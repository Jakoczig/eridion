package history

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/fieldops"
)

func plannedStops(names ...string) []fieldops.Stop {
	out := []fieldops.Stop{}
	for i, n := range names {
		out = append(out, fieldops.Stop{Kind: "travel", System: n, Address: string(rune('1'+i)) + "00"})
	}
	return out
}

var fixtureCommander = []string{
	`{"timestamp":"2026-12-06T08:00:00Z","event":"Fileheader","part":1}`,
	`{"timestamp":"2026-12-06T08:00:01Z","event":"LoadGame","FID":"F1","Commander":"Fixture"}`,
}

// arrive records live arrivals, each in a journal of its own.
func arrive(t *testing.T, s *Store, source string, systems ...string) {
	t.Helper()
	at := time.Now().UTC().Format(time.RFC3339)
	lines := []string{
		`{"timestamp":"` + at + `","event":"Fileheader","part":1}`,
		`{"timestamp":"` + at + `","event":"LoadGame","FID":"F1","Commander":"Fixture"}`,
	}
	for _, name := range systems {
		lines = append(lines, `{"timestamp":"`+at+`","event":"FSDJump","StarSystem":"`+name+`","SystemAddress":`+string(name[0]-'A'+'1')+`00,"StarPos":[0,0,0]}`)
	}
	commitChronologySource(t, s, source, lines)
}

