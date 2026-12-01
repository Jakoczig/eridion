// Package docking projects live docking assignments without game input.
package docking

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

const grantLifetime = 2 * time.Minute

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
	expires    time.Time
	serial     uint64
}

func (m *Model) Clear() {
	m.assignment = Assignment{}
	m.fid = ""
	m.expires = time.Time{}
}

// Observe operates on the single host journal stream. The caller provides
// the fully verified current account, or an empty account when unverified.
func (m *Model) Observe(e journal.Event, phase journal.Phase, fid string, enabled bool, now time.Time) {
	switch e.Type {
	case "Fileheader", "LoadGame", "Shutdown", "Died", "Docked", "DockingCancelled", "DockingDenied", "DockingTimeout", "Undocked", "StartJump", "FSDJump", "CarrierJump", "SupercruiseEntry", "Location", "Touchdown":
		m.Clear()
	case "Music":
		var music struct{ MusicTrack string }
		if json.Unmarshal(e.Raw, &music) == nil && music.MusicTrack == "MainMenu" {
			m.Clear()
		}
	case "DockingGranted":
		// Even a malformed replacement grant invalidates the earlier pad.
		m.Clear()
		if !enabled || phase != journal.Live || fid == "" || len(e.Raw) > 64<<10 || e.Timestamp.IsZero() || e.Timestamp.After(now.Add(5*time.Second)) || !now.Before(e.Timestamp.Add(grantLifetime)) {
			return
		}
		var grant struct {
			StationName string
			StationType string
			LandingPad  int
		}
		if json.Unmarshal(e.Raw, &grant) != nil || !validStation(grant.StationName) {
			return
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
		m.fid, m.expires = fid, e.Timestamp.Add(grantLifetime)
	}
}

func (m *Model) View(fid string, now time.Time) Assignment {
	if fid == "" || m.fid != fid || !now.Before(m.expires) {
		m.Clear()
	}
	return m.assignment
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
