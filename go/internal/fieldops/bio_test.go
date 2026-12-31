package fieldops

import (
	"math"
	"testing"
	"time"
)

func TestPinnedCriteriaRemainPossibleOrUnknownNeverConfirmed(t *testing.T) {
	scan := map[string]any{"AtmosphereType": "CarbonDioxide", "PlanetClass": "High metal content body", "SurfaceTemperature": 180.0, "SurfaceGravity": 1.0, "Volcanism": "No volcanism"}
	find := func() string {
		t.Helper()
		// The parent star (F primary) decides Stratum's colour variant.
		env := Environment{Body: scan, SystemName: "Fixture", Stars: []StarEvidence{{BodyName: "Fixture", Type: "F", DistanceLS: new(float64)}}}
		scan["BodyName"] = "Fixture 1"
		for _, c := range InferEnvironment(env, []string{"$Codex_Ent_Stratum_Genus_Name;"}) {
			if c.Name == "Stratum Tectonicas" {
				return c.State
			}
		}
		t.Fatal("pinned species missing")
		return ""
	}
	if find() != "possible by known criteria" {
		t.Fatal(find())
	}
	delete(scan, "SurfaceTemperature")
	if find() != "unknown criteria" {
		t.Fatal(find())
	}
	scan["SurfaceTemperature"] = 500.0
	if find() != "excluded by a witnessed condition" {
		t.Fatal(find())
	}
	if MinimumDistance("unknown") != nil {
		t.Fatal("invented distance")
	}
}

func TestSurfaceDistanceAndCorrelation(t *testing.T) {
	a := Position{Latitude: 0, Longitude: 179.9, Radius: 1e6}
	b := Position{Latitude: 0, Longitude: -179.9, Radius: 1e6}
	d, ok := SurfaceDistance(a, b)
	if !ok || math.Abs(d-3490.6585) > 0.1 {
		t.Fatal(d, ok)
	}
	b.Latitude = 91
	if _, ok = SurfaceDistance(a, b); ok {
		t.Fatal("impossible latitude")
	}
	b = Position{Latitude: 90, Longitude: 20, Radius: 1e6}
	a = Position{Latitude: 90, Longitude: -140, Radius: 1e6}
	if d, ok = SurfaceDistance(a, b); !ok || d > 0.01 {
		t.Fatal(d)
	}
	at := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	raw := []byte(`{"event":"Status","timestamp":"2026-11-15T12:00:00Z","Flags":2097152,"BodyName":"Fixture 1","Latitude":2,"Longitude":3,"PlanetRadius":1000000}`)
	if _, ok := StatusPosition(raw, "Fixture 1", at, at); !ok {
		t.Fatal("valid status rejected")
	}
	for _, x := range []struct {
		name string
		at   time.Time
	}{{"Other", at}, {"Fixture 1", at.Add(10 * time.Second)}} {
		if _, ok := StatusPosition(raw, x.name, x.at, x.at); ok {
			t.Fatal("uncorrelated status")
		}
	}
}

func TestLiveSpacingUsesNearestKnownSampleAndPreservesUnknownMinimum(t *testing.T) {
	p := Position{Latitude: 0, Longitude: 0, Radius: 1000000}
	a := Position{Latitude: 0, Longitude: 0.01, Radius: 1000000}
	b := Position{Latitude: 0, Longitude: 0.02, Radius: 1000000}
	minimum := 500.0
	s := LiveSpacing(p, []Position{a, b}, &minimum, true)
	if s.DistanceM == nil || math.Abs(*s.DistanceM-174.5329) > 0.01 || s.RemainingM == nil || math.Abs(*s.RemainingM-325.4671) > 0.01 {
		t.Fatal(s)
	}
	s = LiveSpacing(p, []Position{a}, nil, false)
	if s.RemainingM != nil || s.AllLocationsKnown {
		t.Fatal("unknown eligibility hidden", s)
	}
}

// BioScan still lists Concha Biconcavis at 16,777,215 credits (2^24 - 1).
// Newer references have 19,010,800; see docs/testing/bioscan-conformance.md.
func TestBioBaseValueConchaBiconcavis(t *testing.T) {
	value := BioBaseValue("$Codex_Ent_Conchas_04_Name;")
	if value == nil {
		t.Fatal("Concha Biconcavis has no base value")
	}
	if *value != 19010800 {
		t.Errorf("Concha Biconcavis base value = %.0f, want 19010800", *value)
	}
	for _, s := range pack.Species {
		if s.Value == 1<<24-1 {
			t.Errorf("%s still has the value 2^24 - 1", s.Name)
		}
	}
	found := false
	for _, c := range pack.Corrections {
		found = found || c.Symbol == "$Codex_Ent_Conchas_04_Name;" && c.Upstream == 1<<24-1 && c.Value == 19010800 && c.Reason != ""
	}
	if !found {
		t.Error("the rule file does not record the correction")
	}
}

// A correction of the credit value changes no prediction: the criteria stay
// the pinned upstream ones.
func TestBioValueCorrectionKeepsCriteria(t *testing.T) {
	for _, s := range pack.Species {
		if s.Symbol == "$Codex_Ent_Conchas_04_Name;" {
			if len(s.Rulesets) != 1 || s.Rulesets[0]["max_temperature"] != 52.0 || s.Rulesets[0]["min_gravity"] != 0.053 {
				t.Fatalf("%+v", s.Rulesets)
			}
			return
		}
	}
	t.Fatal("species missing")
}
