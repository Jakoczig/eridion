package webapp

import (
	"testing"

	"github.com/Jakoczig/eridion/go/internal/paritystate"
	"github.com/Jakoczig/eridion/go/internal/shipstate"
)

func TestSuperchargeFollowsTheFittedDrive(t *testing.T) {
	ship := func(kind, drive, state string) paritystate.View {
		return paritystate.View{Ship: shipstate.View{ShipType: kind}, ModulesState: state, Modules: []paritystate.Module{{Slot: "MainEngines", Item: "int_engine_size7_class5"}, {Slot: "FrameShiftDrive", Item: drive}}}
	}
	for name, tc := range map[string]struct {
		view paritystate.View
		want int
	}{
		"Caspian with the Mk II SCO drive":  {ship("explorer_nx", "Int_Hyperdrive_Overcharge_Size8_Class5_OverchargeBooster_MkII", "journal_last_known"), 6},
		"Caspian with an ordinary SCO":      {ship("explorer_nx", "int_hyperdrive_overcharge_size8_class5", "journal_last_known"), 4},
		"Caspian with a conventional drive": {ship("explorer_nx", "int_hyperdrive_size8_class5", "journal_last_known"), 4},
		"Anaconda with an SCO":              {ship("anaconda", "int_hyperdrive_overcharge_size6_class5", "journal_last_known"), 4},
		"unverified loadout":                {ship("explorer_nx", "int_hyperdrive_overcharge_size8_class5_overchargebooster_mkii", "pending_loadout"), 0},
		"no drive in the loadout":           {paritystate.View{ModulesState: "journal_last_known"}, 0},
		"unrecognised item":                 {ship("explorer_nx", "int_unknown_drive", "journal_last_known"), 0},
	} {
		got, drive := superchargeAdvice(tc.view)
		if got != tc.want || (got != 0) != (drive != "") {
			t.Errorf("%s: %d (%q), want %d", name, got, drive, tc.want)
		}
	}
	a, _ := superchargeAdvice(ship("explorer_nx", "int_hyperdrive_size8_class5", "journal_last_known"))
	_, first := superchargeAdvice(ship("explorer_nx", "int_hyperdrive_size8_class5", "journal_last_known"))
	_, second := superchargeAdvice(ship("explorer_nx", "Int_Hyperdrive_Overcharge_Size8_Class5_OverchargeBooster_MkII", "journal_last_known"))
	if a != 4 || first == second {
		t.Fatal("a drive change is not visible to the planner")
	}
}
