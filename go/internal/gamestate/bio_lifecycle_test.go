package gamestate

// G4G independent-audit regressions (AUD-01..AUD-05, H-01). Each case models
// an observed gameplay sequence rather than a one-second Status heartbeat.

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type bioHarness struct {
	t       *testing.T
	dir     string
	profile string
	s       *Service
	stop    func()
	// lastStatus is the game time of the last Status written by status().
	lastStatus time.Time
}

func startBioHarness(t *testing.T) *bioHarness {
	t.Helper()
	dir, profile := t.TempDir(), t.TempDir()
	bioJournal(t, dir, "Bacterium")
	h := &bioHarness{t: t, dir: dir, profile: profile}
	h.s, _, h.stop = recordingService(t, profile, dir)
	// Opening a fresh profile can take several seconds on a loaded Windows
	// runner; only startup gets the longer budget.
	waitStateWithin(t, h.s, 15*time.Second, func(v Summary) bool { return !v.ImportInProgress && v.EventsRead == 4 })
	h.event(`{"event":"Music","timestamp":%q,"MusicTrack":"NoTrack"}`)
	waitStateWithin(t, h.s, 15*time.Second, func(v Summary) bool { return v.EventsRead == 5 && v.SourceState == "live" })
	return h
}

func stampNow() string { return time.Now().UTC().Format(time.RFC3339Nano) }

// now is the time for an event that follows the last status().
// Windows advances the wall clock in timer ticks, so an event written
// right after status() can carry the identical instant. The tests mean
// "after that fix"; only an exactly equal stamp moves forward.
func (h *bioHarness) now() time.Time {
	at := time.Now().UTC()
	if at.Equal(h.lastStatus) {
		at = at.Add(time.Millisecond)
	}
	return at
}

func (h *bioHarness) event(format string, args ...any) {
	h.t.Helper()
	appendEvent(h.t, h.dir, fmt.Sprintf(format, append([]any{h.now().Format(time.RFC3339Nano)}, args...)...))
}

// status writes a surface Status at the given longitude on the given body.
func (h *bioHarness) status(body string, longitude float64, at time.Time) {
	h.t.Helper()
	h.lastStatus = at.UTC()
	h.rawStatus(fmt.Sprintf(`{"event":"Status","timestamp":%q,"Flags":2097152,"Flags2":1,"BodyName":%q,"Latitude":0,"Longitude":%g,"PlanetRadius":1000000,"Heading":90}`, at.UTC().Format(time.RFC3339Nano), body, longitude))
}

func (h *bioHarness) rawStatus(raw string) {
	h.t.Helper()
	if err := os.WriteFile(filepath.Join(h.dir, "Status.json"), []byte(raw), 0600); err != nil {
		h.t.Fatal(err)
	}
}

func (h *bioHarness) organic(scanType string) {
	h.t.Helper()
	h.event(`{"event":"ScanOrganic","timestamp":%q,"SystemAddress":9007199254740993,"Body":5,"ScanType":%q,"Genus":"$Codex_Ent_Bacterial_Genus_Name;","Species":"$Codex_Ent_Bacterial_06_Name;","Variant":"fixture-variant"}`, scanType)
}

func (h *bioHarness) wait(what string, check func(BioSurface) bool) BioSurface {
	h.t.Helper()
	deadline := time.After(4 * time.Second)
	for {
		view, _, changed := h.s.BioSurfaceSignal()
		if check(view) {
			return view
		}
		select {
		case <-changed:
		case <-deadline:
			h.t.Fatalf("%s not reached: %+v radar=%+v", what, view, view.Radar)
		}
	}
}

func points(v BioSurface) int {
	if v.Radar == nil {
		return -1
	}
	return len(v.Radar.Points)
}

func atLongitude(lon float64) func(BioSurface) bool {
	return func(v BioSurface) bool { return v.Radar != nil && v.Radar.Player.Longitude == lon }
}

// AUD-01: an unchanged Status stays current; the radar and exclusion data
// remain while the commander stands still.
func TestBioRadarPersistsWhileStationary(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	h.status("Fixture Bio 1", 0, time.Now())
	h.wait("radar", atLongitude(0))
	h.organic("Log")
	before := h.wait("log point", func(v BioSurface) bool { return points(v) == 1 })
	time.Sleep(3 * time.Second) // longer than the former two-second expiry
	view, deadline, _ := h.s.BioSurfaceSignal()
	if view.Radar == nil || points(view) != 1 || view.Spacing.RemainingM == nil || view.Revision != before.Revision || !deadline.IsZero() {
		t.Fatalf("stationary commander lost radar or exclusion: %+v deadline=%v", view, deadline)
	}
}

