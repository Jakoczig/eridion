package fieldops

import (
	"strings"
	"testing"
)

// G4H first-logged valuation: known, unrecorded and unavailable provider
// evidence, journal precedence, sales and no inflation.
func TestFirstLoggedValuation(t *testing.T) {
	const a, b = "$Codex_Ent_Stratum_05_Name;", "$Codex_Ent_SeedABCD_03_Name;"
	va, vb := *BioBaseValue(a), *BioBaseValue(b)
	no, yes := false, true
	unrecorded := ProviderEvidence{Status: "not_recorded", Checked: map[string]string{"edsm": "no_record"}}
	recorded := ProviderEvidence{Status: "recorded", Checked: map[string]string{"spansh": "record"}, Bodies: []string{"5"}}
	for _, tc := range []struct {
		name      string
		organisms []WitnessedOrganism
		evidence  ProviderEvidence
		sales     ConfirmedSales
		want      BioValuation
		basis     string
	}{
		{"unrecorded system", []WitnessedOrganism{{SpeciesID: a, BodyID: "5"}}, unrecorded, ConfirmedSales{},
			BioValuation{Base: va, FirstLoggedBonus: 4 * va, PotentialTotal: 5 * va, FirstLogged: FirstLoggedPossible}, "No system record in EDSM (Spansh not checked)"},
		{"recorded body: unknown, no bonus", []WitnessedOrganism{{SpeciesID: a, BodyID: "5"}}, recorded, ConfirmedSales{},
			BioValuation{Base: va, FirstLogged: FirstLoggedUnknown}, "species records unknown"},
		{"recorded system, unrecorded body", []WitnessedOrganism{{SpeciesID: a, BodyID: "7"}}, recorded, ConfirmedSales{},
			BioValuation{Base: va, FirstLoggedBonus: 4 * va, PotentialTotal: 5 * va, FirstLogged: FirstLoggedPossible}, "this body has no record"},
		{"unavailable provider is not evidence", []WitnessedOrganism{{SpeciesID: a, BodyID: "5"}}, ProviderEvidence{}, ConfirmedSales{},
			BioValuation{Base: va, FirstLogged: FirstLoggedUnknown}, "No conclusive community answer"},
		{"journal undiscovered beats a later provider record", []WitnessedOrganism{{SpeciesID: a, BodyID: "5", PreviouslyDiscovered: &no}}, recorded, ConfirmedSales{},
			BioValuation{Base: va, FirstLoggedBonus: 4 * va, PotentialTotal: 5 * va, FirstLogged: FirstLoggedPossible}, "game journal"},
		{"journal discovered beats provider absence", []WitnessedOrganism{{SpeciesID: a, BodyID: "5", PreviouslyDiscovered: &yes}}, unrecorded, ConfirmedSales{},
			BioValuation{Base: va, FirstLogged: FirstLoggedUnlikely}, "discovered before your scan"},
		{"mixed: only eligible organisms get the bonus", []WitnessedOrganism{{SpeciesID: a, BodyID: "5", PreviouslyDiscovered: &no}, {SpeciesID: b, BodyID: "6", PreviouslyDiscovered: &yes}}, ProviderEvidence{}, ConfirmedSales{},
			BioValuation{Base: va + vb, FirstLoggedBonus: 4 * va, PotentialTotal: 5*va + vb, FirstLogged: FirstLoggedPossible}, "game journal"},
		{"analysed unsold and sold", []WitnessedOrganism{{SpeciesID: a, BodyID: "5", Analysed: true}, {SpeciesID: b, BodyID: "5", Analysed: true}}, unrecorded,
			ConfirmedSales{Value: vb, Bonus: 4 * vb, Species: []string{b}},
			BioValuation{Base: va + vb, AnalysedUnsold: va, FirstLoggedBonus: 4 * va, PotentialTotal: va + vb + 4*va, ConfirmedSale: vb, ConfirmedBonus: 4 * vb, FirstLogged: FirstLoggedPossible}, "No system record"},
		{"duplicate observations are not double counted", []WitnessedOrganism{{SpeciesID: a, BodyID: "5"}, {SpeciesID: a, BodyID: "5"}}, ProviderEvidence{}, ConfirmedSales{},
			BioValuation{Base: va, FirstLogged: FirstLoggedUnknown}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Valuate(tc.organisms, tc.evidence, tc.sales)
			basis := got.Basis
			got.Basis = ""
			if got != tc.want {
				t.Fatalf("got %+v\nwant %+v", got, tc.want)
			}
			if tc.basis != "" && !strings.Contains(basis, tc.basis) {
				t.Fatalf("basis %q lacks %q", basis, tc.basis)
			}
		})
	}
}
