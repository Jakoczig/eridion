package catalog

import (
	"encoding/csv"
	"strconv"
	"strings"
	"time"
)

// Game update 4.5.0.0 (Law & Disorder, 9 December 2026) added a ship and
// modules. The pinned EDCD/FDevIDs revision lists and names them all.
// supplement-4-5.csv is a reviewed ERIDION file with what those lists do not
// have: mass, power and slot restrictions, each with its evidence
// (PROVENANCE.md). It never identifies or names a module, and it marks which
// variants of a shared symbol did not exist before the update.
var update45 = time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)

type supplementRow struct {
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
		// Only the exact module the row was reviewed for.
		if e, ok := entries[get("id")]; !ok || moduleKey(e.Symbol) != moduleKey(get("symbol")) {
			continue
		}
		r := supplementRow{fits: get("fits")}
		if v, err := strconv.ParseFloat(get("mass"), 64); err == nil {
			r.mass = &v
		}
		if v, err := strconv.ParseFloat(get("power"), 64); err == nil {
			r.power = &v
		}
		supplement[get("id")] = r
	}
}

// describeSupplement attaches the reviewed figures and slot restriction to
// symbols that one module of the update uses alone.
func describeSupplement() {
	for id, r := range supplement {
		key := moduleKey(entries[id].Symbol)
		if len(candidates[key]) != 1 {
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

// sharedWithSupplementOnly reports a symbol that named one standard module
// before the update and whose other variants all came with it.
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
