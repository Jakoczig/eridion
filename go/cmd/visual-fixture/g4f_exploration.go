package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

type g4fAstronomyTransport struct {
	calls atomic.Int64
	start time.Time
}

func (f *g4fAstronomyTransport) now() time.Time {
	return f.start.Add(time.Duration(f.calls.Load()) * time.Minute)
}
func (f *g4fAstronomyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	name := req.URL.Query().Get("systemName")
	if req.URL.Host != "www.edsm.net" || req.URL.Path != "/api-system-v1/bodies" || !strings.HasPrefix(name, "Fixture ") {
		return nil, fmt.Errorf("unexpected astronomy request %s", req.URL)
	}
	var n int
	if name != "Fixture Alpha" {
		if _, err := fmt.Sscanf(name, "Fixture Route %d", &n); err != nil || n < 1 || n > 104 {
			return nil, fmt.Errorf("unrecognized synthetic system %s", name)
		}
	}
	f.calls.Add(1)
	raw := fmt.Sprintf(`{"name":%q,"id64":%d,"bodyCount":1,"bodies":[{"bodyId":0,"name":%q,"type":"Star","subType":"G Star"}]}`, name, 9007199254740993+uint64(n), name+" A")
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(raw))}, nil
}

func writeG4FExploration(dir, kind string) bool {
	at := time.Now().UTC().Format(time.RFC3339Nano)
	record := map[string]any{"timestamp": at, "SystemAddress": uint64(9007199254740993)}
	switch kind {
	case "g4f-route":
		hops := []map[string]any{{"StarSystem": "Fixture Alpha", "SystemAddress": uint64(9007199254740993), "StarPos": [3]int{0, 0, 0}, "StarClass": "G"}}
		for i := 1; i <= 104; i++ {
			hops = append(hops, map[string]any{"StarSystem": fmt.Sprintf("Fixture Route %03d", i), "SystemAddress": 9007199254740993 + uint64(i), "StarPos": [3]int{i * 3, 0, i * 3}, "StarClass": "G"})
		}
		raw, err := json.Marshal(map[string]any{"event": "NavRoute", "timestamp": at, "Route": hops})
		if err != nil {
			panic(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "NavRoute.json"), raw, 0600); err != nil {
			panic(err)
		}
		record["event"] = "NavRoute"
	case "g4f-scan":
		record["event"], record["BodyID"], record["BodyName"] = "Scan", 31, "Fixture Alpha 9"
		record["Landable"], record["PlanetClass"], record["AtmosphereType"] = true, "Rocky body", "carbonDioxide"
		record["SurfaceTemperature"], record["SurfaceGravity"], record["SurfacePressure"] = 210, 1.3, 5900
		record["AtmosphereComposition"] = []map[string]any{{"Name": "CarbonDioxide", "Percent": 99.5}}
	case "g4f-surface-zero", "g4f-surface-move":
		longitude := 0.0
		if kind == "g4f-surface-move" {
			longitude = 0.02
		}
		raw, err := json.Marshal(map[string]any{"event": "Status", "timestamp": at, "Flags": 2097152, "Flags2": 1, "BodyName": "Fixture Alpha 9",
			"PlanetRadius": 1_000_000, "Latitude": 0, "Longitude": longitude, "Heading": 90})
		if err != nil {
			panic(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "Status.json"), raw, 0600); err != nil {
			panic(err)
		}
		return true
	case "g4f-organic-log":
		record["event"], record["ScanType"], record["Body"] = "ScanOrganic", "Log", 31
		record["Genus"], record["Genus_Localised"] = "$Codex_Ent_Bacterial_Genus_Name;", "Bacterium"
		record["Species"], record["Species_Localised"] = "$Codex_Ent_Bacterial_01_Name;", "Fixture New Bacterium"
		record["Variant"], record["Variant_Localised"] = "$Codex_Ent_Bacterial_01_A_Name;", "Lime"
	default:
		return false
	}
	file, err := os.OpenFile(filepath.Join(dir, "Journal.20260101.01.log"), os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		panic(err)
	}
	defer file.Close()
	if err = json.NewEncoder(file).Encode(record); err != nil {
		panic(err)
	}
	return true
}
