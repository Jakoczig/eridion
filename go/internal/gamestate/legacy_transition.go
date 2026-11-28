package gamestate

import (
	"encoding/json"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

// LegacyTransition carries only the event names the original switch handler
// consumes, plus the fixed jump type. No raw records cross this boundary.
type LegacyTransition struct {
	Sequence uint64 `json:"-"`
	Event    string `json:"event"`
	JumpType string `json:"JumpType,omitempty"`
	fid      string
}

func (s *Service) captureLegacyTransitionLocked(e journal.Event, phase journal.Phase) {
	if !s.opts.LegacyTrial || phase != journal.Live || s.summary.ImportInProgress || s.active == "" || s.active != s.hostAccountLocked() {
		return
	}
	transition := LegacyTransition{Event: e.Type, fid: s.active, Sequence: s.legacyTransition.Sequence + 1}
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
	default:
		return
	}
	s.legacyTransition = transition
}
