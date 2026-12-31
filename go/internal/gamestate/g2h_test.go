package gamestate

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The context holds the complete route (25 December; it was cut at 192).
func TestG2HGalaxyContextHoldsTheCompleteRoute(t *testing.T) {
	dir := g2bSource(t)
	var route struct {
		Timestamp string           `json:"timestamp"`
		Event     string           `json:"event"`
		Route     []map[string]any `json:"Route"`
	}
	route.Timestamp = "2026-01-01T00:00:02Z"
	route.Event = "NavRoute"
	for i := 0; i < 220; i++ {
		name := fmt.Sprintf("Fixture Route %d", i)
		if i == 0 {
			name = "Fixture Alpha"
		}
		if i == 1 {
			name = "Fixture Beta"
		}
		route.Route = append(route.Route, map[string]any{"StarSystem": name, "SystemAddress": json.Number(fmt.Sprint(uint64(9007199254740993) + uint64(i))), "StarPos": []int{i, 0, 0}, "StarClass": "G"})
	}
	raw, _ := json.Marshal(route)
	if err := os.WriteFile(filepath.Join(dir, "NavRoute.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "Journal.20260101.01.log")
	raw, _ = os.ReadFile(path)
	raw = []byte(strings.ReplaceAll(string(raw), `"RemainingJumpsInRoute":1`, `"RemainingJumpsInRoute":219`))
	os.WriteFile(path, raw, 0600)
	s := startService(t, dir)
	waitProjection(t, s, func() bool { return len(s.Navigation().Hops) == 220 })
	v := s.NavigationContext()
	if len(v.Points) < 219 || len(v.Points) > contextPoints {
		t.Fatal("remaining systems missing from the context", len(v.Points))
	}
	if r := v.GalaxyRoute; r == nil || len(r.Positions) != 220 || r.CurrentIndex != 0 || r.Truncated || r.Bounds[1][0] != 219 || r.Destination.Name != "Fixture Route 219" {
		t.Fatalf("complete overlay or remaining route frame: %+v", r)
	}
	found := false
	for _, p := range v.Points {
		if p.Name == "Fixture Route 219" && p.Coordinates != nil {
			found = true
		}
	}
	if !found {
		t.Fatal("known plotted destination was lost to the context budget")
	}
	appendEvent(t, dir, `{"event":"FSDJump","timestamp":"2026-01-01T00:00:20Z","StarSystem":"Fixture Route 210","SystemAddress":9007199254741203,"StarPos":[210,0,0]}`)
	waitProjection(t, s, func() bool { return s.Navigation().CurrentSystem == "Fixture Route 210" })
	v = s.NavigationContext()
	if len(v.Points) > contextPoints {
		t.Fatal("unbounded remaining context")
	}
	if r := v.GalaxyRoute; r == nil || r.CurrentIndex != 16 || r.Truncated || r.Bounds[0][0] != 210 || r.Positions[0][0] != 194 {
		t.Fatalf("completed overlay shouldn't set the route camera: %+v", r)
	}
	for i := 211; i < 220; i++ {
		found = false
		for _, p := range v.Points {
			if p.Name == fmt.Sprintf("Fixture Route %d", i) && p.Coordinates != nil {
				found = true
			}
		}
		if !found {
			t.Fatalf("upcoming hop %d lost behind completed legs", i)
		}
	}
}
