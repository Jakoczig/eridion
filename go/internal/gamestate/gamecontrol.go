package gamestate

import (
	"strconv"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
)

// GameActionSnapshot captures the selected commander's live source, exact
// system, flight flags, and active plan under the same reducer lock.
// Persistent and replayed observations are insufficient to send native input.
func (s *Service) GameActionSnapshot() gamecontrol.Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()

	fid := s.displayFIDLocked()
	out := gamecontrol.Snapshot{Commander: fid}
	if fid == "" || fid != s.active || s.activeSource == "" || s.stopped ||
		!s.liveTailingLocked() || s.summary.Cached {
		return out
	}
	commander := s.commanders[fid]
	out.System = commander.systemAddress
	session := s.views.activity.View(fid).Commander.Session
	shipID := s.views.ship.LastKnownIdentity(fid)
	if session.StartedAt == "" || session.GameState == "shutdown" || session.GameState == "main_menu" || shipID == "" {
		return out
	}
	out.Session = s.activeSource + "/" + session.StartedAt + "/" + shipID
	status := s.views.parity.Status(fid)
	out.StatusAt, _ = time.Parse(time.RFC3339Nano, status.ObservedAt)
	if status.State != "known" || status.Flags == nil || status.GuiFocus == nil {
		return out
	}
	flags := status.Flags
	if !flags.InMainShip || flags.Docked || flags.Landed || flags.InFighter || flags.InSRV ||
		flags.FSDCharging || flags.FSDJump || flags.BeingInterdicted || flags.InDanger ||
		(status.Flags2 != nil && (status.Flags2.OnFoot || status.Flags2.InTaxi || status.Flags2.InMulticrew ||
			status.Flags2.PhysicalMulticrew || status.Flags2.TelepresenceMulticrew || status.Flags2.FSDHyperdriveCharging)) {
		return out
	}
	out.Ready = true
	out.GuiFocus, out.GearDown, out.Supercruise = *status.GuiFocus, flags.LandingGearDown, flags.Supercruise
	out.LightsOn, out.NightVision = flags.LightsOn, flags.NightVision
	out.CargoScoop, out.Hardpoints = flags.CargoScoopDeployed, flags.HardpointsDeployed
	out.PlotDestination, out.PlotAt = s.views.navigation.LivePlotEvidence(fid)
	if s.store != nil && s.store.BuiltinEnabled("itinerary") {
		stop, err := s.store.NextControlRouteStop(fid)
		if err == nil && stop.RouteID != "" && stop.Address != out.System &&
			!strings.EqualFold(stop.Name, commander.system) {
			out.RouteIdentity = stop.RouteID + "/" + strconv.FormatInt(stop.Revision, 10) + "/" + stop.StopID
			out.NextName, out.NextAddress = stop.Name, stop.Address
		}
	}
	return out
}
