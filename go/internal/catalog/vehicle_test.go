package catalog

import "testing"

func TestVehicleKind(t *testing.T) {
	for symbol, want := range map[string]string{
		"FlightSuit": "suit", "ExplorationSuit_Class3": "suit", "UtilitySuit_Class1": "suit", "TacticalSuit_Class5": "suit",
		"testbuggy": "srv", "combat_multicrew_srv_01": "srv",
		"independent_fighter": "fighter", "empire_fighter": "fighter", "federation_fighter": "fighter", "gdn_hybrid_fighter_v2": "fighter",
		"adder_taxi": "taxi",
		"anaconda":   "ship", "Python_NX": "ship", "unfamiliar_future_hull": "ship",
		"": "",
	} {
		if got := VehicleKind(symbol); got != want {
			t.Fatalf("VehicleKind(%q) = %q, want %q", symbol, got, want)
		}
	}
}

// G4I item 9: the Nomad (lander01) is a ship-launched vessel, never a ship.
func TestNomadIsAVessel(t *testing.T) {
	for _, symbol := range []string{"lander01", "Lander01", " LANDER01 "} {
		if VehicleKind(symbol) != "vessel" || VesselDisplayName(symbol) != "Nomad" {
			t.Fatalf("%q: kind %q, name %q", symbol, VehicleKind(symbol), VesselDisplayName(symbol))
		}
	}
	if VesselDisplayName("anaconda") != "" || VehicleKind("lander02") != "ship" {
		t.Fatal("only the evidenced identifier is a vessel")
	}
}
