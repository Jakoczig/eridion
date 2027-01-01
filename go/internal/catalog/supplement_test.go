package catalog

import (
	"encoding/csv"
	"strings"
	"testing"
	"time"
)

// Game update 4.5: the Copperhead and the new modules resolve from the pinned
// rows. The figures and restrictions the upstream lists do not have stay
// attached from the reviewed supplement.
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
		"mediumsmuggler01_armour_grade3":               {"129051874", "Military Grade Composite", "A", "", 1},
		"int_largecargorack_size5_class1":              {"129055284", "Mk II Cargo Rack", "D", "Fits the Panther Clipper MkII, Anaconda Mk II and Copperhead only.", 5},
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

// The pinned list files the FSD Destabiliser Mine Launcher under "internal".
// The official 4.5 notes name small, medium and large hardpoints, as the "Hpt_"
// symbol does. The pinned copy is not edited by hand: nothing in ERIDION may
// depend on that field, and these are the only rows known to be wrong. When
// the list is corrected, or another row goes wrong, this test asks for a review.
func TestUpstreamCategoryContradictsTheSymbolOnlyWhereReviewed(t *testing.T) {
	once.Do(initData)
	reviewed := map[string]bool{"129051857": true, "129051858": true, "129051859": true}
	for id, e := range entries {
		symbol := strings.ToLower(e.Symbol)
		mounted := strings.HasPrefix(symbol, "hpt_")
		contradicts := mounted && (e.Category == "internal" || e.Category == "standard") || strings.HasPrefix(symbol, "int_") && (e.Category == "hardpoint" || e.Category == "utility")
		if contradicts != reviewed[id] {
			t.Errorf("%s %s: category %q", id, e.Symbol, e.Category)
		}
	}
	for id := range reviewed {
		if r := ResolveModule(entries[id].Symbol, id, false); r.Status != StatusExactID || r.Module.Name != "FSD Destabiliser Mine Launcher" || r.Module.Description != "" {
			t.Errorf("%s: %+v", id, r)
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
	if exact.Status != StatusExactID || exact.Module.Name != "Heat Efficient Power Plant" || !strings.HasPrefix(exact.Module.Description, "Merc Gear") || exact.Module.PowerMW != nil {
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
	// The rule for released variants covers this update's items only: an
	// older shared symbol stays ambiguous at any time.
	old := ResolveModuleAt("int_cargorack_size5_class1", "", true, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	if old.Status != StatusAmbiguous || old.Module.Name != "" || len(old.Candidates) != 2 {
		t.Fatalf("earlier variant: %+v", old)
	}
}

// The refresh of 31 December 2026 (EDCD/FDevIDs 87e3d792) lists every 4.5
// item with its numeric ID and corrects older rows. No earlier ID is lost.
func TestCatalogueRefreshOfDecember2026(t *testing.T) {
	inventoryOnce.Do(loadInventory)
	if e := inventoryByID["shipyard"]["129051870"]; e.symbol != "MediumSmuggler01" {
		t.Errorf("Copperhead ship ID: %+v", e)
	}
	class := func(id string) int {
		e, ok := ModuleByID(id)
		if !ok || e.Class == nil {
			t.Errorf("%s has no class: %+v", id, e)
			return -1
		}
		return *e.Class
	}
	for id, want := range map[string]int{
		"128957069": 5, "128957070": 6, // Corrosion Resistant Cargo Racks
		"129043777": 6, "129043778": 6, // Mk II passenger cabins, listed as size 5 before
	} {
		if got := class(id); got != want {
			t.Errorf("%s: size %d, want %d", id, got, want)
		}
	}
	for _, id := range []string{"128957069", "128957070"} {
		if e, _ := ModuleByID(id); e.Name != "Corrosion Resistant Cargo Rack" || e.Rating != "E" {
			t.Errorf("%s: %+v", id, e)
		}
	}
	once.Do(initData)
	if len(entries) != 1260 {
		t.Errorf("%d module IDs", len(entries))
	}
	if len(supplement) != 15 {
		t.Errorf("%d supplement rows match a pinned module", len(supplement))
	}
}

// The Kill Warrant Scanner left the game in 4.5; recorded ones keep their
// identity and statistics.
func TestUpdate45KillWarrantScannerStaysRecognised(t *testing.T) {
	r := ResolveModule("hpt_crimescanner_size0_class5", "", false)
	if r.ID != "128662534" || r.Module.Name != "Kill Warrant Scanner" || r.Module.MassT == nil {
		t.Fatalf("historical scanner: %+v", r)
	}
	if _, class, _ := ClassifyInventory("outfitting", "128662534", "Hpt_CrimeScanner_Size0_Class5"); class != InventoryExcluded {
		t.Errorf("a removed module is not station stock: %s", class)
	}
}

// The new items are listed, but nobody has reviewed whether every commander can
// buy them. Until then no snapshot containing one is published. Every row of
// the supplement carries its evidence.
func TestUpdate45SupplementIsReviewedAndUnpublished(t *testing.T) {
	b, _ := data.ReadFile("supplement-4-5.csv")
	rows, err := csv.NewReader(strings.NewReader(string(b))).ReadAll()
	if err != nil || len(rows) != 16 {
		t.Fatalf("%d rows: %v", len(rows), err)
	}
	for _, r := range rows[1:] {
		if r[len(r)-1] == "" || r[0] == "" || r[1] == "" {
			t.Errorf("row without ID, symbol or evidence: %v", r)
		}
		if _, class, _ := ClassifyInventory("outfitting", r[0], r[1]); class != InventoryUnverified {
			t.Errorf("%s: %s", r[1], class)
		}
	}
	if _, class, _ := ClassifyInventory("shipyard", "129051870", "MediumSmuggler01"); class != InventoryUnverified {
		t.Errorf("Copperhead: %s", class)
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

// Stock figures for modules the pinned Coriolis revision lists without a
// usable numeric ID. Each was identified by its symbol and agrees with EDSY's
// published figures (10 December 2026). Where the two disagree, or only a
// standard module's figures exist, the figure stays unknown.
func TestStockFiguresIdentifiedBySymbol(t *testing.T) {
	for id, want := range map[string]struct {
		symbol string
		mass   float64
		power  float64 // -1: none
	}{
		"129036576": {"Int_Hyperdrive_Overcharge_Size8_Class1", 160, 0.7},
		"129036577": {"Int_Hyperdrive_Overcharge_Size8_Class2", 64, 0.88},
		"129036578": {"Int_Hyperdrive_Overcharge_Size8_Class3", 160, 0.88},
		"129036579": {"Int_Hyperdrive_Overcharge_Size8_Class4", 160, 0.88},
		"129036580": {"Int_Hyperdrive_Overcharge_Size8_Class5", 160, 1.05},
		"129038968": {"Int_Hyperdrive_Overcharge_Size8_Class5_OverchargeBooster_MkII", 160, 1.05},
		"129041074": {"Int_MkIIAgileBoost_Engine_Size5_Class5", 20, 6.29},
		"128915454": {"Hpt_Mining_SubSurfDispMisle_Fixed_Small", 2, 0.42},
		"128915456": {"Hpt_Mining_SubSurfDispMisle_Fixed_Medium", 4, 1.01},
		"128915457": {"Hpt_Mining_SubSurfDispMisle_Turret_Medium", 4, 0.93},
		"128915460": {"Hpt_Mining_SeismChrgWarhd_Fixed_Medium", 4, 1.2},
		"129019261": {"Int_ExpModuleStabiliser_Size5_Class3", 20, 0},
		"128957069": {"Int_CorrosionProofCargoRack_Size5_Class1", 0, -1},
	} {
		m := ResolveModule(want.symbol, id, false).Module
		if m.Source != "pinned_edcd_coriolis_stock" || m.MassT == nil || *m.MassT != want.mass ||
			(want.power < 0) != (m.PowerMW == nil) || (m.PowerMW != nil && *m.PowerMW != want.power) {
			t.Errorf("%s %s: %+v", id, want.symbol, m)
		}
	}
	for id, symbol := range map[string]string{
		"128915455": "Hpt_Mining_SubSurfDispMisle_Turret_Small", // 0.42 or 0.53 MW
		"129055874": "Int_Powerplant_Size5_Class5",              // Merc Gear
		"129044375": "Hpt_Railgun_Fixed_Medium",                 // Merc Gear
	} {
		if m := ResolveModule(symbol, id, true).Module; m.MassT != nil || m.PowerMW != nil {
			t.Errorf("%s %s has figures without agreeing evidence: %+v", id, symbol, m)
		}
	}
}
