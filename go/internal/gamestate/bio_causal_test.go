package gamestate

// Final verification B2: a sample position needs causal Status evidence,
// never a matching or nearby timestamp.

import (
	"fmt"
	"testing"
	"time"
)

func (h *bioHarness) positions(stage string) int {
	h.t.Helper()
	var n int
	if err := h.query("SELECT count(*) FROM bio_positions p JOIN journal_events e ON e.event_id=p.source_event WHERE json_extract(e.raw_relevant_json,'$.ScanType')='"+stage+"'", &n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

func (h *bioHarness) settleSample() {
	h.t.Helper()
	time.Sleep(150 * time.Millisecond) // the post-commit Status poll runs within 15 ms
	h.settle()
}

func (h *bioHarness) gapAt(at time.Time) {
	h.t.Helper()
	h.rawStatus(fmt.Sprintf(`{"event":"Status","timestamp":%q,"Flags":16777216,"BodyName":"Fixture Bio 1"}`, at.Format(time.RFC3339)))
	h.wait("gap", func(v BioSurface) bool { return v.Body == "5" && v.Radar == nil })
}

// Arrival order 1: the Status from the sample's own game second is read
// before the journal record. Same-second order is ambiguous: no position.
func TestBioSameSecondStatusReadFirstStaysUnknown(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	at := time.Now().UTC().Truncate(time.Second)
	h.gapAt(at.Add(-time.Second))
	h.status("Fixture Bio 1", 0.07, at)
	h.wait("same-second fix", atLongitude(0.07))
	h.organicAt(at, "Log", speciesA, "fixture-variant", 5)
	h.settleSample()
	if v, _, _ := h.s.BioSurfaceSignal(); points(v) != 0 || h.positions("Log") != 0 {
		t.Fatalf("a same-second fix became the sample position: %+v", v)
	}
	if n, _, _ := organismOn(h, "5", speciesA); n != 1 {
		t.Fatalf("progress lost: %d", n)
	}
}

// Arrival order 2: the journal record is committed first and the first fix
// of the same game second is written afterwards. No position.
func TestBioSameSecondStatusReadAfterStaysUnknown(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	at := time.Now().UTC().Truncate(time.Second)
	h.gapAt(at.Add(-time.Second))
	h.organicAt(at, "Log", speciesA, "fixture-variant", 5)
	h.settleSample()
	h.status("Fixture Bio 1", 0.07, at)
	v := h.wait("fix after the Log", atLongitude(0.07))
	if points(v) != 0 || h.positions("Log") != 0 {
		t.Fatalf("a later same-second fix became the sample position: %+v", v)
	}
}

// Delayed journal processing: the commander stood still from an earlier
// second; the record is processed late. The post-commit poll proves it.
func TestBioDelayedJournalUsesEstablishedFix(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	at := time.Now().UTC().Truncate(time.Second)
	h.status("Fixture Bio 1", 0.03, at.Add(-3*time.Second))
	h.wait("fix", atLongitude(0.03))
	time.Sleep(300 * time.Millisecond)
	h.organicAt(at, "Log", speciesA, "fixture-variant", 5)
	v := h.wait("located", func(v BioSurface) bool { return points(v) == 1 })
	if v.Radar.Points[0].Longitude != 0.03 || h.positions("Log") != 1 {
		t.Fatalf("wrong position: %+v", v.Radar.Points)
	}
}

// A batch with two samples: the latest fix shares the Log's second (Log
// ambiguous) and precedes the Sample (Sample proven). Only the Sample is
// located, and with an unlocated Log no exclusion is drawn.
func TestBioBatchLocatesOnlyProvenSamples(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	at := time.Now().UTC().Truncate(time.Second)
	h.status("Fixture Bio 1", 0.05, at)
	h.wait("fix", atLongitude(0.05))
	batch := fmt.Sprintf(`{"event":"ScanOrganic","timestamp":%q,"SystemAddress":9007199254740993,"Body":5,"ScanType":"Log","Genus":"$Codex_Ent_Bacterial_Genus_Name;","Species":%q,"Variant":"v"}`+"\n"+
		`{"event":"ScanOrganic","timestamp":%q,"SystemAddress":9007199254740993,"Body":5,"ScanType":"Sample","Genus":"$Codex_Ent_Bacterial_Genus_Name;","Species":%q,"Variant":"v"}`,
		at.Format(time.RFC3339), speciesA, at.Add(time.Second).Format(time.RFC3339), speciesA)
	appendEvent(t, h.dir, batch)
	h.settleSample()
	if h.positions("Log") != 0 || h.positions("Sample") != 1 {
		t.Fatalf("Log=%d Sample=%d positions", h.positions("Log"), h.positions("Sample"))
	}
	if v, _, _ := h.s.BioSurfaceSignal(); points(v) != 0 || v.Spacing.RemainingM != nil {
		t.Fatalf("exclusion drawn from incomplete evidence: %+v", v)
	}
}

// Movement right after a sample: whichever of the post-commit poll and the
// next write happens first, the sample is either unknown or at the earlier
// spot. The later position never becomes the pin.
func TestBioMovementAfterSampleNeverBecomesItsPin(t *testing.T) {
	for i := 0; i < 5; i++ {
		h := startBioHarness(t)
		at := time.Now().UTC().Truncate(time.Second)
		h.status("Fixture Bio 1", 0.01, at.Add(-2*time.Second))
		h.wait("fix", atLongitude(0.01))
		h.organicAt(at, "Log", speciesA, "fixture-variant", 5)
		h.status("Fixture Bio 1", 0.02, at.Add(time.Second))
		h.wait("moved", atLongitude(0.02))
		h.settleSample()
		v, _, _ := h.s.BioSurfaceSignal()
		for _, p := range v.Radar.Points {
			if p.Longitude != 0.01 {
				t.Fatalf("run %d: the later position became the pin: %+v", i, v.Radar.Points)
			}
		}
		h.stop()
	}
}
