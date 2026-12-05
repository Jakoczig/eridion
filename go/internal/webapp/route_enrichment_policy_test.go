package webapp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// G4I route enrichment on the canonical server path with production
// options (no fixture bulk flag): every route stop is looked up
// automatically with no page open and no selection; a temporary failure is
// reported as offline and retried automatically after its backoff, without
// a manual poll. This replaces the G4H policy (current system only, other
// stops on selection), which G4I item 1 removes.
func TestRouteEnrichmentEveryStopAutomaticAndRetry(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	for _, pair := range [][2]string{{"replay.jsonl", "Journal.20260101.01.log"}, {"NavRoute.json", "NavRoute.json"}, {"Status.json", "Status.json"}, {"Cargo.json", "Cargo.json"}} {
		raw, err := os.ReadFile(filepath.Join("../../../tests/testdata/g2e", pair[0]))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, pair[1]), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := privatefs.Write(profile, "community.json", []byte(`{"enabled":true}`)); err != nil {
		t.Fatal(err)
	}
	var clock atomic.Int64
	clock.Store(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC).Unix())
	now := func() time.Time { return time.Unix(clock.Load(), 0).UTC() }
	advance := func(d time.Duration) { clock.Add(int64(d / time.Second)) }
	var mu sync.Mutex
	calls := map[string]int{}
	betaFails := true
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api-v1/systems" {
			// Documented multi-system metadata lookup for the route.
			mu.Lock()
			calls["metadata"]++
			mu.Unlock()
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`[{"name":"Fixture Alpha","id64":9007199254740993},{"name":"Fixture Beta","id64":9007199254740994}]`))}, nil
		}
		name := r.URL.Query().Get("systemName")
		mu.Lock()
		calls[name]++
		fail := name == "Fixture Beta" && betaFails
		mu.Unlock()
		if fail {
			return nil, &net.OpError{Op: "dial", Err: errors.New("network unreachable")}
		}
		id := map[string]string{"Fixture Alpha": "9007199254740993", "Fixture Beta": "9007199254740994"}[name]
		body := `{"name":"` + name + `","id64":` + id + `,"bodyCount":1,"bodies":[{"bodyId":1,"name":"` + name + ` 1","type":"Planet"}]}`
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: profile, JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true,
		LegacyTrial: true, LANRemote: true, CommunityClient: client, CommunityNow: now, Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close(context.Background()) })
	if s.routeEnrichment == nil {
		t.Fatal("route enrichment not running")
	}
	deadline := time.Now().Add(fixtureReadyTimeout)
	for v := s.game.Snapshot(); v.ImportInProgress || v.CurrentSystem != "Fixture Alpha"; v = s.game.Snapshot() {
		if time.Now().After(deadline) {
			t.Fatal("journal replay not ready")
		}
		time.Sleep(5 * time.Millisecond)
	}
	// A live arrival makes the navigation context current, as in play.
	writeGameEvent(t, dir, `{"event":"Location","timestamp":"`+time.Now().UTC().Format(time.RFC3339)+`","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`)
	const alpha, beta = "9007199254740993", "9007199254740994"
	waitStates := func(what string, ok func(map[string]string) bool) map[string]string {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for {
			_, enabled := s.community.Revision()
			_, states, _ := s.routeEnrichment.snapshot(enabled, s.community.ActiveAstronomy())
			if ok(states) {
				return states
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: %v (calls %v)", what, states, calls)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	// Both stops are looked up with no selection, one after the other with
	// ERIDION's own astronomy spacing; Beta fails first.
	waitStates("current system looked up automatically", func(st map[string]string) bool { return st[alpha] == "cached" && st[beta] == "queued" })
	advance(11 * time.Second)
	waitStates("next stop looked up automatically", func(st map[string]string) bool { return st[alpha] == "cached" && st[beta] == "offline" })

	// After the backoff the stop is retried with no manual action.
	mu.Lock()
	betaFails = false
	mu.Unlock()
	advance(61 * time.Second)
	waitStates("stop retried automatically", func(st map[string]string) bool { return st[beta] == "cached" })
	mu.Lock()
	defer mu.Unlock()
	if calls["Fixture Beta"] != 2 || calls["Fixture Alpha"] != 1 || calls["metadata"] != 1 {
		t.Fatalf("requests %v, want Alpha 1, Beta 2 and one metadata request", calls)
	}
}
