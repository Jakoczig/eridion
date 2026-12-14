package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

func (s *Server) spanshRPC(method string, raw json.RawMessage, includePlanList bool) (any, error) {
	if s.game == nil || s.accountChoiceRequired() || s.game.FieldCommander() == "" {
		if method == "getGoSpanshPlan" {
			return providers.SpanshPlanView{State: "idle"}, nil
		}
		return nil, errors.New("Choose a verified commander to use routes")
	}
	fid := s.game.FieldCommander()
	if method == "setGoRouteLifecycle" {
		var r struct {
			ID          string `json:"id"`
			Revision    int64  `json:"revision"`
			Action      string `json:"action"`
			Acknowledge bool   `json:"acknowledge"`
		}
		db, _ := s.game.History()
		if len(raw) > 4096 || strictDecode(raw, &r) != nil || !r.Acknowledge || r.ID == "" || len(r.ID) > 32 {
			return nil, errors.New("Review the current route and confirm its change")
		}
		if db == nil {
			return nil, errors.New("Route history is unavailable")
		}
		if r.Action == "suspend" || r.Action == "end" {
			// Remove route: its Auto copy stops first, so no pending copy
			// can write the clipboard after the route is gone.
			s.stopAutoCopy(fid, "")
		}
		s.routeChanging()
		route, err := db.SetRouteLifecycleIfRevision(fid, r.ID, r.Action, r.Revision)
		if err != nil {
			diaglog.Info("route.itinerary", "Saved plan not changed", "reason", err.Error())
			return nil, err
		}
		diaglog.Info("route.itinerary", "Saved plan changed", "active", route.Active, "lifecycle", route.Lifecycle, "stops", len(route.Stops), "completed", route.Completed, "revision", route.Revision)
		return s.fieldView(includePlanList), nil
	}
	if s.providers == nil {
		if method == "getGoSpanshPlan" {
			return providers.SpanshPlanView{State: "idle"}, nil
		}
		return nil, errors.New("Spansh planner unavailable")
	}
	if len(raw) > 4096 {
		return nil, errors.New("Spansh request exceeds its limit")
	}
	switch method {
	case "getGoSpanshPlan":
		view, err := s.providers.SpanshPlan(fid)
		if err != nil {
			return nil, err
		}
		parity := s.game.Workspace().Parity
		out := plannerView{SpanshPlanView: view}
		out.Supercharge, out.SuperchargeDrive = superchargeAdvice(parity)
		current, note := currentJumpRange(parity)
		out.CurrentRange, out.CurrentRangeNote = plannerRange(current), note
		return out, nil
	case "startGoSpanshPlan":
		var r struct {
			providers.SpanshPlanRequest
			Acknowledge bool `json:"acknowledge"`
		}
		if strictDecode(raw, &r) != nil || !r.Acknowledge {
			return nil, errors.New("Confirm the itinerary inputs to send them to Spansh")
		}
		// 13 December: without a manual range, the ship's current unboosted
		// range is resolved now from fresh host evidence (never the
		// theoretical maximum, never a value captured when the page
		// opened). The supercharge multiplier is sent apart and never
		// applied to the range here.
		if r.Mode != "colonisation" && r.Range == 0 {
			current, note := currentJumpRange(s.game.Workspace().Parity)
			rangeLY := plannerRange(current)
			if rangeLY == nil {
				return nil, errors.New("The current jump range is unavailable (" + note + "). Enter a jump range")
			}
			r.Range = *rangeLY
			diaglog.Info("spansh.plan", "Current jump range used", "mode", r.Mode)
		}
		return s.providers.StartSpanshPlan(fid, r.SpanshPlanRequest)
	case "findGoSpanshOrigin":
		// Spansh does not know the requested origin or (14 December) the
		// requested destination: the known system nearest the intended one
		// is offered. The player chooses it; nothing is substituted and no
		// calculation starts here. (The RPC keeps its original name and
		// serves both endpoints through one implementation.)
		var r struct {
			Origin      string `json:"origin"`
			Destination string `json:"destination"`
		}
		db, _ := s.game.History()
		if strictDecode(raw, &r) != nil || len(r.Origin) > 64 || len(r.Destination) > 64 || db == nil || (r.Origin == "") == (r.Destination == "") {
			return nil, errors.New("Choose a starting or finishing system")
		}
		name := r.Origin + r.Destination
		at, source, ok := s.knownSystemPosition(fid, name)
		if !ok {
			return nil, errors.New("ERIDION has no trustworthy position for " + name + ", so the nearest system Spansh knows cannot be determined")
		}
		near, err := s.providers.NearestSpanshSystem(context.Background(), at[0], at[1], at[2])
		if err != nil {
			return nil, err
		}
		endpoint := "origin"
		if r.Destination != "" {
			endpoint = "destination"
		}
		diaglog.Info("spansh.plan", "Nearest known system offered", "endpoint", endpoint, "positionFrom", source)
		return map[string]any{"name": near.Name, "address": near.Address, "distance": near.Distance, "endpoint": endpoint, "intended": name, "positionFrom": source}, nil
	case "cancelGoSpanshPlan":
		var r struct {
			ID string `json:"id"`
		}
		if strictDecode(raw, &r) != nil || len(r.ID) != 32 {
			return nil, errors.New("Select a current planner job")
		}
		return s.providers.CancelSpanshPlan(fid, r.ID)
	case "activateGoSpanshPlan":
		var r struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			Acknowledge bool   `json:"acknowledge"`
		}
		if strictDecode(raw, &r) != nil || len(r.ID) != 32 || !r.Acknowledge {
			return nil, errors.New("Review the planner preview and confirm its import")
		}
		s.routeChanging()
		if err := s.providers.ActivateSpanshPlan(fid, r.ID, r.Name); err != nil {
			return nil, err
		}
		return s.fieldView(includePlanList), nil
	}
	return nil, errors.New("Unknown planner operation")
}

// knownSystemPosition finds trustworthy galactic coordinates for a system
// Spansh does not know (14 December, for the origin and the destination):
//  1. the commander's journal (FSDJump, Location, CarrierJump StarPos);
//  2. the navigation context and the game's verified route (NavRoute
//     StarPos), as KnownSystem resolves them;
//  3. EDSM system information, only with the existing community consent
//     (its cache first, then at most one lookup within its own spacing).
//
// Nothing else (no unrelated or guessed system) is used.
func (s *Server) knownSystemPosition(fid, name string) ([3]float64, string, bool) {
	if db, _ := s.game.History(); db != nil {
		if at, ok := db.SystemCoordinates(fid, name); ok {
			return at, "journal", true
		}
	}
	if p, _ := s.game.KnownSystem(name); p.Coordinates != nil && strings.EqualFold(p.Name, name) {
		return *p.Coordinates, "game route", true
	}
	if s.community == nil {
		return [3]float64{}, "", false
	}
	v := s.community.View(name, "")
	if v.Coordinates == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		v = s.community.Lookup(ctx, name)
	}
	if v.Coordinates != nil && strings.EqualFold(v.SystemName, name) {
		return *v.Coordinates, "EDSM", true
	}
	return [3]float64{}, "", false
}
