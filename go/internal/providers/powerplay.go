package providers

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"unicode"
)

const powerplayEndpoint = "https://spansh.co.uk/api/systems/search"

type PowerplaySystem struct {
	Name        string   `json:"name"`
	Distance    float64  `json:"distance"`
	PowerState  string   `json:"powerState"`
	Power       []string `json:"power"`
	HasLargePad bool     `json:"hasLargePad"`
}

type PowerplaySearch struct {
	System string
	Power  string
}

func (q PowerplaySearch) request() ([]byte, error) {
	valid := func(s string) bool {
		return len(s) <= 128 && s == strings.TrimSpace(s) && strings.IndexFunc(s, unicode.IsControl) < 0
	}
	if q.System == "" || !valid(q.System) || !valid(q.Power) {
		return nil, errors.New("Invalid Powerplay reference")
	}
	filters := map[string]any{"power_state": map[string]any{"value": []string{"Stronghold", "Fortified"}}}
	if q.Power != "" {
		p := q.Power
		if p == "Arissa Lavigny-Duval" {
			p = "A. Lavigny-Duval"
		}
		filters["controlling_power"] = map[string]any{"value": []string{p}}
	}
	return json.Marshal(map[string]any{"filters": filters, "sort": []any{map[string]any{"distance": map[string]string{"direction": "asc"}}}, "size": 30, "page": 0, "reference_system": q.System})
}

func decodePowerplay(q PowerplaySearch, raw []byte) ([]PowerplaySystem, error) {
	var data struct {
		Results []struct {
			Name             string
			Distance         *float64
			PowerState       string `json:"power_state"`
			ControllingPower string `json:"controlling_power"`
			Stations         []struct {
				HasLargePad bool `json:"has_large_pad"`
			}
		}
	}
	if json.Unmarshal(raw, &data) != nil || data.Results == nil || len(data.Results) > 30 {
		return nil, errors.New("Invalid Spansh Powerplay search result")
	}
	out := make([]PowerplaySystem, 0, len(data.Results))
	for _, row := range data.Results {
		cap := map[string]float64{"Stronghold": 30, "Fortified": 20}[row.PowerState]
		if row.Name == "" || len(row.Name) > 128 || strings.EqualFold(row.Name, q.System) || cap == 0 || row.Distance == nil || *row.Distance <= 0 || *row.Distance > cap {
			continue
		}
		power := row.ControllingPower
		if power == "A. Lavigny-Duval" {
			power = "Arissa Lavigny-Duval"
		}
		if power == "" || len(power) > 128 || (q.Power != "" && power != q.Power) {
			continue
		}
		large := false
		for _, station := range row.Stations {
			if station.HasLargePad {
				large = true
				break
			}
		}
		out = append(out, PowerplaySystem{row.Name, math.Round(*row.Distance*100) / 100, row.PowerState, []string{power}, large})
	}
	slices.SortStableFunc(out, func(a, b PowerplaySystem) int {
		if a.Distance < b.Distance {
			return -1
		}
		if a.Distance > b.Distance {
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, nil
}
