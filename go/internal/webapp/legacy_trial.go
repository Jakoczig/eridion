package webapp

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/catalog"
	"github.com/Jakoczig/eridion/go/internal/community"
	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"github.com/Jakoczig/eridion/go/internal/gamestate"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/navcontext"
	"github.com/Jakoczig/eridion/go/internal/navstate"
	"github.com/Jakoczig/eridion/go/internal/paritystate"
)

// The event store uses fixed-width nanoseconds for ordering. The live survey
// uses RFC3339Nano's shortest form, so match the observed instant.
func sameJournalInstant(stored, observed string) bool {
	if stored == "" || observed == "" {
		return false
	}
	if stored == observed {
		return true
	}
	a, errA := time.Parse(time.RFC3339Nano, stored)
	b, errB := time.Parse(time.RFC3339Nano, observed)
	return errA == nil && errB == nil && a.Equal(b)
}

func legacyBiology(v map[string]any) map[string]any {
	observed, _ := v["confirmed"].([]explorestate.OrganismView)
	seen := make(map[string]bool, len(observed))
	for _, organism := range observed {
		seen[organism.SpeciesID] = true
	}
	predictions := []map[string]any{}
	candidates, _ := v["candidates"].([]fieldops.Candidate)
	for _, c := range candidates {
		if c.Inference == fieldops.Excluded || seen[c.Symbol] {
			continue
		}
		predictions = append(predictions, map[string]any{
			"genus": fieldops.GenusName(c.Genus), "genusId": c.Genus, "species": c.Name, "speciesId": c.Symbol, "reward": c.BaseValue, "colonyDistance": c.MinimumM, "evidenceState": c.Inference,
		})
	}
	organisms := []map[string]any{}
	samples, _ := v["samples"].([]history.BioSample)
	spacing, _ := v["liveSpacing"].(fieldops.Spacing)
	radar, hasRadar := v["legacyRadar"].(gamestate.LegacyBioRadar)
	for _, o := range observed {
		if o.Species == "" {
			continue
		}
		progress := []map[string]any{}
		var session, source string
		for _, sample := range samples {
			if sample.Species != o.SpeciesID || sample.Variant != o.VariantID || sample.Session == "" {
				continue
			}
			if session == "" {
				if !sameJournalInstant(sample.At, o.LastObservedAt) {
					if sample.Stage == "Analyse" {
						continue // an Analyse the reducer did not accept for this organism
					}
					break
				}
				session, source = sample.Session, sample.Source
			}
			if sample.Session != session || sample.Source != source {
				break
			}
			progress = append(progress, map[string]any{"scanType": sample.Stage, "timestamp": sample.At})
			if sample.Stage == "Log" || len(progress) == 4 {
				break
			}
		}
		progress = legacyScanProgress(progress)
		row := map[string]any{"genus": o.Genus, "species": o.Species, "variant": o.Variant,
			"isComplete": o.Complete, "scanProgress": progress, "scanPositions": []any{},
			"colonyDistance": fieldops.MinimumDistance(o.GenusID),
			"genusId":        o.GenusID, "speciesId": o.SpeciesID, "variantId": o.VariantID,
			"reward": fieldops.BioBaseValue(o.SpeciesID)}
		if !o.Complete && len(progress) > 0 && len(samples) > 0 && samples[0].Species == o.SpeciesID &&
			samples[0].Variant == o.VariantID && sameJournalInstant(samples[0].At, o.LastObservedAt) && spacing.AllLocationsKnown && spacing.RemainingM != nil {
			row["g4bNearestScanDistance"] = spacing.DistanceM
			row["g4bDistanceRemaining"] = spacing.RemainingM
			if len(radar.Points) == len(progress) {
				positions := make([]map[string]float64, 0, len(radar.Points))
				for _, point := range radar.Points {
					positions = append(positions, map[string]float64{"lat": point.Latitude, "lon": point.Longitude})
				}
				row["scanPositions"] = positions
			}
		}
		organisms = append(organisms, row)
	}
	result := map[string]any{"g4bAuthoritative": true, "bodyName": v["bodyName"], "bioSignalCount": v["signals"], "organisms": organisms, "predictions": predictions}
	if hasRadar {
		result["planetRadius"] = radar.Player.Radius
		player := map[string]float64{"lat": radar.Player.Latitude, "lon": radar.Player.Longitude}
		if radar.Heading != nil {
			player["heading"] = *radar.Heading
		}
		result["player"] = player
	}
	return result
}

