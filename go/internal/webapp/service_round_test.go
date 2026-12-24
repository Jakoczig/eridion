package webapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

// Startup service checks (12 December, final round): one round per
// process, gameplay terminals wait until it has answered or for at most the
// limit, waiting checks continue as Deferred, and no upload or test of a
// disabled service is made. Transports are mocks with synthetic latencies;
// the limit is shortened from 15 s to keep the test quick.
// 21 December (review finding 6): EDSM public reference's Read permission
// turns the system map's EDSM lookups on at once (no longer after the
// periodic follow-up this test raced with), and while they are on the
// startup round defers the EDSM check to them (12 December design); the
// cases previously expected an immediate EDSM check.
func TestStartupServiceRoundTimings(t *testing.T) {
	const limit = 1500 * time.Millisecond
	type behaviour struct {
		delay  time.Duration
		status int
		err    error
		hang   bool
	}
	for _, tc := range []struct {
		name     string
		hosts    map[string]behaviour
		cooldown bool
		want     map[string]string
		maxGate  time.Duration
		minGate  time.Duration
	}{
		{"all online", map[string]behaviour{"spansh.co.uk": {delay: 120 * time.Millisecond, status: 200}, "www.edsm.net": {delay: 80 * time.Millisecond, status: 200}}, false,
			map[string]string{"spansh": "online", "edsm-reference": "deferred", "edastro": "disabled"}, 800 * time.Millisecond, 0},
		{"offline", map[string]behaviour{"spansh.co.uk": {err: errors.New("dial tcp: connection refused")}, "www.edsm.net": {err: errors.New("dial tcp: connection refused")}}, false,
			map[string]string{"spansh": "unavailable", "edsm-reference": "deferred"}, 800 * time.Millisecond, 0},
		{"timeout", map[string]behaviour{"spansh.co.uk": {hang: true}, "www.edsm.net": {status: 200}}, false,
			map[string]string{"spansh": "checking", "edsm-reference": "deferred"}, limit + 600*time.Millisecond, limit - 100*time.Millisecond},
		{"cooldown", map[string]behaviour{"spansh.co.uk": {status: 200}, "www.edsm.net": {status: 200}}, true,
			map[string]string{"spansh": "deferred", "edsm-reference": "deferred"}, 800 * time.Millisecond, 0},
		{"partial", map[string]behaviour{"spansh.co.uk": {status: 503}, "www.edsm.net": {status: 200}}, false,
			map[string]string{"spansh": "unavailable", "edsm-reference": "deferred"}, 800 * time.Millisecond, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var uploads, requests int
			transport := transportFunc(func(r *http.Request) (*http.Response, error) {
				mu.Lock()
				requests++
				if r.Method == "POST" {
					uploads++
				}
				b := tc.hosts[r.URL.Host]
				mu.Unlock()
				if b.hang {
					<-r.Context().Done()
					return nil, r.Context().Err()
				}
				time.Sleep(b.delay)
				if b.err != nil {
					return nil, b.err
				}
				return &http.Response{StatusCode: b.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"name":"Sol","id64":10477373803,"stations":[]}`))}, nil
			})
			dir := t.TempDir()
			writeGameEvent(t, dir, `{"event":"Fileheader","timestamp":"2026-12-12T10:00:00Z","part":1,"gameversion":"4.5.0.0"}`)
			writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"2026-12-12T10:00:00Z","FID":"SYNTHETIC-A","Commander":"Fixture"}`)
			s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: t.TempDir(), JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true,
				Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond,
				ProviderOptions: providers.Options{Vault: &accountTestVault{}, Manual: true, Client: &http.Client{Transport: transport}}})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { s.Close(context.Background()) })
			deadline := time.Now().Add(fixtureReadyTimeout)
			for s.serviceRoundView().State != "done" {
				if time.Now().After(deadline) {
					t.Fatal("the first round did not finish")
				}
				time.Sleep(5 * time.Millisecond)
			}
			if requests != 0 {
				t.Fatalf("a round with nothing enabled made %d requests", requests)
			}
			for s.game.FieldCommander() != "SYNTHETIC-A" {
				if time.Now().After(deadline) {
					t.Fatal("commander not verified")
				}
				time.Sleep(5 * time.Millisecond)
			}
			s.providers.PinAccount("SYNTHETIC-A")
			if err := s.providers.ActivateAccount("SYNTHETIC-A", false); err != nil {
				t.Fatal(err)
			}
			// Consent as the owner set it before this run; EDAstro stays off.
			for _, id := range []string{"spansh", "edsm-reference"} {
				if err := s.providers.Configure(id, providers.Config{Read: true}); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.providers.Configure("eddn", providers.Config{Upload: true, Categories: []string{"travel"}}); err != nil {
				t.Fatal(err)
			}
			if tc.cooldown {
				// Spansh asked ERIDION to wait ten minutes earlier in this run.
				b := tc.hosts["spansh.co.uk"]
				tc.hosts["spansh.co.uk"] = behaviour{status: 429}
				s.providers.TestService(context.Background(), "spansh", "")
				tc.hosts["spansh.co.uk"] = b
			}
			mu.Lock()
			requests = 0
			mu.Unlock()
			// A new process: one round, gate at most the limit.
			s.round = serviceRound{limit: limit}
			s.initServiceRound()
			began := time.Now()
			s.startServiceRound()
			s.startServiceRound() // a terminal opening or a refresh starts nothing
			<-s.serviceGate()
			gate := time.Since(began)
			if gate > tc.maxGate || gate < tc.minGate {
				t.Fatalf("terminals waited %s (want %s–%s)", gate, tc.minGate, tc.maxGate)
			}
			view := s.serviceRoundView()
			got := map[string]string{}
			for _, item := range view.Services {
				got[item.ID] = item.State
			}
			for id, state := range tc.want {
				if got[id] != state {
					t.Fatalf("%s: %s (all %v)", id, got[id], got)
				}
			}
			// 12 December (final round, review): an upload-only service is
			// never tested and shows its delivery as unverified until a real
			// submission is confirmed. This previously expected it to be
			// absent from the status. No request reaches it (uploads == 0).
			// 13 December: without a shared session it is waiting for
			// sharing (previously reported as unverified).
			if got["eddn"] != "waiting_session" {
				t.Fatalf("upload-only service: %q", got["eddn"])
			}
			mu.Lock()
			defer mu.Unlock()
			if uploads != 0 {
				t.Fatalf("%d uploads", uploads)
			}
			t.Logf("%s: gameplay terminals waited %s; requests %d; states %v", tc.name, gate.Round(time.Millisecond), requests, got)
		})
	}
}
