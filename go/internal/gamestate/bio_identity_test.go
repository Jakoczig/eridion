package gamestate

// G4G re-audit regressions (B1-B4): context generations, Status observation
// identity, exact-record sample attribution and Analyse lifecycle. Each test
// states a behavioral invariant over a gameplay sequence.

import (
	"fmt"
	"testing"
	"time"
)

func (h *bioHarness) eventAt(at time.Time, format string, args ...any) {
	h.t.Helper()
	appendEvent(h.t, h.dir, fmt.Sprintf(format, append([]any{at.UTC().Format(time.RFC3339Nano)}, args...)...))
}

func (h *bioHarness) organicAt(at time.Time, scanType, species, variant string, body int) {
	h.t.Helper()
	h.eventAt(at, `{"event":"ScanOrganic","timestamp":%q,"SystemAddress":9007199254740993,"Body":%d,"ScanType":%q,"Genus":"$Codex_Ent_Bacterial_Genus_Name;","Species":%q,"Variant":%q}`, body, scanType, species, variant)
}

func (h *bioHarness) settle() {
	h.t.Helper()
	read := h.s.Snapshot().EventsRead
	h.event(`{"event":"Music","timestamp":%q,"MusicTrack":"Exploration"}`)
	waitState(h.t, h.s, func(v Summary) bool { return v.EventsRead > read })
}

func organismOn(h *bioHarness, body, species string) (samples int, complete bool, found bool) {
	for _, b := range h.s.Exploration().Bodies {
		if b.BodyID != body {
			continue
		}
		for _, o := range b.Organisms {
			if o.SpeciesID == species {
				if o.Samples != nil {
					samples = *o.Samples
				}
				return samples, o.Complete, true
			}
		}
	}
	return 0, false, false
}

const speciesA, speciesB = "$Codex_Ent_Bacterial_06_Name;", "$Codex_Ent_Bacterial_01_Name;"

// B1: an observation invalidated by a boundary that shares its game second
// never becomes current again, through module re-evaluation or otherwise. A
// genuinely new observation with the same game second is accepted.
func TestBioInvalidatedObservationStaysInvalid(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	at := time.Now().UTC().Truncate(time.Second)
	h.status("Fixture Bio 1", 0.03, at)
	h.wait("session A surface", atLongitude(0.03))
	for _, kind := range []string{"Shutdown", "LoadGame", "Location"} {
		detail := map[string]string{"LoadGame": `,"FID":"SYNTHETIC-A","Commander":"Fixture"`, "Location": `,"StarSystem":"Fixture Bio","SystemAddress":9007199254740993,"StarPos":[0,0,0]`}[kind]
		read := h.s.Snapshot().EventsRead
		h.eventAt(at, `{"timestamp":%q,"event":%q`+detail+`}`, kind)
		waitState(t, h.s, func(v Summary) bool { return v.EventsRead > read })
	}
	for i := 0; i < 3; i++ {
		h.s.BioModuleChanged()
		if v, _, _ := h.s.BioSurfaceSignal(); v.Radar != nil || v.Body != "" {
			t.Fatalf("re-evaluation %d revived the ended session's Status: %+v", i, v)
		}
	}
	// The new session writes its own Status in the same game second.
	h.status("Fixture Bio 1", 0.031, at)
	h.wait("new observation in the same second", atLongitude(0.031))
}

// B1: after LeaveBody in the same second, a re-read of the old Status never
// returns the departed body; a same-second Status still naming it is
// treated as pre-departure; a later Status after a new approach is accepted.
func TestBioDepartureTieIsConservative(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	at := time.Now().UTC().Truncate(time.Second)
	h.status("Fixture Bio 1", 0.03, at)
	h.wait("surface", atLongitude(0.03))
	read := h.s.Snapshot().EventsRead
	h.eventAt(at, `{"event":"LeaveBody","timestamp":%q,"StarSystem":"Fixture","SystemAddress":9007199254740993,"Body":"Fixture Bio 1","BodyID":5}`)
	waitState(t, h.s, func(v Summary) bool { return v.EventsRead > read })
	h.wait("departure clears", func(v BioSurface) bool { return v.Body == "" })
	h.status("Fixture Bio 1", 0.032, at) // same second, still names the departed body
	time.Sleep(200 * time.Millisecond)
	h.s.BioModuleChanged()
	if v, _, _ := h.s.BioSurfaceSignal(); v.Body != "" {
		t.Fatalf("a same-second Status for the departed body was adopted: %+v", v)
	}
	read = h.s.Snapshot().EventsRead
	h.eventAt(at.Add(time.Second), `{"event":"ApproachBody","timestamp":%q,"StarSystem":"Fixture","SystemAddress":9007199254740993,"Body":"Fixture Bio 1","BodyID":5}`)
	waitState(t, h.s, func(v Summary) bool { return v.EventsRead > read })
	h.status("Fixture Bio 1", 0.033, at.Add(2*time.Second))
	h.wait("return after a new approach", atLongitude(0.033))
}

