package webapp

import (
	"context"
	"encoding/json"
	"errors"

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
		if db == nil || !db.BuiltinEnabled("itinerary") {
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
		// Spansh does not know the requested origin: the known system
		// nearest its journal position is offered. The player chooses it;
		// nothing is substituted and no calculation starts here.
		var r struct {
			Origin string `json:"origin"`
		}
		db, _ := s.game.History()
		if strictDecode(raw, &r) != nil || len(r.Origin) > 64 || db == nil {
			return nil, errors.New("Choose a starting system")
		}
		at, ok := db.SystemCoordinates(fid, r.Origin)
		if !ok {
			return nil, errors.New("Its position is not in your journal")
		}
		return s.providers.NearestSpanshSystem(context.Background(), at[0], at[1], at[2])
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
