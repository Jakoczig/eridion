package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

func writeG4EJournal(dir, command string) bool {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	alpha := map[string]any{"StarSystem": "Fixture Alpha", "SystemAddress": uint64(9007199254740993), "StarPos": [3]int{3, 4, 5}, "StarClass": "G"}
	beta := map[string]any{"StarSystem": "Fixture Beta", "SystemAddress": uint64(9007199254740994), "StarPos": [3]int{3, 4, 0}, "StarClass": "M"}
	gamma := map[string]any{"StarSystem": "Fixture Gamma", "SystemAddress": uint64(9007199254740995), "StarPos": [3]int{16, 18, 14}, "StarClass": "K"}
	record := map[string]any{"timestamp": now}
	switch command {
	case "g4e-long-route", "g4e-short-route":
		route := []map[string]any{alpha, beta, gamma}
		if command == "g4e-long-route" {
			route = append(route, map[string]any{"StarSystem": "Fixture Far", "SystemAddress": uint64(9007199254740996), "StarPos": [3]int{11000, 400, 8000}, "StarClass": "G"})
		}
		raw, err := json.Marshal(map[string]any{"event": "NavRoute", "timestamp": now, "Route": route})
		if err != nil {
			panic(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "NavRoute.json"), raw, 0600); err != nil {
			panic(err)
		}
		record["event"] = "NavRoute"
	case "g4e-beta":
		record = beta
		record["timestamp"] = now
		record["event"] = "FSDJump"
	default:
		return false
	}
	file, err := os.OpenFile(filepath.Join(dir, "Journal.20260101.01.log"), os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		panic(err)
	}
	defer file.Close()
	if err := json.NewEncoder(file).Encode(record); err != nil {
		panic(err)
	}
	return true
}