// B1: a Status written after a boundary (strictly later game time) but read
// before the journal line stays current once the boundary is applied.
func TestBioStatusWrittenAfterBoundaryReadFirst(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	at := time.Now().UTC().Truncate(time.Second)
	h.status("Fixture Bio 1", 0.04, at.Add(time.Second))
	h.wait("status", atLongitude(0.04))
	read := h.s.Snapshot().EventsRead
	h.eventAt(at, `{"event":"ApproachBody","timestamp":%q,"StarSystem":"Fixture","SystemAddress":9007199254740993,"Body":"Fixture Bio 1","BodyID":5}`)
	waitState(t, h.s, func(v Summary) bool { return v.EventsRead > read })
	h.wait("still current after the earlier boundary", atLongitude(0.04))
}

// B2: a sample after a telemetry gap stays unlocated even if the first fix
// arrives within a second; its witnessed progress is kept and no exclusion
// is drawn. Movement after a located sample never moves its pin.
func TestBioAttributionRequiresContinuousEarlierFix(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	h.rawStatus(fmt.Sprintf(`{"event":"Status","timestamp":%q,"Flags":16777216,"BodyName":"Fixture Bio 1"}`, stampNow()))
	h.wait("gap", func(v BioSurface) bool { return v.Body == "5" && v.Radar == nil })
	at := time.Now().UTC()
	h.organicAt(at, "Log", speciesA, "fixture-variant", 5)
	h.settle()
	h.status("Fixture Bio 1", 0.07, at.Add(500*time.Millisecond))
	v := h.wait("first fix after the sample", atLongitude(0.07))
	if points(v) != 0 || v.Spacing.RemainingM != nil {
		t.Fatalf("a later fix located an earlier sample: %+v", v.Radar.Points)
	}
	if n, _, _ := organismOn(h, "5", speciesA); n != 1 {
		t.Fatalf("witnessed progress lost: %d", n)
	}
	// Located sample, then movement: the pin stays where the sample was.
	// The next Sample of that cycle is located, but the cycle's exclusion
	// stays unknown because its Log was never located.
	h.status("Fixture Bio 1", 0.08, at.Add(time.Second))
	h.wait("stand", atLongitude(0.08))
	h.organicAt(at.Add(2*time.Second), "Sample", speciesA, "fixture-variant", 5)
	h.settle()
	if v, _, _ := h.s.BioSurfaceSignal(); points(v) != 0 || v.Spacing.RemainingM != nil {
		t.Fatalf("a cycle with an unlocated sample drew an exclusion: %+v", v)
	}
	if n, _, _ := organismOn(h, "5", speciesA); n != 2 {
		t.Fatalf("progress not retained: %d", n)
	}
	h.organicAt(at.Add(2*time.Second), "Log", speciesB, "w", 5)
	h.wait("located", func(v BioSurface) bool { return points(v) == 1 })
	h.status("Fixture Bio 1", 0.09, at.Add(3*time.Second))
	moved := h.wait("moved", atLongitude(0.09))
	for _, p := range moved.Radar.Points {
		if p.Longitude != 0.08 {
			t.Fatalf("pin moved with the commander: %+v", moved.Radar.Points)
		}
	}
}

