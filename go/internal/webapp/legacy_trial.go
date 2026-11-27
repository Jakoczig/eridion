package webapp

import (
	"fmt"
	"math"
	"strings"

	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/navcontext"
	"github.com/Jakoczig/eridion/go/internal/navstate"
	"github.com/Jakoczig/eridion/go/internal/paritystate"
)

// Translate witnessed survey fields. Legacy credit thresholds and species
// predictions have distinct semantics and are left to a separate adapter.
func legacyExploration(v explorestate.ExplorationView) map[string]any {
	bodies := make([]map[string]any, 0, len(v.Bodies))
	for _, b := range v.Bodies {
		bodies = append(bodies, map[string]any{
			"bodyId": b.BodyID, "name": b.Name, "subType": b.Kind,
			"isStar":     b.Details != nil && b.Details.IsStar,
			"isLandable": b.Landable, "isTerraformable": b.Terraformable,
			"gravity": b.GravityG, "volcanismType": b.Volcanism,
			"bioSignals": b.BioSignals, "wasMapped": b.PreviouslyMapped,
		})
	}
	return map[string]any{"name": v.SystemName, "bodies": bodies, "bodyCount": v.ReportedBodyCount, "bodiesFound": len(bodies)}
}

func legacySystem(p *navcontext.Point) map[string]any {
	if p == nil || p.Name == "" {
		return map[string]any{"name": "Unknown", "unknownSystem": true}
	}
	// Omit stars until a verified orbital hierarchy can be supplied. The
	// original component uses its telemetry-unavailable state for this shape.
	return map[string]any{"name": p.Name, "position": p.Coordinates, "security": p.Security, "objectsInSystem": []any{}}
}

func legacyRoute(n navstate.NavigationView, v navcontext.View) map[string]any {
	points := make(map[string]navcontext.Point, len(v.Points))
	for _, p := range v.Points {
		points[p.Name] = p
	}
	rows := make([]map[string]any, 0, len(n.Hops))
	var destination any
	for i, hop := range n.Hops {
		p := points[hop.Name]
		var distance any
		if p.Coordinates != nil && v.Current != nil && v.Current.Coordinates != nil {
			a, b := *p.Coordinates, *v.Current.Coordinates
			distance = math.Hypot(math.Hypot(a[0]-b[0], a[1]-b[1]), a[2]-b[2])
		}
		row := map[string]any{"system": hop.Name, "address": p.Address, "position": p.Coordinates, "starClass": hop.StarClass, "distance": distance, "isCurrentSystem": hop.IsCurrent}
		rows = append(rows, row)
		if i == len(n.Hops)-1 {
			destination = row
		}
	}
	return map[string]any{"currentSystem": legacySystem(v.Current), "destination": destination, "jumpsToDestination": n.RemainingJumps, "route": rows, "inSystemOnRoute": n.RemainingJumps != nil}
}

