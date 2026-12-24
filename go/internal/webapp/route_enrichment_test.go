package webapp

import (
	"testing"

	"github.com/Jakoczig/eridion/go/internal/community"
	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/navcontext"
)

func TestRouteEnrichmentClassifiesEveryStop(t *testing.T) {
	r := &routeEnrichment{
		points: []navcontext.Point{{Address: "1"}, {Address: "2"}, {Address: "3"}, {Address: "4"}, {Address: "5"}, {Address: "6"}},
		progress: map[string]string{
			"1": "queued", "2": "cached", "3": "partial", "4": "not_recorded", "5": "unavailable", "6": "not_cached",
		},
	}
	// G4I: an uncached stop is queued automatically; there is no
	// selection-only ("policy limited") state any more.
	state, states, _ := r.snapshot(true, "")
	if state.Total != 6 || state.Terminal != 4 || state.Queued != 2 || state.Unavailable != 1 ||
		states["6"] != "queued" || states["4"] != "not_recorded" {
		t.Fatalf("unexpected accounting: %+v %+v", state, states)
	}
	// G4H: the lookup in progress is loading; offline and failed are
	// distinguished (both still count as temporarily unavailable).
	r.progress["5"], r.progress["3"] = "offline", "failed"
	state, states, _ = r.snapshot(true, "1")
	if states["1"] != "loading" || state.Loading != 1 || state.Offline != 1 || state.Failed != 1 || state.Unavailable != 2 || state.Queued != 1 {
		t.Fatalf("loading/offline/failed accounting: %+v %+v", state, states)
	}
	state, states, _ = r.snapshot(false, "")
	if state.Terminal != state.Total || state.ConsentRequired != 6 || states["2"] != "consent_required" {
		t.Fatalf("disabled view exposed cache: %+v %+v", state, states)
	}
}

func TestRouteUsesSameExactBodySignalsAsSystem(t *testing.T) {
	zero, one, two := 0, 1, 2
	survey := legacyExploration(explorestate.ExplorationView{SystemName: "Fixture", Bodies: []explorestate.BodyView{
		{BodyID: "1", Name: "Fixture A", BioSignals: &zero},
		{BodyID: "2", Name: "Fixture B"},
		{BodyID: "3", Name: "Fixture C"},
	}})
	addCommunitySurveySignals(survey, community.View{Status: "cached", Source: "edsm", SystemName: "Fixture", SystemAddress: "1",
		Bodies: []explorestate.BodyView{
			{BodyID: "1", Name: "Fixture A", BioSignals: &two},
			{BodyID: "2", Name: "fixture b", BioSignals: &one, Details: &explorestate.BodyDetails{
				FieldEvidence: map[string]explorestate.FieldEvidence{"bioSignals": {Provider: "spansh"}},
			}},
			{BodyID: "3", Name: "Different Body", BioSignals: &two},
		}}, "Fixture", "1")
	otherAddress := map[string]any{"address": "2", "system": "Fixture"}
	current := map[string]any{"address": "1", "system": "Fixture"}
	route := map[string]any{"route": []map[string]any{otherAddress, current}}
	addLegacyRouteSurveySignals(route, survey, "1")
	bodies := survey["bodies"].([]map[string]any)
	if got := bodies[1]["bioSignalSource"]; got != "SPANSH" {
		t.Fatalf("field source %v", got)
	}
	if current["valuableBiologicals"] != 1 || otherAddress["valuableBiologicals"] != nil {
		t.Fatalf("current %v, different address %v", current, otherAddress)
	}
}