// AUD-02: an unmanned ship dismissal and a player-controlled hop between
// samples on the same body keep the active cycle. A Status without a
// surface position hides only the radar.
func TestBioCycleSurvivesShipDismissalAndHop(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	h.status("Fixture Bio 1", 0, time.Now())
	h.wait("radar", atLongitude(0))
	h.organic("Log")
	h.wait("log point", func(v BioSurface) bool { return points(v) == 1 })
	h.event(`{"event":"Liftoff","timestamp":%q,"PlayerControlled":false,"Taxi":false,"Multicrew":false,"StarSystem":"Fixture","SystemAddress":9007199254740993,"Body":"Fixture Bio 1","BodyID":5,"OnStation":false,"OnPlanet":true,"Latitude":0,"Longitude":0}`)
	h.status("Fixture Bio 1", 0.001, time.Now())
	h.wait("radar after dismissal", func(v BioSurface) bool { return atLongitude(0.001)(v) && points(v) == 1 })
	// Player hop: embark, lift off, telemetry gap, land 600 m away.
	h.event(`{"event":"Embark","timestamp":%q,"SRV":false,"Taxi":false,"Multicrew":false,"ID":1,"StarSystem":"Fixture","SystemAddress":9007199254740993,"Body":"Fixture Bio 1","BodyID":5,"OnStation":false,"OnPlanet":true}`)
	h.event(`{"event":"Liftoff","timestamp":%q,"PlayerControlled":true,"Taxi":false,"Multicrew":false,"StarSystem":"Fixture","SystemAddress":9007199254740993,"Body":"Fixture Bio 1","BodyID":5,"OnStation":false,"OnPlanet":true,"Latitude":0,"Longitude":0.001}`)
	h.rawStatus(fmt.Sprintf(`{"event":"Status","timestamp":%q,"Flags":16777216,"Flags2":0,"BodyName":"Fixture Bio 1"}`, stampNow()))
	gap := h.wait("telemetry gap", func(v BioSurface) bool { return v.Body == "5" && v.Radar == nil })
	if gap.Body != "5" {
		t.Fatal("body lost during gap")
	}
	h.event(`{"event":"Touchdown","timestamp":%q,"PlayerControlled":true,"Taxi":false,"Multicrew":false,"StarSystem":"Fixture","SystemAddress":9007199254740993,"Body":"Fixture Bio 1","BodyID":5,"OnStation":false,"OnPlanet":true,"Latitude":0,"Longitude":0.0344}`)
	h.event(`{"event":"Disembark","timestamp":%q,"SRV":false,"Taxi":false,"Multicrew":false,"ID":1,"StarSystem":"Fixture","SystemAddress":9007199254740993,"Body":"Fixture Bio 1","BodyID":5,"OnStation":false,"OnPlanet":true}`)
	h.status("Fixture Bio 1", 0.0344, time.Now())
	landed := h.wait("cycle after hop", func(v BioSurface) bool { return atLongitude(0.0344)(v) && points(v) == 1 })
	if landed.Spacing.DistanceM == nil || *landed.Spacing.DistanceM < 590 || *landed.Spacing.DistanceM > 610 {
		t.Fatalf("hop distance wrong: %+v", landed.Spacing)
	}
	h.organic("Sample")
	second := h.wait("second sample", func(v BioSurface) bool { return points(v) == 2 && v.Spacing.DistanceM != nil })
	if *second.Spacing.DistanceM != 0 || second.Cycle == gap.Cycle && points(gap) == 2 {
		t.Fatalf("second sample not attributed at current position: %+v", second.Spacing)
	}
}

// AUD-03: a sample without a recent Status rewrite uses the latest
// continuous surface fix. A surface gap before the sample leaves it unknown.
func TestBioSampleCorrelationUsesLatestContinuousFix(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	old := time.Now().Add(-20 * time.Second)
	h.status("Fixture Bio 1", 0.02, old)
	h.wait("old fix", atLongitude(0.02))
	h.organic("Log")
	got := h.wait("located log", func(v BioSurface) bool { return points(v) == 1 })
	if got.Radar.Points[0].Longitude != 0.02 {
		t.Fatalf("wrong attributed position: %+v", got.Radar.Points)
	}
	var notice string
	if err := h.query("SELECT evidence FROM bio_positions ORDER BY source_event DESC LIMIT 1", &notice); err != nil || notice == "" {
		t.Fatalf("notice missing: %v", err)
	}
	if notice != "Latest Status position before the sample with no movement reported in between, not an exact sample pin" {
		t.Fatalf("unexpected notice %q", notice)
	}

	// Evidence gap: off-surface Status, sample, then a fix 5 s after the sample.
	h.rawStatus(fmt.Sprintf(`{"event":"Status","timestamp":%q,"Flags":16777216,"BodyName":"Fixture Bio 1"}`, stampNow()))
	h.wait("gap", func(v BioSurface) bool { return v.Radar == nil && v.Body == "5" })
	h.organic("Log")
	cycle := h.wait("new cycle", func(v BioSurface) bool { return v.Cycle > got.Cycle && v.Radar == nil })
	h.status("Fixture Bio 1", 0.05, time.Now().Add(5*time.Second))
	late := h.wait("late fix", atLongitude(0.05))
	if points(late) != 0 || late.Cycle < cycle.Cycle {
		t.Fatalf("a moved commander received an invented sample position: %+v", late.Radar.Points)
	}
}

