package webapp

import (
	"context"
	"math"
	"strings"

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
	complete := !v.Truncated && v.Prospected == uint64(len(v.Prospects))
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
		row := map[string]any{"timestamp": p.At, "contentLevel": strings.ToLower(p.Content), "motherlode": p.Core, "materials": materials, "isGood": good}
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
	limpetSummary := map[string]any{"used": v.LimpetsLaunched}
	if w.Parity.Cargo.State == "known" {
		cargoSummary["limpetCount"] = limpets
		limpetSummary["remaining"] = limpets
		if w.Parity.Cargo.Count != nil && w.Parity.Ship.CargoCapacityT != nil &&
			*w.Parity.Ship.CargoCapacityT > 0 && float64(*w.Parity.Cargo.Count) <= *w.Parity.Ship.CargoCapacityT {
			cargoSummary["fillPercent"] = math.Round(1000*float64(*w.Parity.Cargo.Count) / *w.Parity.Ship.CargoCapacityT) / 10
		}
	}
	refinedSummary := map[string]any{"items": refined}
	if !v.Truncated && v.StartedAt != "" {
		refinedSummary["totalTons"] = tons
		if v.ElapsedSeconds > 0 {
			refinedSummary["ratePerHour"] = math.Round(float64(tons)*36000/v.ElapsedSeconds) / 10
		}
	}
	return map[string]any{
		"active": v.LastEventAt != "", "systemName": v.System, "sessionStart": v.StartedAt,
		"cargo": cargoSummary, "limpets": limpetSummary, "session": session, "refined": refinedSummary,
	}
}
