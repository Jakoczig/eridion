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

// 13 December: a multi-jump route. The immediate hyperspace target (the
// first jump, FSDTarget) is not the route's destination; only the last
// system of the live NavRoute confirms a targeting operation.
func TestLivePlotEvidenceIsTheRoutesLastSystem(t *testing.T) {
	m := NewModel()
	now := time.Now()
	r := &route{stamp: now, hops: []routeHop{
		{name: "Synthetic Origin", address: "9007199254740001"},
		{name: "Synthetic Hop", address: "9007199254740002"},
		{name: "Synthetic Relay", address: "9007199254740003"},
		{name: "Synthetic Waypoint", address: "9007199254740004"},
	}}
	s := m.state("Synthetic")
	s.route, s.state, s.markerLive = r, "verified", true
	s.currentName, s.currentAddress = "Synthetic Origin", "9007199254740001"
	s.targetName, s.targetAddress, s.targetLive = "Synthetic Hop", "9007199254740002", true
	m.candidate, m.sourceValid = r, true
	destination, at := m.LivePlotEvidence("Synthetic")
	if destination != "9007199254740004" || !at.Equal(now) {
		t.Fatalf("destination %s", destination)
	}
	v := m.View("Synthetic")
	if v.TargetSystem != "Synthetic Hop" || v.DestinationSystem != "Synthetic Waypoint" || v.RemainingJumps == nil || *v.RemainingJumps != 3 {
		t.Fatalf("target %q destination %q remaining %v", v.TargetSystem, v.DestinationSystem, v.RemainingJumps)
	}
}
