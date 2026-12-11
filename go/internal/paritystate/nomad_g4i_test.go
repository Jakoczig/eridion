package paritystate

import (
	"fmt"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/sidecar"
)

// ev is journal record n (contiguous sequence) written at second 2n; a
// Status written after record n uses second 2n+1.
func ev(t *testing.T, n uint64, kind, fields string) journal.Event {
	t.Helper()
	e, err := journal.ParseLine([]byte(fmt.Sprintf(`{"timestamp":"2026-11-14T10:00:%02dZ","event":%q%s}`, 2*n, kind, fields)), journal.SourcePosition{FileID: "f", Offset: int64(n) * 100, Sequence: n})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func statusAt(t *testing.T, after uint64, flags int, fuel float64) sidecar.Change {
	stamp := ev(t, after, "Anything", "").Timestamp.Add(time.Second)
	return sidecar.Change{Kind: "Status", Valid: true, Timestamp: stamp, Raw: []byte(fmt.Sprintf(`{"timestamp":%q,"event":"Status","Flags":%d,"Fuel":{"FuelMain":%g,"FuelReservoir":0.1},"Cargo":2}`, stamp.Format("2006-01-02T15:04:05Z"), flags, fuel))}
}

// G4I consolidated item 9: deploying, piloting, boarding, destroying and
// reloading the Nomad (lander01) keeps the mothership's loadout and facts,
// shows the vessel's own records while it is piloted, and never treats it
// as the main ship.
func TestNomadIsTrackedApartFromTheMothership(t *testing.T) {
	const mothership = `,"Ship":"anaconda","ShipID":18446744073709551614,"HullHealth":1,"FuelCapacity":{"Main":32},"Modules":[{"Slot":"PowerPlant","Item":"int_powerplant_size2_class1","On":true,"Engineering":{"BlueprintName":"PowerPlant_Boosted","Level":5,"Quality":1,"Modifiers":[]}}]`
	m := session(t)
	m.ApplyEvent("a", ev(t, 2, "Loadout", mothership))
	m.ApplySidecar("a", statusAt(t, 2, 16777216, 30))
	if v := m.View("a"); v.Status.FuelMainT == nil || *v.Status.FuelMainT != 30 || v.Ship.Controlled != "ship" {
		t.Fatalf("mothership status not applied: %+v", v.Status)
	}

	// Deploy and pilot.
	m.ApplyEvent("a", ev(t, 3, "LaunchVessel", `,"VesselType":"lander01","VesselType_Localised":"Nomad","Loadout":"base","ID":98,"PlayerControlled":true`))
	m.ApplyEvent("a", ev(t, 4, "Loadout", `,"Ship":"lander01","ShipID":98,"HullHealth":0.9,"CargoCapacity":4,"FuelCapacity":{"Main":0.5},"Modules":[{"Slot":"MainEngines","Item":"int_engine_lander","On":true,"Engineering":{"BlueprintName":"Engine_Dirty","Level":1,"Quality":0,"Modifiers":[]}}]`))
	// Status during piloting (whatever its flags) belongs to the vessel.
	m.ApplySidecar("a", statusAt(t, 4, 16777216, 0.4))
	m.ApplyEvent("a", ev(t, 5, "HullDamage", `,"Health":0.7,"PlayerPilot":true`))
	v := m.View("a")
	if v.Ship.Controlled != "vessel" || v.Ship.Vessel == nil || v.Ship.Vessel.Name != "Nomad" || v.Ship.Vessel.ID != "98" {
		t.Fatalf("Nomad not piloted: %+v", v.Ship)
	}
	if v.Ship.ShipType != "anaconda" || len(v.Modules) != 1 || v.Modules[0].Engineering == nil || *v.Ship.HullHealth != 1 || *v.Ship.FuelCapacityT != 32 {
		t.Fatalf("mothership facts changed: %+v modules %+v", v.Ship, v.Modules)
	}
	if len(v.VesselModules) != 1 || v.VesselModules[0].Engineering != nil {
		t.Fatalf("vessel modules: %+v", v.VesselModules)
	}
	if vv := v.Ship.Vessel; *vv.HullHealth != 0.7 || *vv.FuelCapacityT != 0.5 || *vv.CargoCapacityT != 4 {
		t.Fatalf("vessel facts: %+v", vv)
	}
	if v.Status.FuelMainT != nil || v.Status.CargoT != nil || v.Status.Flags.InMainShip || v.VesselStatus == nil || *v.VesselStatus.FuelMainT != 0.4 {
		t.Fatalf("vessel Status projected as main ship: %+v vessel %+v", v.Status, v.VesselStatus)
	}

	// Back to the mothership: its information returns at once.
	m.ApplyEvent("a", ev(t, 6, "VehicleSwitch", `,"To":"Mothership"`))
	m.ApplySidecar("a", statusAt(t, 6, 16777216, 29))
	v = m.View("a")
	if v.Ship.Controlled != "ship" || v.Ship.Vessel != nil || v.VesselModules != nil || v.VesselStatus != nil || *v.Status.FuelMainT != 29 {
		t.Fatalf("mothership not restored: %+v status %+v", v.Ship, v.Status)
	}

	// Pilot the deployed vessel again: its facts are kept; destruction returns.
	m.ApplyEvent("a", ev(t, 7, "VehicleSwitch", `,"To":"Fighter"`))
	if v = m.View("a"); v.Ship.Controlled != "vessel" || *v.Ship.Vessel.HullHealth != 0.7 {
		t.Fatalf("re-piloting lost the vessel: %+v", v.Ship)
	}
	m.ApplyEvent("a", ev(t, 8, "FighterDestroyed", `,"ID":98`))
	if v = m.View("a"); v.Ship.Controlled != "ship" || v.Ship.Vessel != nil {
		t.Fatalf("destruction did not return to the mothership: %+v", v.Ship)
	}

	// Restart while piloting: the game loads in the Nomad.
	m.ApplyEvent("a", ev(t, 9, "LoadGame", `,"FID":"private","Ship":"lander01","ShipID":98,"FuelLevel":0.3,"FuelCapacity":0.5`))
	v = m.View("a")
	if v.Ship.Controlled != "vessel" || v.Ship.Vessel == nil || v.Ship.Vessel.Name != "Nomad" || v.Ship.ShipType != "anaconda" {
		t.Fatalf("reload in the Nomad: %+v", v.Ship)
	}
	// Boarding the ship ends piloting.
	m.ApplyEvent("a", ev(t, 10, "Embark", `,"SRV":false,"Taxi":false,"Multicrew":false`))
	if v = m.View("a"); v.Ship.Controlled != "ship" || v.Ship.Vessel != nil {
		t.Fatalf("embark kept the vessel: %+v", v.Ship)
	}
}

// Conventional SRVs and ship-launched fighters behave as before.
func TestSRVAndFighterHandlingUnchangedByTheNomad(t *testing.T) {
	m := session(t)
	m.ApplyEvent("a", ev(t, 2, "LaunchFighter", `,"Loadout":"zero","ID":68,"PlayerControlled":true`))
	if v := m.View("a"); v.Ship.Controlled != "ship" || v.Ship.Vessel != nil {
		t.Fatalf("fighter launch changed control: %+v", v.Ship)
	}
	m.ApplyEvent("a", ev(t, 3, "FighterDestroyed", `,"ID":68`))
	m.ApplyEvent("a", ev(t, 4, "LaunchSRV", `,"SRVType":"testbuggy","Loadout":"default","ID":33,"PlayerControlled":true`))
	if v := m.View("a"); v.Ship.Controlled != "srv" {
		t.Fatalf("SRV launch: %+v", v.Ship)
	}
	m.ApplyEvent("a", ev(t, 5, "SRVDestroyed", `,"ID":33,"SRVType":"testbuggy"`))
	if v := m.View("a"); v.Ship.Controlled != "srv" {
		t.Fatalf("SRV destruction handling changed: %+v", v.Ship)
	}
	m.ApplyEvent("a", ev(t, 6, "DockSRV", `,"ID":33,"SRVType":"testbuggy"`))
	if v := m.View("a"); v.Ship.Controlled != "ship" || v.Ship.ShipType != "anaconda" {
		t.Fatalf("SRV dock: %+v", v.Ship)
	}
}
