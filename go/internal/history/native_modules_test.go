package history

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
)

// derivedState is every row of the tables the native modules derive at
// ingestion, in a stable order, for exact comparison.
func derivedState(t *testing.T, s *Store) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, table := range []string{"operation_sources", "fleet_ship_events", "fleet_ships", "carrier_observations", "carrier_owned", "carrier_facts", "trade_ledger", "commander_operations", "commander_current", "field_tally", "journal_events"} {
		rows, err := s.reader.Query("SELECT * FROM " + table)
		if err != nil {
			t.Fatal(table, err)
		}
		columns, _ := rows.Columns()
		for rows.Next() {
			values := make([]any, len(columns))
			pointers := make([]any, len(columns))
			for i := range values {
				pointers[i] = &values[i]
			}
			if err = rows.Scan(pointers...); err != nil {
				t.Fatal(err)
			}
			out[table] = append(out[table], fmt.Sprint(values...))
		}
		rows.Close()
		sort.Strings(out[table])
	}
	return out
}

// 13 December (maintainer): native modules have no persisted activation.
// An older profile, or a restored backup, whose records disabled every
// native module is upgraded by the versioned migration: the records go,
// what ingestion skipped while a module was off is derived once (including
// the boundary events normalised for mining only), and a repeated run or a
// second restored copy of the records changes nothing.
func TestNativeModulesUpgradeBackfillsOnce(t *testing.T) {
	s := operationFixture(t,
		`{"event":"ShipyardNew","NewShipID":1,"ShipType":"asp"}`,
		`{"event":"CarrierStats","CarrierID":42,"Callsign":"ABC-123","Name":"Fixture Carrier"}`,
		`{"event":"MarketBuy","MarketID":3228,"Type":"gold","Count":2,"BuyPrice":10,"TotalCost":20}`,
		`{"event":"CrewHire","CrewID":7,"Name":"Fixture Crew","Faction":"Fixture","Cost":100,"CombatRank":1}`,
		`{"event":"ShipyardSwap","ShipID":1,"ShipType":"asp","StoreOldShip":"sidewinder","StoreShipID":2}`,
		`{"event":"JoinACrew","Captain":"Fixture Captain"}`,
		`{"event":"MissionCompleted","MissionID":9,"Faction":"Home","Reward":100,"FactionEffects":[{"Faction":"A","Reputation":"+","Influence":[{"SystemAddress":9007199254740993,"Influence":"+"}]}]}`,
	)
	want := derivedState(t, s)
	for _, table := range []string{"fleet_ship_events", "carrier_observations", "trade_ledger", "commander_operations", "field_tally"} {
		if len(want[table]) == 0 {
			t.Fatalf("the fixture derived no %s rows", table)
		}
	}
	version := slices.Index(migrations, nativeModulesMigration) + 1
	olderProfile := func(s *Store) {
		t.Helper()
		var ids []string
		for _, id := range NativeModules {
			ids = append(ids, "('"+id+"',0)")
		}
		for _, q := range []string{
			// The activation records of an older profile, all disabled.
			"CREATE TABLE IF NOT EXISTS builtin_modules(id TEXT PRIMARY KEY,enabled INTEGER NOT NULL)",
			"INSERT OR REPLACE INTO builtin_modules VALUES" + strings.Join(ids, ","),
			// What ingestion skipped while they were off: events never
			// normalised, and the two boundary events normalised for mining
			// only (their source row stays, their fleet and crew rows are
			// missing).
			"DELETE FROM operation_sources WHERE event_id NOT IN (SELECT event_id FROM journal_events WHERE type IN ('ShipyardSwap','JoinACrew'))",
			"DELETE FROM fleet_ship_events", "DELETE FROM fleet_ships", "DELETE FROM carrier_observations", "DELETE FROM carrier_owned", "DELETE FROM carrier_facts",
			"DELETE FROM trade_ledger", "DELETE FROM commander_operations", "DELETE FROM commander_current", "DELETE FROM field_tally",
			fmt.Sprintf("DELETE FROM schema_migrations WHERE version>=%d", version),
		} {
			if _, err := s.writer.Exec(q); err != nil {
				t.Fatal(q, err)
			}
		}
	}
	dir := s.dir
	olderProfile(s)
	s.Close()
	for round, setup := range []string{"upgrade", "repeated migration", "restored backup with disabled records"} {
		reopened, err := Open(dir)
		if err != nil {
			t.Fatal(setup, err)
		}
		if got := derivedState(t, reopened); !mapsEqual(got, want) {
			for table := range want {
				if !slices.Equal(got[table], want[table]) {
					t.Errorf("%s: %s differs:\n got %v\nwant %v", setup, table, got[table], want[table])
				}
			}
			t.FailNow()
		}
		var tables int
		if err = reopened.reader.QueryRow("SELECT count(*) FROM sqlite_master WHERE name='builtin_modules'").Scan(&tables); err != nil || tables != 0 {
			t.Fatalf("%s: activation records remain (%d, %v)", setup, tables, err)
		}
		for _, m := range reopened.BuiltinModules() {
			if !m.Enabled || m.Upstream == "" && (m.ID == "bgs" || m.ID == "bioscan" || m.ID == "itinerary" || m.ID == LandingPadModule) {
				t.Fatalf("%s: module metadata %+v", setup, m)
			}
			if err = reopened.SetBuiltinModule(m.ID, false); err == nil || !strings.Contains(err.Error(), "no host setting") {
				t.Fatalf("%s: %s could be switched off: %v", setup, m.ID, err)
			}
		}
		switch round {
		case 0:
			if _, err = reopened.writer.Exec(fmt.Sprintf("DELETE FROM schema_migrations WHERE version>=%d", version)); err != nil {
				t.Fatal(err)
			}
		case 1:
			// A backup from before the upgrade still carries the records;
			// the derived rows are already present.
			if _, err = reopened.writer.Exec("CREATE TABLE builtin_modules(id TEXT PRIMARY KEY,enabled INTEGER NOT NULL)"); err != nil {
				t.Fatal(err)
			}
			if _, err = reopened.writer.Exec("INSERT INTO builtin_modules VALUES('fleet',0),('economy',0),('bgs',0),('commander-operations',0)"); err != nil {
				t.Fatal(err)
			}
			if _, err = reopened.writer.Exec(fmt.Sprintf("DELETE FROM schema_migrations WHERE version>=%d", version)); err != nil {
				t.Fatal(err)
			}
		}
		reopened.Close()
	}
}

func mapsEqual(a, b map[string][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if !slices.Equal(v, b[k]) {
			return false
		}
	}
	return true
}
