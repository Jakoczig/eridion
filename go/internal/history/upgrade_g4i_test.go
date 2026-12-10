package history

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// largeExplorationJournal is a deterministic 45,000+ event history: jumps,
// discovery scans and detailed body scans with realistic payload sizes.
func largeExplorationJournal(events int) []string {
	lines := []string{
		`{"timestamp":"2026-01-01T00:00:00Z","event":"Fileheader","part":1,"gameversion":"4.2.0.0"}`,
		`{"timestamp":"2026-01-01T00:00:01Z","event":"LoadGame","FID":"F9999001","Commander":"Fixture"}`,
	}
	at := time.Date(2026, 1, 1, 0, 0, 2, 0, time.UTC)
	system := 0
	materials := `[{"Name":"iron","Percent":19.1},{"Name":"nickel","Percent":14.4},{"Name":"sulphur","Percent":13.6},{"Name":"carbon","Percent":11.4},{"Name":"chromium","Percent":8.6},{"Name":"manganese","Percent":7.9},{"Name":"phosphorus","Percent":7.3},{"Name":"zinc","Percent":5.2},{"Name":"germanium","Percent":4.0},{"Name":"niobium","Percent":1.3}]`
	for len(lines) < events {
		at = at.Add(3 * time.Second)
		stamp := at.Format(time.RFC3339)
		switch {
		case len(lines)%12 == 2:
			system++
			lines = append(lines, fmt.Sprintf(`{"timestamp":%q,"event":"FSDJump","StarSystem":"Workload %d","SystemAddress":%d,"StarPos":[%d,0,0]}`, stamp, system, 2000000+system, system))
		case len(lines)%12 == 3:
			lines = append(lines, fmt.Sprintf(`{"timestamp":%q,"event":"FSSDiscoveryScan","Progress":0.4,"BodyCount":12,"NonBodyCount":2,"SystemName":"Workload %d","SystemAddress":%d}`, stamp, system, 2000000+system))
		default:
			body := len(lines) % 12
			lines = append(lines, fmt.Sprintf(`{"timestamp":%q,"event":"Scan","ScanType":"Detailed","BodyName":"Workload %d %d","BodyID":%d,"StarSystem":"Workload %d","SystemAddress":%d,"DistanceFromArrivalLS":%d,"TidalLock":false,"TerraformState":"","PlanetClass":"Rocky body","Atmosphere":"","AtmosphereType":"None","Volcanism":"","MassEM":0.0123,"Radius":1500000.0,"SurfaceGravity":2.1,"SurfaceTemperature":170.0,"SurfacePressure":0.0,"Landable":true,"Materials":%s,"Composition":{"Ice":0.0,"Rock":0.9,"Metal":0.1},"SemiMajorAxis":1.0e10,"Eccentricity":0.01,"OrbitalInclination":0.1,"Periapsis":12.0,"OrbitalPeriod":2.0e6,"AscendingNode":1.0,"MeanAnomaly":2.0,"RotationPeriod":90000.0,"AxialTilt":0.1,"WasDiscovered":false,"WasMapped":false}`, stamp, system, body, body, system, 2000000+system, 100*body, materials))
		}
	}
	return lines
}

// G4I P0-02/P0-03: an existing G4H profile with a large exploration
// history upgrades to G4I: the Data Inventory index is added by a backed-up
// migration, history is preserved, and the inventory read stays bounded.
func TestG4HProfileUpgradeAndLargeInventoryHistory(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	lines := largeExplorationJournal(45200)
	started := time.Now()
	// The reader commits at most 256 events per transaction; one journal
	// source per 250 events keeps every commit inside that budget.
	for start := 2; start < len(lines); start += 250 {
		commitChronologySource(t, s, fmt.Sprintf("large-%03d", start/250), append([]string{lines[0], lines[1]}, lines[start:min(start+250, len(lines))]...))
	}
	ingest := time.Since(started)
	var observations int
	if err := s.reader.QueryRow("SELECT count(*) FROM body_observations").Scan(&observations); err != nil {
		t.Fatal(err)
	}
	if observations < 30000 {
		t.Fatalf("history too small: %d body observations", observations)
	}
	measure := func(label string) (int, time.Duration) {
		t.Helper()
		start := time.Now()
		bodies, err := s.ExplorationInventory(context.Background(), "F9999001")
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		return len(bodies), time.Since(start)
	}
	withIndex, fast := measure("with index")
	// Roll the profile back to the G4H schema: no index, previous version.
	// The index is migration "last"; later G4I migrations are rolled back
	// with it (they only repair derived rows).
	last := 0
	for i, m := range migrations {
		if strings.Contains(m, "body_commander_time") {
			last = i + 1
		}
	}
	if last == 0 {
		t.Fatal("the G4I index migration is missing; update this test")
	}
	if _, err := s.writer.Exec("DROP INDEX body_commander_time"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.writer.Exec("DELETE FROM schema_migrations WHERE version>=?", last); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("history: %d events, %d body observations, ingested in %s; inventory %d bodies in %s with the index", len(lines), observations, ingest.Round(time.Millisecond), withIndex, fast.Round(time.Millisecond))

	// Upgrade: reopening applies the G4I migration with a verified backup.
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Stats().Schema != schemaVersion {
		t.Fatalf("schema %d, want %d", s.Stats().Schema, schemaVersion)
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "backups", fmt.Sprintf("pre-migration-v%d-*.sqlite", last-1)))
	if len(paths) != 1 {
		t.Fatalf("missing migration backup: %v", paths)
	}
	if _, err := verifyBackup(paths[0]); err != nil {
		t.Fatal(err)
	}
	var after int
	if err := s.reader.QueryRow("SELECT count(*) FROM body_observations").Scan(&after); err != nil || after != observations {
		t.Fatalf("history changed by the upgrade: %d -> %d (%v)", observations, after, err)
	}
	upgraded, took := measure("after upgrade")
	if upgraded != withIndex || took > 5*time.Second {
		t.Fatalf("inventory after upgrade: %d bodies in %s", upgraded, took)
	}
}

// The index changes only the speed of the inventory read, never its result.
// This comparison was part of the large-profile test above, where the read
// without the index took most of the package's time (45 s of 73 s, and more
// than 2 m 51 s on a slow Windows runner). More bodies than the read's limit
// are enough to compare the results.
func TestInventoryIsTheSameWithoutTheG4IIndex(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	lines := largeExplorationJournal(3000)
	for start := 2; start < len(lines); start += 250 {
		commitChronologySource(t, s, fmt.Sprintf("small-%03d", start/250), append([]string{lines[0], lines[1]}, lines[start:min(start+250, len(lines))]...))
	}
	read := func() ([]ExplorationInventoryBody, time.Duration) {
		t.Helper()
		started := time.Now()
		bodies, err := s.ExplorationInventory(context.Background(), "F9999001")
		if err != nil {
			t.Fatal(err)
		}
		return bodies, time.Since(started)
	}
	with, fast := read()
	if _, err := s.writer.Exec("DROP INDEX body_commander_time"); err != nil {
		t.Fatal(err)
	}
	without, slow := read()
	t.Logf("%d bodies in %s with the index, %s without", len(with), fast.Round(time.Millisecond), slow.Round(time.Millisecond))
	if len(with) != 512 || !reflect.DeepEqual(with, without) {
		t.Fatalf("inventory differs with and without the index: %d vs %d", len(with), len(without))
	}
}