// legacyScanProgress turns one witnessed cycle (newest first) into the
// original three-pip progress list. Accepted orders are Log, Sample,
// [Sample], [Analyse]: the game logs the third sample as a second Sample and
// writes Analyse separately. Analyse marks the last pip instead of adding a
// fourth, so the original "n / 3" counter never exceeds three.
func legacyScanProgress(newestFirst []map[string]any) []map[string]any {
	n := len(newestFirst)
	if n == 0 || newestFirst[n-1]["scanType"] != "Log" {
		return nil
	}
	cycle := make([]map[string]any, n)
	for i := range newestFirst {
		cycle[n-1-i] = newestFirst[i]
	}
	out := []map[string]any{cycle[0]}
	sampled, analysed := 0, false
	for _, step := range cycle[1:] {
		switch {
		case !analysed && step["scanType"] == "Sample" && sampled < 2:
			sampled++
			out = append(out, step)
		case !analysed && step["scanType"] == "Analyse" && sampled > 0:
			analysed = true
			if len(out) < 3 {
				out = append(out, step)
			} else {
				out[2] = map[string]any{"scanType": "Analyse", "timestamp": step["timestamp"]}
			}
		default:
			return nil
		}
	}
	return out
}

// Translate witnessed survey fields. Legacy credit thresholds and species
// predictions have distinct semantics and are left to a separate adapter.
func legacyExploration(v explorestate.ExplorationView) map[string]any {
	bodies := make([]map[string]any, 0, len(v.Bodies))
	for _, b := range v.Bodies {
		var mass *float64
		if b.Details != nil {
			mass = b.Details.MassEarths
			if b.Details.IsStar {
				mass = b.Details.MassSolar
			}
		}
		bodies = append(bodies, map[string]any{
			"bodyId": b.BodyID, "name": b.Name, "subType": b.Kind,
			"g4bMass":    mass,
			"isStar":     b.Details != nil && b.Details.IsStar,
			"isLandable": b.Landable, "isTerraformable": b.Terraformable,
			"gravity": b.GravityG, "volcanismType": b.Volcanism,
			"bioSignals": b.BioSignals, "wasMapped": b.DSSMapped,
		})
	}
	return map[string]any{"name": v.SystemName, "bodies": bodies, "bodyCount": v.ReportedBodyCount, "bodiesFound": len(bodies)}
}

func addCommunitySurveySignals(view map[string]any, external community.View, name, address string) {
	if view["name"] != name || !history.EqualAstronomyIdentity(name, address, external.SystemName, external.SystemAddress) ||
		(external.Status != "cached" && external.Status != "stale") {
		return
	}
	bodies := make(map[string]explorestate.BodyView, len(external.Bodies))
	for _, body := range external.Bodies {
		bodies[body.BodyID] = body
	}
	for _, row := range view["bodies"].([]map[string]any) {
		id, _ := row["bodyId"].(string)
		signals, _ := row["bioSignals"].(*int)
		b, ok := bodies[id]
		if !ok || !strings.EqualFold(row["name"].(string), b.Name) || signals != nil || b.BioSignals == nil {
			continue
		}
		row["bioSignals"] = b.BioSignals
		source := external.Source
		if b.Details != nil {
			if evidence := b.Details.FieldEvidence["bioSignals"]; evidence.Provider != "" {
				source = evidence.Provider
			} else if b.Details.SignalProvider != "" {
				source = b.Details.SignalProvider
			}
		}
		row["bioSignalSource"] = strings.ToUpper(source)
		if external.Status == "stale" {
			row["bioSignalSource"] = strings.ToUpper(source) + " (stale)"
		}
	}
}

func legacySurveyBiology(view map[string]any, survey explorestate.ExplorationView, candidates map[string][]fieldops.Candidate) {
	rows, _ := view["bodies"].([]map[string]any)
	for i, body := range survey.Bodies {
		detail := []map[string]any{}
		confirmed := make(map[string]bool)
		var knownValue float64
		for _, o := range body.Organisms {
			if o.SpeciesID == "" {
				continue
			}
			reward := fieldops.BioBaseValue(o.SpeciesID)
			detail = append(detail, map[string]any{"genus": o.Genus, "species": o.Species, "variant": o.Variant,
				"genusId": o.GenusID, "speciesId": o.SpeciesID, "variantId": o.VariantID,
				"isConfirmed": true, "isScanned": o.Complete, "samples": o.Samples, "reward": reward})
			if reward != nil && !confirmed[o.SpeciesID] {
				knownValue += *reward
			}
			confirmed[o.SpeciesID] = true
		}
		listed := map[string]bool{}
		for _, c := range candidates[body.BodyID] {
			if confirmed[c.Symbol] || (c.Inference == fieldops.Excluded && !slices.Contains(body.CodexSpecies, c.Symbol)) {
				continue
			}
			listed[c.Symbol] = true
			detail = append(detail, map[string]any{"genus": fieldops.GenusName(c.Genus), "genusId": c.Genus,
				"species": c.Name, "speciesId": c.Symbol, "reward": c.BaseValue, "evidenceState": c.Inference,
				"genusConfirmed": slices.Contains(body.GenusIDs, c.Genus), "codexIdentified": slices.Contains(body.CodexSpecies, c.Symbol)})
		}
		// Species identified by a Codex entry for this body but not
		// predicted (G4I P1-03): identified, not sampled.
		for i, symbol := range body.CodexSpecies {
			reward := fieldops.BioBaseValue(symbol)
			if confirmed[symbol] || listed[symbol] || reward == nil || i >= len(body.CodexNames) {
				continue
			}
			name := body.CodexNames[i]
			genus, _, _ := strings.Cut(name, " ")
			row := map[string]any{"genus": genus, "species": name, "speciesId": symbol, "reward": reward, "codexIdentified": true}
			// The catalogue genus, so a Codex-identified species occupies
			// the same genus as its predicted alternatives (G4I).
			if id := fieldops.SpeciesGenus(symbol); id != "" {
				row["genusId"] = id
				if label := fieldops.GenusName(id); label != "" {
					row["genus"] = label
				}
			}
			detail = append(detail, row)
		}
		if len(detail) > 0 {
			rows[i]["speciesDetail"] = detail
		}
		if knownValue > 0 {
			rows[i]["bioValue"] = knownValue
		}
	}
}

