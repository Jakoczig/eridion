package webapp

import (
	"testing"

	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"github.com/Jakoczig/eridion/go/internal/history"
)

// G4I item 3: before sampling, a plausible species on a body nobody had
// discovered (or set foot on) shows its own possible extra on System and
// Biologicals, marked plausible. Witnessed totals never include predictions,
// and astronomical and biological first discovery are separate evidence.
func TestPlausibleSpeciesFirstLoggedNeverSummed(t *testing.T) {
	const witnessed, predictedA, predictedB = "$Codex_Ent_Stratum_05_Name;", "$Codex_Ent_Bacterial_01_Name;", "$Codex_Ent_Tussocks_06_Name;"
	base := *fieldops.BioBaseValue(witnessed)
	yes, no := true, false
	survey := explorestate.ExplorationView{SystemName: "Fixture", Bodies: []explorestate.BodyView{
		// Discovered by someone else, but nobody had set foot on it.
		{BodyID: "3", Name: "Fixture 3", PreviouslyDiscovered: &yes, PreviouslyFootfalled: &no,
			Organisms: []explorestate.OrganismView{{SpeciesID: witnessed, Species: "Fixture species", Complete: false}}},
		// Discovered and footfalled: biological status unknown/unlikely.
		{BodyID: "4", Name: "Fixture 4", PreviouslyDiscovered: &yes, PreviouslyFootfalled: &yes},
	}}
	view := map[string]any{"bodies": []map[string]any{
		{"speciesDetail": []map[string]any{
			{"speciesId": witnessed, "isConfirmed": true},
			{"speciesId": predictedA, "isConfirmed": false},
			{"speciesId": predictedB, "isConfirmed": false},
		}},
		{"speciesDetail": []map[string]any{{"speciesId": predictedA, "isConfirmed": false}}},
	}}
	addLegacySystemFirstLogged(view, survey, fieldops.ProviderEvidence{}, history.OrganicSaleTotals{})
	summary, ok := view["bioFirstLogged"].(fieldops.BioValuation)
	if !ok || summary.Base != base || summary.FirstLoggedBonus != 4*base {
		t.Fatalf("witnessed summary %+v (predictions must not be summed)", summary)
	}
	rows := view["bodies"].([]map[string]any)
	detail := rows[0]["speciesDetail"].([]map[string]any)
	if detail[0]["firstLoggedBasis"] != "Nobody had set foot on this body before you (game journal)" || detail[0]["firstLoggedPlausible"] != nil {
		t.Fatalf("witnessed row %+v", detail[0])
	}
	for _, d := range detail[1:] {
		value := fieldops.BioBaseValue(d["speciesId"].(string))
		if d["firstLoggedPlausible"] != true || d["firstLogged"] != fieldops.FirstLoggedPossible || value == nil || d["firstLoggedBonus"] != 4**value {
			t.Fatalf("plausible row %+v", d)
		}
	}
	if d := rows[1]["speciesDetail"].([]map[string]any)[0]; d["firstLoggedBonus"] != nil || d["firstLogged"] == fieldops.FirstLoggedPossible {
		t.Fatalf("footfalled body produced a bonus: %+v", d)
	}

	bio := map[string]any{"organisms": []map[string]any{}, "predictions": []map[string]any{{"speciesId": predictedA}}}
	addLegacyBiologicalsFirstLoggedBody(bio, fieldops.WitnessedOrganism{BodyID: "3", PreviouslyDiscovered: &yes, PreviouslyFootfalled: &no}, fieldops.ProviderEvidence{})
	if p := bio["predictions"].([]map[string]any)[0]; p["firstLoggedPlausible"] != true || p["firstLoggedBonus"] != detail[1]["firstLoggedBonus"] {
		t.Fatalf("Biologicals disagree with System for a plausible species: %+v", p)
	}
	// A timeout or an incomplete reply is not evidence: no bonus.
	unknown := map[string]any{"predictions": []map[string]any{{"speciesId": predictedA}}}
	addLegacyBiologicalsFirstLoggedBody(unknown, fieldops.WitnessedOrganism{BodyID: "9"}, fieldops.ProviderEvidence{})
	if p := unknown["predictions"].([]map[string]any)[0]; p["firstLoggedBonus"] != nil || p["firstLogged"] != fieldops.FirstLoggedUnknown {
		t.Fatalf("missing evidence produced a plausible bonus: %+v", p)
	}
}

