package webapp

import (
	"testing"

	"github.com/Jakoczig/eridion/go/internal/community"
	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/fieldops"
)

func plausible(genus, species string, reward float64) map[string]any {
	return map[string]any{"genusId": genus, "speciesId": species, "reward": &reward, "evidenceState": fieldops.Possible}
}

func signalCount(n int) *int { return &n }

// G4I consolidated item 2: the System Value sort and row include biological
// potential from the existing prediction and first-logged models, one
// species per genus (signal), with observed, identified, predicted and
// conditional parts kept apart.
func TestLegacyBioPotential(t *testing.T) {
	observed := 1_000_000.0
	for _, tc := range []struct {
		name                 string
		row                  map[string]any
		observed, identified float64
		low, high, bonus     float64
		unknown              int
	}{
		{"one species per genus, best genera for the signals", map[string]any{"bioSignals": signalCount(2), "speciesDetail": []map[string]any{
			plausible("x", "x1", 1e6), plausible("x", "x2", 19e6), plausible("y", "y1", 5e6), plausible("z", "z1", 2e6)}},
			0, 0, 0, 24e6, 0, 0},
		{"a sampled genus is not predicted again", map[string]any{"bioSignals": signalCount(2), "speciesDetail": []map[string]any{
			{"genusId": "x", "speciesId": "x1", "reward": &observed, "isConfirmed": true}, plausible("x", "x2", 19e6), plausible("y", "y1", 5e6)}},
			1e6, 0, 0, 5e6, 0, 0},
		{"signals beyond the plausible genera stay unknown", map[string]any{"bioSignals": signalCount(3), "speciesDetail": []map[string]any{plausible("y", "y1", 5e6)}},
			0, 0, 0, 5e6, 0, 2},
		{"signals without inputs are unknown, not zero", map[string]any{"bioSignals": signalCount(2)},
			0, 0, 0, 0, 0, 2},
		{"a confirmed genus without a plausible species keeps its signal", map[string]any{"bioSignals": signalCount(1), "speciesDetail": []map[string]any{
			{"genusId": "w", "speciesId": "w1", "evidenceState": fieldops.Unknown, "genusConfirmed": true}, plausible("y", "y1", 5e6)}},
			0, 0, 0, 0, 0, 1},
		{"a confirmed genus bounds the low estimate", map[string]any{"bioSignals": signalCount(2), "speciesDetail": []map[string]any{
			func() map[string]any { r := plausible("x", "x1", 1e6); r["genusConfirmed"] = true; return r }(),
			func() map[string]any { r := plausible("x", "x2", 3e6); r["genusConfirmed"] = true; return r }(),
			plausible("y", "y1", 9e6)}},
			0, 0, 1e6, 12e6, 0, 0},
		{"codex identification and conditional first-logged extra", map[string]any{"bioSignals": signalCount(2), "speciesDetail": []map[string]any{
			{"genus": "Concha", "speciesId": "c1", "reward": &observed, "codexIdentified": true, "firstLoggedBonus": 4e6},
			func() map[string]any { r := plausible("y", "y1", 5e6); r["firstLoggedBonus"] = 20e6; return r }()}},
			0, 1e6, 0, 5e6, 24e6, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := bodyBioPotential(tc.row)
			if p == nil {
				t.Fatal("no potential")
			}
			if p.Observed != tc.observed || p.Identified != tc.identified || p.Low != tc.low || p.High != tc.high || p.FirstLogged != tc.bonus || p.Unknown != tc.unknown {
				t.Fatalf("got %+v", *p)
			}
			if p.SortValue != p.Observed+p.Identified+p.High+p.FirstLogged {
				t.Fatalf("sort value %g", p.SortValue)
			}
		})
	}
	if bodyBioPotential(map[string]any{"bioSignals": signalCount(0)}) != nil {
		t.Fatal("a body without signals or species has no potential")
	}
}

// G4I final refinement, item 8: a species identified by a Codex entry but
// not predicted occupies its catalogue genus, so a predicted alternative of
// that genus is not counted again.
func TestCodexFallbackRowOccupiesItsCatalogueGenus(t *testing.T) {
	const identified, alternative, other = "$Codex_Ent_Cactoid_01_Name;", "$Codex_Ent_Cactoid_02_Name;", "$Codex_Ent_Clypeus_01_Name;"
	two := 2
	view := map[string]any{"bodies": []map[string]any{{"bodyId": "5", "bioSignals": &two}}}
	survey := explorestate.ExplorationView{Bodies: []explorestate.BodyView{{BodyID: "5", CodexSpecies: []string{identified}, CodexNames: []string{"Cactoida Cortexum"}}}}
	candidates := map[string][]fieldops.Candidate{"5": {
		{Genus: "$Codex_Ent_Cactoid_Genus_Name;", Symbol: alternative, Name: "Cactoida Lapis", Inference: fieldops.Possible, BaseValue: fieldops.BioBaseValue(alternative)},
		{Genus: "$Codex_Ent_Clypeus_Genus_Name;", Symbol: other, Name: "Clypeus Lacrimam", Inference: fieldops.Possible, BaseValue: fieldops.BioBaseValue(other)},
	}}
	legacySurveyBiology(view, survey, candidates)
	row := view["bodies"].([]map[string]any)[0]
	var codex map[string]any
	for _, d := range row["speciesDetail"].([]map[string]any) {
		if d["speciesId"] == identified {
			codex = d
		}
	}
	if codex == nil || codex["genusId"] != "$Codex_Ent_Cactoid_Genus_Name;" {
		t.Fatalf("Codex row without catalogue genus: %v", codex)
	}
	p := bodyBioPotential(row)
	if p == nil || p.Identified != *fieldops.BioBaseValue(identified) || p.High != *fieldops.BioBaseValue(other) || p.Unknown != 0 {
		t.Fatalf("potential counted a second Cactoida: %+v", p)
	}
}

