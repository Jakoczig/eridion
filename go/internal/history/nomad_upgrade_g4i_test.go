package history

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

// G4I final refinement, item 8: a profile written before G4I stored a Nomad
// Loadout as an owned, active ship and marked the mothership last known.
// The upgrade removes the Nomad's derived fleet rows, makes the mothership
// current again, keeps every journal event and backs the profile up first.
// Another commander without a Nomad is not touched.
func TestUpgradeRepairsANomadRecordedAsAnOwnedShip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	commitChronologySource(t, s, "nomad", []string{
		`{"timestamp":"2026-12-06T08:00:00Z","event":"Fileheader","part":1,"gameversion":"4.2.0.0"}`,
		`{"timestamp":"2026-12-06T08:00:01Z","event":"LoadGame","FID":"F9999003","Commander":"Fixture","Ship":"anaconda","ShipID":5}`,
		`{"timestamp":"2026-12-06T08:00:02Z","event":"Loadout","Ship":"anaconda","ShipID":5,"ShipName":"Fixture","Modules":[]}`,
		`{"timestamp":"2026-12-06T08:00:04Z","event":"Loadout","Ship":"lander01","ShipID":98,"Modules":[]}`,
	})
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.writer.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	var nomadEvent int64
	if err := s.reader.QueryRow("SELECT event_id FROM journal_events WHERE type='Loadout' ORDER BY event_id DESC LIMIT 1").Scan(&nomadEvent); err != nil {
		t.Fatal(err)
	}
	// What the pre-G4I normalisation stored.
	exec("UPDATE fleet_ships SET state='last_known' WHERE commander_fid='F9999003' AND ship_id='5'")
	exec("INSERT INTO fleet_ships VALUES('F9999003','98','lander01','','known_active','','','2026-12-06T08:00:04Z',?,'{}')", nomadEvent)
	exec("INSERT INTO fleet_ship_events VALUES(?,1,'F9999003','98','Loadout','2026-12-06T08:00:04Z','{}')", nomadEvent)
	// An unrelated commander whose ship is legitimately last known.
	exec("INSERT INTO fleet_ships VALUES('F9999004','7','python','','last_known','','','2026-12-06T07:00:00Z',?,'{}')", nomadEvent)
	var events int
	if err := s.reader.QueryRow("SELECT count(*) FROM journal_events").Scan(&events); err != nil {
		t.Fatal(err)
	}
	// The Nomad repair is no longer the newest migration (12 December added
	// an index after it): the profile is taken back to just before it.
	nomadVersion := slices.Index(migrations, nomadFleetRepair) + 1
	exec("DELETE FROM schema_migrations WHERE version>=?", nomadVersion)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if paths, _ := filepath.Glob(filepath.Join(dir, "backups", fmt.Sprintf("pre-migration-v%d-*.sqlite", nomadVersion-1))); len(paths) != 1 {
		t.Fatalf("missing migration backup: %v", paths)
	}
	var nomad, after int
	var mothership, other string
	if err := s.reader.QueryRow("SELECT count(*) FROM fleet_ships WHERE lower(model)='lander01'").Scan(&nomad); err != nil {
		t.Fatal(err)
	}
	if err := s.reader.QueryRow("SELECT state FROM fleet_ships WHERE commander_fid='F9999003' AND ship_id='5'").Scan(&mothership); err != nil {
		t.Fatal(err)
	}
	if err := s.reader.QueryRow("SELECT state FROM fleet_ships WHERE commander_fid='F9999004' AND ship_id='7'").Scan(&other); err != nil {
		t.Fatal(err)
	}
	if err := s.reader.QueryRow("SELECT count(*) FROM journal_events").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if nomad != 0 || mothership != "known_active" || other != "last_known" || after != events {
		t.Fatalf("Nomad rows %d, mothership %q, other commander %q, journal events %d -> %d", nomad, mothership, other, events, after)
	}
}
