package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Write the same journal marker and sidecar the normal ingestion path consumes.
// The test waits for each market observation before writing the next one.
func markG4DMarket(journal, system, station string, id uint64, buy, sell int) ([]byte, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	marker := map[string]any{"timestamp": now, "event": "Market", "StarSystem": system, "StationName": station, "MarketID": id}
	file, err := os.OpenFile(filepath.Join(journal, "Journal.20260101.01.log"), os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	writer := json.NewEncoder(file)
	for _, event := range []any{
		map[string]any{"timestamp": now, "event": "Location", "SystemAddress": id, "StarSystem": system},
		map[string]any{"timestamp": now, "event": "Docked", "MarketID": id, "StarSystem": system, "StationName": station},
		marker,
	} {
		if err := writer.Encode(event); err != nil {
			return nil, err
		}
	}
	config := []map[string]any{{"Name": "gold", "BuyPrice": buy, "SellPrice": sell, "Stock": 12, "Demand": 8}}
	marker["Items"] = config
	return json.Marshal(marker)
}
