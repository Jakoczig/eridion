package gamestate

import (
	"testing"
	"time"
)

// G4I consolidated corrections, item 5: the exact physical sequence on body
// 67 (an estimated Log, then two Samples located by strictly earlier fixes).
// Each confirmed sample is a marker with its own exclusion evidence; the
// estimate stays an estimate; the cycle is never complete, so no overall
// clearance is claimed; a matching Analyse clears everything.
func TestBioEstimatedLogThenTwoConfirmedSamples(t *testing.T) {
	h := startBioHarness(t)
	defer h.stop()
	base := time.Now().UTC().Truncate(time.Second)
	h.status("Fixture Bio 1", 0.4, base.Add(-time.Second))
	waitFix(t, h, base.Add(-time.Second))
	h.status("Fixture Bio 1", 0.4, base)
	waitFix(t, h, base)
	h.organicAt(base, "Log", speciesA, "fixture-variant", 5)
	h.wait("Log estimated", func(v BioSurface) bool { return v.Species == speciesA && v.Spacing.Estimated == 1 })

	// Move about 870 m, then sample: the fix is a second earlier (confirmed).
	h.status("Fixture Bio 1", 0.45, base.Add(2*time.Second))
	waitFix(t, h, base.Add(2*time.Second))
	h.organicAt(base.Add(3*time.Second), "Sample", speciesA, "fixture-variant", 5)
	h.wait("second sample located", func(v BioSurface) bool { return markers(v) == 1 })
	h.status("Fixture Bio 1", 0.5, base.Add(5*time.Second))
	waitFix(t, h, base.Add(5*time.Second))
	h.organicAt(base.Add(6*time.Second), "Sample", speciesA, "fixture-variant", 5)
	v := h.wait("third sample located", func(v BioSurface) bool { return markers(v) == 2 })

	if v.Spacing.Unknown != 1 || v.Spacing.Estimated != 1 || len(v.Radar.Estimated) != 1 {
		t.Fatalf("the estimated Log must stay one unknown, estimated position: %+v %+v", v.Spacing, v.Radar)
	}
	if lon := v.Radar.Estimated[0].Longitude; lon != 0.4 {
		t.Fatalf("estimate at longitude %g, want 0.4", lon)
	}
	if got := []float64{v.Radar.Markers[0].Longitude, v.Radar.Markers[1].Longitude}; got[0]+got[1] != 0.95 {
		t.Fatalf("confirmed markers at %v, want 0.45 and 0.5", got)
	}
	if points(v) != 0 || v.Spacing.AllLocationsKnown || v.Spacing.RemainingM != nil {
		t.Fatalf("overall clearance evidence while a location is unconfirmed: %+v %+v", v.Radar, v.Spacing)
	}
	if n := h.positions("Log"); n != 0 {
		t.Fatalf("the estimate was stored as a confirmed position: %d", n)
	}
	if n := h.positions("Sample"); n != 2 {
		t.Fatalf("%d confirmed Sample positions stored, want 2", n)
	}

	h.organicAt(base.Add(7*time.Second), "Analyse", speciesA, "fixture-variant", 5)
	h.wait("cycle cleared on Analyse", func(v BioSurface) bool {
		return v.Species == "" && markers(v) <= 0 && v.Spacing.Unknown == 0 && (v.Radar == nil || len(v.Radar.Estimated) == 0)
	})
}