func legacyFuelEvidence(v paritystate.View) map[string]any {
	// 13 December: the same verified evidence as the current jump range
	// (jump_range.go). The mass is unladen + cargo + main tank fuel; the
	// reserve tank is not part of it (physical validation).
	in, scoop, note := rangeEvidence(v)
	if note != "" {
		return nil
	}
	if ship := v.Ship; ship.FuelCapacityT == nil {
		return nil
	}
	input := map[string]any{
		"symbol": in.Drive, "moduleId": in.DriveID, "scoop": scoop, "engineered": in.OptimalMass > 0 || in.MaxFuelPerJump > 0,
		"booster": in.Booster, "boosterId": in.BoosterID,
		"dryMass": in.UnladenMass + in.CargoMass, "fuelCapacity": v.Ship.FuelCapacityT,
		"availableFuel": in.MainFuel,
	}
	if in.OptimalMass > 0 {
		input["optimalMass"] = in.OptimalMass
	}
	if in.MaxFuelPerJump > 0 {
		input["maxFuelPerJump"] = in.MaxFuelPerJump
	}
	return input
}

// rounded keeps two decimals for display; nil stays nil.
func rounded(v *float64) *float64 {
	if v == nil {
		return nil
	}
	r := math.Round(*v*100) / 100
	return &r
}

func legacyLocker(v paritystate.InventoryView) map[string]any {
	if v.ShipLockerState != "known" && v.ShipLockerState != "partial" {
		return map[string]any{}
	}
	items := []map[string]any{}
	counts := map[string]int{}
	types := map[string]string{"consumables": "Consumable", "items": "Goods", "components": "Component", "data": "Data"}
	for _, item := range v.Items {
		if item.Location != "shiplocker" || types[item.Category] == "" {
			continue
		}
		name := item.Label
		if name == "" {
			name = item.Name
		}
		items = append(items, map[string]any{"name": name, "count": item.Count, "type": types[item.Category]})
		counts[item.Category] += item.Count
	}
	counts["goods"] = counts["items"]
	return map[string]any{"items": items, "counts": counts}
}

func legacySystem(p *navcontext.Point) map[string]any {
	if p == nil || p.Name == "" {
		return map[string]any{"name": "Unknown", "unknownSystem": true}
	}
	// Omit stars until a verified orbital hierarchy can be supplied. The
	// original component uses its telemetry-unavailable state for this shape.
	system := map[string]any{"name": p.Name, "position": p.Coordinates, "security": p.Security, "objectsInSystem": []any{}}
	if p.Government != "" {
		system["government"] = p.Government
	}
	if p.Allegiance != "" {
		system["allegiance"] = p.Allegiance
	}
	return system
}

