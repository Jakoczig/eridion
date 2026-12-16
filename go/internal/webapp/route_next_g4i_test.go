package webapp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
	"github.com/Jakoczig/eridion/go/internal/journal"
)

type recordedInput struct {
	mu   sync.Mutex
	taps []uint16
}

func (r *recordedInput) Foreground() gamecontrol.Window {
	return gamecontrol.Window{Handle: 1, Process: 1}
}
func (r *recordedInput) Tap(_ gamecontrol.Window, scan uint16) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.taps = append(r.taps, scan)
	return nil
}
func (r *recordedInput) count() int { r.mu.Lock(); defer r.mu.Unlock(); return len(r.taps) }

// 13 December: the route-targeting operation holds keys and pastes; both
// are recorded with the taps (a paste as pasteMark).
const pasteMark = 0xffff

func (r *recordedInput) Hold(w gamecontrol.Window, scan uint16, _ time.Duration) error {
	return r.Tap(w, scan)
}
func (r *recordedInput) Paste(w gamecontrol.Window, _ time.Duration) error {
	return r.Tap(w, pasteMark)
}

// Physical finding of 11 December: Route to next stop did nothing for an
// itinerary kept from an earlier session. The itinerary is created in one
// host session, replaced, and imported again in the next one; the game's
// Status is ten minutes old, because nothing changed since. Input is
// simulated; this is not evidence from the game.
//
// Maintainer specification of 13 December: Route to next stop is the full
// targeting operation after the launcher's Spansh auto-targeting setup, so
// this test now runs that setup (synthetic presets of
// tests/testdata/targeting, Galaxy Map on B), imports stops with system
// addresses and expects the map key held first. It previously expected one
// tap of F8 with no setup.
func TestRouteToNextStopWithAnItineraryFromAnEarlierSession(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	start := time.Now().UTC().Add(-11 * time.Minute)
	for _, line := range []string{
		`{"event":"Fileheader","timestamp":"` + stamp(start) + `","part":1,"gameversion":"4.5.0.0"}`,
		`{"event":"LoadGame","timestamp":"` + stamp(start) + `","FID":"SYNTHETIC-A","Commander":"Fixture","Ship":"explorer_nx","ShipID":8}`,
		`{"event":"Loadout","timestamp":"` + stamp(start) + `","Ship":"explorer_nx","ShipID":8,"Modules":[]}`,
		`{"event":"Location","timestamp":"` + stamp(start.Add(time.Second)) + `","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`,
	} {
		writeGameEvent(t, dir, line)
	}
	status := `{"timestamp":"` + stamp(start.Add(time.Minute)) + `","event":"Status","Flags":16777224,"Flags2":0,"Pips":[4,4,4],"GuiFocus":0,"Fuel":{"FuelMain":20.0,"FuelReservoir":0.5},"Cargo":0.0}`
	if err := os.WriteFile(filepath.Join(dir, "Status.json"), []byte(status), 0o600); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var copied []string
	input := &recordedInput{}
	sources := targetingFolders(t)
	open := func() *Server {
		s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: profile, JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true, LegacyTrial: true,
			Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond, GameBindings: sources,
			GameInput:    func([]string) gamecontrol.Input { return input },
			GameRunning:  func() (bool, error) { return false, nil },
			CopyWaypoint: func(name string) error { mu.Lock(); defer mu.Unlock(); copied = append(copied, name); return nil }})
		if err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(fixtureReadyTimeout)
		for v := s.game.Snapshot(); v.ImportInProgress || v.CurrentSystem != "Fixture Alpha"; v = s.game.Snapshot() {
			if time.Now().After(deadline) {
				t.Fatal("journal replay not ready")
			}
			time.Sleep(5 * time.Millisecond)
		}
		return s
	}
	ctx := context.Background()
	s := open()
	csv := func(name, systems string) {
		t.Helper()
		raw, _ := json.Marshal(map[string]any{"name": name, "csv": "System Name,SystemAddress\n" + systems})
		if _, err := s.fieldRPC(ctx, "importGoItinerary", raw); err != nil {
			t.Fatal(err)
		}
	}
	csv("Earlier route", "Fixture Alpha,9007199254740993\nFixture Beta,9007199254740994\nFixture Gamma,9007199254740996\n")
	csv("Another route", "Fixture Delta,9007199254740997\n")
	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}

	s = open()
	t.Cleanup(func() { _ = s.Close(ctx) })
	db, _ := s.game.History()
	plans, err := db.Itineraries("SYNTHETIC-A")
	if err != nil || len(plans) != 2 {
		t.Fatalf("%d saved plans (%v)", len(plans), err)
	}
	for _, p := range plans {
		if p.Name == "Earlier route" {
			raw, _ := json.Marshal(map[string]any{"id": p.ID, "revision": p.Revision, "action": "activate", "acknowledge": true})
			if _, err := s.spanshRPC("setGoRouteLifecycle", raw, false); err != nil {
				t.Fatal(err)
			}
		}
	}
	rpc := func(name string, body any) (any, error) {
		raw, _ := json.Marshal(body)
		return s.gameControlRPC(ctx, name, raw, socketPrincipal{valid: func() bool { return true }}, s.account.current())
	}
	if _, err := rpc("setG4FGameSettings", map[string]any{"enabled": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := rpc("setupG4FTargeting", map[string]any{"acknowledge": true}); err != nil {
		t.Fatal(err)
	}
	view := func() gamecontrol.View {
		t.Helper()
		v, err := rpc("getG4FGameControls", nil)
		if err != nil {
			t.Fatal(err)
		}
		return v.(gamecontrol.View)
	}
	// A restored session counts as running once the game writes again.
	writeGameEvent(t, dir, `{"event":"Music","timestamp":"`+stamp(time.Now())+`","MusicTrack":"Exploration"}`)
	deadline := time.Now().Add(5 * time.Second)
	v := view()
	for ; !v.CanPrepareRoute && time.Now().Before(deadline); v = view() {
		time.Sleep(10 * time.Millisecond)
	}
	if !v.CanPrepareRoute || v.Ticket == "" {
		t.Fatalf("Route to next stop unavailable: %q", v.Unavailable[gamecontrol.Route])
	}
	run := func(id string) error {
		_, err := rpc("runG4FGameAction", map[string]any{"id": id, "action": gamecontrol.Route, "ticket": view().Ticket, "acknowledge": true})
		return err
	}
	if err := run("route-first-request"); err != nil {
		t.Fatal(err)
	}
	for deadline = time.Now().Add(5 * time.Second); input.count() < 1 && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	got := strings.Join(copied, ",")
	mu.Unlock()
	if input.count() != 1 || input.taps[0] != gamecontrol.ScanCode("Key_B") || got != "Fixture Beta" {
		t.Fatalf("taps %v, copied %q", input.taps, got)
	}
	// While it waits for the plot, a second request sends nothing.
	if err := run("route-while-waiting"); err == nil || input.count() != 1 {
		t.Fatalf("a second request ran during the first (%v)", err)
	}
	// The player gives up; the same stop can be prepared again at once.
	s.gameControls.Cancel()
	for deadline = time.Now().Add(5 * time.Second); view().Busy && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	if err := run("route-manual-retry"); err != nil {
		t.Fatalf("manual retry refused: %v", err)
	}
	s.gameControls.Cancel()
}
