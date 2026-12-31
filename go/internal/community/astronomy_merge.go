package community

import (
	"maps"
	"strings"

	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/history"
)

func mergeAstronomy(current *View, old history.AstronomyRecord) {
	if current.Coordinates == nil {
		current.Coordinates = old.Coordinates
		current.CoordinateSource = old.CoordinateSource
		if old.Coordinates != nil && current.CoordinateSource == "" {
			current.CoordinateSource = old.Provider
		}
	}
	if current.ReportedBodyCount == nil && old.BodyCount != nil {
		current.ReportedBodyCount = old.BodyCount
		current.BodyCountSource = old.BodyCountSource
		if current.BodyCountSource == "" {
			current.BodyCountSource = old.Provider
		}
		current.BodyCountFetchedAt = old.BodyCountFetchedAt
		if current.BodyCountFetchedAt == "" {
			current.BodyCountFetchedAt = old.FetchedAt
		}
	}

	byID := make(map[string]int, len(current.Bodies))
	for i, body := range current.Bodies {
		byID[body.BodyID] = i
	}
	for _, prev := range old.Bodies {
		i, exists := byID[prev.BodyID]
		if !exists {
			if len(current.Bodies) < explorestate.MaxBodies {
				current.Bodies = append(current.Bodies, prev)
			} else {
				current.Truncated = true
			}
			continue
		}
		body := &current.Bodies[i]
		if !strings.EqualFold(body.Name, prev.Name) {
			continue
		}
		if body.Details == nil {
			body.Details = &explorestate.BodyDetails{Provider: current.Source}
		} else {
			copy := *body.Details
			copy.FieldEvidence = maps.Clone(copy.FieldEvidence)
			body.Details = &copy
		}
		detail := body.Details
		prior := prev.Details
		if prior == nil {
			prior = &explorestate.BodyDetails{Provider: old.Provider}
		}
		if detail.ProviderBodyID != "" && prior.ProviderBodyID != "" && detail.ProviderBodyID != prior.ProviderBodyID {
			continue
		}
		inherit := func(field string) {
			evidence, ok := prior.FieldEvidence[field]
			if !ok {
				evidence.Provider, evidence.ObservedAt = prior.Provider, prior.ProviderUpdatedAt
				if field == "bioSignals" || field == "geoSignals" {
					if prior.SignalProvider != "" {
						evidence.Provider = prior.SignalProvider
					}
					evidence.ObservedAt = prior.ProviderSignalsAt
				}
			}
			if evidence.Provider == "" {
				evidence.Provider = old.Provider
			}
			if detail.FieldEvidence == nil {
				detail.FieldEvidence = make(map[string]explorestate.FieldEvidence)
			}
			detail.FieldEvidence[field] = evidence
		}
		mergeBodyField(&detail.ProviderBodyID, prior.ProviderBodyID, "providerBodyId", inherit)
		if body.Kind == "" && prior.IsStar {
			detail.IsStar = true
		}
		mergeBodyField(&body.Kind, prev.Kind, "kind", inherit)
		mergeBodyField(&body.Atmosphere, prev.Atmosphere, "atmosphere", inherit)
		mergeBodyField(&body.Volcanism, prev.Volcanism, "volcanism", inherit)
		mergeBodyField(&body.Landable, prev.Landable, "landable", inherit)
		mergeBodyField(&body.Terraformable, prev.Terraformable, "terraformable", inherit)
		mergeBodyField(&body.DistanceLS, prev.DistanceLS, "distanceLS", inherit)
		mergeBodyField(&body.GravityG, prev.GravityG, "gravityG", inherit)
		mergeBodyField(&body.BioSignals, prev.BioSignals, "bioSignals", inherit)
		mergeBodyField(&body.GeoSignals, prev.GeoSignals, "geoSignals", inherit)
		mergeBodyField(&detail.RadiusKM, prior.RadiusKM, "radiusKM", inherit)
		mergeBodyField(&detail.TemperatureK, prior.TemperatureK, "temperatureK", inherit)
		mergeBodyField(&detail.PressureATM, prior.PressureATM, "pressureATM", inherit)
		mergeBodyField(&detail.MassEarths, prior.MassEarths, "massEarths", inherit)
		mergeBodyField(&detail.MassSolar, prior.MassSolar, "massSolar", inherit)
		mergeBodyField(&detail.AgeMY, prior.AgeMY, "ageMY", inherit)
		mergeBodyField(&detail.OrbitalDays, prior.OrbitalDays, "orbitalDays", inherit)
		mergeBodyField(&detail.RotationHours, prior.RotationHours, "rotationHours", inherit)
		mergeBodyField(&detail.SemiMajorAU, prior.SemiMajorAU, "semiMajorAU", inherit)
		mergeBodyField(&detail.Eccentricity, prior.Eccentricity, "eccentricity", inherit)
		mergeBodyField(&detail.AxialTiltDegrees, prior.AxialTiltDegrees, "axialTiltDegrees", inherit)
		mergeBodyField(&detail.TidalLock, prior.TidalLock, "tidalLock", inherit)
		mergeBodyField(&detail.Luminosity, prior.Luminosity, "luminosity", inherit)
		mergeBodyField(&detail.Discoverer, prior.Discoverer, "discoverer", inherit)
		mergeBodyField(&detail.MainStar, prior.MainStar, "mainStar", inherit)
		mergeBodyList(&detail.Parents, prior.Parents, "parents", inherit)
		mergeBodyList(&detail.Rings, prior.Rings, "rings", inherit)
		mergeBodyList(&detail.Materials, prior.Materials, "materials", inherit)
		mergeBodyList(&detail.Composition, prior.Composition, "composition", inherit)
		mergeBodyList(&detail.AtmosphereComposition, prior.AtmosphereComposition, "atmosphereComposition", inherit)
	}
}

func mergeBodyField[T comparable](field *T, old T, name string, inherited func(string)) {
	var missing T
	if *field == missing && old != missing {
		*field = old
		inherited(name)
	}
}

func mergeBodyList[T any](field *[]T, old []T, name string, inherited func(string)) {
	if len(*field) == 0 && len(old) != 0 {
		*field = old
		inherited(name)
	}
}
