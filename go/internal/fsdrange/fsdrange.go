// Package fsdrange computes a ship's current, unboosted single-jump range
// (13 December). One model for the Ship Status page, the Spansh planner and
// route estimates (scripts/build/g4b-route.js uses the same reference data
// and the same formula):
//
//	f     = min(main tank fuel, maximum fuel per jump)
//	mass  = unladen mass + main tank fuel + cargo
//	range = (f / fuelMultiplier)^(1/fuelPower) × optimalMass / mass
//	      + guardianBoost × (f / maximum fuel per jump)^(1/fuelPower)
//
// Physical validation (Caspian Explorer, size 8 Mk II SCO drive, size 5
// Guardian booster, 13 December): the fuel of ten ordinary FSDJump records
// is reproduced within 0.33 %, and the game's Loadout MaxJumpRange (mass
// unladen + maximum fuel per jump) to 0.0001 LY. Adding the reserve tank to
// the mass, or adding the booster's range in full below the maximum fuel,
// contradicts those records. Engineered optimal mass and maximum fuel come
// from the journal's effective values and are never multiplied again.
package fsdrange

import (
	_ "embed"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
)

//go:embed fsd-reference.json
var referenceJSON []byte

// Module is a stock frame shift drive or Guardian booster.
type Module struct {
	ID             int64   `json:"id"`
	OptimalMass    float64 `json:"optimalMass"`
	MaxFuelPerJump float64 `json:"maxFuelPerJump"`
	FuelMultiplier float64 `json:"fuelMultiplier"`
	FuelPower      float64 `json:"fuelPower"`
	Range          float64 `json:"range"`
}

var reference = func() map[string]Module {
	var r struct {
		Modules map[string]Module `json:"modules"`
	}
	if err := json.Unmarshal(referenceJSON, &r); err != nil {
		panic("fsdrange: invalid reference: " + err.Error())
	}
	return r.Modules
}()

// Lookup returns a stock module by its lower-case symbol.
func Lookup(symbol string) (Module, bool) {
	m, ok := reference[strings.ToLower(symbol)]
	return m, ok
}

// Input is the verified evidence for one calculation. Optional engineered
// values are the journal's effective ones (0 = not engineered).
type Input struct {
	Drive, DriveID     string
	OptimalMass        float64
	MaxFuelPerJump     float64
	Booster, BoosterID string // "" when none is fitted, enabled and working
	UnladenMass        float64
	CargoMass          float64
	MainFuel           float64
}

// Result is the current range and the drive constants used.
type Result struct {
	RangeLY        float64
	MaxFuelPerJump float64
	FuelLimited    bool // the main tank holds less than a full jump's fuel
}

func matches(m Module, id string) bool {
	return id == "" || id == strconv.FormatInt(m.ID, 10)
}

// Current computes the range, or says why it cannot.
func Current(in Input) (Result, error) {
	drive, ok := Lookup(in.Drive)
	if !ok || drive.FuelMultiplier <= 0 || drive.FuelPower <= 0 {
		return Result{}, errors.New("the fitted frame shift drive is not in ERIDION's reference data")
	}
	if !matches(drive, in.DriveID) {
		return Result{}, errors.New("the fitted frame shift drive does not match its reference")
	}
	optimal, maxFuel := drive.OptimalMass, drive.MaxFuelPerJump
	if in.OptimalMass > 0 {
		optimal = in.OptimalMass
	}
	if in.MaxFuelPerJump > 0 {
		maxFuel = in.MaxFuelPerJump
	}
	boost := 0.0
	if in.Booster != "" {
		b, ok := Lookup(in.Booster)
		if !ok || b.Range <= 0 || !matches(b, in.BoosterID) {
			return Result{}, errors.New("the fitted Guardian FSD booster is not in ERIDION's reference data")
		}
		boost = b.Range
	}
	for _, v := range []float64{optimal, maxFuel, in.UnladenMass} {
		if !(v > 0) || math.IsInf(v, 0) {
			return Result{}, errors.New("the ship's mass or drive values are unknown")
		}
	}
	if in.MainFuel < 0 || in.CargoMass < 0 || math.IsNaN(in.MainFuel) || math.IsNaN(in.CargoMass) {
		return Result{}, errors.New("the ship's fuel or cargo is unknown")
	}
	fuel := math.Min(in.MainFuel, maxFuel)
	out := Result{MaxFuelPerJump: maxFuel, FuelLimited: in.MainFuel < maxFuel}
	if fuel <= 0 {
		return out, nil
	}
	mass := in.UnladenMass + in.MainFuel + in.CargoMass
	exponent := 1 / drive.FuelPower
	out.RangeLY = math.Pow(fuel/drive.FuelMultiplier, exponent)*optimal/mass + boost*math.Pow(fuel/maxFuel, exponent)
	return out, nil
}

// FuelFor is the fuel a jump of distance needs at the given evidence, by
// the same model (the range for that fuel equals distance).
func FuelFor(in Input, distance float64) (float64, error) {
	full := in
	r, err := Current(full)
	if err != nil {
		return 0, err
	}
	drive, _ := Lookup(in.Drive)
	fuel := math.Min(in.MainFuel, r.MaxFuelPerJump)
	if r.RangeLY <= 0 || distance > r.RangeLY {
		return 0, errors.New("out of range")
	}
	return fuel * math.Pow(distance/r.RangeLY, drive.FuelPower), nil
}
