package webapp

import (
	"context"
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

// 12 December (final round, review): while EDSM system information is on,
// its startup check (since 19 December, EDSM public reference's) is deferred, not dropped. It runs through the same test
// queue once terminals may open, after a quiet period, only while no system
// lookup is running or waiting, and only when the shared EDSM budget has a
// slot: a gameplay lookup goes first and is never delayed by it. Mocked
// transports and a fake budget clock.
func TestDeferredEDSMCheckWaitsForIdleLookupsAndTheBudget(t *testing.T) {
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
	var order []string
	release := make(chan struct{})
	transport := transportFunc(func(r *http.Request) (*http.Response, error) {
		name := r.URL.Query().Get("systemName")
		mu.Lock()
		order = append(order, r.URL.Path+"?"+name)
		mu.Unlock()
		if name == "Fixture Blocked" {
			<-release // a gameplay lookup in progress
		}
		body := `{"name":"Sol","id64":10477373803}`
		if name != "Sol" {
			body = `{}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	const quiet = 300 * time.Millisecond
	start := func() *Server {
		s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: profile, JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true,
			CommunityClient: &http.Client{Transport: transport}, CommunityNow: clock, Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond,
			ServiceCheckQuiet: quiet, ServiceCheckPoll: 10 * time.Millisecond,
			ProviderOptions: providers.Options{Vault: &accountTestVault{}, Manual: true, Now: clock, Client: &http.Client{Transport: transport}}})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	// 19 December (EDSM merge): the system map's EDSM lookups follow EDSM
	// public reference's Read permission, which belongs to a commander. As on
	// a real profile, the commander is known from an earlier run, so the
	// permission is active when the startup round is planned. Previously one
	// start sufficed, with a separate "community" check.
	earlier := start()
	activateFixtureCommander(t, earlier)
	// The commander is stored once the journal import finished.
	ready := time.Now().Add(fixtureReadyTimeout)
	for v := earlier.game.Snapshot(); v.ImportInProgress || v.CurrentSystem == ""; v = earlier.game.Snapshot() {
		if time.Now().After(ready) {
			t.Fatal("journal import not finished")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := earlier.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	// A lookup of the first run used the one-per-minute EDSM budget at the
	// fake time; the second run starts after it.
	mu.Lock()
	order = nil
	now = now.Add(2 * time.Minute)
	mu.Unlock()
	s := start()
	t.Cleanup(func() { s.Close(context.Background()) })
	state := func() string {
		for _, item := range s.serviceRoundView().Services {
			if item.ID == "edsm-reference" {
				return item.State
			}
		}
		return ""
	}
	sol := func() int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, o := range order {
			if strings.HasSuffix(o, "?Sol") {
				n++
			}
		}
		return n
	}
	deadline := time.Now().Add(fixtureReadyTimeout)
	for s.serviceRoundView().State != "done" {
		if time.Now().After(deadline) {
			t.Fatal("startup round did not finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
	<-s.serviceGate()
	if state() != "deferred" || sol() != 0 {
		t.Fatalf("at the gate: %s, %d checks", state(), sol())
	}
	// A terminal opens and asks for its system: the lookup runs first.
	lookupDone := make(chan struct{})
	go func() { s.community.Lookup(context.Background(), "Fixture Blocked"); close(lookupDone) }()
	time.Sleep(3 * quiet)
	if sol() != 0 || state() != "deferred" {
		t.Fatalf("the deferred check ran during a lookup: %d", sol())
	}
	close(release)
	<-lookupDone
	// The lookup took the one-per-minute slot: the check waits for it.
	time.Sleep(3 * quiet)
	if sol() != 0 {
		t.Fatalf("the deferred check ignored the shared budget: %d", sol())
	}
	mu.Lock()
	now = now.Add(61 * time.Second)
	mu.Unlock()
	// 21 December (review finding 5): the lookup's own verified outcome
	// already shows the service online; the test therefore waits for the
	// deferred check's request itself (it previously waited for "online").
	for sol() < 1 || state() != "online" {
		if time.Now().After(deadline.Add(10 * time.Second)) {
			t.Fatalf("the deferred check never ran: %s %v", state(), order)
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	first := order[0]
	mu.Unlock()
	if sol() != 1 || !strings.HasSuffix(first, "?Fixture Blocked") {
		t.Fatalf("order %v", order)
	}
	// Advanced diagnostics show the same result.
	for _, d := range s.diagnosticsSnapshot().Services {
		if d.ID == "edsm-reference" && (d.LastTest == nil || d.LastTest.Status != "success") {
			t.Fatalf("diagnostics: %+v", d.LastTest)
		}
	}
}
