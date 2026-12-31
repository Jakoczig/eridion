package webapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

// G4H follow-up: Test all on the canonical server path. EDSM's community
// system information, account and public reference tests share one request
// per minute; the queue runs them one after another as slots free, shows the
// wait, and none of them fails because of the others. Mocked transports and
// a fake clock: the queue's sleep advances the clock.
func TestDiagnosticsQueueRunsSharedBudgetTestsInTurn(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	for _, pair := range [][2]string{{"replay.jsonl", "Journal.20260101.01.log"}, {"Status.json", "Status.json"}} {
		raw, err := os.ReadFile(filepath.Join("../../../tests/testdata/g2e", pair[0]))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, pair[1]), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	seedEDSMLookups(t, profile)
	var mu sync.Mutex
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	type sent struct {
		path string
		at   time.Time
	}
	var requests []sent
	transport := transportFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		requests = append(requests, sent{r.URL.Host + r.URL.Path, now})
		mu.Unlock()
		body := `{}`
		switch r.URL.Host + r.URL.Path {
		case "www.edsm.net/api-v1/system":
			body = `{"name":"Sol","id64":10477373803}`
		case "www.edsm.net/api-logs-v1/get-logs":
			body = `{"msgnum":100,"logs":[]}`
		case "www.edsm.net/api-system-v1/stations":
			body = `{"id64":10477373803,"stations":[]}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: profile, JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true,
		CommunityClient: &http.Client{Transport: transport}, CommunityNow: clock, Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond,
		ProviderOptions: providers.Options{Vault: &accountTestVault{}, Manual: true, Now: clock, Client: &http.Client{Transport: transport}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close(context.Background()) })
	activateFixtureCommander(t, s)
	deadline := time.Now().Add(fixtureReadyTimeout)
	for v := s.game.Snapshot(); v.ImportInProgress || v.CurrentSystem == ""; v = s.game.Snapshot() {
		if time.Now().After(deadline) {
			t.Fatal("journal replay not ready")
		}
		time.Sleep(5 * time.Millisecond)
	}
	// 12 December (final round): the process's startup check round leaves
	// the EDSM budget to system lookups while EDSM system information is on
	// (Deferred), so it sends no EDSM request.
	for s.serviceRoundView().State != "done" {
		if time.Now().After(deadline) {
			t.Fatal("startup service round did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	startup := len(requests)
	mu.Unlock()
	if startup != 0 {
		t.Fatalf("the startup round took an EDSM request slot: %d requests", startup)
	}
	// 19 December (EDSM merge, maintainer request): the system map's EDSM
	// lookups are checked as EDSM public reference; this previously checked
	// a separate "community" (EDSM system information) item.
	for _, item := range s.serviceRoundView().Services {
		if item.ID == "community" || (item.ID == "edsm-reference" && item.State != "deferred") {
			t.Fatalf("EDSM public reference: %s %s", item.ID, item.State)
		}
	}
	if err := s.providers.SetCredential("edsm", providers.Credential{APIKey: "synthetic-key", Commander: "Fixture"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"edsm", "edsm-reference"} {
		if err := s.providers.Configure(id, providers.Config{Read: true}); err != nil {
			t.Fatal(err)
		}
	}
	var waits []diagJob
	release := make(chan struct{})
	s.diagSleep = func(ctx context.Context, d time.Duration) error {
		<-release // hold the first wait until the duplicate click is checked
		v := s.diagnosticsSnapshot()
		mu.Lock()
		for _, j := range v.Queue {
			if j.State == "waiting" {
				waits = append(waits, j)
			}
		}
		now = now.Add(d)
		mu.Unlock()
		return nil
	}
	rpc := func(name, message string) map[string]any {
		t.Helper()
		out, err := s.diagnosticsRPC(context.Background(), name, json.RawMessage(message))
		if err != nil {
			t.Fatal(err)
		}
		return out.(map[string]any)
	}
	started := rpc("testGoServices", "")["started"].([]string)
	if len(started) < 3 {
		t.Fatalf("started %v", started)
	}
	// A repeated click on a queued test is ignored.
	if again := rpc("testGoService", `{"id":"edsm"}`); len(again["started"].([]string)) != 0 || len(again["alreadyQueued"].([]string)) != 1 {
		t.Fatalf("duplicate click started a second test: %v", again)
	}
	close(release)
	deadline = time.Now().Add(30 * time.Second)
	for len(s.diagnosticsSnapshot().Queue) != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("queue did not drain: %+v", s.diagnosticsSnapshot().Queue)
		}
		time.Sleep(10 * time.Millisecond)
	}
	v := s.diagnosticsSnapshot()
	// 19 December: Test all no longer runs a separate community check (it
	// duplicated EDSM public reference's); previously three EDSM tests.
	results := map[string]string{}
	for _, d := range v.Services {
		if d.LastTest != nil {
			results[d.ID] = d.LastTest.Status + "/" + d.LastTest.Reason
		}
		if d.ID == "edsm" && (d.LastSuccess == nil || d.LastSuccess.Operation != "get-logs") {
			t.Fatalf("EDSM account success must come from its authenticated request: %+v", d.LastSuccess)
		}
		if d.ID == "edsm-reference" && (d.LastSuccess == nil || d.LastSuccess.Operation != "stations") {
			t.Fatalf("public reference attribution: %+v", d.LastSuccess)
		}
	}
	if v.Community != nil && v.Community.LastTest != nil {
		t.Fatalf("a separate community check ran: %+v", v.Community.LastTest)
	}
	if results["edsm"] != "success/" || results["edsm-reference"] != "success/" {
		t.Fatalf("Test all failed its own tests: %v", results)
	}
	mu.Lock()
	defer mu.Unlock()
	var edsm []sent
	for _, r := range requests {
		if strings.HasPrefix(r.path, "www.edsm.net") {
			edsm = append(edsm, r)
		}
	}
	if len(edsm) != 2 {
		t.Fatalf("EDSM requests %v", edsm)
	}
	for i := 1; i < len(edsm); i++ {
		if gap := edsm[i].at.Sub(edsm[i-1].at); gap < time.Minute {
			t.Fatalf("EDSM spacing not kept: %v", edsm)
		}
	}
	if len(waits) < 1 {
		t.Fatalf("waiting state not shown: %+v", waits)
	}
	for _, w := range waits {
		if w.Budget != "edsm" || w.Reason != "local_spacing" || w.Until == "" {
			t.Fatalf("wait state: %+v", w)
		}
	}
}