func legacyOrbitalSystem(p *navcontext.Point, survey explorestate.ExplorationView) map[string]any {
	system := legacySystem(p)
	if p == nil || !strings.EqualFold(p.Name, survey.SystemName) {
		return system
	}
	bodies := make([]map[string]any, 0, len(survey.Bodies))
	for _, b := range survey.Bodies {
		if b.Details == nil || b.BodyID == "" {
			continue
		}
		d := b.Details
		kind := "Planet"
		if d.IsStar {
			kind = "Star"
		}
		parents := make([]map[string]string, 0, len(d.Parents))
		for _, parent := range d.Parents {
			parents = append(parents, map[string]string{parent.Kind: parent.BodyID})
		}
		body := map[string]any{
			"name": b.Name, "bodyId": b.BodyID, "id64": "journal-" + b.BodyID,
			"type": kind, "subType": b.Kind, "parents": parents, "radius": d.RadiusKM,
			"distanceToArrival": b.DistanceLS, "isLandable": b.Landable,
			"gravity": b.GravityG, "surfaceTemperature": d.TemperatureK,
			"solarMasses": d.MassSolar, "luminosity": d.Luminosity,
			"orbitalPeriod": d.OrbitalDays, "axialTilt": d.AxialTiltDegrees,
			"semiMajorAxis": d.SemiMajorAU, "argOfPeriapsis": nil,
			"atmosphereType": b.Atmosphere, "surfacePressure": d.PressureATM,
			"volcanismType": b.Volcanism, "biologicalGenuses": b.Genuses,
			"signals": map[string]any{"biological": b.BioSignals, "geological": b.GeoSignals},
		}
		if b.DSSMapped {
			body["mapped"] = true
		}
		if b.Terraformable != nil {
			if *b.Terraformable {
				body["terraformingState"] = "Terraformable"
			} else {
				body["terraformingState"] = "Not terraformable"
			}
		}
		if len(d.AtmosphereComposition) != 0 {
			gases := make(map[string]float64, len(d.AtmosphereComposition))
			for _, gas := range d.AtmosphereComposition {
				gases[gas.Name] = gas.Percent
			}
			body["atmosphereComposition"] = gases
		}
		if d.IsStar && d.RadiusKM != nil {
			body["solarRadius"] = *d.RadiusKM / 696340
		}
		bodies = append(bodies, body)
	}
	if len(bodies) > 0 {
		system["g4bOrbitalInput"] = true
		system["bodies"] = bodies
	}
	return system
}

// Supplement journal observations with an identity-matched, fresh cached
// community view. The dashboard receives its existing orbital input shape.
func legacyOrbitalWithCommunity(p *navcontext.Point, survey explorestate.ExplorationView, external community.View) map[string]any {
	if p == nil || p.Address == "" || external.SystemAddress != p.Address ||
		!strings.EqualFold(external.SystemName, p.Name) || (external.Status != "cached" && external.Status != "stale") {
		return legacyOrbitalSystem(p, survey)
	}
	if !strings.EqualFold(survey.SystemName, p.Name) {
		survey = explorestate.ExplorationView{SystemName: p.Name}
	}
	bodies := append([]explorestate.BodyView(nil), survey.Bodies...)
	seen := make(map[string]bool, len(bodies))
	for _, body := range bodies {
		seen[body.BodyID] = true
	}
	for _, body := range external.Bodies {
		if body.BodyID != "" && !seen[body.BodyID] {
			bodies = append(bodies, body)
			seen[body.BodyID] = true
		}
	}
	survey.Bodies = bodies
	result := legacyOrbitalSystem(p, survey)
	stations := make([]map[string]any, 0, len(external.Stations))
	if external.Status == "stale" {
		result["communityStatus"] = "stale astronomical cache"
	}
	for _, station := range external.Stations {
		if external.Status != "cached" {
			continue
		}
		if station.Name == "" || station.Type == "" || station.DistanceLS == nil {
			continue
		}
		id := "station:" + station.Name
		stations = append(stations, map[string]any{"id64": id, "bodyId": id, "name": station.Name, "type": station.Type, "distanceToArrival": station.DistanceLS})
	}
	if _, ok := result["bodies"]; ok && len(stations) != 0 {
		result["stations"] = stations
	}
	return result
}

func (s *Server) legacyOrbitalView(point *navcontext.Point, survey explorestate.ExplorationView) map[string]any {
	if point == nil || s.community == nil || point.Name == "" {
		return legacyOrbitalSystem(point, survey)
	}
	if point.Address != "" {
		return legacyOrbitalWithCommunity(point, survey, s.community.View(point.Name, point.Address))
	}
	external := s.community.Named(point.Name)
	if (external.Status != "cached" && external.Status != "stale") || external.SystemAddress == "" {
		return legacyOrbitalSystem(nil, explorestate.ExplorationView{})
	}
	p := navcontext.Point{Name: external.SystemName, Address: external.SystemAddress, Coordinates: external.Coordinates}
	return legacyOrbitalWithCommunity(&p, survey, external)
}

// addLegacyNavigationState says whether the system is the commander's current
// one, so that a display can tell following from inspecting, and how much of it
// the journal reports as scanned. What is not known is left out.
func addLegacyNavigationState(system map[string]any, point, current *navcontext.Point, survey explorestate.ExplorationView) {
	if system["unknownSystem"] == true || point == nil {
		return
	}
	if current != nil && current.Name != "" {
		same := strings.EqualFold(point.Name, current.Name)
		if point.Address != "" && current.Address != "" {
			same = point.Address == current.Address
		}
		system["currentSystem"] = same
	}
	if !strings.EqualFold(survey.SystemName, point.Name) {
		return
	}
	scanned := 0
	for _, body := range survey.Bodies {
		// Belt clusters have no kind and are not in the game's body count.
		if body.Details != nil && body.Kind != "" {
			scanned++
		}
	}
	switch {
	case survey.AllBodiesFound:
		system["scanPercentComplete"] = 100
	case scanned > 0 && survey.ReportedBodyCount != nil && *survey.ReportedBodyCount > 0:
		system["scanPercentComplete"] = min(100, max(1, 100*scanned / *survey.ReportedBodyCount))
	}
}

