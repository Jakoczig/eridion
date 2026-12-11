package webapp

import (
	"encoding/json"
	"errors"
	"sync"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/navstate"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// hiddenRoutes is ERIDION's own "Clear planned route" (11 December). The
// game has no binding that clears a plotted route, and its NavRoute.json is
// never written, so the game keeps its plot. ERIDION stops showing that one
// plotted route; the next route the game reports is shown again. Saved
// itineraries are a separate thing and are not touched.
type hiddenRoutes struct {
	mu     sync.Mutex
	loaded bool
	byFID  map[string]string // commander → hidden route identity
}

const hiddenRouteFile = "hidden-route.json"

func (s *Server) hiddenRouteLocked() map[string]string {
	h := &s.routeHide
	if !h.loaded {
		h.loaded, h.byFID = true, map[string]string{}
		if raw, err := privatefs.Read(s.profile, hiddenRouteFile); err == nil {
			_ = json.Unmarshal(raw, &h.byFID)
		}
	}
	return h.byFID
}

// visibleNavigation is the game route as the terminal shows it.
func (s *Server) visibleNavigation(n navstate.NavigationView) navstate.NavigationView {
	fid := s.game.FieldCommander()
	s.routeHide.mu.Lock()
	hidden := s.hiddenRouteLocked()[fid]
	s.routeHide.mu.Unlock()
	if fid == "" || hidden == "" || hidden != n.RouteID {
		return n
	}
	n.Hops, n.DestinationSystem, n.RemainingJumps, n.ReportedRemainingJumps, n.Truncated = []navstate.Hop{}, "", nil, nil, false
	return n
}

// clearPlannedRoute hides the game route currently shown.
func (s *Server) clearPlannedRoute() error {
	fid := s.game.FieldCommander()
	n := s.game.Navigation()
	if fid == "" || n.RouteID == "" || len(s.visibleNavigation(n).Hops) == 0 {
		return errors.New("No planned route")
	}
	s.routeHide.mu.Lock()
	defer s.routeHide.mu.Unlock()
	hidden := s.hiddenRouteLocked()
	hidden[fid] = n.RouteID
	raw, _ := json.Marshal(hidden)
	if err := privatefs.Write(s.profile, hiddenRouteFile, raw); err != nil {
		return err
	}
	diaglog.Info("route.game", "Planned route cleared in ERIDION; the game keeps its own plot", "hops", len(n.Hops))
	return nil
}
