package webapp

import (
	"testing"

	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/navcontext"
)

func TestLegacyNavigationStateSaysOnlyWhatIsKnown(t *testing.T) {
	count := func(n int) *int { return &n }
	scanned := func(n int) []explorestate.BodyView {
		bodies := []explorestate.BodyView{{Kind: "planet"}, {Details: &explorestate.BodyDetails{}}} // not scanned, belt cluster
		for range n {
			bodies = append(bodies, explorestate.BodyView{Kind: "planet", Details: &explorestate.BodyDetails{}})
		}
		return bodies
	}
	here := navcontext.Point{Name: "Fixture Orbit", Address: "9007199254750001"}
	for _, test := range []struct {
		name              string
		point, current    *navcontext.Point
		survey            explorestate.ExplorationView
		unknown           bool
		following, amount any
	}{
		{name: "the current system", point: &here, current: &here, following: true},
		{name: "another system", point: &here, current: &navcontext.Point{Name: "Fixture Harbour", Address: "9007199254750002"}, following: false},
		{name: "addresses decide between equal names", point: &here, current: &navcontext.Point{Name: "Fixture Orbit", Address: "9007199254750002"}, following: false},
		{name: "addresses beyond a double's precision", point: &here, current: &navcontext.Point{Name: "Fixture Orbit", Address: "9007199254750000"}, following: false},
		{name: "a name without an address", point: &navcontext.Point{Name: "FIXTURE orbit"}, current: &here, following: true},
		{name: "no known location", point: &here},
		{name: "no system", current: &here},
		{name: "a system without any record", point: &here, current: &here, unknown: true},
		{name: "part of the reported bodies", point: &here, current: &here, survey: explorestate.ExplorationView{SystemName: "Fixture Orbit", ReportedBodyCount: count(3), Bodies: scanned(2)}, following: true, amount: 66},
		{name: "one of very many bodies", point: &here, current: &here, survey: explorestate.ExplorationView{SystemName: "Fixture Orbit", ReportedBodyCount: count(150), Bodies: scanned(1)}, following: true, amount: 1},
		{name: "more bodies than reported", point: &here, current: &here, survey: explorestate.ExplorationView{SystemName: "Fixture Orbit", ReportedBodyCount: count(1), Bodies: scanned(2)}, following: true, amount: 100},
		{name: "scans without a reported count", point: &here, current: &here, survey: explorestate.ExplorationView{SystemName: "Fixture Orbit", Bodies: scanned(2)}, following: true},
		{name: "a count without scans", point: &here, current: &here, survey: explorestate.ExplorationView{SystemName: "Fixture Orbit", ReportedBodyCount: count(3), Bodies: scanned(0)}, following: true},
		{name: "all bodies found", point: &here, current: &here, survey: explorestate.ExplorationView{SystemName: "Fixture Orbit", AllBodiesFound: true}, following: true, amount: 100},
		{name: "the survey of another system", point: &here, current: &here, survey: explorestate.ExplorationView{SystemName: "Fixture Harbour", AllBodiesFound: true}, following: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			system := map[string]any{}
			if test.unknown {
				system["unknownSystem"] = true
			}
			addLegacyNavigationState(system, test.point, test.current, test.survey)
			if system["currentSystem"] != test.following || system["scanPercentComplete"] != test.amount {
				t.Fatalf("got %v, want currentSystem %v and scanPercentComplete %v", system, test.following, test.amount)
			}
		})
	}
}