// legacyRoute lists every system of the plotted route. Positions belong to the
// route; the context's points only fill in for a route restored without them.
// A distance is null while it is unknown.
func legacyRoute(n navstate.NavigationView, v navcontext.View) map[string]any {
	points := make(map[string]navcontext.Point, len(v.Points))
	for _, p := range v.Points {
		if p.Address != "" {
			points[p.Address] = p
		}
	}
	rows := make([]map[string]any, 0, len(n.Hops))
	var destination any
	for i, hop := range n.Hops {
		position := hop.Coordinates
		if position == nil {
			position = points[hop.Address].Coordinates
		}
		var distance any
		if position != nil && v.Current != nil && v.Current.Coordinates != nil {
			a, b := *position, *v.Current.Coordinates
			distance = math.Hypot(math.Hypot(a[0]-b[0], a[1]-b[1]), a[2]-b[2])
		}
		row := map[string]any{"system": hop.Name, "address": hop.Address, "position": position, "starClass": hop.StarClass, "distance": distance, "isCurrentSystem": hop.IsCurrent}
		rows = append(rows, row)
		if i == len(n.Hops)-1 {
			destination = row
		}
	}
	return map[string]any{"currentSystem": legacySystem(v.Current), "destination": destination, "jumpsToDestination": n.RemainingJumps, "route": rows, "inSystemOnRoute": n.RemainingJumps != nil}
}

func legacyExplorationRoute(n navstate.NavigationView, v navcontext.View, survey explorestate.ExplorationView) map[string]any {
	result := legacyRoute(n, v)
	rows := result["route"].([]map[string]any)
	for i, row := range rows {
		hop := n.Hops[i]
		row["jumpNumber"] = i
		row["hopDistance"] = hop.DistanceFromPreviousLY
		row["isScoopable"] = len(hop.StarClass) == 1 && strings.Contains("OBAFGKM", hop.StarClass)
		row["bodyStatus"] = "unknown"
		if hop.IsCurrent && hop.Name == survey.SystemName && survey.ReportedBodyCount != nil {
			row["bodyCount"] = survey.ReportedBodyCount
			row["bodyCountSource"] = "journal"
			row["scanProgress"] = survey.FSSProgress
			if len(survey.Bodies) > 0 {
				row["bodyStatus"] = "partial"
				row["bodyStatusText"] = "Survey data available"
			}
		}
	}
	return result
}

// Route uses the same current-system signal fields as the System page. The
// total covers only identified bodies with reported signals.
func addLegacyRouteSurveySignals(route, survey map[string]any, address string) {
	total, observed := 0, false
	communityEvidence := false
	for _, row := range survey["bodies"].([]map[string]any) {
		if signals, _ := row["bioSignals"].(*int); signals != nil {
			observed = true
			total += *signals
			communityEvidence = communityEvidence || row["bioSignalSource"] != nil
		}
	}
	if !observed {
		return
	}
	evidence := "Journal signals on observed bodies"
	if communityEvidence {
		evidence = "Journal or community signals on identified bodies"
	}
	for _, row := range route["route"].([]map[string]any) {
		if address != "" && row["address"] == address && row["system"] == survey["name"] {
			row["valuableBiologicals"] = total
			row["bioSignalEvidence"] = evidence
			if p, _ := row["bioPotential"].(map[string]any); p != nil && knownWithoutBiology(survey, p["body"]) {
				delete(row, "bioPotential")
			}
		}
	}
}

// knownWithoutBiology: the commander's own scan says the body a provider
// record predicts biology for has none. The newer local evidence wins.
func knownWithoutBiology(survey map[string]any, body any) bool {
	for _, row := range survey["bodies"].([]map[string]any) {
		if signals, _ := row["bioSignals"].(*int); signals != nil && *signals == 0 && row["name"] == body && row["bioSignalSource"] == nil {
			return true
		}
	}
	return false
}

// The original route compares estimated base value with the estimated base
// value already analysed. Sale receipts and discovery bonuses are distinct.
func addLegacyRouteBioValue(route map[string]any, observations map[string][]explorestate.RouteSpecies) {
	for _, row := range route["route"].([]map[string]any) {
		address, _ := row["address"].(string)
		var observed, analysed float64
		known := 0
		for _, species := range observations[address] {
			value := fieldops.BioBaseValue(species.SpeciesID)
			if value == nil {
				continue
			}
			known++
			observed += *value
			if species.Complete {
				analysed += *value
			}
		}
		if observed > 0 {
			row["bioValue"] = observed
			row["bioValueExtracted"] = analysed
			row["bioValueCoverage"] = fmt.Sprintf("%d of %d witnessed observations", known, len(observations[address]))
		}
	}
}

