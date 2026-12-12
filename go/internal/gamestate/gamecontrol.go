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
		out.Blocked = "Waiting for a running game session"
		return out
	}
	commander := s.commanders[fid]
	out.System = commander.systemAddress
	session := s.views.activity.View(fid).Commander.Session
	shipID := s.views.ship.LastKnownIdentity(fid)
	if session.StartedAt == "" || session.GameState == "shutdown" || session.GameState == "main_menu" || shipID == "" {
		out.Blocked = "Waiting for a running game session"
		return out
	}
	out.Session = s.activeSource + "/" + session.StartedAt + "/" + shipID
	out.StatusSeq, out.StatusUncertain = s.telemetry.seq, s.telemetry.uncertain
	status := s.views.parity.Status(fid)
	out.StatusAt, _ = time.Parse(time.RFC3339Nano, status.ObservedAt)
	if status.State != "known" || status.Flags == nil || status.GuiFocus == nil {
		out.Blocked = "Waiting for the game's ship status"
		return out
	}
	flags := status.Flags
	switch {
	case !flags.InMainShip || flags.InFighter || flags.InSRV ||
		(status.Flags2 != nil && (status.Flags2.OnFoot || status.Flags2.InTaxi || status.Flags2.InMulticrew ||
			status.Flags2.PhysicalMulticrew || status.Flags2.TelepresenceMulticrew)):
		out.Blocked = "Only while you fly your ship"
	case flags.FSDCharging || flags.FSDJump || (status.Flags2 != nil && status.Flags2.FSDHyperdriveCharging):
		out.Blocked = "Not available while the frame shift drive is charging or jumping"
	case flags.BeingInterdicted:
		out.Blocked = "Not available during an interdiction"
	}
	if out.Blocked != "" {
		return out
	}
	// Docked, landed and danger do not block every action: each one has its
	// own rules (gamecontrol.unavailable).
	out.Docked, out.Landed, out.InDanger = flags.Docked, flags.Landed, flags.InDanger
	out.Ready = true
	out.GuiFocus, out.GearDown, out.Supercruise = *status.GuiFocus, flags.LandingGearDown, flags.Supercruise
	out.LightsOn, out.NightVision = flags.LightsOn, flags.NightVision
	out.CargoScoop, out.Hardpoints = flags.CargoScoopDeployed, flags.HardpointsDeployed
	out.PlotDestination, out.PlotAt = s.views.navigation.LivePlotEvidence(fid)
	out.RouteNote = "Import an itinerary first"
	if s.store != nil && s.store.BuiltinEnabled("itinerary") {
		stop, err := s.store.NextControlRouteStop(fid)
		switch {
		case err != nil || stop.RouteID == "":
		case stop.Address == out.System || strings.EqualFold(stop.Name, commander.system):
			out.RouteNote = "You are in the next stop's system"
		default:
			out.RouteIdentity = stop.RouteID + "/" + strconv.FormatInt(stop.Revision, 10) + "/" + stop.StopID
			out.NextName, out.NextAddress, out.RouteNote = stop.Name, stop.Address, ""
		}
	}
	return out
}
