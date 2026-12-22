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

// 14 December: the known system nearest an endpoint Spansh does not know
// (the destination, as for the origin) is found from trustworthy
// coordinates only: the journal, the game's verified route, or EDSM under
// the community consent. Without any, the player is told the nearest
// system cannot be determined and nothing is asked of Spansh.
func TestSpanshNearestKnownSystemForAnUnknownEndpoint(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	start := time.Now().UTC().Add(-2 * time.Minute)
	for _, line := range []string{
		`{"event":"Fileheader","timestamp":"` + stamp(start) + `","part":1,"gameversion":"4.5.0.0"}`,
		`{"event":"LoadGame","timestamp":"` + stamp(start) + `","FID":"SYNTHETIC-A","Commander":"Fixture"}`,
		`{"event":"FSDJump","timestamp":"` + stamp(start.Add(time.Second)) + `","StarSystem":"Fixture Visited","SystemAddress":9007199254741101,"StarPos":[10,20,30]}`,
		`{"event":"FSDJump","timestamp":"` + stamp(start.Add(2*time.Second)) + `","StarSystem":"Fixture Here","SystemAddress":9007199254741102,"StarPos":[1,2,3]}`,
	} {
		writeGameEvent(t, dir, line)
	}
	routeLine := `{"timestamp":"` + stamp(start.Add(3*time.Second)) + `","event":"NavRoute","Route":[{"StarSystem":"Fixture Here","SystemAddress":9007199254741102,"StarPos":[1,2,3],"StarClass":"K"},{"StarSystem":"Fixture Routed","SystemAddress":9007199254741103,"StarPos":[100,200,300],"StarClass":"K"}]}`
	if err := os.WriteFile(filepath.Join(dir, "NavRoute.json"), []byte(routeLine), 0o600); err != nil {
		t.Fatal(err)
	}
	writeGameEvent(t, dir, routeLine)

	var mu sync.Mutex
	var nearest []string // the coordinates sent to Spansh, one entry per request
	var edsm []string    // the system names asked of EDSM
	reply := func(raw string) *http.Response {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(raw))}
	}
	spansh := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/nearest" {
			t.Errorf("unexpected Spansh request %s", r.URL)
			return reply(`{}`), nil
		}
		q := r.URL.Query()
		mu.Lock()
		nearest = append(nearest, q.Get("x")+","+q.Get("y")+","+q.Get("z"))
		mu.Unlock()
		return reply(`{"system":{"id64":9007199254741200,"name":"Fixture Known","x":0,"y":0,"z":0,"distance":12.34}}`), nil
	})}
	community := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		name := r.URL.Query().Get("systemName")
		mu.Lock()
		edsm = append(edsm, name)
		mu.Unlock()
		if name != "Fixture Edsm" {
			return reply(`{}`), nil
		}
		// The existing EDSM system lookup: identity and coordinates, then
		// the bodies and stations it caches with them.
		switch r.URL.Path {
		case "/api-v1/system":
			return reply(`{"id":5,"id64":9007199254741104,"name":"Fixture Edsm","coords":{"x":5,"y":6,"z":7}}`), nil
		case "/api-system-v1/stations":
			return reply(`{"id":5,"name":"Fixture Edsm","stations":[]}`), nil
		}
		return reply(`{"id":5,"id64":9007199254741104,"name":"Fixture Edsm","bodies":[],"stations":[]}`), nil
	})}
	clock := time.Now()
	var clockMu sync.Mutex
	now := func() time.Time { clockMu.Lock(); defer clockMu.Unlock(); return clock }
	s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: profile, JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true,
		Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond, CommunityClient: community,
		ProviderOptions: providers.Options{Vault: &accountTestVault{}, Manual: true, Client: spansh, Now: now}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	deadline := time.Now().Add(fixtureReadyTimeout)
	for {
		p, _ := s.game.KnownSystem("Fixture Routed")
		if v := s.game.Snapshot(); !v.ImportInProgress && v.CurrentSystem == "Fixture Here" && p.Coordinates != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("journal and route not ready")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := s.providers.Configure("spansh", providers.Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	find := func(body map[string]string) (map[string]any, error) {
		t.Helper()
		raw, _ := json.Marshal(body)
		v, err := s.spanshRPC("findGoSpanshOrigin", raw, false)
		clockMu.Lock()
		clock = clock.Add(11 * time.Second) // past the nearest-system spacing
		clockMu.Unlock()
		if err != nil {
			return nil, err
		}
		out, _ := v.(map[string]any)
		return out, nil
	}
	last := func() string { mu.Lock(); defer mu.Unlock(); return nearest[len(nearest)-1] }
	for _, tc := range []struct {
		body       map[string]string
		coords, by string
	}{
		{map[string]string{"origin": "Fixture Visited"}, "10.00000,20.00000,30.00000", "journal"},
		{map[string]string{"destination": "Fixture Visited"}, "10.00000,20.00000,30.00000", "journal"},
		{map[string]string{"destination": "Fixture Routed"}, "100.00000,200.00000,300.00000", "game route"},
	} {
		got, err := find(tc.body)
		if err != nil || got["name"] != "Fixture Known" || got["distance"] != 12.34 || got["positionFrom"] != tc.by || last() != tc.coords {
			t.Fatalf("%v: %v %v (sent %s)", tc.body, got, err, last())
		}
	}
	mu.Lock()
	edsmBefore := len(edsm)
	mu.Unlock()
	if edsmBefore != 0 {
		t.Fatalf("EDSM asked without consent or need: %v", edsm)
	}
	// EDSM: only with the community consent.
	if _, err := find(map[string]string{"destination": "Fixture Edsm"}); err == nil || !strings.Contains(err.Error(), "cannot be determined") {
		t.Fatalf("without consent: %v", err)
	}
	grantEDSMLookups(t, s) // 21 December: EDSM public reference's Read permission (previously only SetEnabled)
	got, err := find(map[string]string{"destination": "Fixture Edsm"})
	if err != nil || got["positionFrom"] != "EDSM" || last() != "5.00000,6.00000,7.00000" || got["intended"] != "Fixture Edsm" || got["endpoint"] != "destination" {
		t.Fatalf("EDSM coordinates: %v %v", got, err)
	}
	// No trustworthy position: explained, and Spansh is not asked.
	mu.Lock()
	sent := len(nearest)
	mu.Unlock()
	if _, err := find(map[string]string{"destination": "Fixture Nowhere"}); err == nil || !strings.Contains(err.Error(), "no trustworthy position for Fixture Nowhere") {
		t.Fatalf("missing coordinates: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(nearest) != sent {
		t.Fatal("Spansh asked without coordinates")
	}
	for _, bad := range []map[string]string{{}, {"origin": "A", "destination": "B"}} {
		raw, _ := json.Marshal(bad)
		if _, err := s.spanshRPC("findGoSpanshOrigin", raw, false); err == nil {
			t.Fatalf("%v accepted", bad)
		}
	}
}
