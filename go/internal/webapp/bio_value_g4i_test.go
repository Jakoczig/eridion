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
