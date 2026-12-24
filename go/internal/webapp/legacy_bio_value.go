package webapp

import (
	"context"
	"slices"

	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/webapp/bioimages"
)

// First-logged credit estimates (G4H) for Route, System and Biologicals,
// all from fieldops.Valuate so the three pages agree.

// bioProviderEvidence is the stored first conclusive community answer for a
// system. Without community consent nothing is used.
func (s *Server) bioProviderEvidence(ctx context.Context, name, address string) fieldops.ProviderEvidence {
	if s.community == nil || address == "" {
		return fieldops.ProviderEvidence{}
	}
	if _, enabled := s.community.Revision(); !enabled {
		return fieldops.ProviderEvidence{}
	}
	e, ok := s.community.DiscoveryEvidence(ctx, name, address)
	if !ok {
		return fieldops.ProviderEvidence{}
	}
	return fieldops.ProviderEvidence{Status: e.Status, Checked: e.Checked, Bodies: e.Bodies}
}

func confirmedSales(t history.OrganicSaleTotals) fieldops.ConfirmedSales {
	return fieldops.ConfirmedSales{Value: t.Value, Bonus: t.Bonus, Species: t.Species}
}

// addLegacyRouteFirstLogged adds bioFirstLogged to each route stop with
// witnessed organisms.
func addLegacyRouteFirstLogged(route map[string]any, observations map[string][]explorestate.RouteSpecies, evidence func(name, address string) fieldops.ProviderEvidence, sales map[string]history.OrganicSaleTotals) {
	for _, row := range route["route"].([]map[string]any) {
		address, _ := row["address"].(string)
		name, _ := row["system"].(string)
		organisms := make([]fieldops.WitnessedOrganism, 0, len(observations[address]))
		for _, o := range observations[address] {
			organisms = append(organisms, fieldops.WitnessedOrganism{SpeciesID: o.SpeciesID, BodyID: o.BodyID, Analysed: o.Complete, PreviouslyDiscovered: o.PreviouslyDiscovered, PreviouslyFootfalled: o.PreviouslyFootfalled})
		}
		sold := sales[address]
		if len(organisms) == 0 && sold.Value == 0 {
			continue
		}
		v := fieldops.Valuate(organisms, evidence(name, address), confirmedSales(sold))
		if v.Base > 0 || v.ConfirmedSale > 0 {
			row["bioFirstLogged"] = v
		}
	}
}

// addLegacySystemFirstLogged adds the system summary and per-species
// eligibility for confirmed organisms on the System page.
func addLegacySystemFirstLogged(view map[string]any, survey explorestate.ExplorationView, evidence fieldops.ProviderEvidence, sold history.OrganicSaleTotals) {
	rows, _ := view["bodies"].([]map[string]any)
	all := []fieldops.WitnessedOrganism{}
	for i, body := range survey.Bodies {
		if i >= len(rows) {
			break
		}
		for _, o := range body.Organisms {
			if o.SpeciesID == "" {
				continue
			}
			all = append(all, fieldops.WitnessedOrganism{SpeciesID: o.SpeciesID, BodyID: body.BodyID, Analysed: o.Complete, PreviouslyDiscovered: body.PreviouslyDiscovered, PreviouslyFootfalled: body.PreviouslyFootfalled})
		}
		detail, _ := rows[i]["speciesDetail"].([]map[string]any)
		for _, d := range detail {
			confirmed, _ := d["isConfirmed"].(bool)
			identified, _ := d["codexIdentified"].(bool)
			markFirstLogged(d, fieldops.WitnessedOrganism{BodyID: body.BodyID, PreviouslyDiscovered: body.PreviouslyDiscovered, PreviouslyFootfalled: body.PreviouslyFootfalled}, evidence, !confirmed && !identified)
		}
	}
	if len(all) == 0 && sold.Value == 0 {
		return
	}
	if v := fieldops.Valuate(all, evidence, confirmedSales(sold)); v.Base > 0 || v.ConfirmedSale > 0 {
		view["bioFirstLogged"] = v
	}
}

// addLegacyBiologicalsFirstLogged marks each witnessed organism on the
// Biologicals page with its eligibility and potential bonus.
func addLegacyBiologicalsFirstLogged(result map[string]any, bodyID string, previouslyDiscovered *bool, evidence fieldops.ProviderEvidence) {
	addLegacyBiologicalsFirstLoggedBody(result, fieldops.WitnessedOrganism{BodyID: bodyID, PreviouslyDiscovered: previouslyDiscovered}, evidence)
}

// addLegacyBiologicalsFirstLoggedBody marks witnessed organisms and, before
// sampling, the plausible species predicted for the body (G4I). A plausible
// species carries its own potential bonus, labelled as plausible; it is
// never added to any total, since predictions exclude each other.
func addLegacyBiologicalsFirstLoggedBody(result map[string]any, body fieldops.WitnessedOrganism, evidence fieldops.ProviderEvidence) {
	organisms, _ := result["organisms"].([]map[string]any)
	for _, row := range organisms {
		markFirstLogged(row, body, evidence, false)
	}
	predictions, _ := result["predictions"].([]map[string]any)
	for _, row := range predictions {
		identified, _ := row["codexIdentified"].(bool)
		markFirstLogged(row, body, evidence, !identified)
	}
}

// markFirstLogged sets firstLogged, firstLoggedBasis and, when possible,
// firstLoggedBonus (4× base) on one species row. Plausible rows are marked
// so pages word them as conditional on the species being present.
func markFirstLogged(row map[string]any, body fieldops.WitnessedOrganism, evidence fieldops.ProviderEvidence, plausible bool) {
	id, _ := row["speciesId"].(string)
	o := body
	o.SpeciesID = id
	state, basis := fieldops.OrganismEligibility(o, evidence)
	row["firstLogged"], row["firstLoggedBasis"] = state, basis
	if plausible {
		row["firstLoggedPlausible"] = true
	}
	if value := fieldops.BioBaseValue(id); value != nil && state == fieldops.FirstLoggedPossible {
		row["firstLoggedBonus"] = 4 * *value
	}
}

// markGenusConfirmed labels predicted species whose genus the commander's
// own Detailed Surface Scan reported (SAASignalsFound Genuses): presence and
// genus are journal facts, the species is still a prediction (G4I).
func markGenusConfirmed(result map[string]any, genusIDs []string) {
	predictions, _ := result["predictions"].([]map[string]any)
	for _, row := range predictions {
		genus, _ := row["genusId"].(string)
		row["genusConfirmed"] = genus != "" && slices.Contains(genusIDs, genus)
	}
}

// markCodexIdentified labels predictions whose species a Codex entry for
// this body identified (G4I P1-03); they stay out of witnessed totals.
func markCodexIdentified(result map[string]any, species []string) {
	predictions, _ := result["predictions"].([]map[string]any)
	for _, row := range predictions {
		id, _ := row["speciesId"].(string)
		if id != "" && slices.Contains(species, id) {
			row["codexIdentified"] = true
		}
	}
}

// addLegacyBioImages restores the original page's species photographs
// (G4I). They are hosted by Canonn, so they are offered only while Canonn
// reads are allowed; otherwise the page keeps its placeholder icon.
func addLegacyBioImages(result map[string]any) {
	for _, key := range []string{"organisms", "predictions"} {
		rows, _ := result[key].([]map[string]any)
		for _, row := range rows {
			variant, _ := row["variant"].(string)
			species, _ := row["species"].(string)
			genus, _ := row["genus"].(string)
			if u := bioimages.URL(variant, species, genus); u != "" {
				row["imageUrl"] = u
			}
		}
	}
}
