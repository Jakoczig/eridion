package webapp

import (
	"testing"

	"github.com/Jakoczig/eridion/go/internal/navstate"
	"github.com/Jakoczig/eridion/go/internal/paritystate"
	"github.com/Jakoczig/eridion/go/internal/shipstate"
)

// G4I consolidated item 9: the Ship page shows the piloted Nomad's own
// records (no engineering, no mothership values) and the mothership again
// afterwards.
func TestShipPageShowsThePilotedNomad(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	grade := 5
	mothership := paritystate.View{
		Ship:    shipstate.View{ShipType: "anaconda", Controlled: "ship", FuelCapacityT: f(32), RebuyCredits: f(1e6), MaxJumpRangeLY: f(40)},
		Modules: []paritystate.Module{{Slot: "PowerPlant", Item: "int_powerplant_size2_class1", Engineering: &paritystate.Engineering{Blueprint: "PowerPlant_Boosted", Grade: &grade}}},
		Status:  paritystate.StatusView{State: "known", Flags: &paritystate.StatusFlags{InMainShip: true}, FuelMainT: f(30)},
	}
	ship := legacyShip(mothership, navstate.JumpBoost{})
	if ship["type"] != "Anaconda" || ship["vehicle"] != nil || ship["fuelLevel"].(*float64) == nil {
		t.Fatalf("mothership page: %v", ship)
	}
	nomad := mothership
	nomad.Ship.Controlled = "vessel"
	nomad.Ship.Vessel = &shipstate.VesselView{Type: "lander01", Name: "Nomad", ID: "98", FuelCapacityT: f(0.5), HullHealth: f(0.7)}
	nomad.VesselModules = []paritystate.Module{{Slot: "MainEngines", Item: "int_engine_lander"}}
	nomad.VesselStatus = &paritystate.VesselTelemetry{FuelMainT: f(0.4)}
	nomad.Status = paritystate.StatusView{State: "known", Flags: &paritystate.StatusFlags{}}
	page := legacyShip(nomad, navstate.JumpBoost{})
	modules := page["modules"].(map[string]any)
	if page["type"] != "Nomad" || page["vehicle"] != "vessel" || page["mothership"] != "Anaconda" || page["onBoard"] != true {
		t.Fatalf("Nomad page: %v", page)
	}
	if *page["fuelLevel"].(*float64) != 0.4 || *page["fuelCapacity"].(*float64) != 0.5 || page["rebuy"] != nil || page["maxJumpRange"].(*float64) != nil {
		t.Fatalf("Nomad page shows mothership values: %v", page)
	}
	if len(modules) != 1 || modules["MainEngines"] == nil || modules["MainEngines"].(map[string]any)["engineering"] != nil {
		t.Fatalf("Nomad modules: %v", modules)
	}
}