// addLegacyRouteCommunity adds each stop's community evidence (G4I): body
// coverage, the cartographic estimate of scanning and mapping the recorded
// bodies (no discovery bonus: a provider record proves the bodies are known),
// community-reported biological signals and EDSM's first submitter of the
// main star. Unknown, unrecorded, incomplete and complete are distinct.
func addLegacyRouteCommunity(route map[string]any, summaries func(map[string]string) map[string]community.RouteSummary) {
	systems := make(map[string]string)
	for _, row := range route["route"].([]map[string]any) {
		systems[row["address"].(string)] = row["system"].(string)
	}
	byAddress := summaries(systems)
	for _, row := range route["route"].([]map[string]any) {
		address, _ := row["address"].(string)
		summary, ok := byAddress[address]
		if !ok {
			continue
		}
		source := "EDSM"
		if summary.Source == "spansh" {
			source = "Spansh"
		}
		journal := row["bodyCount"] != nil
		switch summary.Status {
		case "unrecorded":
			if !journal {
				row["bodyStatus"] = "unrecorded"
				row["bodyStatusText"] = "Unrecorded"
				row["bodyStatusTitle"] = "Neither Spansh nor EDSM has a record of this system"
			}
			continue
		case "complete":
			if !journal {
				row["bodyStatus"] = "complete"
				row["bodyStatusText"] = fmt.Sprintf("%d %s", summary.Bodies, map[bool]string{true: "body", false: "bodies"}[summary.Bodies == 1])
			}
		default:
			if !journal {
				row["bodyStatus"] = "partial"
				if summary.Reported != nil && *summary.Reported > summary.Bodies {
					row["bodyStatusText"] = fmt.Sprintf("%d/%d recorded", summary.Bodies, *summary.Reported)
				} else if summary.Bodies == 0 {
					row["bodyStatusText"] = "No bodies recorded"
				} else {
					row["bodyStatusText"] = fmt.Sprintf("%d recorded · incomplete", summary.Bodies)
				}
			}
		}
		title := source + " community record"
		if summary.Status != "complete" {
			title += "; incomplete, so values cover only the recorded bodies"
		}
		if summary.Stale {
			title += " (older cached copy)"
		}
		if !journal {
			row["bodyStatusTitle"] = title
			if summary.Reported != nil {
				row["bodyCount"] = *summary.Reported
			} else {
				row["bodyCount"] = summary.Bodies
			}
			row["bodyCountSource"] = source + " community record"
		}
		// With journal survey data the display uses the journal's own values
		// (journal evidence wins over provider records).
		if summary.Value > 0 && !journal {
			row["bodyValue"] = summary.Value
			row["bodyValueBasis"] = "Scan and map every recorded body, without first-discovery bonuses. " + title
			row["valuableBodies"] = summary.ValuableBodies
		}
		if summary.BioSignals != nil && row["valuableBiologicals"] == nil {
			row["valuableBiologicals"] = *summary.BioSignals
			row["bioSignalEvidence"] = "Biological signals reported by " + source
		}
		if summary.Discoverer != "" {
			row["discoverer"] = summary.Discoverer
		}
		if p := summary.BioPotential; p != nil {
			// A prediction from the record (G4I P1-03); never a total.
			row["bioPotential"] = map[string]any{"maxBase": p.MaxBase, "species": p.Species, "body": p.Body, "signalBodies": p.SignalBodies, "source": source}
		}
	}
}

// legacyShip converts only witnessed and catalogue-resolved values. It does not
// expose raw Loadout records or attempt to reconstruct engineering multipliers.
func legacyShip(v paritystate.View, boost navstate.JumpBoost) map[string]any {
	if v.Ship.Controlled == "vessel" && v.Ship.Vessel != nil {
		return legacyVessel(v)
	}
	modules := legacyModules(v.Modules)
	jump := chargedJumpRange(v, boost)
	shipType := catalog.ShipDisplayName(v.Ship.ShipType)
	if shipType == "" {
		shipType = "Unknown"
	}
	pips := map[string]any{}
	if p := v.Status.Pips; p != nil {
		pips["systems"], pips["engines"], pips["weapons"] = p.Sys*2, p.Eng*2, p.Wep*2
	}
	cargo := []map[string]any{}
	for _, item := range v.Cargo.Items {
		name := item.Label
		if name == "" {
			name = item.Name
		}
		cargo = append(cargo, map[string]any{"name": name, "count": item.Count, "mission": item.Mission, "stolen": item.Stolen != nil && *item.Stolen > 0})
	}
	// 17 December: the ship's own name and identifier as the journal
	// reported them for this ship ("" when it has none); the Ship page shows
	// the model when there is no name. (Previously fixed "Unknown".)
	return map[string]any{
		"type": shipType, "name": v.Ship.ShipName, "ident": v.Ship.ShipIdent, "armour": "Unknown",
		"modules": modules, "pips": pips, "fuelLevel": v.Status.FuelMainT,
		"fuelReservoir": v.Status.FuelReservoirT, "fuelCapacity": v.Ship.FuelCapacityT,
		"maxJumpRange": v.Ship.MaxJumpRangeLY, "rebuy": v.Ship.RebuyCredits,
		// 13 December: the current range (fuel, cargo, loadout); nil when it
		// cannot be calculated, never the theoretical maximum. 1.0.2: it
		// includes the charge for the next jump, named beside it with the
		// range without it (as in shipTelemetryView).
		"currentJumpRange": rounded(jump.RangeLY), "currentJumpRangeNote": jump.Note,
		"jumpCharge": jump.Charge, "jumpChargeMultiplier": jump.Multiplier, "ordinaryJumpRange": rounded(jump.OrdinaryLY),
		"onBoard": v.Status.Flags != nil && v.Status.Flags.InMainShip,
		"cargo":   map[string]any{"capacity": v.Ship.CargoCapacityT, "count": v.Cargo.Count, "inventory": cargo},
	}
}

