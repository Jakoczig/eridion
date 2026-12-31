package community

import (
	"testing"

	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/history"
)

func TestAstronomyMergePreservesFieldEvidence(t *testing.T) {
	radius, temperature := 1350.0, 266.0
	zero, one := 0, 1
	coords := [3]float64{1, 2, 3}
	before := "2026-01-01T01:00:00Z"
	after := "2026-01-02T01:00:00Z"
	old := history.AstronomyRecord{
		Provider: "spansh", FetchedAt: before, Coordinates: &coords, BodyCount: &one, BodyCountSource: "spansh",
		Bodies: []explorestate.BodyView{{BodyID: "2", Name: "Fixture A", BioSignals: &one, Details: &explorestate.BodyDetails{
			Provider: "spansh", ProviderBodyID: "123", ProviderUpdatedAt: before, RadiusKM: &radius,
			SignalProvider: "spansh", ProviderSignalsAt: before, Materials: []explorestate.FractionView{{Name: "iron", Percent: 12}},
		}}},
	}
	current := View{Source: "edsm", FetchedAt: after, Bodies: []explorestate.BodyView{
		{BodyID: "2", Name: "Fixture A", GeoSignals: &zero, Details: &explorestate.BodyDetails{
			Provider: "edsm", ProviderBodyID: "123", ProviderUpdatedAt: after, TemperatureK: &temperature, SignalProvider: "edsm",
		}},
	}}
	mergeAstronomy(&current, old)
	body := current.Bodies[0]
	if body.Details.RadiusKM == nil || *body.Details.RadiusKM != radius || body.Details.TemperatureK == nil ||
		len(body.Details.Materials) != 1 || body.BioSignals == nil || *body.BioSignals != 1 ||
		body.GeoSignals == nil || *body.GeoSignals != 0 {
		t.Fatalf("known fields lost or changed: %+v %+v", body, body.Details)
	}
	for _, field := range []string{"radiusKM", "materials", "bioSignals"} {
		if got := body.Details.FieldEvidence[field]; got.Provider != "spansh" || got.ObservedAt != before {
			t.Fatalf("%s evidence: %+v", field, got)
		}
	}
	if current.Coordinates == nil || current.CoordinateSource != "spansh" ||
		current.BodyCountFetchedAt != before || current.ReportedBodyCount == nil {
		t.Fatalf("system fields lost or misattributed: %+v", current)
	}
	current.Bodies[0].Details.ProviderBodyID = "124"
	current.Bodies[0].Details.RadiusKM = nil
	mergeAstronomy(&current, old)
	if current.Bodies[0].Details.RadiusKM != nil {
		t.Fatal("joined different exact provider body IDs")
	}
}
