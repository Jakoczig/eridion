package catalog

import "strings"

// The Rhino (September 2026) breaks the _srv naming pattern: public journal
// extracts name it "mev_rhino" in LaunchSRV's SRVType (community evidence;
// the Journal manual v38 and the EDCD lists do not include it).

// VehicleKind classifies a journal "Ship"/"ShipType" symbol as the
// commander's main ship or another controlled entity. Unknown symbols are
// treated as genuine ships so a future hull is never rejected merely because
// it is missing from the catalogue. An empty symbol returns "".
func VehicleKind(symbol string) string {
	s := strings.ToLower(strings.TrimSpace(symbol))
	switch {
	case s == "":
		return ""
	case strings.Contains(s, "suit"):
		return "suit"
	case s == "testbuggy" || s == "mev_rhino" || strings.Contains(s, "_srv"):
		return "srv"
	case strings.HasSuffix(s, "_fighter") || strings.Contains(s, "_fighter_"):
		return "fighter"
	case strings.HasSuffix(s, "_taxi"):
		return "taxi"
	case vessels[s] != "":
		return "vessel"
	default:
		return "ship"
	}
}

// vessels are ship-launched vessels the commander can pilot (G4I item 9).
// Evidence: the community journal schema for LaunchVessel ("When written:
// deploying the Vessel from a ship. (Added in the Rhino update)") gives
// VesselType "lander01" with VesselType_Localised "Nomad"; LaunchFighter
// shows the same pair. The Journal manual v38 and the EDCD shipyard list do
// not list it: it is not an owned ship.
var vessels = map[string]string{"lander01": "Nomad"}

// VesselDisplayName is the player-facing name of a vessel symbol, or "".
func VesselDisplayName(symbol string) string {
	return vessels[strings.ToLower(strings.TrimSpace(symbol))]
}