// legacyVessel is the Ship page while the commander pilots the Nomad (G4I
// item 9): the vessel's own name, live Status telemetry and its own loadout
// modules without engineering. Values the journal did not report stay
// unknown; nothing of the mothership is shown as the vessel's.
func legacyVessel(v paritystate.View) map[string]any {
	vessel := v.Ship.Vessel
	name := vessel.Name
	if name == "" {
		name = catalog.ShipDisplayName(vessel.Type)
	}
	out := map[string]any{
		"type": name, "name": "", "ident": "", "armour": "Unknown",
		"modules": legacyModules(v.VesselModules), "pips": map[string]any{},
		"fuelLevel": nil, "fuelReservoir": nil, "fuelCapacity": vessel.FuelCapacityT,
		"maxJumpRange": vessel.MaxJumpRangeLY, "rebuy": nil, "onBoard": true,
		"cargo":   map[string]any{"capacity": vessel.CargoCapacityT, "count": nil, "inventory": []map[string]any{}},
		"vehicle": "vessel", "hullHealth": vessel.HullHealth,
	}
	if t := v.VesselStatus; t != nil {
		out["fuelLevel"], out["fuelReservoir"] = t.FuelMainT, t.FuelReservoirT
		out["cargo"].(map[string]any)["count"] = t.CargoT
	}
	if mothership := catalog.ShipDisplayName(v.Ship.ShipType); mothership != "" {
		out["mothership"] = mothership
	}
	return out
}

func legacyModules(list []paritystate.Module) map[string]any {
	modules := make(map[string]any, len(list))
	for _, m := range list {
		slot := strings.ToLower(m.Slot)
		utility := strings.HasPrefix(slot, "tinyhardpoint")
		hardpoint := strings.Contains(slot, "hardpoint")
		size := ""
		for _, candidate := range []string{"huge", "large", "medium", "small", "tiny"} {
			if hardpoint && strings.HasPrefix(slot, candidate) {
				size = candidate
				break
			}
		}
		core := false
		switch slot {
		case "armour", "powerplant", "mainengines", "frameshiftdrive", "lifesupport", "powerdistributor", "radar", "fueltank":
			core = true
		}
		entry := map[string]any{"slot": m.Slot, "slotName": SlotLabel(m.Slot), "name": m.Name, "symbol": m.Item, "health": m.Health, "on": m.On, "size": size, "hardpoint": hardpoint && !utility, "utility": utility, "core": core, "internal": strings.HasPrefix(slot, "slot")}
		if m.Reference != nil {
			entry["class"], entry["rating"] = m.Reference.Class, m.Reference.Rating
			entry["mass"], entry["power"], entry["description"] = m.Reference.MassT, m.Reference.PowerMW, m.Reference.Description
		}
		if engineering := m.Engineering; engineering != nil {
			delete(entry, "mass")
			delete(entry, "power")
			if !engineering.Truncated {
				for _, modifier := range engineering.Modifiers {
					if modifier.Value == nil || *modifier.Value < 0 || math.IsNaN(*modifier.Value) || math.IsInf(*modifier.Value, 0) {
						continue
					}
					switch modifier.Label {
					case "Mass":
						entry["mass"] = modifier.Value
					case "PowerDraw":
						entry["power"] = modifier.Value
					}
				}
			}
		}
		if m.Engineering != nil && m.Engineering.Grade != nil && *m.Engineering.Grade >= 1 && *m.Engineering.Grade <= 5 {
			modifiers := []map[string]any{}
			for _, mod := range m.Engineering.Modifiers {
				if mod.Value == nil || mod.OriginalValue == nil || mod.LessIsGood == nil || *mod.Value == *mod.OriginalValue {
					continue
				}
				diff := *mod.Value - *mod.OriginalValue
				modifiers = append(modifiers, map[string]any{"name": mod.Label, "improvement": (diff < 0) == *mod.LessIsGood, "difference": fmt.Sprintf("%+.4g", diff)})
			}
			entry["engineering"] = map[string]any{"level": *m.Engineering.Grade, "symbol": m.Engineering.Blueprint, "originalName": m.Engineering.Blueprint, "experimentalEffect": m.Engineering.Experimental, "modifiers": modifiers}
		}
		modules[m.Slot] = entry
	}
	return modules
}

