package catalog

import (
	"encoding/csv"
	"strings"
	"testing"
	"time"
)

// Game update 4.5: the Copperhead and the new modules resolve from the
// supplement, the pinned rows are unchanged and no restriction is lost.
func TestUpdate45CopperheadAndModules(t *testing.T) {
	if ShipDisplayName("mediumsmuggler01") != "Copperhead" || VehicleKind("MediumSmuggler01") != "ship" || LargePad("mediumsmuggler01") {
		t.Fatal("the Copperhead is a medium-pad ship")
	}
	for symbol, want := range map[string]struct {
		id, name, rating, fits string
		class                  int
	}{
		"hpt_manifestscanneutraliser":                  {"129051855", "Manifest Scan Neutraliser", "E", "Fits the Copperhead only.", 0},
		"hpt_scanjammer":                               {"129051856", "Scanner Scrambler", "F", "", 0},
		"hpt_fsddestabiliserminelauncher_fixed_small":  {"129051858", "FSD Destabiliser Mine Launcher", "I", "", 1},
		"hpt_fsddestabiliserminelauncher_fixed_medium": {"129051857", "FSD Destabiliser Mine Launcher", "I", "", 2},
		"hpt_fsddestabiliserminelauncher_fixed_large":  {"129051859", "FSD Destabiliser Mine Launcher", "I", "", 3},
		"int_silentrunning_mkii_size2_class3":          {"129055283", "Emissions Sink Stabiliser", "F", "Fits the Copperhead only.", 2},
		"mediumsmuggler01_armour_grade3":               {"129051874", "Military Grade Composite", "I", "", 1},
	} {
		r := ResolveModule(symbol, "", false)
		if r.Status != StatusUniqueSymbol || r.ID != want.id || r.Module.Name != want.name || r.Module.Rating != want.rating || r.Module.Class == nil || *r.Module.Class != want.class || r.Module.Description != want.fits {
			t.Errorf("%s: %+v", symbol, r)
		}
	}
	for _, symbol := range []string{"Corsair_Armour_Grade1", "Int_Powerplant_Size4_Class5", "Hpt_PlasmaAccelerator_Fixed_Huge"} {
		if r := ResolveModule(symbol, "", true); r.Status != StatusUniqueSymbol {
			t.Errorf("%s changed: %+v", symbol, r)
		}
	}
}

// Merc Gear shares the standard module's symbol. Only the exact numeric ID
// names it; a symbol alone never does, and a loadout from before 4.5 keeps
// its exact identification.
func TestUpdate45MercGearIsNeverGuessed(t *testing.T) {
	plain := ResolveModule("int_powerplant_size5_class5", "", false)
	if plain.Status != StatusStandardUnengineered || plain.ID != "128064052" || plain.Module.Name != "Power Plant" {
		t.Fatalf("stock power plant: %+v", plain)
	}
	exact := ResolveModule("Int_PowerPlant_Size5_Class5", "129055874", true)
	if exact.Status != StatusExactID || exact.Module.Name != "Super Low Emissions Powerplant" || !strings.HasPrefix(exact.Module.Description, "Merc Gear") || exact.Module.PowerMW != nil {
		t.Fatalf("Merc Gear by ID: %+v", exact)
	}
	shared := ResolveModule("int_powerplant_size5_class5", "", true)
	if shared.Status != StatusAmbiguous || shared.ID != "" || shared.Module.Name != "Power Plant" || shared.Module.Rating != "A" || *shared.Module.Class != 5 || shared.Module.MassT != nil || len(shared.Candidates) != 2 {
		t.Fatalf("engineered, no ID: %+v", shared)
	}
	before := ResolveModuleAt("hpt_plasmaaccelerator_fixed_large", "", true, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	if before.Status != StatusUniqueSymbol || before.ID != "128049466" || before.Module.Name != "Plasma Accelerator" {
		t.Fatalf("pre-4.5 loadout: %+v", before)
	}
	if n := ModuleDisplayName("hpt_plasmaaccelerator_fixed_large"); n != "Plasma Accelerator" {
		t.Fatalf("shared label %q", n)
	}
}

// The Kill Warrant Scanner left the game in 4.5; recorded ones keep their
// identity and statistics.
func TestUpdate45KillWarrantScannerStaysRecognised(t *testing.T) {
	r := ResolveModule("hpt_crimescanner_size0_class5", "", false)
	if r.ID != "128662534" || r.Module.Name != "Kill Warrant Scanner" || r.Module.MassT == nil {
		t.Fatalf("historical scanner: %+v", r)
	}
}

// The supplement never widens EDDN publication, and every row carries its
// evidence.
func TestUpdate45SupplementIsReviewedAndUnpublished(t *testing.T) {
	b, _ := data.ReadFile("supplement-4-5.csv")
	rows, err := csv.NewReader(strings.NewReader(string(b))).ReadAll()
	if err != nil || len(rows) != 17 {
		t.Fatalf("%d rows: %v", len(rows), err)
	}
	for _, r := range rows[1:] {
		if r[len(r)-1] == "" || r[1] == "" || r[3] == "" {
			t.Errorf("row without symbol, name or evidence: %v", r)
		}
		kind := "outfitting"
		if r[2] == "ship" {
			kind = "shipyard"
		}
		if _, class, _ := ClassifyInventory(kind, r[0], r[1]); class != InventoryUnknown {
			t.Errorf("%s became publishable: %s", r[1], class)
		}
	}
}

func TestLargePads(t *testing.T) {
	for _, s := range []string{"Anaconda", "AnacondaMkII", "PantherMkII", "Explorer_NX", "Type9_Military"} {
		if !LargePad(s) {
			t.Errorf("%s needs a large pad", s)
		}
	}
	for _, s := range []string{"Type8", "LakonMiner", "MediumTransport01", "Mandalay", "", "future_ship"} {
		if LargePad(s) {
			t.Errorf("%s does not need a large pad", s)
		}
	}
	if VehicleKind("mev_rhino") != "srv" {
		t.Error("the Rhino is an SRV, not a ship")
	}
}
