package history

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Synthetic records in the shape of the community journal schemas
// (docs/api-reference/journal, 10 December 2026). They are not game output.
var update45Session = []string{
	`{"timestamp":"2026-12-10T08:00:00Z","event":"Fileheader","part":1,"gameversion":"4.5.0.0"}`,
	`{"timestamp":"2026-12-10T08:00:01Z","event":"LoadGame","FID":"F9999001","Commander":"Fixture","Ship":"mediumsmuggler01","ShipID":21}`,
	`{"timestamp":"2026-12-10T08:00:02Z","event":"Loadout","Ship":"mediumsmuggler01","ShipID":21,"ShipName":"","ShipIdent":"","NewField45":{"a":[1]},"Modules":[{"Slot":"TinyHardpoint1","Item":"hpt_scanjammer","On":true,"Priority":0,"Health":1.0}]}`,
	`{"timestamp":"2026-12-10T08:00:03Z","event":"FSDJump","StarSystem":"Workload 1","SystemAddress":2000001,"StarPos":[1,0,0],"SystemGovernment":"$government_Anarchy;","SystemSecurity":"$GALAXY_MAP_SECURITY_high_criminal;"}`,
	`{"timestamp":"2026-12-10T08:00:04Z","event":"SomethingNewIn45","Payload":{"deep":[{"x":1}]}}`,
	`{"timestamp":"2026-12-10T08:01:00Z","event":"CommitCrime","CrimeType":"assault","Victim":"Fixture Victim","Jurisdictions":[{"Type":"Faction","Name":"Fixture Syndicate","FactionID":1001,"Bounty":1000,"Fine":0,"Confirmed":false,"Hostile":true},{"Type":"Power","Name":"Fixture Power","PowerID":2002,"Bounty":500,"Confirmed":false,"Hostile":false,"Extra":1}]}`,
	`{"timestamp":"2026-12-10T08:02:00Z","event":"CrimeConfirm","Jurisdictions":[{"Type":"Faction","Name":"Fixture Syndicate","FactionID":1001,"ConfirmedBounty":1000,"ConfirmedFine":0}]}`,
	`{"timestamp":"2026-12-10T08:03:00Z","event":"CommitCrime","CrimeType":"murder","Jurisdictions":[{"Type":"Faction","Name":"$faction_PilotsFederation;","FactionID":3003,"Bounty":90000,"Confirmed":true,"Hostile":true},{"Type":"Faction","Name":"Unclear","FactionID":4004,"Bounty":5}]}`,
	`{"timestamp":"2026-12-10T08:04:00Z","event":"CrimeBountyPayoff","WasGlobalPayoff":0,"Jurisdictions":[{"Type":"Faction","Name":"Fixture Syndicate","FactionID":1001,"CrimeTier":2,"Bounty":1000,"Fine":0}]}`,
}

var pre45Session = []string{
	`{"timestamp":"2026-11-20T08:00:00Z","event":"Fileheader","part":1,"gameversion":"4.4.2.1"}`,
	`{"timestamp":"2026-11-20T08:00:01Z","event":"LoadGame","FID":"F9999001","Commander":"Fixture","Ship":"vulture","ShipID":4}`,
	`{"timestamp":"2026-11-20T08:00:02Z","event":"Loadout","Ship":"vulture","ShipID":4,"ShipName":"Hunter","Modules":[{"Slot":"TinyHardpoint1","Item":"hpt_crimescanner_size0_class5","On":true,"Priority":0,"Health":1.0,"Value":1097095}]}`,
	`{"timestamp":"2026-11-20T08:00:03Z","event":"FSDJump","StarSystem":"Old Lair","SystemAddress":77,"StarPos":[4,4,4],"SystemGovernment":"$government_Anarchy;","SystemSecurity":"$GAlAXY_MAP_INFO_state_anarchy;","SystemSecurity_Localised":"Anarchy"}`,
	`{"timestamp":"2026-11-20T08:00:04Z","event":"CommitCrime","CrimeType":"assault","Faction":"Old Faction","Victim":"Old Victim","Bounty":400}`,
	`{"timestamp":"2026-11-20T08:00:05Z","event":"Bounty","Rewards":[{"Faction":"Old Faction","Reward":5000}],"Target":"viper","TotalReward":5000,"VictimFaction":"Pirates"}`,
	`{"timestamp":"2026-11-20T08:00:06Z","event":"RedeemVoucher","Type":"bounty","Amount":5000,"Factions":[{"Faction":"Old Faction","Amount":5000}]}`,
	`{"timestamp":"2026-11-20T08:00:07Z","event":"PayBounties","Amount":500,"Faction":"Old Faction","ShipID":4,"BrokerPercentage":25.0}`,
	`{"timestamp":"2026-11-20T08:00:08Z","event":"NavRoute","Route":[{"StarSystem":"Old Lair","SystemAddress":77,"StarPos":[4,4,4],"StarClass":"K"}]}`,
}

