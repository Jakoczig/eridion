package webapp

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

// 21 December (review finding 5): the launcher's service status follows the
// newest verified request outcome of this run. After the startup round, a
// gameplay read refused for authentication, then a temporary service
// failure, then a successful reconnection each show without another manual
// service test.
func TestServiceRoundFollowsGameplayOutcomes(t *testing.T) {
	var status atomic.Int32
	status.Store(200)
	var mu sync.Mutex
	clock := time.Now()
	now := func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	transport := transportFunc(func(r *http.Request) (*http.Response, error) {
		code := int(status.Load())
		return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"system":{"name":"Sol","id64":10477373803}}`))}, nil
	})
	dir := t.TempDir()
	writeGameEvent(t, dir, `{"event":"Fileheader","timestamp":"2026-12-12T10:00:00Z","part":1,"gameversion":"4.5.0.0"}`)
	writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"2026-12-12T10:00:00Z","FID":"SYNTHETIC-A","Commander":"Fixture"}`)
	s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: t.TempDir(), JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true,
		Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond,
		ProviderOptions: providers.Options{Vault: &accountTestVault{}, Manual: true, Now: now, Client: &http.Client{Transport: transport}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close(context.Background()) })
	deadline := time.Now().Add(fixtureReadyTimeout)
	for s.serviceRoundView().State != "done" || s.game.FieldCommander() != "SYNTHETIC-A" {
		if time.Now().After(deadline) {
			t.Fatal("fixture not ready")
		}
		time.Sleep(5 * time.Millisecond)
	}
	s.providers.PinAccount("SYNTHETIC-A")
	if err := s.providers.ActivateAccount("SYNTHETIC-A", false); err != nil {
		t.Fatal(err)
	}
	if err := s.providers.Configure("spansh", providers.Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	state := func() ServiceRoundItem {
		for _, it := range s.serviceRoundView().Services {
			if it.ID == "spansh" {
				return it
			}
		}
		return ServiceRoundItem{}
	}
	if st := state().State; st != "deferred" {
		t.Fatalf("before any request: %s", st)
	}
	read := func(code int) {
		t.Helper()
		mu.Lock()
		clock = clock.Add(2 * time.Minute) // past ERIDION's request spacing
		mu.Unlock()
		status.Store(int32(code))
		_, _ = s.providers.Read(context.Background(), "spansh", "system", "10477373803", 1)
	}
	for _, step := range []struct {
		code  int
		state string
	}{
		{http.StatusUnauthorized, "authentication_required"},
		{http.StatusServiceUnavailable, "unavailable"},
		{http.StatusOK, "online"},
	} {
		read(step.code)
		if it := state(); it.State != step.state || it.Reason == "" || it.At == "" {
			t.Fatalf("after HTTP %d: %+v", step.code, it)
		}
	}
	if len(s.diagnosticsSnapshot().Queue) != 0 {
		t.Fatal("a manual service test ran")
	}
}
