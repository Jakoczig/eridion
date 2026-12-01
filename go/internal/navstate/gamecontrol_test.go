package navstate

import (
	"testing"
	"time"
)

func TestG4FLivePlotEvidenceRequiresCurrentLiveCorrelatedRoute(t *testing.T) {
	m := NewModel()
	now := time.Now()
	r := &route{stamp: now, hops: []routeHop{{address: "9007199254740993"}, {address: "9007199254740994"}}}
	s := m.state("Synthetic")
	s.route, s.state, s.markerLive = r, "verified", true
	m.candidate, m.sourceValid = r, true
	if destination, at := m.LivePlotEvidence("Synthetic"); destination != "9007199254740994" || !at.Equal(now) {
		t.Fatalf("live destination is wrong: %s %s", destination, at)
	}
	s.markerLive = false
	if destination, _ := m.LivePlotEvidence("Synthetic"); destination != "" {
		t.Fatal("replayed route confirmed plotting")
	}
	s.markerLive, m.sourceValid = true, false
	if destination, _ := m.LivePlotEvidence("Synthetic"); destination != "" {
		t.Fatal("invalid route sidecar confirmed plotting")
	}
	if destination, _ := m.LivePlotEvidence("Different"); destination != "" {
		t.Fatal("different commander accessed plotting evidence")
	}
}