// Update 4.5, item 10: a profile with 45,000+ earlier events, a Kill Warrant
// Scanner loadout, Anarchy records and bounty history takes the backed-up
// migrations and then 4.5 records, with the old history untouched.
func TestUpdate45ExistingLargeProfile(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	lines := largeExplorationJournal(45200)
	for start := 2; start < len(lines); start += 250 {
		commitChronologySource(t, s, fmt.Sprintf("large-%03d", start/250), append([]string{lines[0], lines[1]}, lines[start:min(start+250, len(lines))]...))
	}
	commitChronologySource(t, s, "pre45", pre45Session)
	digestOld := func() (string, int) {
		t.Helper()
		h, n := sha256.New(), 0
		for _, q := range []string{
			"SELECT event_id||type||coalesce(event_utc,'')||coalesce(system_address,'')||raw_relevant_json FROM journal_events WHERE event_utc<'2026-12-09' ORDER BY event_id",
			"SELECT loadout_id||slot||module_symbol FROM ship_module_snapshots WHERE module_symbol LIKE '%crimescanner%' ORDER BY loadout_id,slot",
			"SELECT source_event_id||commander_fid||raw_json FROM transactions WHERE observed_at<'2026-12-09' ORDER BY id",
		} {
			rows, err := s.reader.Query(q)
			if err != nil {
				t.Fatalf("%s: %v", q, err)
			}
			for rows.Next() {
				var line string
				if err := rows.Scan(&line); err != nil {
					t.Fatal(err)
				}
				h.Write([]byte(line))
				n++
			}
			rows.Close()
		}
		return fmt.Sprintf("%x", h.Sum(nil)), n
	}
	before, counted := digestOld()
	if counted < 45000 {
		t.Fatalf("only %d records", counted)
	}
	// The G4H schema: the profile upgrades through every later migration.
	last := 0
	for i, m := range migrations {
		if strings.Contains(m, "body_commander_time") {
			last = i + 1
		}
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
	started := time.Now()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	opened := time.Since(started)
	backups, _ := filepath.Glob(filepath.Join(dir, "backups", "pre-migration-v*.sqlite"))
	if len(backups) == 0 {
		t.Fatal("the upgrade made no backup")
	}
	if _, err := verifyBackup(backups[0]); err != nil {
		t.Fatal(err)
	}
	commitChronologySource(t, s, "update45", update45Session)
	// Another commander's 4.5 crimes.
	other := append([]string(nil), update45Session...)
	other[1] = strings.Replace(other[1], "F9999001", "F9999002", 1)
	for i := range other {
		other[i] = strings.ReplaceAll(other[i], "Fixture Syndicate", "Other Syndicate")
	}
	commitChronologySource(t, s, "update45-other", other)
	if after, n := digestOld(); after != before || n != counted {
		t.Fatalf("earlier history changed: %d -> %d records", counted, n)
	}
	ctx := context.Background()
	started = time.Now()
	records, err := s.CrimeRecords(ctx, "F9999001", 6)
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(started); took > 2*time.Second {
		t.Fatalf("crime records took %s", took)
	}
	t.Logf("%d earlier records, upgrade and open %s, %d crime records", counted, opened.Round(time.Millisecond), len(records))
	show := []string{}
	for _, r := range records {
		amount := func(v *int64) string {
			if v == nil {
				return "-"
			}
			return fmt.Sprint(*v)
		}
		show = append(show, strings.Join([]string{r.Status, r.Jurisdiction, r.Name, amount(r.Bounty), amount(r.Fine), amount(r.Tier)}, "/"))
	}
	// Newest first. The paid jurisdiction keeps only its payment; a record
	// without Confirmed is not given either meaning; the pre-4.5 bounty is
	// not a current liability; an unreported fine stays unknown.
	want := []string{
		"paid/faction/Fixture Syndicate/1000/0/2",
		"confirmed/faction/Pilots' Federation/90000/-/-",
		"unconfirmed/power/Fixture Power/500/-/-",
	}
	if strings.Join(show, "\n") != strings.Join(want, "\n") {
		t.Fatalf("crime records:\n%s\nwant:\n%s", strings.Join(show, "\n"), strings.Join(want, "\n"))
	}
	// Before the payment, the confirmation stands for the crime it covers.
	if _, err := s.writer.Exec("DELETE FROM journal_events WHERE commander_fid='F9999002' AND type='CrimeBountyPayoff'"); err != nil {
		t.Fatal(err)
	}
	theirs, err := s.CrimeRecords(ctx, "F9999002", 6)
	if err != nil {
		t.Fatal(err)
	}
	syndicate := []string{}
	for _, r := range theirs {
		if r.Name == "Fixture Syndicate" {
			t.Fatal("another commander's record leaked")
		}
		if r.Name == "Other Syndicate" {
			syndicate = append(syndicate, r.Status)
		}
	}
	if strings.Join(syndicate, ",") != "confirmed" {
		t.Fatalf("one confirmed crime is listed as %v", syndicate)
	}
	if none, err := s.CrimeRecords(ctx, "F9999003", 6); err != nil || len(none) != 0 {
		t.Fatalf("a commander without records got %v (%v)", none, err)
	}
	var unknown, fitted int
	if err := s.reader.QueryRow("SELECT count(*) FROM journal_events WHERE type='SomethingNewIn45' AND raw_relevant_json='{}'").Scan(&unknown); err != nil || unknown != 2 {
		t.Fatalf("unknown events %d (%v)", unknown, err)
	}
	if err := s.reader.QueryRow("SELECT count(*) FROM ship_module_snapshots WHERE module_symbol='hpt_crimescanner_size0_class5'").Scan(&fitted); err != nil || fitted != 1 {
		t.Fatalf("the recorded Kill Warrant Scanner is gone: %d (%v)", fitted, err)
	}
	inventory, err := s.ExplorationInventory(ctx, "F9999001")
	if err != nil || len(inventory) == 0 {
		t.Fatalf("exploration history: %d (%v)", len(inventory), err)
	}
}

// Only the exact service listing finds a Record Cleaner: neither the removed
// Interstellar Factors nor a criminal system stands in for it.
func TestUpdate45RecordCleanerNeedsItsOwnListing(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.writer.Exec("INSERT INTO systems(system_address,name,x,y,z) VALUES('10','Origin',0,0,0)"); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	station := func(market, name string, services map[string]bool) StationReference {
		return StationReference{Provider: "spansh", MarketID: market, SystemAddress: "11", SystemName: "Lair", Name: name, Coordinates: [3]float64{1, 0, 0}, Services: services, Fetched: now.Format(time.RFC3339), Expires: now.Add(time.Hour).Format(time.RFC3339)}
	}
	if err := s.SaveStations([]StationReference{station("1", "Plain", map[string]bool{"repair": true}), station("2", "Cleaner", map[string]bool{"record_cleaner": true})}); err != nil {
		t.Fatal(err)
	}
	found, err := s.Nearest(context.Background(), "10", "record_cleaner", 50, now)
	if err != nil || len(found) != 1 || found[0].Name != "Cleaner" {
		t.Fatalf("%v (%v)", found, err)
	}
	if _, err := s.Nearest(context.Background(), "10", "interstellar_factors", 50, now); err == nil {
		t.Fatal("the removed service is still searchable")
	}
}