// G4I item 6: presence (signals), genus (own DSS) and species (sampler) are
// distinct. A prediction in a DSS-reported genus is "genus confirmed" on
// both System and Biologicals; one outside it is not.
func TestPredictedSpeciesCarryGenusConfirmation(t *testing.T) {
	three := 3
	survey := explorestate.ExplorationView{Bodies: []explorestate.BodyView{{BodyID: "1", BioSignals: &three, GenusIDs: []string{"$Codex_Ent_Stratum_Genus_Name;"}}}}
	view := map[string]any{"bodies": []map[string]any{{}}}
	candidates := map[string][]fieldops.Candidate{"1": {
		{Genus: "$Codex_Ent_Stratum_Genus_Name;", Symbol: "$Codex_Ent_Stratum_05_Name;", Name: "Stratum Fixture", Inference: fieldops.Possible},
		{Genus: "$Codex_Ent_Bacterial_Genus_Name;", Symbol: "$Codex_Ent_Bacterial_01_Name;", Name: "Bacterium Fixture", Inference: fieldops.Unknown},
	}}
	legacySurveyBiology(view, survey, candidates)
	detail := view["bodies"].([]map[string]any)[0]["speciesDetail"].([]map[string]any)
	if detail[0]["genusConfirmed"] != true || detail[1]["genusConfirmed"] != false {
		t.Fatalf("system rows %+v", detail)
	}
	bio := map[string]any{"predictions": []map[string]any{{"genusId": "$Codex_Ent_Stratum_Genus_Name;"}, {"genusId": "$Codex_Ent_Bacterial_Genus_Name;"}}}
	markGenusConfirmed(bio, survey.Bodies[0].GenusIDs)
	rows := bio["predictions"].([]map[string]any)
	if rows[0]["genusConfirmed"] != true || rows[1]["genusConfirmed"] != false {
		t.Fatalf("biologicals rows %+v", rows)
	}
}

// G4I P1-03: a Codex-identified species is labelled identified on System
// and Biologicals, is never "plausible", and never enters witnessed totals.
func TestCodexIdentifiedSpeciesStayOutOfTotals(t *testing.T) {
	const tubus = "$Codex_Ent_Tubus_01_Name;"
	no := false
	survey := explorestate.ExplorationView{Bodies: []explorestate.BodyView{{BodyID: "1", PreviouslyDiscovered: &no, CodexSpecies: []string{tubus}, CodexNames: []string{"Tubus Conifer"}}}}
	view := map[string]any{"bodies": []map[string]any{{}}}
	legacySurveyBiology(view, survey, map[string][]fieldops.Candidate{})
	addLegacySystemFirstLogged(view, survey, fieldops.ProviderEvidence{}, history.OrganicSaleTotals{})
	rows := view["bodies"].([]map[string]any)
	detail := rows[0]["speciesDetail"].([]map[string]any)
	if len(detail) != 1 || detail[0]["codexIdentified"] != true || detail[0]["isConfirmed"] != nil || detail[0]["firstLoggedPlausible"] != nil {
		t.Fatalf("codex row %+v", detail)
	}
	if view["bioFirstLogged"] != nil || rows[0]["bioValue"] != nil {
		t.Fatalf("an identified, unsampled species entered a total: %v %v", view["bioFirstLogged"], rows[0]["bioValue"])
	}
	bio := map[string]any{"predictions": []map[string]any{{"speciesId": tubus}}}
	markCodexIdentified(bio, survey.Bodies[0].CodexSpecies)
	addLegacyBiologicalsFirstLoggedBody(bio, fieldops.WitnessedOrganism{BodyID: "1", PreviouslyDiscovered: &no}, fieldops.ProviderEvidence{})
	if p := bio["predictions"].([]map[string]any)[0]; p["codexIdentified"] != true || p["firstLoggedPlausible"] != nil {
		t.Fatalf("Biologicals prediction %+v", p)
	}
}
