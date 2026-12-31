package gamestate

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

// LegacyTransition carries only the event names the original switch handler
// consumes, plus the fixed jump type. No raw records cross this boundary.
//
// G4I final refinement: the terminal's exploration auto-switch needs the
// identity of what happened, not a decision: the system and body a live
// event belongs to, the scan type, and how many biological signals the
// journal reports for the body. These are facts; the terminal decides.
type LegacyTransition struct {
	Sequence      uint64 `json:"-"`
	Timestamp     string `json:"timestamp,omitempty"`
	Key           string `json:"_checksum"`
	Event         string `json:"event"`
	JumpType      string `json:"JumpType,omitempty"`
	BodyType      string `json:"BodyType,omitempty"`
	SystemAddress string `json:"systemAddress,omitempty"`
	BodyID        string `json:"bodyId,omitempty"`
	ScanType      string `json:"scanType,omitempty"`
	BioSignals    *int   `json:"bioSignals,omitempty"`
	fid           string
}

// legacyTransitionWindow bounds the live transitions kept for delivery. A
// single slot lost events that arrive together (an FSDJump and the arrival
// star's Scan are milliseconds apart); displays now receive every one, in
// order.
const legacyTransitionWindow = 32

func bodyIDText(raw []byte) string {
	var input struct {
		BodyID *json.Number
	}
	if json.Unmarshal(raw, &input) != nil || input.BodyID == nil {
		return ""
	}
	if _, err := strconv.ParseUint(string(*input.BodyID), 10, 64); err != nil {
		return ""
	}
	return string(*input.BodyID)
}

func biologicalSignals(raw []byte) *int {
	var input struct {
		Signals []struct {
			Type  string
			Count int
		}
	}
	if json.Unmarshal(raw, &input) != nil {
		return nil
	}
	n := 0
	for _, signal := range input.Signals {
		if signal.Type == "$SAA_SignalType_Biological;" && signal.Count > 0 {
			n += signal.Count
		}
	}
	return &n
}

func (s *Service) captureLegacyTransitionLocked(e journal.Event, phase journal.Phase) {
	if !s.opts.LegacyTrial || phase != journal.Live || s.summary.ImportInProgress || s.active == "" || s.active != s.hostAccountLocked() {
		return
	}
	transition := LegacyTransition{Event: e.Type, fid: s.active, Sequence: s.legacyTransition.Sequence + 1, SystemAddress: e.SystemAddress}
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
		transition.BodyID = bodyIDText(e.Raw)
		if e.Type == "ApproachBody" && transition.BodyID != "" {
			for _, body := range s.views.exploration.View(s.active, e.SystemAddress).Bodies {
				if body.BodyID == transition.BodyID && body.BioSignals != nil {
					n := *body.BioSignals
					transition.BioSignals = &n
				}
			}
		}
	case "FSSBodySignals":
		transition.BodyID, transition.BioSignals = bodyIDText(e.Raw), biologicalSignals(e.Raw)
	case "SupercruiseEntry":
	case "SupercruiseExit":
		var input struct{ BodyType string }
		if json.Unmarshal(e.Raw, &input) != nil || input.BodyType != "PlanetaryRing" {
			return
		}
		transition.BodyType = "PlanetaryRing"
	case "Scan":
		var input struct{ ScanType string }
		if json.Unmarshal(e.Raw, &input) == nil && safeText(input.ScanType) && len(input.ScanType) <= 32 {
			transition.ScanType = input.ScanType
		}
		transition.BodyID = bodyIDText(e.Raw)
	case "SAASignalsFound":
		transition.BodyID, transition.BioSignals = bodyIDText(e.Raw), biologicalSignals(e.Raw)
	case "Loadout", "JetConeBoost", "Synthesis", "SellExplorationData", "MultiSellExplorationData", "SellOrganicData", "ScanOrganic", "SAAScanComplete", "Powerplay", "PowerplayMerits", "PowerplayRank", "PowerplayJoin", "PowerplayLeave", "PowerplayDefect":
		// Typed notification only. Consumers fetch the current scoped DTO.
	default:
		return
	}
	s.legacyTransition = transition
	s.legacyTransitions = append(s.legacyTransitions, transition)
	if len(s.legacyTransitions) > legacyTransitionWindow {
		s.legacyTransitions = s.legacyTransitions[len(s.legacyTransitions)-legacyTransitionWindow:]
	}
}