// AUD-04: restarting ERIDION during an active cycle restores the committed
// exclusion points from SQLite on the first surface Status.
func TestBioRestartRestoresActiveCycle(t *testing.T) {
	h := startBioHarness(t)
	h.status("Fixture Bio 1", 0, time.Now())
	h.wait("radar", atLongitude(0))
	h.organic("Log")
	h.wait("log", func(v BioSurface) bool { return points(v) == 1 })
	h.status("Fixture Bio 1", 0.01, time.Now())
	h.wait("moved", atLongitude(0.01))
	h.organic("Sample")
	h.wait("sample", func(v BioSurface) bool { return points(v) == 2 })
	h.stop()

	s, _, stop := recordingService(t, h.profile, h.dir)
	defer stop()
	waitState(t, s, func(v Summary) bool { return !v.ImportInProgress && v.SourceState == "live" })
	h.s = s
	// The game keeps running; no new Status has been written yet.
	restored := h.wait("restored from unchanged Status", func(v BioSurface) bool { return points(v) == 2 })
	if restored.Spacing.DistanceM == nil || restored.Species != "$Codex_Ent_Bacterial_06_Name;" {
		t.Fatalf("restart did not restore spacing: %+v", restored)
	}
}

// Game restart (LoadGame) or departure ends the cycle; the companion must
// not restore a cycle across it.
func TestBioDepartureAndCommanderChangeEndCycle(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	h.status("Fixture Bio 1", 0, time.Now())
	h.wait("radar", atLongitude(0))
	h.organic("Log")
	h.wait("log", func(v BioSurface) bool { return points(v) == 1 })
	h.event(`{"event":"LeaveBody","timestamp":%q,"StarSystem":"Fixture","SystemAddress":9007199254740993,"Body":"Fixture Bio 1","BodyID":5}`)
	h.wait("departure clears", func(v BioSurface) bool { return v.Body == "" })
	read := h.s.Snapshot().EventsRead
	h.event(`{"event":"ApproachBody","timestamp":%q,"StarSystem":"Fixture","SystemAddress":9007199254740993,"Body":"Fixture Bio 1","BodyID":5}`)
	waitState(t, h.s, func(v Summary) bool { return v.EventsRead >= read+1 })
	h.status("Fixture Bio 1", 0.002, time.Now().Add(time.Second))
	back := h.wait("return", atLongitude(0.002))
	if points(back) != 0 {
		t.Fatalf("departure did not end the cycle: %+v", back.Radar.Points)
	}
	h.event(`{"event":"LoadGame","timestamp":%q,"FID":"SYNTHETIC-B","Commander":"Other"}`)
	cleared := h.wait("commander change", func(v BioSurface) bool { return v.Body == "" && v.Radar == nil })
	if cleared.Body != "" {
		t.Fatal("old commander surface survived")
	}
}