// legacyShip converts only witnessed and catalogue-resolved values. It does not
// expose raw Loadout records or attempt to reconstruct engineering multipliers.
func legacyShip(v paritystate.View) map[string]any {
	modules := make(map[string]any, len(v.Modules))
	for _, m := range v.Modules {
		slot := strings.ToLower(m.Slot)
		utility := strings.HasPrefix(slot, "tinyhardpoint")
		hardpoint := strings.Contains(slot, "hardpoint")
		size := ""
		for _, candidate := range []string{"huge", "large", "medium", "small", "tiny"} {
			if hardpoint && strings.HasPrefix(slot, candidate) {
				size = candidate
				break
			}
		}
		core := false
		switch slot {
		case "armour", "powerplant", "mainengines", "frameshiftdrive", "lifesupport", "powerdistributor", "radar", "fueltank":
			core = true
		}
		entry := map[string]any{"slot": m.Slot, "slotName": m.Slot, "name": m.Name, "symbol": m.Item, "health": m.Health, "on": m.On, "size": size, "hardpoint": hardpoint && !utility, "utility": utility, "core": core, "internal": strings.HasPrefix(slot, "slot")}
		if m.Reference != nil {
			entry["class"], entry["rating"] = m.Reference.Class, m.Reference.Rating
			entry["mass"], entry["power"], entry["description"] = m.Reference.MassT, m.Reference.PowerMW, m.Reference.Description
		}
		if m.Engineering != nil && m.Engineering.Grade != nil && *m.Engineering.Grade >= 1 && *m.Engineering.Grade <= 5 {
			modifiers := []map[string]any{}
			for _, mod := range m.Engineering.Modifiers {
				if mod.Value == nil || mod.OriginalValue == nil || mod.LessIsGood == nil || *mod.Value == *mod.OriginalValue {
					continue
				}
				diff := *mod.Value - *mod.OriginalValue
				modifiers = append(modifiers, map[string]any{"name": mod.Label, "improvement": (diff < 0) == *mod.LessIsGood, "difference": fmt.Sprintf("%+.4g", diff)})
			}
			entry["engineering"] = map[string]any{"level": *m.Engineering.Grade, "symbol": m.Engineering.Blueprint, "originalName": m.Engineering.Blueprint, "experimentalEffect": m.Engineering.Experimental, "modifiers": modifiers}
		}
		modules[m.Slot] = entry
	}
	shipType := v.Ship.ShipType
	if shipType == "" {
		shipType = "Unknown"
	}
	pips := map[string]any{}
	if p := v.Status.Pips; p != nil {
		pips["systems"], pips["engines"], pips["weapons"] = p.Sys*2, p.Eng*2, p.Wep*2
	}
	return map[string]any{
		"type": shipType, "name": "Unknown", "ident": "Unknown", "armour": "Unknown",
		"modules": modules, "pips": pips, "fuelLevel": v.Status.FuelMainT,
		"fuelReservoir": v.Status.FuelReservoirT, "fuelCapacity": v.Ship.FuelCapacityT,
		"maxJumpRange": v.Ship.MaxJumpRangeLY, "rebuy": v.Ship.RebuyCredits,
		"onBoard": v.Status.Flags != nil && v.Status.Flags.InMainShip,
		"cargo":   map[string]any{"capacity": v.Ship.CargoCapacityT, "count": v.Cargo.Count, "inventory": []any{}},
	}
}

func legacyStatus(v paritystate.StatusView) any {
	f := v.Flags
	if f == nil || v.State != "known" {
		return nil
	}
	var flags, flags2 uint32
	for _, bit := range []struct {
		on   bool
		mask uint32
	}{
		{f.Docked, 1}, {f.Landed, 2}, {f.LandingGearDown, 4}, {f.ShieldsUp, 8},
		{f.Supercruise, 16}, {f.FlightAssistOff, 32}, {f.HardpointsDeployed, 64},
		{f.LightsOn, 256}, {f.CargoScoopDeployed, 512}, {f.SilentRunning, 1024},
		{f.ScoopingFuel, 2048}, {f.FSDMassLocked, 65536}, {f.FSDCharging, 131072},
		{f.FSDCooldown, 262144}, {f.LowFuel, 524288}, {f.Overheating, 1048576},
		{f.InDanger, 4194304}, {f.BeingInterdicted, 8388608}, {f.InMainShip, 16777216},
		{f.InFighter, 33554432}, {f.InSRV, 67108864}, {f.AnalysisMode, 134217728},
		{f.NightVision, 268435456}, {f.FSDJump, 1073741824},
	} {
		if bit.on {
			flags |= bit.mask
		}
	}
	if v.Flags2 != nil && v.Flags2.FSDHyperdriveCharging {
		flags2 |= 524288
	}
	status := map[string]any{"Flags": flags, "Flags2": flags2}
	if v.FuelMainT != nil {
		status["Fuel"] = map[string]any{"FuelMain": v.FuelMainT, "FuelReservoir": v.FuelReservoirT}
	}
	if p := v.Pips; p != nil {
		status["Pips"] = []float64{p.Sys * 2, p.Eng * 2, p.Wep * 2}
	}
	return map[string]any{"_changedFile": "Status", "Status": status}
}
