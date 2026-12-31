package catalog

import (
	"encoding/csv"
	"strconv"
	"strings"
	"time"
)

// Game update 4.5.0.0 (Law & Disorder, 9 December 2026) added a ship and
// modules the pinned EDCD/FDevIDs revision does not list yet. They are kept
// in supplement-4-5.csv, a reviewed ERIDION file, so the pinned copies stay
// byte-identical to upstream. PROVENANCE.md explains every evidence label.
// When a pinned refresh lists an identifier, the pinned row wins.
//
// The supplement identifies and labels modules only. It is not read by the
// EDDN publication inventory (public_inventory.go): availability of these
// items has not been reviewed, so a station snapshot containing one stays
// unpublished instead of being sent with an item missing.
var update45 = time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)

type supplementRow struct {
	Entry
	fits        string
	mass, power *float64
}

var supplement map[string]supplementRow // numeric ID -> row

func loadSupplement() {
	supplement = map[string]supplementRow{}
	b, _ := data.ReadFile("supplement-4-5.csv")
	rows, err := csv.NewReader(strings.NewReader(string(b))).ReadAll()
	if err != nil || len(rows) == 0 {
		return
	}
	cols := map[string]int{}
	for i, h := range rows[0] {
		cols[h] = i
	}
	for _, row := range rows[1:] {
		get := func(name string) string { return row[cols[name]] }
		if get("category") == "ship" {
			if key := strings.ToLower(get("symbol")); labels[key] == "" {
				labels[key] = get("name")
			}
			continue
		}
		e := Entry{ID: get("id"), Symbol: get("symbol"), Category: get("category"), Name: get("name"), Mount: get("mount"), Guidance: get("guidance"), Ship: get("ship"), Rating: get("rating")}
		if _, pinned := entries[e.ID]; pinned || e.ID == "" {
			continue
		}
		if n, err := strconv.Atoi(get("class")); err == nil && n >= 0 && n <= 8 {
			e.Class = &n
		}
		r := supplementRow{Entry: e, fits: get("fits")}
		if v, err := strconv.ParseFloat(get("mass"), 64); err == nil {
			r.mass = &v
		}
		if v, err := strconv.ParseFloat(get("power"), 64); err == nil {
			r.power = &v
		}
		entries[e.ID] = e
		supplement[e.ID] = r
		candidates[moduleKey(e.Symbol)] = append(candidates[moduleKey(e.Symbol)], e.ID)
	}
}

// describeSupplement attaches the published figures and slot restriction to
// symbols that only the supplement uses.
func describeSupplement() {
	for id, r := range supplement {
		key := moduleKey(r.Symbol)
		if len(candidates[key]) != 1 || candidates[key][0] != id {
			continue
		}
		m := modules[key]
		m.Source, m.MassT, m.PowerMW = "supplement_4_5", copyPtr(r.mass), copyPtr(r.power)
		if r.fits != "" {
			m.Description = "Fits the " + r.fits + " only."
		}
		modules[key] = m
	}
}

// sharedWithSupplementOnly reports a symbol whose pinned meaning is one
// standard module and whose other variants all come from the supplement.
func sharedWithSupplementOnly(symbol string) bool {
	once.Do(initData)
	ids := candidates[moduleKey(symbol)]
	if len(ids) < 2 {
		return false
	}
	if _, added := supplement[ids[0]]; added {
		return false
	}
	for _, id := range ids[1:] {
		if _, added := supplement[id]; !added {
			return false
		}
	}
	return true
}

// largePad lists the ships that need a large landing pad, by lower-case
// symbol (hull size class 3 in EDSY's published ship data, 6 December 2026).
var largePad = map[string]bool{
	"type7": true, "type9": true, "type9_military": true, "orca": true, "belugaliner": true,
	"anaconda": true, "anacondamkii": true, "federation_corvette": true, "cutter": true,
	"empire_trader": true, "panthermkii": true, "explorer_nx": true,
}

// LargePad reports whether the ship needs a large landing pad.
func LargePad(symbol string) bool { return largePad[strings.ToLower(strings.TrimSpace(symbol))] }
