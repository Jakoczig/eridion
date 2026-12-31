package history

import "testing"

// G4I consolidated item 9: piloting the Nomad (lander01) writes no owned
// ship and leaves the mothership the active ship in the fleet history.
func TestNomadLoadoutIsNotAnOwnedShip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	commitChronologySource(t, s, "nomad", []string{
		`{"timestamp":"2026-12-06T08:00:00Z","event":"Fileheader","part":1,"gameversion":"4.2.0.0"}`,
		`{"timestamp":"2026-12-06T08:00:01Z","event":"LoadGame","FID":"F9999002","Commander":"Fixture","Ship":"anaconda","ShipID":5}`,
		`{"timestamp":"2026-12-06T08:00:02Z","event":"Loadout","Ship":"anaconda","ShipID":5,"ShipName":"Fixture","Modules":[]}`,
		`{"timestamp":"2026-12-06T08:00:03Z","event":"LaunchVessel","VesselType":"lander01","VesselType_Localised":"Nomad","Loadout":"base","ID":98,"PlayerControlled":true}`,
		`{"timestamp":"2026-12-06T08:00:04Z","event":"Loadout","Ship":"lander01","ShipID":98,"Modules":[]}`,
	})
	var ships, nomad int
	var state string
	if err := s.reader.QueryRow("SELECT count(*), sum(model='lander01') FROM fleet_ships WHERE commander_fid='F9999002'").Scan(&ships, &nomad); err != nil {
		t.Fatal(err)
	}
	if err := s.reader.QueryRow("SELECT state FROM fleet_ships WHERE commander_fid='F9999002' AND ship_id='5'").Scan(&state); err != nil {
		t.Fatal(err)
	}
	if ships != 1 || nomad != 0 || state != "known_active" {
		t.Fatalf("fleet: %d ships, %d Nomad rows, mothership %q", ships, nomad, state)
	}
}
