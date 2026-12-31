package community

import (
	"testing"

	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/fieldops"
)

func fp(v float64) *float64 { return &v }

// G4I P1-03: a recorded route body is expressed in the journal fields the
// biological model reads, so the same body predicts the same species from a
// community record as from the commander's own Scan. Missing inputs stay
// unknown and never make a species plausible.
func TestRouteBioPotentialMatchesJournalPrediction(t *testing.T) {
	two := 2
	star := explorestate.BodyView{BodyID: "0", Name: "Fixture", Kind: "K (Yellow-Orange) Star", DistanceLS: fp(0), Details: &explorestate.BodyDetails{IsStar: true}}
	body := explorestate.BodyView{BodyID: "1", Name: "Fixture 1", Kind: "Rocky body", Atmosphere: "Thin Carbon dioxide", Volcanism: "No volcanism", GravityG: fp(0.1123), BioSignals: &two,
		Details: &explorestate.BodyDetails{TemperatureK: fp(190), PressureATM: fp(0.0582), MassEarths: fp(0.05), Parents: []explorestate.ParentView{{Kind: "Star", BodyID: "0"}}}}
	view := View{SystemName: "Fixture", Bodies: []explorestate.BodyView{star, body}}
	got := bioPotential(view)
	if got == nil || got.SignalBodies != 1 {
		t.Fatalf("potential %+v", got)
	}
	journal := fieldops.InferEnvironment(fieldops.Environment{SystemName: "Fixture", Body: map[string]any{
		"BodyName": "Fixture 1", "PlanetClass": "Rocky body", "AtmosphereType": "CarbonDioxide", "Volcanism": "",
		"SurfaceGravity": 0.1123 * 9.80665, "SurfaceTemperature": 190.0, "SurfacePressure": 0.0582 * 101325, "MassEM": 0.05, "Parents": []any{map[string]any{"Star": 0.0}},
	}, Stars: []fieldops.StarEvidence{{BodyName: "Fixture", Type: "K", DistanceLS: fp(0)}}, Planets: []fieldops.PlanetEvidence{{BodyName: "Fixture 1", Class: "Rocky body"}}}, nil)
	best := 0.0
	for _, c := range journal {
		if c.Inference == fieldops.Possible && c.BaseValue != nil && *c.BaseValue > best {
			best = *c.BaseValue
		}
	}
	if best == 0 || got.MaxBase != best {
		t.Fatalf("community prediction %v, journal prediction %v", got.MaxBase, best)
	}
	// Without atmosphere and temperature the model cannot decide: no
	// species becomes plausible from a guess.
	bare := body
	bare.Atmosphere = ""
	bare.Details = &explorestate.BodyDetails{}
	if p := bioPotential(View{SystemName: "Fixture", Bodies: []explorestate.BodyView{star, bare}}); p == nil || p.MaxBase != 0 {
		t.Fatalf("plausible species from missing inputs: %+v", p)
	}
	if bioPotential(View{Bodies: []explorestate.BodyView{star}}) != nil {
		t.Fatal("potential without biological signals")
	}
}

func TestProviderNamesMapToJournalNames(t *testing.T) {
	for in, want := range map[string]string{"Thin Carbon dioxide": "CarbonDioxide", "Thin Water-rich": "WaterRich", "No atmosphere": "None", "Thick Sulphur dioxide": "SulphurDioxide"} {
		if got, ok := journalAtmosphere(in); !ok || got != want {
			t.Errorf("%q -> %q", in, got)
		}
	}
	for in, want := range map[string]string{"K (Yellow-Orange) Star": "K", "White Dwarf (DA) Star": "DA", "Neutron Star": "N", "Black Hole": "H", "M (Red dwarf) Star": "M"} {
		if got := journalStarType(in); got != want {
			t.Errorf("%q -> %q", in, got)
		}
	}
}
