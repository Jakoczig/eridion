package webapp

import (
	"testing"

	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"github.com/Jakoczig/eridion/go/internal/history"
)

// G4H: diagnostics are host-local. LAN and gameplay displays cannot read
// logs, run tests or change logging; only the owner's launcher can.
func TestDiagnosticsAreLauncherOnly(t *testing.T) {
	launcher := socketPrincipal{role: "owner", scope: scopeLauncher}
	for _, name := range []string{"getGoDiagnostics", "testGoService", "testGoServices", "setGoVerboseLogging", "exportGoDiagnostics", "copyGoDiagnostics", "openGoLogFolder"} {
		for _, p := range []socketPrincipal{{role: "viewer", scope: scopeViewer, lan: true}, {role: "owner", scope: scopeGameplay}, {role: "viewer", scope: scopeViewer}} {
			if rpcAllowed(p, name) {
				t.Fatalf("%s allowed for %+v", name, p)
			}
		}
		if !rpcAllowed(launcher, name) {
			t.Fatalf("%s refused for the launcher", name)
		}
	}
}

// G4H: Route and Biologicals use the same model, so the same evidence gives
// the same bonus on both pages.
func TestFirstLoggedWiringAgreesAcrossPages(t *testing.T) {
	const species = "$Codex_Ent_Stratum_05_Name;"
	base := *fieldops.BioBaseValue(species)
	no := false
	evidence := fieldops.ProviderEvidence{Status: "not_recorded", Checked: map[string]string{"edsm": "no_record"}}
	route := map[string]any{"route": []map[string]any{{"address": "7", "system": "Fixture"}, {"address": "8", "system": "Other"}}}
	addLegacyRouteFirstLogged(route, map[string][]explorestate.RouteSpecies{"7": {{SpeciesID: species, BodyID: "3", Complete: true, PreviouslyDiscovered: &no}}},
		func(string, string) fieldops.ProviderEvidence { return evidence }, map[string]history.OrganicSaleTotals{})
	rows := route["route"].([]map[string]any)
	v, ok := rows[0]["bioFirstLogged"].(fieldops.BioValuation)
	if !ok || v.FirstLoggedBonus != 4*base || v.AnalysedUnsold != base || rows[1]["bioFirstLogged"] != nil {
		t.Fatalf("route valuation: %+v / %+v", rows[0], rows[1])
	}
	bio := map[string]any{"organisms": []map[string]any{{"speciesId": species}}}
	addLegacyBiologicalsFirstLogged(bio, "3", &no, fieldops.ProviderEvidence{})
	organism := bio["organisms"].([]map[string]any)[0]
	if organism["firstLogged"] != fieldops.FirstLoggedPossible || organism["firstLoggedBonus"] != v.FirstLoggedBonus {
		t.Fatalf("biologicals disagree with route: %+v", organism)
	}
	unknown := map[string]any{"organisms": []map[string]any{{"speciesId": species}}}
	addLegacyBiologicalsFirstLogged(unknown, "3", nil, fieldops.ProviderEvidence{})
	if row := unknown["organisms"].([]map[string]any)[0]; row["firstLogged"] != fieldops.FirstLoggedUnknown || row["firstLoggedBonus"] != nil {
		t.Fatalf("unavailable evidence produced a bonus: %+v", row)
	}
}
