package webapp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/navcontext"
	"github.com/Jakoczig/eridion/go/internal/navstate"
)

// Physical testing (25 December): with 202 systems plotted, the Route page got
// no distance for the systems beyond the map's shortened point list and
// stopped, also after every restart. The list also lost the systems passed
// more than 64 jumps ago. Every row's distance now comes from the route
// itself, whatever its length and progress.
func TestRouteDistancesCoverTheCompleteRoute(t *testing.T) {
	for _, tc := range []struct{ systems, jumps int }{{193, 0}, {202, 0}, {100, 80}, {navstate.MaxHops, 0}} {
		t.Run(fmt.Sprintf("%d systems after %d jumps", tc.systems, tc.jumps), func(t *testing.T) {
			dir := t.TempDir()
			at := time.Now().Add(-time.Hour)
			stamp := func(offset int) string { return at.Add(time.Duration(offset) * time.Second).UTC().Format(time.RFC3339) }
			name := func(i int) string {
				if i == 0 {
					return "Fixture Alpha"
				}
				return fmt.Sprintf("Fixture Sector AB-C d%d", i)
			}
			lines := []map[string]any{
				{"timestamp": stamp(0), "event": "Fileheader", "part": 1, "gameversion": "4.5.0.1", "build": "r337574/r0 "},
				{"timestamp": stamp(1), "event": "LoadGame", "FID": "SYNTHETIC-A", "Commander": "Fixture Pilot", "Odyssey": true},
				{"timestamp": stamp(2), "event": "Location", "StarSystem": name(0), "SystemAddress": 1000, "StarPos": []int{0, 0, 0}},
				{"timestamp": stamp(3), "event": "NavRoute"},
			}
			route := make([]map[string]any, tc.systems)
			for i := range route {
				route[i] = map[string]any{"StarSystem": name(i), "SystemAddress": 1000 + i, "StarPos": []int{i * 9, 0, 0}, "StarClass": "K"}
			}
			for i := 1; i <= tc.jumps; i++ {
				lines = append(lines, map[string]any{"timestamp": stamp(3 + i), "event": "FSDJump", "StarSystem": name(i), "SystemAddress": 1000 + i, "StarPos": []int{i * 9, 0, 0}})
			}
			var text []byte
			for _, line := range lines {
				raw, _ := json.Marshal(line)
				text = append(append(text, raw...), '\n')
			}
			sidecar, _ := json.Marshal(map[string]any{"timestamp": stamp(3), "event": "NavRoute", "Route": route})
			for file, raw := range map[string][]byte{"Journal.2026-12-25T080000.01.log": text, "NavRoute.json": sidecar} {
				if err := os.WriteFile(filepath.Join(dir, file), raw, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: t.TempDir(), JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true, LegacyTrial: true, Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close(context.Background())
			for deadline := time.Now().Add(fixtureReadyTimeout); ; time.Sleep(5 * time.Millisecond) {
				v := s.game.Navigation()
				if len(v.Hops) == tc.systems && v.CurrentSystem == name(tc.jumps) && v.RemainingJumps != nil && !s.game.Snapshot().ImportInProgress {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("the route wasn't read: %d systems, at %q, %s, truncated %v", len(v.Hops), v.CurrentSystem, v.RouteState, v.Truncated)
				}
			}
			navigation, navContext, survey, _ := s.game.ExplorationRouteSnapshot()
			for page, view := range map[string]map[string]any{
				"Navigation":  legacyRoute(s.game.Navigation(), s.game.NavigationContext()),
				"Exploration": legacyExplorationRoute(navigation, navContext, survey),
			} {
				rows := view["route"].([]map[string]any)
				if len(rows) != tc.systems {
					t.Fatalf("%s: %d rows", page, len(rows))
				}
				for i, row := range rows {
					want := float64(max(i-tc.jumps, tc.jumps-i) * 9)
					if got, ok := row["distance"].(float64); !ok || got != want {
						t.Fatalf("%s: system %d: distance %v, want %v", page, i+1, row["distance"], want)
					}
					if p, _ := row["position"].(*[3]float64); p == nil || p[0] != float64(i*9) {
						t.Fatalf("%s: system %d has no position", page, i+1)
					}
				}
			}
		})
	}
}

// An unknown own position stays unknown: no distance, never zero.
func TestRouteDistanceStaysUnknownWithoutAPosition(t *testing.T) {
	x := [3]float64{1, 2, 3}
	v := legacyRoute(navstate.NavigationView{Hops: []navstate.Hop{{Address: "1", Name: "Fixture Alpha", Coordinates: &x}}}, navcontext.View{})
	if row := v["route"].([]map[string]any)[0]; row["distance"] != nil || v["destination"].(map[string]any)["distance"] != nil {
		t.Fatalf("a distance without a position: %v", row)
	}
}
