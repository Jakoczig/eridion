package gamestate

import (
	"sync"
	"testing"
	"time"
)

func markers(v BioSurface) int {
	if v.Radar == nil {
		return -1
	}
	return len(v.Radar.Markers)
}

// recordFrames collects every published BioSurface until stop is called.
func recordFrames(h *bioHarness) (stop func() []BioSurface) {
	var mu sync.Mutex
	frames := []BioSurface{}
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		var last uint64
		for {
			view, _, changed := h.s.BioSurfaceSignal()
			if view.Revision != last {
				mu.Lock()
				frames = append(frames, view)
				mu.Unlock()
				last = view.Revision
			}
			select {
			case <-changed:
			case <-done:
				return
			}
		}
	}()
	return func() []BioSurface {
		close(done)
		<-finished
		mu.Lock()
		defer mu.Unlock()
		return frames
	}
}

// G4I physical report: the first Log shared its game second with the latest
// Status (position rejected: no strictly earlier fix); the second and third
// samples were located. The radar must keep the located samples, never
// publish an empty frame between ordinary updates, and a Sample must not
// start a new display cycle.
func TestBioRadarKeepsKnownSamplesWhenFirstIsUnlocated(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	base := time.Now().UTC().Truncate(time.Second).Add(time.Second)
	h.status("Fixture Bio 1", 0, base)
	h.wait("radar", atLongitude(0))
	stop := recordFrames(h)
	// Stationary first Log in the same game second as the Status.
	h.organicAt(base, "Log", speciesA, "fixture-variant", 5)
	logged := h.wait("first Log applied", func(v BioSurface) bool { return v.Species == speciesA || v.Cycle > 0 && v.Radar != nil })
	// Walk: one Status per game second; each reaches the radar.
	for i := 1; i <= 3; i++ {
		lon := float64(i) * 0.01
		h.status("Fixture Bio 1", lon, base.Add(time.Duration(i)*time.Second))
		h.wait("walk position", atLongitude(lon))
	}
	// Second sample: a strictly earlier fix exists, so it is located.
	h.organicAt(base.Add(4*time.Second), "Sample", speciesA, "fixture-variant", 5)
	located := h.wait("located second sample shown as a marker", func(v BioSurface) bool { return markers(v) == 1 && v.Species == speciesA })
	h.status("Fixture Bio 1", 0.04, base.Add(5*time.Second))
	moved := h.wait("radar after sample", atLongitude(0.04))
	frames := stop()

	if located.Cycle != logged.Cycle {
		t.Errorf("a Sample started a new display cycle: %d -> %d", logged.Cycle, located.Cycle)
	}
	if markers(moved) != 1 {
		t.Errorf("located sample marker lost on movement: %+v", moved.Radar)
	}
	// The audit rule stands: with an unlocated sample no exclusion is drawn
	// and no clearance is claimed.
	if points(moved) != 0 || moved.Spacing.RemainingM != nil {
		t.Errorf("exclusion drawn from an incomplete cycle: %+v", moved)
	}
	if moved.Spacing.AllLocationsKnown {
		t.Errorf("an unlocated sample must not be reported as known")
	}
	if moved.Spacing.Unknown != 1 {
		t.Errorf("unlocated sample count = %d, want 1", moved.Spacing.Unknown)
	}
	for _, f := range frames {
		if f.Body == "" || f.Radar == nil {
			t.Errorf("empty or radar-less frame published during ordinary surface updates: revision %d %+v", f.Revision, f)
		}
	}
}

// G4I: one malformed journal line leaves the reader in "parse_warning" for
// the reader's lifetime. The line is a possible gap, so the session stays
// unverified until the next LoadGame (unchanged integrity rule). After a new
// game session the radar and its markers must work again; with the former
// exact-"live" check they stayed dead until ERIDION restarted.
func TestBioRadarWorksAfterMalformedJournalLine(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	appendEvent(t, h.dir, `{"event":"ReceiveText","timestamp":`)
	waitState(t, h.s, func(v Summary) bool { return v.SourceState == "parse_warning" })
	h.event(`{"event":"LoadGame","timestamp":%q,"FID":"SYNTHETIC-A","Commander":"Fixture"}`)
	h.event(`{"event":"Location","timestamp":%q,"StarSystem":"Fixture","SystemAddress":9007199254740993,"StarPos":[0,0,0],"Body":"Fixture Bio 1","BodyID":5,"BodyType":"Planet","Docked":false}`)
	waitState(t, h.s, func(v Summary) bool { return v.SourceState == "parse_warning" && !v.ImportInProgress })
	base := time.Now().UTC().Truncate(time.Second).Add(time.Second)
	h.status("Fixture Bio 1", 0.2, base)
	h.wait("radar after a malformed line", atLongitude(0.2))
	h.organicAt(base.Add(time.Second), "Log", speciesA, "fixture-variant", 5)
	h.wait("sample marker after a malformed line", func(v BioSurface) bool { return markers(v) == 1 })
	h.s.mu.Lock()
	live := h.s.liveTailingLocked()
	h.s.mu.Unlock()
	if !live {
		t.Fatal("a session with one malformed line is not treated as live")
	}
}

// G4I: the game rewrites Status.json constantly while moving, so a read can
// catch a write in progress. That unreadable content must not blank the
// radar (the physical flicker), and a sample committed after it must never
// be located from the older snapshot: the newer write's content is unknown.
func TestBioUnreadableStatusWriteKeepsRadarAndNeverLocatesFromOlderFix(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	base := time.Now().UTC().Truncate(time.Second).Add(time.Second)
	h.status("Fixture Bio 1", 0.3, base)
	h.wait("radar", atLongitude(0.3))
	stop := recordFrames(h)
	h.rawStatus(`{"timestamp":"` + base.Add(time.Second).Format(time.RFC3339) + `","event":"Status","Flags":2097`)
	time.Sleep(150 * time.Millisecond)
	// A sample committed after the unreadable write: the only readable fix is
	// older than an unknown newer write, so it cannot locate the sample.
	h.organicAt(base.Add(2*time.Second), "Log", speciesA, "fixture-variant", 5)
	h.settleSample()
	h.status("Fixture Bio 1", 0.31, base.Add(3*time.Second))
	h.wait("radar after the unreadable write", atLongitude(0.31))
	frames := stop()
	for _, f := range frames {
		if f.Body == "" || f.Radar == nil {
			t.Fatalf("an unreadable Status write blanked the radar: revision %d %+v", f.Revision, f)
		}
	}
	if n := h.positions("Log"); n != 0 {
		t.Fatalf("a sample was located from a snapshot older than an unreadable write: %d positions", n)
	}
}
