package main

import (
	"encoding/json"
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
// record so the session is live. Disposable journal directory only.
func writeDisplayFixture(dir, command string) bool {
	if !strings.HasPrefix(command, "g4j-") {
		return false
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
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
	file, err := os.OpenFile(filepath.Join(dir, "Journal.20260101.01.log"), os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		panic(err)
	}
	if err := json.NewEncoder(file).Encode(map[string]any{"timestamp": now, "event": "Music", "MusicTrack": "NoTrack"}); err != nil {
		panic(err)
	}
	_ = file.Close()
	raw, _ := json.Marshal(status)
	if err := os.WriteFile(filepath.Join(dir, "Status.json"), raw, 0600); err != nil {
		panic(err)
	}
	return true
}
