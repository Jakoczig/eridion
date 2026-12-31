package history

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"github.com/Jakoczig/eridion/go/internal/journal"
)

// routeFeed appends live journal events for a synthetic commander.
type routeFeed struct {
	t  *testing.T
	s  *Store
	cp journal.Checkpoint
	id string
}

func newRouteFeed(t *testing.T, s *Store, source string) *routeFeed {
	src := journal.Source{ID: source, Identity: "synthetic-" + source}
	cp, err := s.Resume(src)
	if err != nil {
		t.Fatal(err)
	}
	return &routeFeed{t: t, s: s, cp: cp, id: source}
}

func (f *routeFeed) add(raw string) {
	f.t.Helper()
	if !strings.Contains(raw, `"timestamp"`) {
		raw = raw[:len(raw)-1] + `,"timestamp":"` + time.Now().UTC().Format(time.RFC3339Nano) + `"}`
	}
	ev, err := journal.ParseLine([]byte(raw), journal.SourcePosition{FileID: f.id, Sequence: f.cp.Sequence + 1, Offset: f.cp.Offset, Length: 100})
	if err != nil {
		f.t.Fatal(err)
	}
	f.cp.Offset += 100
	f.cp.Sequence++
	if err = f.s.Commit(context.Background(), f.cp, []journal.Record{{Event: ev, Phase: journal.Live}}, nil); err != nil {
		f.t.Fatal(err)
	}
}