// Physical finding of 11 December: bodies with plausible species but no
// signal report sorted as if they had no biological value, and a body known
// to have no biology still showed its predictions.
func TestBioPotentialWithoutAPositiveSignalCount(t *testing.T) {
	bonus := plausible("x", "x2", 19e6)
	bonus["firstLoggedBonus"] = 76e6
	species := []map[string]any{plausible("x", "x1", 1e6), bonus, plausible("y", "y1", 5e6)}
	unknown := bodyBioPotential(map[string]any{"bioSignals": (*int)(nil), "speciesDetail": species})
	if unknown == nil || !unknown.Conditional || unknown.Signals != nil || unknown.High != 19e6 || unknown.Low != 0 || unknown.FirstLogged != 76e6 || unknown.SortValue != 95e6 || unknown.Unknown != 0 {
		t.Fatalf("unknown count: %+v", unknown)
	}
	if zero := bodyBioPotential(map[string]any{"bioSignals": signalCount(0), "speciesDetail": species}); zero != nil {
		t.Fatalf("known zero: %+v", *zero)
	}
	if one := bodyBioPotential(map[string]any{"bioSignals": signalCount(1), "speciesDetail": species}); one == nil || one.Conditional || one.High != 19e6 {
		t.Fatalf("one signal: %+v", one)
	}
	observed := 1_000_000.0
	witnessed := map[string]any{"genusId": "z", "speciesId": "z1", "reward": &observed, "isConfirmed": true}
	// A witnessed organism is kept whatever the list says, and an unknown
	// count adds nothing to it.
	for _, signals := range []*int{signalCount(0), nil} {
		p := bodyBioPotential(map[string]any{"bioSignals": signals, "speciesDetail": append([]map[string]any{witnessed}, species...)})
		if p == nil || p.Observed != 1e6 || p.High != 0 || p.SortValue != 1e6 {
			t.Fatalf("witnessed with signals %v: %+v", signals, p)
		}
	}
}

// The commander's own scan is newer and closer than a provider record: a
// known zero is never replaced by the provider's signal count, and the
// provider's predicted value for that body is dropped from the Route page.
func TestLocalNegativeBiologyWinsOverProviderData(t *testing.T) {
	zero, three := 0, 3
	survey := explorestate.ExplorationView{SystemName: "Fixture", Bodies: []explorestate.BodyView{{BodyID: "7", Name: "Fixture 4", BioSignals: &zero}, {BodyID: "8", Name: "Fixture 5"}}}
	external := community.View{Status: "cached", SystemName: "Fixture", SystemAddress: "77", Source: "spansh", Bodies: []explorestate.BodyView{{BodyID: "7", Name: "Fixture 4", BioSignals: &three}, {BodyID: "8", Name: "Fixture 5", BioSignals: &three}}}
	view := legacyExploration(survey)
	addCommunitySurveySignals(view, external, "Fixture", "77")
	rows := view["bodies"].([]map[string]any)
	if got := rows[0]["bioSignals"].(*int); got == nil || *got != 0 || rows[0]["bioSignalSource"] != nil {
		t.Fatalf("local zero replaced: %v", rows[0])
	}
	if got := rows[1]["bioSignals"].(*int); got == nil || *got != 3 || rows[1]["bioSignalSource"] != "SPANSH" {
		t.Fatalf("provider signal for an unknown body lost: %v", rows[1])
	}
	for body, kept := range map[string]bool{"Fixture 4": false, "Fixture 5": true} {
		route := map[string]any{"route": []map[string]any{{"address": "77", "system": "Fixture", "bioPotential": map[string]any{"body": body, "maxBase": 19e6}}}}
		addLegacyRouteSurveySignals(route, view, "77")
		if _, found := route["route"].([]map[string]any)[0]["bioPotential"]; found != kept {
			t.Errorf("provider potential of %s kept=%v, want %v", body, found, kept)
		}
	}
}
