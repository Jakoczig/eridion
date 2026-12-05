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

// G4H route enrichment, reproduced on the canonical server path with the
// production (non-bulk) policy: the current system loads automatically with
// no page open; other stops wait for an explicit selection; a temporary
// failure is reported as offline and retried automatically after its
// backoff, without a manual poll.
func TestRouteEnrichmentProductionPolicyAndRetry(t *testing.T) {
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
	waitStates("current system loaded automatically", func(st map[string]string) bool { return st[alpha] == "cached" && st[beta] == "policy_limited" })
	mu.Lock()
	if calls["Fixture Beta"] != 0 {
		t.Fatalf("policy-limited stop requested: %v", calls)
	}
	mu.Unlock()

	// An explicit selection (a route row click) is permitted; it fails.
	advance(61 * time.Second)
	s.routeEnrichment.selectStop(beta)
	waitStates("selected stop offline", func(st map[string]string) bool { return st[beta] == "offline" })

	// After the backoff the stop is retried with no manual action.
	mu.Lock()
	betaFails = false
	mu.Unlock()
	advance(61 * time.Second)
	waitStates("selected stop retried automatically", func(st map[string]string) bool { return st[beta] == "cached" })
	mu.Lock()
	defer mu.Unlock()
	if calls["Fixture Beta"] != 2 || calls["Fixture Alpha"] != 1 {
		t.Fatalf("requests %v, want Alpha 1 and Beta 2", calls)
	}
}
