package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// writeLandingFixture is called only for the explicitly opted-in synthetic
// browser fixture with a disposable journal directory.
func writeLandingFixture(dir, command string) bool {
	if !strings.HasPrefix(command, "g4f-landing-") {
		return false
	}
	event := map[string]any{"timestamp": time.Now().UTC().Format(time.RFC3339Nano)}
	switch command {
	case "g4f-landing-starport":
		event["event"], event["StationType"], event["StationName"], event["LandingPad"] = "DockingGranted", "Orbis", "Fixture Orbital", 15
	case "g4f-landing-fleet":
		event["event"], event["StationType"], event["StationName"], event["LandingPad"] = "DockingGranted", "FleetCarrier", "TST-FLE", 16
	case "g4f-landing-squadron":
		event["event"], event["StationType"], event["StationName"], event["LandingPad"] = "DockingGranted", "FleetCarrier", "TST1", 29
	case "g4f-landing-colonisation":
		event["event"], event["StationType"], event["StationName"], event["LandingPad"], event["MarketID"] = "DockingGranted", "SurfaceStation", "Fixture Colonisation Ship", 14, 129032183
	case "g4f-landing-outpost":
		event["event"], event["StationType"], event["StationName"], event["LandingPad"] = "DockingGranted", "Outpost", "Fixture Outpost", 3
	case "g4f-landing-settlement":
		event["event"], event["StationType"], event["StationName"], event["LandingPad"] = "DockingGranted", "OnFootSettlement", "Fixture Settlement", 2
	case "g4f-landing-cancel":
		event["event"] = "DockingCancelled"
	// 13 December physical sequences (Coriolis): request, grant, the
	// docking computer's music during the approach, then Docked.
	case "g4f-landing-ray-requested":
		event["event"], event["StationType"], event["StationName"] = "DockingRequested", "Coriolis", "Ray Gateway"
	case "g4f-landing-ray":
		event["event"], event["StationType"], event["StationName"], event["LandingPad"] = "DockingGranted", "Coriolis", "Ray Gateway", 10
	case "g4f-landing-kolmogorov":
		event["event"], event["StationType"], event["StationName"], event["LandingPad"] = "DockingGranted", "Coriolis", "Kolmogorov City", 40
	case "g4f-landing-docking-computer":
		event["event"], event["MusicTrack"] = "Music", "DockingComputer"
	case "g4f-landing-docked":
		event["event"], event["StationType"], event["StationName"] = "Docked", "Coriolis", "Ray Gateway"
	default:
		return false
	}
	file, err := os.OpenFile(filepath.Join(dir, "Journal.20260101.01.log"), os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		panic(err)
	}
	defer file.Close()
	if err := json.NewEncoder(file).Encode(event); err != nil {
		panic(err)
	}
	return true
}