// A body change hides the cycle and a journal departure ends it; malformed or missing telemetry
// hides the radar without ending the cycle.
func TestBioBodyChangeAndInvalidTelemetry(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	h.event(`{"event":"Scan","timestamp":%q,"ScanType":"Detailed","StarSystem":"Fixture","SystemAddress":9007199254740993,"BodyID":6,"BodyName":"Fixture Bio 2","PlanetClass":"Rocky body","Landable":true}`)
	h.status("Fixture Bio 1", 0, time.Now())
	h.wait("radar", atLongitude(0))
	h.organic("Log")
	h.wait("log", func(v BioSurface) bool { return points(v) == 1 })
	h.rawStatus(`{"event":"Status","timestamp":`)
	h.wait("malformed hides", func(v BioSurface) bool { return v.Body == "" && v.Radar == nil })
	h.status("Fixture Bio 1", 0.001, time.Now())
	h.wait("cycle kept through malformed telemetry", func(v BioSurface) bool { return atLongitude(0.001)(v) && points(v) == 1 })
	if err := os.Remove(filepath.Join(h.dir, "Status.json")); err != nil {
		t.Fatal(err)
	}
	h.wait("missing hides", func(v BioSurface) bool { return v.Radar == nil })
	h.status("Fixture Bio 2", 0, time.Now())
	other := h.wait("other body", func(v BioSurface) bool { return v.Body == "6" && v.Radar != nil })
	if points(other) != 0 {
		t.Fatal("cycle followed the commander to another body")
	}
	// Telemetry naming another body without a journal departure does not end
	// the game's cycle: the committed points return with the first body.
	h.status("Fixture Bio 1", 0.001, time.Now())
	h.wait("first body again", func(v BioSurface) bool { return v.Body == "5" && points(v) == 1 })
	read := h.s.Snapshot().EventsRead
	h.event(`{"event":"LeaveBody","timestamp":%q,"StarSystem":"Fixture","SystemAddress":9007199254740993,"Body":"Fixture Bio 1","BodyID":5}`)
	h.event(`{"event":"ApproachBody","timestamp":%q,"StarSystem":"Fixture","SystemAddress":9007199254740993,"Body":"Fixture Bio 2","BodyID":6}`)
	waitState(t, h.s, func(v Summary) bool { return v.EventsRead >= read+2 })
	h.status("Fixture Bio 2", 0, time.Now().Add(time.Second))
	h.wait("second body after departure", func(v BioSurface) bool { return v.Body == "6" && points(v) == 0 })
	h.status("Fixture Bio 1", 0.001, time.Now().Add(2*time.Second))
	if v := h.wait("first body after departure", func(v BioSurface) bool { return v.Body == "5" && v.Radar != nil }); points(v) != 0 {
		t.Fatal("a departed body's cycle was restored")
	}
}

// AUD-05: before landing the body is known from Status without a radar; a
// Status older than the latest context boundary is never adopted.
func TestBioOffSurfaceAndStaleStatus(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	h.rawStatus(fmt.Sprintf(`{"event":"Status","timestamp":%q,"Flags":16777240,"BodyName":"Fixture Bio 1"}`, stampNow()))
	orbit := h.wait("orbit body", func(v BioSurface) bool { return v.Body == "5" })
	if orbit.Radar != nil {
		t.Fatal("radar without a surface position")
	}
	h.rawStatus(fmt.Sprintf(`{"event":"Status","timestamp":%q,"Flags":16777240}`, stampNow()))
	h.wait("deep space", func(v BioSurface) bool { return v.Body == "" })
	read := h.s.Snapshot().EventsRead
	h.event(`{"event":"LeaveBody","timestamp":%q,"StarSystem":"Fixture","SystemAddress":9007199254740993,"Body":"Fixture Bio 1","BodyID":5}`)
	waitState(t, h.s, func(v Summary) bool { return v.EventsRead >= read+1 })
	h.status("Fixture Bio 1", 0, time.Now().Add(-time.Minute))
	time.Sleep(300 * time.Millisecond)
	if v, _, _ := h.s.BioSurfaceSignal(); v.Body != "" || v.Radar != nil {
		t.Fatalf("Status older than the departure was adopted: %+v", v)
	}
}

// H-01: the game logs the third sample as a second Sample and writes Analyse
// separately. Both the live cycle and the organism counter follow it.
func TestBioFourEventSequence(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	for i, scan := range []string{"Log", "Sample", "Sample"} {
		lon := float64(i) * 0.01
		h.status("Fixture Bio 1", lon, time.Now())
		h.wait("position", atLongitude(lon))
		h.organic(scan)
		h.wait(scan, func(v BioSurface) bool { return points(v) == i+1 })
	}
	organisms := h.s.Exploration().Bodies
	var samples int
	for _, b := range organisms {
		for _, o := range b.Organisms {
			if o.Samples != nil {
				samples = *o.Samples
			}
		}
	}
	if samples != 3 {
		t.Fatalf("third sample counted as %d", samples)
	}
	h.organic("Analyse")
	done := h.wait("analysed", func(v BioSurface) bool { return points(v) == 0 })
	if done.Spacing.DistanceM != nil {
		t.Fatal("completed organism kept exclusion spacing")
	}
	var analysed int
	if err := h.query("SELECT count(*) FROM bio_positions p JOIN journal_events e ON e.event_id=p.source_event WHERE json_extract(e.raw_relevant_json,'$.ScanType')='Analyse'", &analysed); err != nil || analysed != 0 {
		t.Fatalf("Analyse received a position: %d %v", analysed, err)
	}
}

// query reads the profile database read-only, as an external observer.
func (h *bioHarness) query(q string, dest ...any) error {
	h.t.Helper()
	db, err := sql.Open("sqlite3", "file:"+filepath.Join(h.profile, "daedalus.sqlite")+"?mode=ro&_busy_timeout=5000")
	if err != nil {
		return err
	}
	defer db.Close()
	return db.QueryRowContext(context.Background(), q).Scan(dest...)
}
