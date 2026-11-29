package gamestate

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

// LegacyTransition carries only the event names the original switch handler
// consumes, plus the fixed jump type. No raw records cross this boundary.
type LegacyTransition struct {
	Sequence  uint64 `json:"-"`
	Timestamp string `json:"timestamp,omitempty"`
	Key       string `json:"_checksum"`
	Event     string `json:"event"`
	JumpType  string `json:"JumpType,omitempty"`
	BodyType  string `json:"BodyType,omitempty"`
	fid       string
}

func (s *Service) captureLegacyTransitionLocked(e journal.Event, phase journal.Phase) {
	if !s.opts.LegacyTrial || phase != journal.Live || s.summary.ImportInProgress || s.active == "" || s.active != s.hostAccountLocked() {
		return
	}
	transition := LegacyTransition{Event: e.Type, fid: s.active, Sequence: s.legacyTransition.Sequence + 1}
	if !e.Timestamp.IsZero() {
		transition.Timestamp = e.Timestamp.UTC().Format(time.RFC3339Nano)
	}
	transition.Key = "live-" + strconv.FormatUint(transition.Sequence, 10)
	switch e.Type {
	case "StartJump":
		var input struct{ JumpType string }
		if json.Unmarshal(e.Raw, &input) != nil || input.JumpType != "Hyperspace" {
			return
		}
		transition.JumpType = "Hyperspace"
	case "FSDJump", "Location":
		if e.SystemAddress == "" || !safeText(e.SystemName) {
			return
		}
	case "ApproachBody", "LeaveBody":
		if c := s.commanders[s.active]; c.systemAddress == "" || c.systemAddress != e.SystemAddress {
			return
		}
	case "SupercruiseEntry":
	case "SupercruiseExit":
		var input struct{ BodyType string }
		if json.Unmarshal(e.Raw, &input) != nil || input.BodyType != "PlanetaryRing" {
			return
		}
		transition.BodyType = "PlanetaryRing"
	case "Loadout", "JetConeBoost", "Synthesis", "Scan", "SAASignalsFound", "SellExplorationData", "MultiSellExplorationData", "SellOrganicData", "ScanOrganic", "SAAScanComplete", "Powerplay", "PowerplayMerits", "PowerplayRank", "PowerplayJoin", "PowerplayLeave", "PowerplayDefect":
		// Typed notification only. Consumers fetch the current scoped DTO.
	default:
		return
	}
	s.legacyTransition = transition
}