func legacyStatus(v paritystate.StatusView) any {
	f := v.Flags
	if f == nil || v.State != "known" {
		return nil
	}
	var flags, flags2 uint32
	for _, bit := range []struct {
		on   bool
		mask uint32
	}{
		{f.Docked, 1}, {f.Landed, 2}, {f.LandingGearDown, 4}, {f.ShieldsUp, 8},
		{f.Supercruise, 16}, {f.FlightAssistOff, 32}, {f.HardpointsDeployed, 64},
		{f.LightsOn, 256}, {f.CargoScoopDeployed, 512}, {f.SilentRunning, 1024},
		{f.ScoopingFuel, 2048}, {f.FSDMassLocked, 65536}, {f.FSDCharging, 131072},
		{f.FSDCooldown, 262144}, {f.LowFuel, 524288}, {f.Overheating, 1048576}, {f.HasSurfacePosition, 2097152},
		{f.InDanger, 4194304}, {f.BeingInterdicted, 8388608}, {f.InMainShip, 16777216},
		{f.InFighter, 33554432}, {f.InSRV, 67108864}, {f.AnalysisMode, 134217728},
		{f.NightVision, 268435456}, {f.FSDJump, 1073741824},
	} {
		if bit.on {
			flags |= bit.mask
		}
	}
	if v.Flags2 != nil && v.Flags2.FSDHyperdriveCharging {
		flags2 |= 524288
	}
	status := map[string]any{"Flags": flags, "Flags2": flags2}
	if v.FuelMainT != nil {
		status["Fuel"] = map[string]any{"FuelMain": v.FuelMainT, "FuelReservoir": v.FuelReservoirT}
	}
	if p := v.Pips; p != nil {
		status["Pips"] = []float64{p.Sys * 2, p.Eng * 2, p.Wep * 2}
	}
	return map[string]any{"_changedFile": "Status", "Status": status}
}

// Only the selected route system or the next two plotted stops may trigger
// enrichment. Later route rows can still use cached data.
func legacyRouteLookupPoints(route navstate.NavigationView, navigation navcontext.View, selected string) []navcontext.Point {
	if !navigation.Fresh || navigation.Current == nil || route.RemainingJumps == nil {
		return nil
	}
	var points []navcontext.Point
	for _, hop := range route.Hops {
		if selected != "" && hop.Address == selected {
			for _, point := range navigation.Points {
				if point.Address == hop.Address && point.Name == hop.Name {
					return []navcontext.Point{point}
				}
			}
			return []navcontext.Point{{Name: hop.Name, Address: hop.Address, Source: "verified_route"}}
		}
	}
	if selected != "" {
		return nil
	}
	for _, hop := range route.Hops {
		if hop.IsNext || len(points) > 0 {
			for _, point := range navigation.Points {
				if point.Source == "verified_route" && point.Address == hop.Address && point.Name == hop.Name {
					points = append(points, point)
					break
				}
			}
		}
		if len(points) == 2 {
			break
		}
	}
	return points
}

// legacyShipStatus is getShipStatus: the ship from the parity view, named
// by the resolved ship identity (journal, witnessed rename or fresh
// Frontier evidence, in their established precedence) when that identity
// is of the same ship model; never another ship's name (17 December).
func (s *Server) legacyShipStatus() map[string]any {
	workspace, shipID := s.game.EngineeringWorkspace()
	parity := workspace.Parity
	out := legacyShip(parity, workspace.Boost)
	// The ship whose modules these are; the Nomad has no wishlist.
	out["shipId"] = ""
	if out["vehicle"] == "vessel" {
		return out
	}
	out["shipId"] = shipID
	if id := s.game.OwnerShipIdentity(); id["shipName"] != "" && parity.Ship.ShipType != "" && id["shipType"] == catalog.ShipDisplayName(parity.Ship.ShipType) {
		out["name"] = id["shipName"]
	}
	return out
}

// legacyCmdrStatus is getCmdrStatus: the Status flags, and the HUD mode as
// the original terminal names it (hudInAnalysisMode: Analysis when true,
// Combat when false). It is given only from verified Status, so a known
// false flag is Combat and unknown telemetry is no mode at all
// (17 December; the page previously always showed nothing).
func legacyCmdrStatus(status paritystate.StatusView) map[string]any {
	if status.Flags == nil {
		return map[string]any{"flags": nil}
	}
	raw, _ := json.Marshal(status.Flags)
	flags := map[string]any{}
	_ = json.Unmarshal(raw, &flags)
	if status.State == "known" {
		flags["hudInAnalysisMode"] = status.Flags.AnalysisMode
	}
	return map[string]any{"flags": flags}
}
