package webapp

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/catalog"

	"github.com/Jakoczig/eridion/go/internal/gamestate"
)

var legacyMiningTargets = setOf("tritium", "painite", "platinum", "lowtemperaturediamond", "opal", "musgravite", "monazite", "rhodplumsite", "serendibite", "benitoite", "alexandrite", "grandidierite", "voidopals")

func (s *Server) legacyMiningRings(ctx context.Context) (map[string]any, error) {
	out := map[string]any{"rings": []any{}}
	db, _ := s.game.History()
	current := s.game.NavigationContext().Current
	fid := s.game.FieldCommander()
	if db == nil || current == nil || fid == "" {
		return out, nil
	}
	rings, err := db.MiningRings(ctx, fid, current.Address)
	if err != nil {
		return nil, err
	}
	if now := s.game.NavigationContext().Current; now == nil || now.Address != current.Address || s.game.FieldCommander() != fid {
		return out, nil
	}
	result := make([]map[string]any, 0, len(rings))
	for _, ring := range rings {
		hotspots := []map[string]any{}
		hasTarget := false
		for _, spot := range ring.Hotspots {
			target := legacyMiningTargets[spot.Key]
			hasTarget = hasTarget || target
			hotspots = append(hotspots, map[string]any{"key": spot.Key, "count": spot.Count, "isTarget": target})
		}
		result = append(result, map[string]any{"bodyName": ring.Name, "ringType": ring.Type, "hotspots": hotspots, "hasTargetHotspots": hasTarget})
	}
	out["rings"], out["systemName"] = result, current.Name
	return out, nil
}