func reopen(t *testing.T, s *Store, dir string) *Store {
	t.Helper()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// surveyStops is a route whose body objective can be done before the first
// arrival: its completion is not a prefix of the stop list.
func surveyStops() []fieldops.Stop {
	stops := plannedStops("A", "B", "C")
	body := fieldops.Stop{Kind: fieldops.StopBody, System: "B", Address: "200", Body: "B 1", BodyID: "5"}
	return []fieldops.Stop{stops[0], stops[1], body, stops[2]}
}

func evidence(p Itinerary) string {
	b, _ := json.Marshal(p.Stops)
	return string(b)
}

// Physical finding of 11 December: a saved itinerary imported again was
// active but stayed suspended, so it offered no next stop and froze. Import
// now activates it, across restarts, and keeps every completion as it was.
func TestSavedPlanIsReactivatedWithItsProgress(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	commitChronologySource(t, s, "c", fixtureCommander)
	first, err := s.SavePlannedRoute("F1", "earlier plan", "riches", surveyStops(), nil)
	if err != nil {
		t.Fatal(err)
	}
	// The body is done although both travel stops are open.
	if first, err = s.CompleteStop("F1", first.ID, first.Stops[2].StopID, true, true); err != nil || first.Next != 0 {
		t.Fatalf("next %d (%v)", first.Next, err)
	}
	if _, err = s.SavePlannedRoute("F1", "another plan", "neutron", plannedStops("X", "Y"), nil); err != nil {
		t.Fatal(err)
	}
	s = reopen(t, s, dir)
	saved, err := s.Itinerary("F1", first.ID)
	if err != nil || saved.Active || saved.Lifecycle != LifecycleSuspended {
		t.Fatalf("saved plan: active=%v %s (%v)", saved.Active, saved.Lifecycle, err)
	}
	if _, err = s.SetRouteLifecycleIfRevision("F1", saved.ID, "activate", saved.Revision-1); err == nil {
		t.Fatal("an outdated review activated the plan")
	}
	p, err := s.SetRouteLifecycleIfRevision("F1", saved.ID, "activate", saved.Revision)
	if err != nil || !p.Active || p.Lifecycle != LifecycleInProgress {
		t.Fatalf("imported again: active=%v %s (%v)", p.Active, p.Lifecycle, err)
	}
	if evidence(p) != evidence(first) {
		t.Fatalf("completion evidence changed:\n%s\n%s", evidence(first), evidence(p))
	}
	s = reopen(t, s, dir)
	if stop, err := s.NextControlRouteStop("F1"); err != nil || stop.Name != "A" || stop.RouteID != first.RouteID {
		t.Fatalf("next stop for the game action: %+v (%v)", stop, err)
	}
	for i, want := range []string{"B", "C"} {
		arrive(t, s, "arrival "+want, string(rune('A'+i)))
		if stop, err := s.NextControlRouteStop("F1"); err != nil || stop.Name != want {
			t.Fatalf("after arriving: %+v, want %s (%v)", stop, want, err)
		}
	}
	if p, err = s.Itinerary("F1", ""); err != nil || p.Completed != 3 || p.Lifecycle != LifecycleInProgress {
		t.Fatalf("%d complete, %s (%v)", p.Completed, p.Lifecycle, err)
	}
}

// Profiles written by earlier builds can hold an active route that is still
// suspended (or ended). Opening them repairs the route once, keeps its
// completion evidence and applies the arrivals recorded while it was frozen.
func TestActiveButSuspendedRouteIsRepairedOnOpen(t *testing.T) {
	for _, lifecycle := range []string{LifecycleSuspended, LifecycleEnded} {
		t.Run(lifecycle, func(t *testing.T) {
			dir := t.TempDir()
			s, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { s.Close() }()
			commitChronologySource(t, s, "c", fixtureCommander)
			idle, err := s.SavePlannedRoute("F1", "suspended plan", "neutron", plannedStops("A", "B"), nil)
			if err != nil {
				t.Fatal(err)
			}
			route, err := s.SavePlannedRoute("F1", "frozen plan", "riches", surveyStops(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if route, err = s.CompleteStop("F1", route.ID, route.Stops[2].StopID, true, true); err != nil {
				t.Fatal(err)
			}
			if _, err = s.writer.Exec("UPDATE itineraries SET lifecycle=? WHERE id=?", lifecycle, route.ID); err != nil {
				t.Fatal(err)
			}
			if _, err = s.NextControlRouteStop("F1"); err == nil {
				t.Fatal("the fixture does not reproduce the frozen route")
			}
			arrive(t, s, "while frozen", "A")
			journal := func() (n int, hashes string) {
				if err := s.reader.QueryRow("SELECT count(*),group_concat(line_hash||raw_relevant_json) FROM journal_events").Scan(&n, &hashes); err != nil {
					t.Fatal(err)
				}
				return
			}
			count, hashes := journal()

			s = reopen(t, s, dir)
			p, err := s.Itinerary("F1", "")
			if err != nil || p.ID != route.ID || p.Lifecycle != LifecycleInProgress {
				t.Fatalf("repaired: %s %s (%v)", p.Name, p.Lifecycle, err)
			}
			if !p.Stops[0].Completed || p.Stops[1].Completed || p.Stops[2].CompletedAt != route.Stops[2].CompletedAt || p.Stops[2].Completion != "manual" {
				t.Fatalf("stops after the repair: %s", evidence(p))
			}
			if stop, err := s.NextControlRouteStop("F1"); err != nil || stop.Name != "B" {
				t.Fatalf("next stop: %+v (%v)", stop, err)
			}
			if n, h := journal(); n != count || h != hashes {
				t.Fatal("the repair changed journal records")
			}
			if other, err := s.Itinerary("F1", idle.ID); err != nil || other.Active || other.Lifecycle != LifecycleSuspended || other.Completed != 0 {
				t.Fatalf("the suspended plan changed: %+v (%v)", other, err)
			}
			s = reopen(t, s, dir)
			if again, err := s.Itinerary("F1", ""); err != nil || again.Revision != p.Revision {
				t.Fatalf("repaired twice: revision %d, then %d (%v)", p.Revision, again.Revision, err)
			}
			arrive(t, s, "live", "B")
			if stop, err := s.NextControlRouteStop("F1"); err != nil || stop.Name != "C" {
				t.Fatalf("after arriving: %+v (%v)", stop, err)
			}
		})
	}
}

// A calculation travelled to its end is imported as a new itinerary, once.
func TestFinishedCalculationIsImportedAsANewItinerary(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	commitChronologySource(t, s, "c", []string{
		`{"timestamp":"2026-12-06T08:00:00Z","event":"Fileheader","part":1}`,
		`{"timestamp":"2026-12-06T08:00:01Z","event":"LoadGame","FID":"F1","Commander":"Fixture"}`,
	})
	job := PlannerJob{ID: "0123456789abcdef0123456789abcdef", Family: "neutron", Hash: "h", Input: json.RawMessage(`{"origin":"A"}`)}
	if err = s.BeginPlannerJob("F1", 1, job, time.Now()); err != nil {
		t.Fatal(err)
	}
	job.State = "completed"
	job.Result, _ = json.Marshal(plannedStops("A", "B"))
	if err = s.FinishPlannerStep("F1", job, time.Now()); err != nil {
		t.Fatal(err)
	}
	first, err := s.ActivatePlannerRoute("F1", job.ID, "plan")
	if err != nil {
		t.Fatal(err)
	}
	for _, stop := range first.Stops {
		if _, err = s.CompleteStop("F1", first.ID, stop.StopID, true, true); err != nil {
			t.Fatal(err)
		}
	}
	var ids []string
	for range 2 {
		next, err := s.ActivatePlannerRoute("F1", job.ID, "plan")
		if err != nil || next.ID == first.ID || !next.Active || next.Completed != 0 {
			t.Fatalf("%+v (%v)", next, err)
		}
		ids = append(ids, next.ID)
	}
	if ids[0] != ids[1] {
		t.Fatalf("a double click made two itineraries: %v", ids)
	}
}

// A completed calculation imported in an earlier session stays importable:
// it makes the same itinerary active again, with its progress, and never a
// second copy.
func TestImportedCalculationCanBeFollowedAgain(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	commitChronologySource(t, s, "c", []string{
		`{"timestamp":"2026-12-06T08:00:00Z","event":"Fileheader","part":1}`,
		`{"timestamp":"2026-12-06T08:00:01Z","event":"LoadGame","FID":"F1","Commander":"Fixture"}`,
	})
	job := PlannerJob{ID: "0123456789abcdef0123456789abcdef", Family: "neutron", Hash: "h", Input: json.RawMessage(`{"origin":"A"}`)}
	if err = s.BeginPlannerJob("F1", 1, job, time.Now()); err != nil {
		t.Fatal(err)
	}
	job.State = "completed"
	job.Result, _ = json.Marshal(plannedStops("A", "B", "C"))
	if err = s.FinishPlannerStep("F1", job, time.Now()); err != nil {
		t.Fatal(err)
	}
	imported, err := s.ActivatePlannerRoute("F1", job.ID, "plan")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CompleteStop("F1", imported.ID, imported.Stops[0].StopID, true, true); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SavePlannedRoute("F1", "another plan", "neutron", plannedStops("X", "Y"), nil); err != nil {
		t.Fatal(err)
	}
	for range 2 { // a double click
		again, err := s.ActivatePlannerRoute("F1", job.ID, "plan")
		if err != nil || again.ID != imported.ID || !again.Active || again.Lifecycle != LifecycleInProgress || again.Completed != 1 {
			t.Fatalf("followed again: %+v (%v)", again, err)
		}
	}
	if all, err := s.Itineraries("F1"); err != nil || len(all) != 2 {
		t.Fatalf("%d itineraries (%v)", len(all), err)
	}
}
