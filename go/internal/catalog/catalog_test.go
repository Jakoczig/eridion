package catalog

import "testing"

func TestBundledReference(t *testing.T) {
	m, ok := ModuleBySymbol("int_powerplant_size2_class1")
	if !ok || m.Name != "Power Plant" || m.Class == nil || *m.Class != 2 || m.Source != "pinned_edcd_coriolis_stock" {
		t.Fatalf("missing reference: %+v", m)
	}
	if Label("iron") != "Iron" {
		t.Fatal("material name missing")
	}
	*m.Class = 99
	if n, _ := ModuleBySymbol("int_powerplant_size2_class1"); *n.Class != 2 {
		t.Fatal("catalog aliases mutable reference")
	}
}

func TestFDevDisplayNameTakesPriorityOverReferenceAbbreviation(t *testing.T) {
	m, ok := ModuleBySymbol("int_hyperdrive_size5_class5")
	if !ok || m.Name != "Frame Shift Drive" {
		t.Fatalf("display name lost: %q", m.Name)
	}
}

func TestModuleSymbolNormalizationAndUnknownFighter(t *testing.T) {
	for _, symbol := range []string{"INT_FIGHTERBAYMK2_S", "$int_fighterbaymk2_s;", "int__fighterbaymk2_s"} {
		m, ok := ModuleBySymbol(symbol)
		if !ok || m.Name != "Fighter Hangar Mk II" || m.Class != nil || m.MassT != nil || m.PowerMW != nil {
			t.Fatalf("unverified alias fabricated facts: %#v", m)
		}
	}
	a, _ := ModuleBySymbol("INT_HYPERDRIVE_SIZE5_CLASS5")
	b, _ := ModuleBySymbol("$int__hyperdrive_size5_class5;")
	if a.Name != b.Name || b.Class == nil || *b.Class != 5 {
		t.Fatal("normalization lost verified reference")
	}
}

func TestShipLabelsReuseBundledFDevIDsWithoutPerformanceAliases(t *testing.T) {
	if got := ShipDisplayName("asp"); got != "Asp Explorer" {
		t.Fatal(got)
	}
	if _, ok := ModuleBySymbol("unverified_new_module_variant"); ok {
		t.Fatal("unknown module assigned reference statistics")
	}
}

func TestPinnedStockStatisticsUseExactVariant(t *testing.T) {
	sco := ResolveModule("int_hyperdrive_overcharge_size5_class5", "129030592", false)
	if sco.Status != StatusExactID || sco.Module.Source != "pinned_edcd_coriolis_stock" || sco.Module.MassT == nil || *sco.Module.MassT != 20 {
		t.Fatalf("missing exact stock SCO data: %+v", sco)
	}
	refinery := ResolveModule("int_refinery_size4_class5", "", false)
	if refinery.Module.RefineryBins == nil || *refinery.Module.RefineryBins != 10 {
		t.Fatalf("missing refinery capacity: %+v", refinery)
	}
}
