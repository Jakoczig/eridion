package gamestate

import (
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/activitystate"
)

// 12 December (final round): Engineering › Engineers showed none. The
// startup EngineerProgress roster comes before LoadGame and is restored from
// the startup batch, which rejected the whole roster when any RankProgress
// was above 1; the game reports a percentage (14, 26). A sanitized roster
// shaped like the physical one: unlocked at several ranks, invited, known,
// and one progress value the model does not recognise.
const engineerRoster = `"event":"EngineerProgress","Engineers":[` +
	`{"Engineer":"Felicity Farseer","EngineerID":300100,"Progress":"Unlocked","RankProgress":0,"Rank":5},` +
	`{"Engineer":"Elvira Martuuk","EngineerID":300160,"Progress":"Unlocked","RankProgress":26,"Rank":2},` +
	`{"Engineer":"Lei Cheung","EngineerID":300120,"Progress":"Unlocked","RankProgress":14,"Rank":4},` +
	`{"Engineer":"Ram Tah","EngineerID":300110,"Progress":"Invited"},` +
	`{"Engineer":"Liz Ryder","EngineerID":300080,"Progress":"Known"},` +
	`{"Engineer":"Hero Ferrari","EngineerID":400003,"Progress":"Barred"}]`

func engineerByID(v []activitystate.EngineerProgressView, id string) (activitystate.EngineerProgressView, bool) {
	for _, e := range v {
		if e.ID == id {
			return e, true
		}
	}
	return activitystate.EngineerProgressView{}, false
}

func TestEngineerRosterSurvivesStartupRestartAndLiveUpdate(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	stamp := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }
	for _, line := range []string{
		`{"timestamp":"` + stamp(-time.Minute) + `","event":"Fileheader","part":1,"gameversion":"4.5.0.0"}`,
		`{"timestamp":"` + stamp(-time.Minute) + `","event":"Commander","FID":"SYNTHETIC-A","Name":"Fixture"}`,
		`{"timestamp":"` + stamp(-time.Minute) + `",` + engineerRoster + `}`,
		`{"timestamp":"` + stamp(-59*time.Second) + `","event":"LoadGame","FID":"SYNTHETIC-A","Commander":"Fixture","Ship":"explorer_nx","ShipID":8}`,
		`{"timestamp":"` + stamp(-58*time.Second) + `","event":"Location","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`,
	} {
		appendEvent(t, dir, line)
	}
	check := func(s *Service, when string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		var c activitystate.CommanderView
		for {
			c = s.Workspace().Activity.Commander
			if len(c.Engineers) == 6 || time.Now().After(deadline) {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if len(c.Engineers) != 6 || !c.EngineersReported {
			t.Fatalf("%s: %d engineers, reported %v", when, len(c.Engineers), c.EngineersReported)
		}
		e, _ := engineerByID(c.Engineers, "300160")
		if e.Progress != "Unlocked" || e.Rank == nil || *e.Rank != 2 || e.RankProgress == nil || *e.RankProgress != 26 {
			t.Fatalf("%s: Elvira Martuuk %+v", when, e)
		}
		if e, _ := engineerByID(c.Engineers, "300110"); e.Progress != "Invited" {
			t.Fatalf("%s: Ram Tah %+v", when, e)
		}
		if e, ok := engineerByID(c.Engineers, "400003"); !ok || e.Progress != "" {
			t.Fatalf("%s: an unrecognised progress must stay unreported, not invented: %+v", when, e)
		}
	}
	s, stop := durableService(t, profile, dir)
	waitState(t, s, func(v Summary) bool { return !v.ImportInProgress })
	check(s, "first start")
	stop()

	s, stop = durableService(t, profile, dir)
	defer stop()
	waitState(t, s, func(v Summary) bool { return !v.ImportInProgress })
	check(s, "after restart")

	// A live rank-up names one engineer; the rest of the roster stays.
	appendEvent(t, dir, `{"timestamp":"`+stamp(0)+`","event":"EngineerProgress","Engineer":"Elvira Martuuk","EngineerID":300160,"Rank":3}`)
	deadline := time.Now().Add(5 * time.Second)
	for {
		c := s.Workspace().Activity.Commander
		if e, _ := engineerByID(c.Engineers, "300160"); e.Rank != nil && *e.Rank == 3 {
			if len(c.Engineers) != 6 || e.Progress != "Unlocked" {
				t.Fatalf("live update: %+v", c.Engineers)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the live rank-up was not applied: %+v", c.Engineers)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