// TestG3MRouteMigrationPreservesProgress: a schema-8 database with an
// imported itinerary (cursor 1, frozen off_route state) migrates to typed
// stops without losing progress or history, gains a stable route ID, and no
// longer freezes on the old off_route state.
func TestG3MRouteMigrationPreservesProgress(t *testing.T) {
	dir := t.TempDir()
	full := migrations
	migrations = full[:8]
	s, err := Open(dir)
	if err != nil {
		migrations = full
		t.Fatal(err)
	}
	f := newRouteFeed(t, s, "migrate")
	f.add(`{"event":"LoadGame","FID":"SYNTHETIC-A","Commander":"A"}`)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO itineraries(id,commander_fid,name,source_hash,created_at,next_hop,state,active,last_event,origin) VALUES(5,'SYNTHETIC-A','Legacy','` + strings.Repeat("a", 64) + `','2026-01-01T00:00:00Z',1,'off_route',1,0,'journal arrival')`,
		`INSERT INTO itinerary_waypoints VALUES(5,0,'Alpha','9007199254740993',1,0,'[1,2,3]')`,
		`INSERT INTO itinerary_waypoints VALUES(5,1,'Beta','',0,1,'')`,
		`INSERT INTO itinerary_edits(itinerary_id,next_hop,origin,at) VALUES(5,1,'journal arrival','2026-01-01T00:05:00Z')`,
	} {
		if _, err = s.writer.ExecContext(ctx, q); err != nil {
			migrations = full
			t.Fatal(err)
		}
	}
	s.Close()
	migrations = full
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Stats().Schema != schemaVersion {
		t.Fatal("not migrated")
	}
	p, err := s.Itinerary("SYNTHETIC-A", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.RouteID) != 32 || p.Kind != "imported" || p.Lifecycle != LifecycleInProgress || p.Next != 1 || p.Completed != 1 || len(p.Stops) != 2 {
		t.Fatalf("progress lost: %+v", p)
	}
	if st := p.Stops[0]; st.StopID != "s0001" || st.Completion != "migrated_cursor" || st.CompletedAt != "2026-01-01T00:05:00Z" || st.Address != "9007199254740993" || st.Coordinates == nil || !st.Neutron {
		t.Fatalf("stop not migrated faithfully: %+v", st)
	}
	var edits int
	s.reader.QueryRow("SELECT count(*) FROM itinerary_edits WHERE itinerary_id=5").Scan(&edits)
	if edits != 1 {
		t.Fatal("edit history lost")
	}
	// The old off_route freeze no longer stops progress.
	f = newRouteFeed(t, s, "after")
	f.add(`{"event":"LoadGame","FID":"SYNTHETIC-A","Commander":"A"}`)
	f.add(`{"event":"FSDJump","StarSystem":"Beta","SystemAddress":42}`)
	if p, _ = s.Itinerary("SYNTHETIC-A", ""); p.Next != 2 || p.Lifecycle != LifecycleCompleted || !p.Active {
		t.Fatalf("frozen or not completed: %+v", p)
	}
}

// TestG3MRepeatedVisitsObjectivesAndLifecycle: A → B → A with two organisms
// on one body and a body scan; travel advances only on matching arrivals,
// objectives only on matching evidence, selecting/copying nothing; a
// completed route stays visible until ended; another commander's events and
// a restart neither advance nor lose it.
func TestG3MRepeatedVisitsObjectivesAndLifecycle(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	f := newRouteFeed(t, s, "objectives")
	f.add(`{"event":"LoadGame","FID":"SYNTHETIC-A","Commander":"A"}`)
	f.add(`{"event":"Location","StarSystem":"Home","SystemAddress":1}`)
	var sym string
	for _, name := range []string{"Bacterium Aurasus"} {
		for _, c := range []string{"$Codex_Ent_Bacterial_02_Name;", "$Codex_Ent_Bacterial_01_Name;", "$Codex_Ent_Bacterial_03_Name;"} {
			if fieldops.SpeciesName(c) == name {
				sym = c
			}
		}
	}
	if sym == "" {
		t.Skip("species symbol not in pinned pack")
	}
	stops := []fieldops.Stop{
		{Kind: fieldops.StopTravel, System: "Home", Address: "1"},
		{Kind: fieldops.StopTravel, System: "Alpha", Address: "11"},
		{Kind: fieldops.StopBiology, System: "Alpha", Address: "11", Body: "Alpha 1", BodyID: "4", Objective: fieldops.Objective{Species: "Bacterium Aurasus"}},
		{Kind: fieldops.StopBiology, System: "Alpha", Address: "11", Body: "Alpha 1", BodyID: "4", Objective: fieldops.Objective{Species: "Stratum Tectonicas"}},
		{Kind: fieldops.StopBody, System: "Alpha", Address: "11", Body: "Alpha 2"},
		{Kind: fieldops.StopTravel, System: "Beta", Address: "22"},
		{Kind: fieldops.StopTravel, System: "Alpha", Address: "11"},
	}
	p, err := s.SavePlannedRoute("SYNTHETIC-A", "Exobiology · Home", "exobiology", stops, []byte(`{"family":"exobiology"}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Next != 1 || !p.Stops[0].Completed || p.Source != "spansh_planner" || p.Revision < 1 {
		t.Fatalf("start not completed from last location: %+v", p)
	}
	rev := p.Revision
	f.add(`{"event":"FSDTarget","Name":"Alpha","SystemAddress":11}`)
	f.add(`{"event":"FSDJump","StarSystem":"Alpha","SystemAddress":11}`)
	f.add(`{"event":"ScanOrganic","ScanType":"Sample","SystemAddress":11,"Body":4,"Species":"` + sym + `"}`)
	if p, _ = s.Itinerary("SYNTHETIC-A", ""); p.Completed != 2 || p.Next != 2 || p.Revision <= rev {
		t.Fatalf("arrival/sample: %+v", p)
	}
	// Another commander analysing the same organism never touches A's route.
	g := newRouteFeed(t, s, "other")
	g.add(`{"event":"LoadGame","FID":"SYNTHETIC-B","Commander":"B"}`)
	g.add(`{"event":"ScanOrganic","ScanType":"Analyse","SystemAddress":11,"Body":4,"Species":"` + sym + `"}`)
	if p, _ = s.Itinerary("SYNTHETIC-A", ""); p.Completed != 2 {
		t.Fatal("another commander's evidence crossed accounts")
	}
	f.add(`{"event":"ScanOrganic","ScanType":"Analyse","SystemAddress":11,"Body":4,"Species":"` + sym + `"}`)
	f.add(`{"event":"Scan","ScanType":"Detailed","StarSystem":"Alpha","SystemAddress":11,"BodyName":"Alpha 2","BodyID":5}`)
	if p, _ = s.Itinerary("SYNTHETIC-A", ""); !p.Stops[2].Completed || p.Stops[3].Completed || !p.Stops[4].Completed || p.Next != 3 {
		t.Fatalf("objectives: %+v", p.Stops)
	}
	// The outstanding organism does not block travel to Beta and back to Alpha.
	f.add(`{"event":"FSDJump","StarSystem":"Beta","SystemAddress":22}`)
	f.add(`{"event":"FSDJump","StarSystem":"Alpha","SystemAddress":11}`)
	if p, _ = s.Itinerary("SYNTHETIC-A", ""); !p.Stops[5].Completed || !p.Stops[6].Completed || p.Lifecycle != LifecycleInProgress {
		t.Fatalf("travel blocked by an objective: %+v", p)
	}
	// Manual completion of the remaining organism completes the route; it
	// stays visible (active, completed) after a restart until ended.
	if _, err = s.CompleteStop("SYNTHETIC-A", p.RouteID, p.Stops[3].StopID, true, false); err == nil {
		t.Fatal("manual completion without confirmation")
	}
	if p, err = s.CompleteStop("SYNTHETIC-A", p.RouteID, p.Stops[3].StopID, true, true); err != nil || p.Lifecycle != LifecycleCompleted || !p.Active || p.Stops[3].Completion != "manual" {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err = s.CompleteStop("SYNTHETIC-B", p.RouteID, p.Stops[3].StopID, false, true); err == nil {
		t.Fatal("another commander edited the route")
	}
	s.Close()
	if s, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if p, err = s.Itinerary("SYNTHETIC-A", ""); err != nil || p.Lifecycle != LifecycleCompleted || p.Completed != 7 {
		t.Fatalf("restart: %+v %v", p, err)
	}
	if p, err = s.SetRouteLifecycle("SYNTHETIC-A", p.RouteID, "end"); err != nil || p.Active || p.Lifecycle != LifecycleEnded || p.Completed != 7 {
		t.Fatalf("end: %+v %v", p, err)
	}
	if _, err = s.Itinerary("SYNTHETIC-A", ""); err == nil {
		t.Fatal("an ended route is still active")
	}
}

// Malformed historical stop data is tolerated (objective/coordinates ignored),
// never crashes reading, and is never invented.
func TestG3MMalformedStoredStopData(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	f := newRouteFeed(t, s, "malformed")
	f.add(`{"event":"LoadGame","FID":"SYNTHETIC-A","Commander":"A"}`)
	p, err := s.ImportItinerary("SYNTHETIC-A", "CSV", []byte("system\nAlpha\nBeta\nAlpha\n"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.writer.Exec("UPDATE itinerary_stops SET objective_json='{not json',coordinates='[1,\"x\"]' WHERE itinerary_id=? AND ordinal=1", p.ID); err != nil {
		t.Fatal(err)
	}
	if p, err = s.Itinerary("SYNTHETIC-A", p.ID); err != nil || len(p.Stops) != 3 || p.Stops[1].Objective.Species != "" || p.Stops[1].Coordinates != nil && p.Stops[1].Coordinates[1] != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	if p.Stops[0].System != "Alpha" || p.Stops[2].System != "Alpha" || p.Stops[2].StopID == p.Stops[0].StopID {
		t.Fatal("repeated system lost its own stop identity")
	}
}