// B2: each committed sample is bound to its exact journal record, also when
// two arrive in one batch and when an unrelated record is newer when the
// position is finally attributed.
func TestBioPositionsBindToExactRecords(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	at := time.Now().UTC()
	h.status("Fixture Bio 1", 0.01, at.Add(-2*time.Second))
	h.wait("fix", atLongitude(0.01))
	both := fmt.Sprintf(`{"event":"ScanOrganic","timestamp":%q,"SystemAddress":9007199254740993,"Body":5,"ScanType":"Log","Genus":"$Codex_Ent_Bacterial_Genus_Name;","Species":%q,"Variant":"v"}`+"\n"+
		`{"event":"ScanOrganic","timestamp":%q,"SystemAddress":9007199254740993,"Body":5,"ScanType":"Sample","Genus":"$Codex_Ent_Bacterial_Genus_Name;","Species":%q,"Variant":"v"}`,
		at.Format(time.RFC3339Nano), speciesA, at.Add(time.Second).Format(time.RFC3339Nano), speciesA)
	appendEvent(t, h.dir, both)
	h.wait("both samples located", func(v BioSurface) bool { return points(v) == 2 })
	var rows, matched int
	if err := h.query("SELECT count(*) FROM bio_positions", &rows); err != nil || rows != 2 {
		t.Fatalf("rows=%d %v", rows, err)
	}
	if err := h.query("SELECT count(*) FROM bio_positions p JOIN journal_events e ON e.event_id=p.source_event WHERE json_extract(e.raw_relevant_json,'$.ScanType') IN ('Log','Sample') AND e.type='ScanOrganic'", &matched); err != nil || matched != 2 {
		t.Fatalf("positions not on their own records: %d %v", matched, err)
	}

	// Delayed journal processing: the commander stands at 0.02 (written one
	// game second before the Log); the Log and an unrelated, newer Analyse
	// record are committed later. The post-commit Status poll still shows the
	// earlier fix, so the position lands on the exact Log record.
	logAt := at.Add(5 * time.Second)
	h.status("Fixture Bio 1", 0.02, logAt.Add(-time.Second))
	h.wait("fix before the Log", atLongitude(0.02))
	time.Sleep(100 * time.Millisecond)
	h.organicAt(logAt, "Log", speciesB, "w", 5)
	h.organicAt(logAt.Add(time.Second), "Analyse", "$Codex_Ent_Other_Name;", "x", 6)
	v := h.wait("Log located", func(v BioSurface) bool { return points(v) == 1 && v.Species == speciesB })
	var onLog int
	if err := h.query("SELECT count(*) FROM bio_positions p JOIN journal_events e ON e.event_id=p.source_event WHERE json_extract(e.raw_relevant_json,'$.Species')='"+speciesB+"' AND json_extract(e.raw_relevant_json,'$.ScanType')='Log'", &onLog); err != nil || onLog != 1 {
		t.Fatalf("the delayed fix did not land on the exact Log record: %d %v", onLog, err)
	}
	var onAnalyse int
	_ = h.query("SELECT count(*) FROM bio_positions p JOIN journal_events e ON e.event_id=p.source_event WHERE json_extract(e.raw_relevant_json,'$.ScanType')='Analyse'", &onAnalyse)
	if onAnalyse != 0 {
		t.Fatal("a position was written to an Analyse record")
	}
	_ = v
}

// B3: an Analyse for another body, another species or a duplicate leaves the
// current cycle and every unrelated organism unchanged.
func TestBioUnrelatedAnalyseChangesNothing(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	h.status("Fixture Bio 1", 0.02, time.Now())
	h.wait("radar", atLongitude(0.02))
	h.organic("Log")
	h.wait("pin", func(v BioSurface) bool { return points(v) == 1 })
	for _, x := range []struct {
		body    int
		species string
	}{{6, speciesA}, {5, speciesB}, {6, speciesB}} {
		h.organicAt(time.Now(), "Analyse", x.species, "fixture-variant", x.body)
		h.settle()
		if v, _, _ := h.s.BioSurfaceSignal(); points(v) != 1 {
			t.Fatalf("Analyse body %d species %s changed the active cycle: %+v", x.body, x.species, v)
		}
		if _, complete, found := organismOn(h, fmt.Sprint(x.body), x.species); complete || (found && x.body == 6) {
			t.Fatalf("Analyse body %d species %s invented a completion", x.body, x.species)
		}
	}
	if n, complete, _ := organismOn(h, "5", speciesA); n != 1 || complete {
		t.Fatalf("active organism changed: samples=%d complete=%v", n, complete)
	}
	// The cycle continues: a second sample keeps the first pin.
	h.status("Fixture Bio 1", 0.04, time.Now())
	h.wait("move", atLongitude(0.04))
	h.organic("Sample")
	h.wait("two pins despite unrelated Analyse", func(v BioSurface) bool { return points(v) == 2 })
}