// Use the pinned mining dashboard's target and threshold rules on the
// authoritative journal projection. Missing provider estimates stay absent.
func legacyMining(w gamestate.WorkspaceView) map[string]any {
	v := w.Activity.Mining
	targets := setOf("tritium", "painite", "platinum", "lowtemperaturediamond", "opal", "musgravite", "monazite", "rhodplumsite", "serendibite", "benitoite", "alexandrite", "grandidierite", "void opals")
	recent := make([]map[string]any, 0, len(v.Prospects))
	goodCount := 0
	complete := v.Evidence != "partial" && v.Prospected == uint64(len(v.Prospects))
	for _, p := range v.Prospects {
		good := targets[strings.ToLower(p.Core)]
		materials := []map[string]any{}
		for _, m := range p.Materials {
			key := strings.ToLower(m.Name)
			target := targets[key] && m.Proportion != nil
			if targets[key] && m.Proportion == nil {
				complete = false
			}
			good = good || (target && *m.Proportion >= 10)
			name := m.LocalizedName
			if name == "" {
				name = m.Name
			}
			materials = append(materials, map[string]any{"key": key, "name": name, "pct": m.Proportion, "isTarget": target})
		}
		contentLevel := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(p.Content), "$asteroidmaterialcontent_"), ";")
		if contentLevel == "" {
			contentLevel = "unknown"
		}
		row := map[string]any{"timestamp": p.At, "contentLevel": contentLevel, "motherlode": p.Core, "materials": materials, "isGood": good}
		if p.Remaining != nil {
			row["remaining"] = p.Remaining
		}
		recent = append(recent, row)
		if good {
			goodCount++
		}
	}
	refined := []map[string]any{}
	var tons uint64
	for _, item := range v.Refined {
		tons += item.Units
		refined = append(refined, map[string]any{"key": strings.ToLower(item.Name), "count": item.Units})
	}
	cargo := []map[string]any{}
	var limpets int
	for _, item := range w.Parity.Cargo.Items {
		key := strings.ToLower(item.Name)
		if key == "drones" {
			limpets += item.Count
		}
		cargo = append(cargo, map[string]any{"key": key, "count": item.Count})
	}
	session := map[string]any{"recentResults": recent, "totalRocks": v.Prospected}
	if complete && v.Prospected > 0 {
		session["goodRocks"] = goodCount
		session["goodRockPercent"] = math.Round(float64(goodCount)*1000/float64(v.Prospected)) / 10
	}
	cargoSummary := map[string]any{"items": cargo, "current": w.Parity.Cargo.Count, "max": w.Parity.Ship.CargoCapacityT}
	// An incomplete session (e.g. a launch without a retained subtype) has
	// no reliable launched count: omit it rather than show a lower number.
	limpetSummary := map[string]any{}
	if v.Evidence != "partial" {
		limpetSummary["used"] = v.LimpetsLaunched
	}
	if w.Parity.Cargo.State == "known" {
		cargoSummary["limpetCount"] = limpets
		limpetSummary["remaining"] = limpets
		if w.Parity.Cargo.Count != nil && w.Parity.Ship.CargoCapacityT != nil &&
			*w.Parity.Ship.CargoCapacityT > 0 && float64(*w.Parity.Cargo.Count) <= *w.Parity.Ship.CargoCapacityT {
			cargoSummary["fillPercent"] = math.Round(1000*float64(*w.Parity.Cargo.Count) / *w.Parity.Ship.CargoCapacityT) / 10
		}
	}
	refinedSummary := map[string]any{"items": refined}
	if !v.RefinedIncomplete && v.StartedAt != "" {
		refinedSummary["totalTons"] = tons
		if v.ElapsedSeconds > 0 {
			refinedSummary["ratePerHour"] = math.Round(float64(tons)*36000/v.ElapsedSeconds) / 10
		}
	}
	out := map[string]any{
		"active": v.LastEventAt != "", "systemName": v.System, "sessionStart": v.StartedAt,
		"cargo": cargoSummary, "limpets": limpetSummary, "session": session, "refined": refinedSummary,
	}
	if len(recent) > 0 {
		out["recentProspect"] = recent[0]
	}
	if status := w.Parity.Status; status.State == "known" && status.Pips != nil {
		out["weaponPips"] = map[string]any{"halfPips": status.Pips.Wep * 2, "isFull": status.Pips.Wep >= 4}
	}
	if w.Parity.ModulesState == "journal_last_known" {
		slots := []map[string]any{}
		for _, fitted := range w.Parity.Modules {
			item := strings.ToLower(fitted.Item)
			var kind string
			switch {
			case strings.HasPrefix(item, "int_refinery_"):
				kind = "Refinery"
			case strings.HasPrefix(item, "int_dronecontrol_collection_"):
				kind = "Collector"
			case strings.HasPrefix(item, "int_dronecontrol_prospector_"):
				kind = "Prospector"
			case strings.HasPrefix(item, "int_multidronecontrol_mining_"), strings.HasPrefix(item, "int_multidronecontrol_universal_"):
				kind = "Shared mining controller"
			default:
				continue
			}
			row := map[string]any{"slot": fitted.Slot, "kind": kind, "on": fitted.On}
			if fitted.ModuleID != "" && fitted.Engineering == nil {
				ref := catalog.ResolveModule(fitted.Item, fitted.ModuleID, false).Module
				row["bins"], row["limpetLimit"] = ref.RefineryBins, ref.LimpetLimit
			}
			slots = append(slots, row)
		}
		out["miningSlots"] = slots
	}
	return out
}

func (s *Server) legacyMiningStatus(ctx context.Context, w gamestate.WorkspaceView) map[string]any {
	out := legacyMining(w)
	db, _ := s.game.History()
	fid := s.game.FieldCommander()
	name, address := s.game.SystemIdentity()
	if db == nil || fid == "" || address == "" {
		return out
	}
	started, _ := time.Parse(time.RFC3339Nano, w.Activity.Commander.Session.StartedAt)
	receipts, _ := db.MiningReceipts(ctx, fid, started)
	var quote any
	mining := w.Activity.Mining
	if s.providers != nil && s.providers.ReadEnabled("edsm-reference") && !mining.RefinedIncomplete && mining.System == name {
		output := make(map[string]uint64, len(mining.Refined))
		for _, commodity := range mining.Refined {
			output[commodity.Name] = commodity.Units
		}
		if value, _ := db.MiningMarket(ctx, fid, address, output, time.Now()); value != nil && s.providers.ReadEnabled("edsm-reference") {
			quote = value
		}
	}
	if currentName, currentAddress := s.game.SystemIdentity(); currentName == name && currentAddress == address && s.game.FieldCommander() == fid {
		if quote != nil {
			out["marketEstimate"] = quote
		}
		out["saleReceipts"] = receipts
	}
	return out
}
