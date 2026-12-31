package webapp

import (
	"math"
	"strings"
	"testing"

	"github.com/Jakoczig/eridion/go/internal/paritystate"
	"github.com/Jakoczig/eridion/go/internal/shipstate"
)

// The physical Caspian Explorer of 13 December (no commander data).
func caspianView(fuel, cargo float64) paritystate.View {
	unladen, capacity, optimal, on := 1287.790039, 128.0, 7528.039551, true
	reserve := 1.14
	return paritystate.View{
		Status:       paritystate.StatusView{State: "known", Flags: &paritystate.StatusFlags{InMainShip: true}, FuelMainT: &fuel, FuelReservoirT: &reserve, CargoT: &cargo},
		Ship:         shipstate.View{UnladenMassT: &unladen, FuelCapacityT: &capacity},
		ModulesState: "journal_last_known",
		Modules: []paritystate.Module{
			{Slot: "FrameShiftDrive", Item: "Int_Hyperdrive_Overcharge_Size8_Class5_OverchargeBooster_MkII", ModuleID: "129038968", On: &on, Reference: &paritystate.ModuleReference{},
				Engineering: &paritystate.Engineering{Modifiers: []paritystate.Modifier{{Label: "FSDOptimalMass", Value: &optimal}}}},
			{Slot: "Slot03_Size6", Item: "int_guardianfsdbooster_size5", ModuleID: "128833979", On: &on, Reference: &paritystate.ModuleReference{}},
		},
	}
}

func TestCurrentJumpRangeFromLiveEvidence(t *testing.T) {
	r, note := currentJumpRange(caspianView(128, 0))
	if r == nil || math.Abs(*r-79.85) > 0.05 || note != "" {
		t.Fatalf("%v %q", r, note)
	}
	laden, _ := currentJumpRange(caspianView(128, 30))
	if laden == nil || !(*laden < *r) {
		t.Fatal("cargo did not shorten the range")
	}
	if p := plannerRange(r); p == nil || *p > *r || *r-*p >= 0.01 {
		t.Fatalf("planner range %v from %v", p, *r)
	}
	// The booster switched off or broken does not count.
	off := caspianView(128, 0)
	no := false
	off.Modules[1].On = &no
	if o, _ := currentJumpRange(off); o == nil || !(*o < *r-9) {
		t.Fatalf("booster off: %v", o)
	}
	broken := caspianView(128, 0)
	zero := 0.0
	broken.Modules[1].Health = &zero
	if b, _ := currentJumpRange(broken); b == nil || !(*b < *r-9) {
		t.Fatalf("booster broken: %v", b)
	}
}

// A shutdown Status (Flags 0, no fuel or cargo) and other missing evidence
// give no range, never zero and never the theoretical maximum.
func TestCurrentJumpRangeIsUnavailableWithoutEvidence(t *testing.T) {
	shutdown := caspianView(128, 0)
	shutdown.Status = paritystate.StatusView{State: "known", Flags: &paritystate.StatusFlags{}}
	noFuel := caspianView(128, 0)
	noFuel.Status.FuelMainT = nil
	noLoadout := caspianView(128, 0)
	noLoadout.ModulesState = "unknown"
	unknownDrive := caspianView(128, 0)
	unknownDrive.Modules[0].Item = "int_hyperdrive_size9_class9"
	empty := caspianView(0, 0)
	for name, v := range map[string]paritystate.View{"empty main tank": empty, "shutdown snapshot": shutdown, "no fuel": noFuel, "no loadout": noLoadout, "unknown drive": unknownDrive} {
		r, note := currentJumpRange(v)
		if r != nil || note == "" {
			t.Errorf("%s: %v %q", name, r, note)
		}
		if p := plannerRange(r); p != nil {
			t.Errorf("%s: planner range %v", name, *p)
		}
	}
	if _, note := currentJumpRange(unknownDrive); !strings.Contains(note, "reference") {
		t.Errorf("unknown drive note %q", note)
	}
}
