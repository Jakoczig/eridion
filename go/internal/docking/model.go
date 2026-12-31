// Package docking projects live docking assignments without game input.
//
// 13 December (physical acceptance): a grant stays until the docking ends
// (Docked, cancelled, denied, timed out) or the session, commander or
// location changes. The two-minute display lifetime is removed: the
// physical approaches took 64 and 84 seconds, and a slow approach must not
// lose the pad. There is no backend activation setting; each display's
// header switch is the only control.
package docking

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

// Assignment is the only client-visible docking projection.
type Assignment struct {
	GrantID     string `json:"grantId,omitempty"`
	StationName string `json:"stationName,omitempty"`
	Layout      string `json:"layout,omitempty"`
	Pad         int    `json:"pad,omitempty"`
}

type Model struct {
	assignment Assignment
	fid        string
	serial     uint64
}

// Outcome reports what one observation did, for concise diagnostics:
// Action is "accepted", "rejected" or "cleared" ("" when nothing changed).
type Outcome struct {
	Action, Reason, Layout string
	Pad                    int
}

func (m *Model) Clear() {
	m.assignment = Assignment{}
	m.fid = ""
}

// End clears the assignment for a reason outside the journal (the session
// is no longer live-tailing).
func (m *Model) End(reason string) Outcome { return m.clear(reason) }

func (m *Model) clear(reason string) Outcome {
	if m.assignment.GrantID == "" {
		return Outcome{}
	}
	m.Clear()
	return Outcome{Action: "cleared", Reason: reason}
}

// Observe operates on the single host journal stream. The caller provides
// the fully verified current account, or an empty account when unverified.
// Only these events end an assignment; Status snapshots, DockingComputer
// music and unrelated events leave it in place.
func (m *Model) Observe(e journal.Event, phase journal.Phase, fid string) Outcome {
	switch e.Type {
	case "Fileheader", "LoadGame", "Shutdown", "Died", "Docked", "DockingCancelled", "DockingDenied", "DockingTimeout", "Undocked", "StartJump", "FSDJump", "CarrierJump", "SupercruiseEntry", "Location", "Touchdown":
		return m.clear(e.Type)
	case "Music":
		var music struct{ MusicTrack string }
		if json.Unmarshal(e.Raw, &music) == nil && music.MusicTrack == "MainMenu" {
			return m.clear("MainMenu")
		}
	case "DockingGranted":
		// Even a malformed replacement grant invalidates the earlier pad.
		m.Clear()
		switch {
		case phase != journal.Live:
			return Outcome{} // history replay: never shown, nothing to report
		case fid == "":
			return Outcome{Action: "rejected", Reason: "no_verified_commander"}
		case len(e.Raw) > 64<<10 || e.Timestamp.IsZero():
			return Outcome{Action: "rejected", Reason: "malformed"}
		}
		var grant struct {
			StationName string
			StationType string
			LandingPad  int
		}
		if json.Unmarshal(e.Raw, &grant) != nil || !validStation(grant.StationName) {
			return Outcome{Action: "rejected", Reason: "malformed"}
		}
		pad := grant.LandingPad
		if pad < 1 || pad > 128 {
			pad = 0
		}
		m.serial++
		m.assignment = Assignment{
			GrantID: strconv.FormatUint(m.serial, 10), StationName: grant.StationName, Pad: pad,
			Layout: layout(grant.StationType, grant.StationName, e.MarketID, pad),
		}
		m.fid = fid
		return Outcome{Action: "accepted", Layout: m.assignment.Layout, Pad: pad}
	}
	return Outcome{}
}

// View is the assignment for the verified current account; a change of
// account (or none) ends it.
func (m *Model) View(fid string) (Assignment, Outcome) {
	if fid == "" || m.fid != fid {
		return Assignment{}, m.clear("commander_changed")
	}
	return m.assignment, Outcome{}
}

func validStation(name string) bool {
	return strings.TrimSpace(name) != "" && utf8.RuneCountInString(name) <= 128 && strings.IndexFunc(name, unicode.IsControl) < 0
}

func layout(stationType, station, market string, pad int) string {
	typ := strings.ToLower(strings.TrimSpace(stationType))
	if (typ == "surfacestation" || typ == "unknown" || typ == "") && isColonisationShip(station, market) {
		typ = "colonisationship"
	}
	var kind string
	var maxPad int
	switch typ {
	case "bernal", "coriolis", "orbis", "asteroidbase", "ocellus", "dodec":
		kind, maxPad = "starport", 45
	case "fleetcarrier":
		kind, maxPad = "fleet-carrier", 16
		if squadronCallsign(station) {
			kind, maxPad = "squadron-carrier", 32
		}
	case "squadroncarrier":
		kind, maxPad = "squadron-carrier", 32
	case "colonisationship":
		kind, maxPad = "colonisation-ship", 16
	}
	if pad < 1 || pad > maxPad {
		return "unknown"
	}
	return kind
}

// LandingPad uses four-character squadron callsigns in FleetCarrier events.
// Restrict the inference to the canonical uppercase ASCII callsign shape.
func squadronCallsign(station string) bool {
	if len(station) != 4 {
		return false
	}
	for _, c := range station {
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func isColonisationShip(station, market string) bool {
	if strings.HasPrefix(station, "$EXT_PANEL_ColonisationShip") {
		return true
	}
	switch market {
	case "129032183", "129032283", "129032439", "129032695", "129032951", "129033207", "129033463":
		return true
	}
	return false
}
