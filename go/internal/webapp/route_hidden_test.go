package webapp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Clear planned route (11 December) hides the game route ERIDION shows. The
// game's NavRoute.json and the saved itineraries are untouched, the next
// route the game plots is shown, and the choice survives a restart.
func TestClearPlannedRouteIsLocalAndKeepsItineraries(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	for _, pair := range [][2]string{{"replay.jsonl", "Journal.20260101.01.log"}, {"NavRoute.json", "NavRoute.json"}, {"Status.json", "Status.json"}, {"Cargo.json", "Cargo.json"}} {
		raw, err := os.ReadFile(filepath.Join("../../../tests/testdata/g2e", pair[0]))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, pair[1]), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := startG4IRouteServer(t, dir, profile, nil)
	at := time.Now()
	plot := func(stops []int) {
		t.Helper()
		at = at.Add(2 * time.Second)
		line := g4iNavRoute(stops, at)
		if err := os.WriteFile(filepath.Join(dir, "NavRoute.json"), []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
		writeGameEvent(t, dir, line)
	}
	shown := func(s *Server) int {
		return len(legacyRoute(s.visibleNavigation(s.game.Navigation()), s.game.NavigationContext())["route"].([]map[string]any))
	}
	waitShown := func(s *Server, want int) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for shown(s) != want {
			if time.Now().After(deadline) {
				t.Fatalf("%d route rows, want %d", shown(s), want)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	writeGameEvent(t, dir, `{"event":"Location","timestamp":"`+time.Now().UTC().Format(time.RFC3339)+`","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`)
	plot([]int{0, 1, 2})
	waitShown(s, 3)
	csv, _ := json.Marshal(map[string]any{"name": "Saved plan", "csv": "System Name\nFixture R5\nFixture R6\n"})
	if _, err := s.fieldRPC(context.Background(), "importGoItinerary", csv); err != nil {
		t.Fatal(err)
	}
	db, _ := s.game.History()
	before, err := db.Itinerary(s.game.FieldCommander(), "")
	if err != nil {
		t.Fatal(err)
	}
	game, _ := os.ReadFile(filepath.Join(dir, "NavRoute.json"))

	if err = s.clearPlannedRoute(); err != nil {
		t.Fatal(err)
	}
	waitShown(s, 0)
	if after, _ := os.ReadFile(filepath.Join(dir, "NavRoute.json")); string(after) != string(game) {
		t.Fatal("the game's route file was written")
	}
	if after, err := db.Itinerary(s.game.FieldCommander(), ""); err != nil || after.ID != before.ID || after.Revision != before.Revision || !after.Active {
		t.Fatalf("the itinerary changed: %+v %v", after, err)
	}
	if err = s.clearPlannedRoute(); err == nil {
		t.Fatal("cleared a route that is not shown")
	}
	if err = s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	s = startG4IRouteServer(t, dir, profile, nil)
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	writeGameEvent(t, dir, `{"event":"Music","timestamp":"`+time.Now().UTC().Format(time.RFC3339)+`","MusicTrack":"Exploration"}`)
	time.Sleep(200 * time.Millisecond)
	waitShown(s, 0)
	plot([]int{0, 3, 4, 5})
	waitShown(s, 4)
}