// B3: a delayed matching Analyse completes its own three-sample cycle even
// after the next organism was logged, without touching the new cycle. A
// second Analyse for the completed organism changes nothing.
func TestBioDelayedAnalyseCompletesOnlyItsOwnCycle(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	for i, stage := range []string{"Log", "Sample", "Sample"} {
		lon := float64(i) * 0.01
		h.status("Fixture Bio 1", lon, time.Now())
		h.wait("position", atLongitude(lon))
		h.organic(stage)
		h.wait(stage, func(v BioSurface) bool { return points(v) == i+1 })
	}
	h.status("Fixture Bio 1", 0.05, time.Now())
	h.wait("walk", atLongitude(0.05))
	h.organicAt(time.Now(), "Log", speciesB, "w", 5)
	h.wait("next organism pinned", func(v BioSurface) bool { return points(v) == 1 && v.Species == speciesB })
	if n, complete, _ := organismOn(h, "5", speciesA); n != 3 || complete {
		t.Fatalf("three-sample organism interrupted: %d %v", n, complete)
	}
	h.organicAt(time.Now().Add(time.Minute), "Analyse", speciesA, "fixture-variant", 5)
	h.settle()
	if _, complete, _ := organismOn(h, "5", speciesA); !complete {
		t.Fatal("matching delayed Analyse did not complete its cycle")
	}
	if v, _, _ := h.s.BioSurfaceSignal(); points(v) != 1 || v.Species != speciesB {
		t.Fatalf("delayed Analyse disturbed the new cycle: %+v", v)
	}
	h.organicAt(time.Now().Add(2*time.Minute), "Analyse", speciesA, "fixture-variant", 5)
	h.settle()
	if v, _, _ := h.s.BioSurfaceSignal(); points(v) != 1 {
		t.Fatalf("duplicate Analyse disturbed the new cycle: %+v", v)
	}
	var analysePins int
	if err := h.query("SELECT count(*) FROM bio_positions p JOIN journal_events e ON e.event_id=p.source_event WHERE json_extract(e.raw_relevant_json,'$.ScanType')='Analyse'", &analysePins); err != nil || analysePins != 0 {
		t.Fatalf("Analyse supplied a position: %d %v", analysePins, err)
	}
}

// B3: an Analyse in a later journal session does not complete a cycle of an
// earlier session.
func TestBioAnalyseRequiresSameSession(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	for i, stage := range []string{"Log", "Sample"} {
		lon := float64(i) * 0.01
		h.status("Fixture Bio 1", lon, time.Now())
		h.wait("position", atLongitude(lon))
		h.organic(stage)
		h.wait(stage, func(v BioSurface) bool { return points(v) == i+1 })
	}
	h.event(`{"event":"LoadGame","timestamp":%q,"FID":"SYNTHETIC-A","Commander":"Fixture"}`)
	h.event(`{"event":"Location","timestamp":%q,"StarSystem":"Fixture Bio","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`)
	h.organicAt(time.Now().Add(time.Second), "Analyse", speciesA, "fixture-variant", 5)
	h.settle()
	if _, complete, _ := organismOn(h, "5", speciesA); complete {
		t.Fatal("an Analyse from a new session completed an earlier session's cycle")
	}
}

// B4: with the game clock 30 s behind or ahead of the host, a record
// appended while running is live and its sample is located.
func TestBioClockOffsetsKeepAppendedSamplesLive(t *testing.T) {
	for _, offset := range []time.Duration{-30 * time.Second, 30 * time.Second} {
		t.Run(offset.String(), func(t *testing.T) {
			h := startBioHarness(t)
			defer h.stop()
			at := time.Now().UTC().Add(offset)
			h.status("Fixture Bio 1", 0.02, at)
			h.wait("radar", atLongitude(0.02))
			h.organicAt(at.Add(time.Second), "Log", speciesA, "fixture-variant", 5)
			h.wait("pin", func(v BioSurface) bool { return points(v) == 1 })
		})
	}
}
