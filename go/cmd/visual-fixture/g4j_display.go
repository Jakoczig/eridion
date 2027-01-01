package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// writeDisplayFixture (16 December) drives the insufficient-fuel warning of
// the opted-in synthetic G2E browser fixture: "g4j-fuel-<main>-<cargo>"
// writes the main ship's live Status with that main tank fuel and cargo (in
// tonnes), "g4j-srv" the Status of the SRV. Each also appends a live journal
// record so the session is live. "g4j-charge" (1.0.2) reports a neutron star's
// charge of an ordinary drive, and nothing else. Disposable journal directory
// only.
func writeDisplayFixture(dir, command string) bool {
	if !strings.HasPrefix(command, "g4j-") {
		return false
	}
	if strings.HasPrefix(command, "g4j-route-") {
		return writeRouteCase(dir, strings.TrimPrefix(command, "g4j-route-"))
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if command == "g4j-charge" {
		appendFixtureRecord(dir, map[string]any{"timestamp": now, "event": "JetConeBoost", "BoostValue": 4.0})
		return true
	}
	status := map[string]any{"event": "Status", "timestamp": now, "Flags2": 0, "Pips": []int{4, 4, 4}, "GuiFocus": 0}
	switch {
	case command == "g4j-srv":
		status["Flags"] = 0x04000000
	case strings.HasPrefix(command, "g4j-fuel-"):
		// g4j-fuel-<main>-<cargo>[-analysis]: the HUD in Analysis mode.
		parts := strings.Split(strings.TrimPrefix(command, "g4j-fuel-"), "-")
		analysis := len(parts) == 3 && parts[2] == "analysis"
		if len(parts) != 2 && !analysis {
			return false
		}
		fuel, err1 := strconv.ParseFloat(parts[0], 64)
		cargo, err2 := strconv.ParseFloat(parts[1], 64)
		if err1 != nil || err2 != nil {
			return false
		}
		status["Flags"] = 0x01000000 | 0x8 // in the main ship, shields up
		if analysis {
			status["Flags"] = 0x01000000 | 0x8 | 0x08000000
		}
		status["Fuel"] = map[string]float64{"FuelMain": fuel, "FuelReservoir": 0.4}
		status["Cargo"] = cargo
	default:
		return false
	}
	appendFixtureRecord(dir, map[string]any{"timestamp": now, "event": "Music", "MusicTrack": "NoTrack"})
	raw, _ := json.Marshal(status)
	if err := os.WriteFile(filepath.Join(dir, "Status.json"), raw, 0600); err != nil {
		panic(err)
	}
	return true
}

// appendFixtureRecord adds one record to the disposable synthetic journal.
func appendFixtureRecord(dir string, record map[string]any) {
	file, err := os.OpenFile(filepath.Join(dir, "Journal.20260101.01.log"), os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		panic(err)
	}
	if err := json.NewEncoder(file).Encode(record); err != nil {
		panic(err)
	}
	_ = file.Close()
}

// writeRouteCase (19 December, Route layout): g4j-route-<stops>-<name length>
// plots a synthetic route from the current system (Fixture Alpha) through
// <stops> systems whose names are <name length> characters long.
func writeRouteCase(dir, spec string) bool {
	parts := strings.Split(spec, "-")
	if len(parts) != 2 {
		return false
	}
	stops, err1 := strconv.Atoi(parts[0])
	length, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || stops < 1 || stops > 200 || length < 3 || length > 120 {
		return false
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	classes := []string{"G", "M", "K", "F", "DA", "N", "A"}
	route := []map[string]any{{"StarSystem": "Fixture Alpha", "SystemAddress": uint64(9007199254740993), "StarPos": []float64{0, 0, 0}, "StarClass": "G"}}
	for i := 1; i < stops; i++ {
		name := fmt.Sprintf("Fixture Route %03d ", i)
		for len(name) < length {
			name += "Sector "
		}
		route = append(route, map[string]any{"StarSystem": strings.TrimSpace(name[:length]), "SystemAddress": uint64(9007199254750000 + i), "StarPos": []float64{float64(i) * 7.5, float64(i % 5), float64(i % 3)}, "StarClass": classes[i%len(classes)]})
	}
	event := map[string]any{"timestamp": now, "event": "NavRoute", "Route": route}
	raw, _ := json.Marshal(event)
	if err := os.WriteFile(filepath.Join(dir, "NavRoute.json"), raw, 0600); err != nil {
		panic(err)
	}
	appendFixtureRecord(dir, map[string]any{"timestamp": now, "event": "NavRoute"})
	return true
}
