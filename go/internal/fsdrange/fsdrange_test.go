package fsdrange

import (
	"math"
	"testing"
)

// Physical evidence of 13 December 2026 (Caspian Explorer, size 8 Mk II SCO
// drive engineered to an optimal mass of 7528.039551 t, size 5 Guardian FSD
// booster on, unladen 1287.790039 t; no commander data).
var caspian = Input{
	Drive: "int_hyperdrive_overcharge_size8_class5_overchargebooster_mkii", DriveID: "129038968",
	OptimalMass: 7528.039551, Booster: "int_guardianfsdbooster_size5", BoosterID: "128833979",
	UnladenMass: 1287.790039,
}

// The game's Loadout MaxJumpRange: maximum fuel per jump, no cargo.
func TestGameReportedMaximumIsReproduced(t *testing.T) {
	in := caspian
	in.MainFuel = 6.8
	r, err := Current(in)
	if err != nil || math.Abs(r.RangeLY-86.336922) > 0.001 {
		t.Fatalf("%+v %v", r, err)
	}
}

// The five ordinary size 8 SCO drives. The game's MaxJumpRange of a stock
// Caspian Explorer is reproduced for the 8E drive (two real Loadout records of
// 23 June 2026, published with jixxed/ed-odyssey-materials-helper 86d3965, MIT).
// The figures of the other ratings agree between Coriolis and EDSY.
func TestSizeEightOverchargeDrives(t *testing.T) {
	for unladen, want := range map[float64]float64{1654: 21.828001, 1671.800049: 21.597466} {
		r, err := Current(Input{Drive: "int_hyperdrive_overcharge_size8_class1", DriveID: "129036576", UnladenMass: unladen, MainFuel: 13.6})
		if err != nil || math.Abs(r.RangeLY-want) > 0.0005 {
			t.Errorf("unladen %.1f t: %+v %v, game %.6f LY", unladen, r, err, want)
		}
	}
	for symbol, want := range map[string]Module{
		"int_hyperdrive_overcharge_size8_class1": {ID: 129036576, OptimalMass: 2800, MaxFuelPerJump: 13.6, FuelMultiplier: 0.008, FuelPower: 2.9},
		"int_hyperdrive_overcharge_size8_class2": {ID: 129036577, OptimalMass: 4200, MaxFuelPerJump: 20.4, FuelMultiplier: 0.012, FuelPower: 2.9},
		"int_hyperdrive_overcharge_size8_class3": {ID: 129036578, OptimalMass: 4200, MaxFuelPerJump: 20.4, FuelMultiplier: 0.012, FuelPower: 2.9},
		"int_hyperdrive_overcharge_size8_class4": {ID: 129036579, OptimalMass: 4200, MaxFuelPerJump: 20.4, FuelMultiplier: 0.012, FuelPower: 2.9},
		"int_hyperdrive_overcharge_size8_class5": {ID: 129036580, OptimalMass: 4670, MaxFuelPerJump: 20.7, FuelMultiplier: 0.013, FuelPower: 2.9},
	} {
		if got, ok := Lookup(symbol); !ok || got != want {
			t.Errorf("%s: %+v", symbol, got)
		}
	}
	// No source publishes usable figures for the conventional size 8 drives.
	if _, ok := Lookup("int_hyperdrive_size8_class5"); ok {
		t.Error("figures for a drive without a source")
	}
}

// Ten ordinary (unboosted) FSDJump records: distance, fuel used, main tank
// before the jump, cargo. The model's fuel for each distance matches.
func TestPhysicalJumpsAreReproduced(t *testing.T) {
	for _, j := range []struct{ distance, used, before, cargo float64 }{
		{75.76, 5.904305, 119.620698, 2}, {64.328, 3.774681, 97.220787, 0}, {73.273, 5.101495, 81.701524, 0},
		{79.538, 5.827435, 37.173203, 0}, {78.865, 5.649864, 31.345768, 0}, {79.566, 5.722332, 25.695904, 0},
		{79.356, 5.630268, 19.973572, 0}, {78.07, 5.353888, 14.343304, 0}, {70.631, 4.130914, 11.136405, 0},
		{75.947, 5.999486, 127.999997, 0},
	} {
		in := caspian
		in.MainFuel, in.CargoMass = j.before, j.cargo
		fuel, err := FuelFor(in, j.distance)
		if err != nil || math.Abs(fuel-j.used)/j.used > 0.005 {
			t.Errorf("%.3f LY: model %.4f t, game %.4f t (%v)", j.distance, fuel, j.used, err)
		}
	}
}

// The current range falls with fuel and cargo mass, and with too little
// fuel for a full jump; it never exceeds the theoretical maximum.
func TestCurrentRangeFollowsFuelAndCargo(t *testing.T) {
	full := caspian
	full.MainFuel = 128
	r, err := Current(full)
	if err != nil || math.Abs(r.RangeLY-79.85) > 0.05 || r.FuelLimited {
		t.Fatalf("full tank: %+v %v", r, err)
	}
	laden := full
	laden.CargoMass = 32
	if l, _ := Current(laden); !(l.RangeLY < r.RangeLY) {
		t.Fatal("cargo did not shorten the range")
	}
	low := caspian
	low.MainFuel = 3
	l, err := Current(low)
	if err != nil || !l.FuelLimited || !(l.RangeLY < 86.336922) {
		t.Fatalf("low fuel: %+v %v", l, err)
	}
	empty := caspian
	if e, err := Current(empty); err != nil || e.RangeLY != 0 {
		t.Fatalf("empty: %+v %v", e, err)
	}
}

func TestUnknownEvidenceIsRefused(t *testing.T) {
	for name, in := range map[string]Input{
		"unknown drive":     {Drive: "int_hyperdrive_size9_class9", UnladenMass: 1000, MainFuel: 10},
		"wrong drive id":    {Drive: caspian.Drive, DriveID: "1", UnladenMass: 1000, MainFuel: 10},
		"unknown booster":   {Drive: caspian.Drive, Booster: "int_guardianfsdbooster_size9", UnladenMass: 1000, MainFuel: 10},
		"no unladen mass":   {Drive: caspian.Drive, MainFuel: 10},
		"negative fuel":     {Drive: caspian.Drive, UnladenMass: 1000, MainFuel: -1},
		"negative cargo":    {Drive: caspian.Drive, UnladenMass: 1000, MainFuel: 10, CargoMass: -1},
		"not-a-number fuel": {Drive: caspian.Drive, UnladenMass: 1000, MainFuel: math.NaN()},
	} {
		if _, err := Current(in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Engineered values are the journal's effective ones: a stock drive and an
// engineered one differ only by those values.
func TestEngineeredValuesAreUsedOnce(t *testing.T) {
	stock := caspian
	stock.OptimalMass, stock.MainFuel = 0, 6.8
	s, _ := Current(stock)
	engineered := stock
	engineered.OptimalMass = 4670 // the stock value, given as effective
	e, _ := Current(engineered)
	if math.Abs(s.RangeLY-e.RangeLY) > 1e-9 {
		t.Fatalf("stock %v, effective stock %v", s.RangeLY, e.RangeLY)
	}
}

// Supercharged jumps (Mk II SCO: JetConeBoost 6 at neutron stars, 3 at a
// white dwarf) multiply the whole range, booster included: the fuel of the
// physical jumps matches the model at distance / multiplier.
func TestSuperchargedJumpsMultiplyTheWholeRange(t *testing.T) {
	for _, j := range []struct{ distance, used, before, boost float64 }{
		{479.029, 5.940489, 43.113692, 6}, {472.441, 5.818056, 51.543062, 6}, {439.087, 5.012524, 72.652005, 6},
		{129.866, 1.384202, 89.652444, 3},
	} {
		in := caspian
		in.MainFuel = j.before
		fuel, err := FuelFor(in, j.distance/j.boost)
		if err != nil || math.Abs(fuel-j.used)/j.used > 0.01 {
			t.Errorf("%.3f LY ×%v: model %.4f t, game %.4f t (%v)", j.distance, j.boost, fuel, j.used, err)
		}
	}
}
