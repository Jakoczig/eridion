package gamestate

import (
	"context"
	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"github.com/Jakoczig/eridion/go/internal/history"
	"strings"
	"time"
)

func (s *Service) FieldCommander() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.displayFIDLocked()
}

type FieldRouteState struct {
	Progress        history.ItineraryProgress
	Enabled         bool
	Total           int
	Current, Target string
	Evidence        history.NavigationEvidence
	Plans           []history.Itinerary
}

func (s *Service) FieldProgress(owner bool) (FieldRouteState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out FieldRouteState
	if s.store == nil {
		return out, nil
	}
	out.Enabled = s.store.BuiltinEnabled("itinerary")
	var e error
	out.Progress, e = s.store.ItineraryProgress(s.displayFIDLocked())
	if e != nil {
		return out, e
	}
	out.Total, e = s.store.ItinerarySize(out.Progress.Plan.ID)
	if e != nil {
		return out, e
	}
	out.Current = s.selectedSummaryLocked().CurrentSystem
	out.Target = s.projectionLocked().Navigation.TargetSystem
	out.Evidence, e = s.store.FieldNavigationEvidence(s.displayFIDLocked())
	if e != nil {
		return out, e
	}
	if owner {
		out.Plans, e = s.store.Itineraries(s.displayFIDLocked())
	}
	return out, e
}

// bioContext is the state a BioScan read is computed for. A reply is only
// returned while the service still shows this context (Task 18).
type bioContext struct {
	fid, system, body string
	survey            explorestate.BodyView
	allBodiesFound    bool
	scannerBodies     int
	live              bool
	activeSource      string
}

func (s *Service) bioContextLocked(body string) (bioContext, bool) {
	fid := s.displayFIDLocked()
	state := s.commanders[fid]
	c := bioContext{fid: fid, system: state.systemAddress, body: body}
	if state.systemAddress == "" {
		return c, false
	}
	survey := s.views.exploration.View(fid, state.systemAddress)
	c.allBodiesFound = survey.AllBodiesFound
	if survey.ScannerBodyCount != nil {
		c.scannerBodies = *survey.ScannerBodyCount
	}
	for _, b := range survey.Bodies {
		if b.BodyID == body {
			c.survey = b
			c.live = fid == s.active && !s.stopped && s.liveTailingLocked()
			c.activeSource = s.activeSource
			return c, true
		}
	}
	return c, false
}

// FieldBio returns the BioScan view for a body of the displayed commander's
// current system. Private normalized scans and commander identity never
// cross the viewer boundary. The service mutex is held only to snapshot the
// context and to revalidate it: database reads and candidate inference run
// outside it, and identical concurrent inferences share one computation.
type LegacyBioRadar struct {
	Player  fieldops.Position
	Heading *float64
	// Points is the exclusion evidence: the cycle's sample positions, present
	// only when every sample of the cycle was located. With an unlocated
	// sample no exclusion is drawn.
	Points []fieldops.Position
	// Markers are the located samples of the active cycle, shown even when
	// another sample's position is unknown (G4I). Markers never imply an
	// exclusion zone on their own.
	Markers []fieldops.Position
	// Estimated are positions of unlocated samples estimated from a
	// same-second fix while stationary (G4I P1-02). Never exclusion
	// evidence and never clearance.
	Estimated []fieldops.Position
}

func (s *Service) FieldBio(body string, owner bool) (map[string]any, error) {
	return s.fieldBio(body, owner, false)
}

func (s *Service) LegacyFieldBio(body string) (map[string]any, error) {
	return s.fieldBio(body, false, true)
}

func canInferBiology(body explorestate.BodyView, scan map[string]any) bool {
	if body.BioSignals != nil {
		return *body.BioSignals > 0
	}
	atmosphere, _ := scan["AtmosphereType"].(string)
	return body.Landable != nil && *body.Landable && atmosphere != "" && !strings.EqualFold(atmosphere, "none") && !strings.EqualFold(atmosphere, "no atmosphere")
}

// LegacyBioSurvey evaluates the same rules as the surface view using the
// current system's journal scans. It does not depend on surface telemetry.
func (s *Service) LegacyBioSurvey(ctx context.Context, survey explorestate.ExplorationView) map[string][]fieldops.Candidate {
	s.mu.Lock()
	fid, store := s.displayFIDLocked(), s.store
	system := s.commanders[fid].systemAddress
	s.mu.Unlock()
	if fid == "" || system == "" || store == nil || !store.BuiltinEnabled("bioscan") {
		return nil
	}
	env, scans, err := store.BioSurveyEnvironment(ctx, fid, system)
	if err != nil || env.SystemName != survey.SystemName {
		return nil
	}
	scannerCount := 0
	if survey.ScannerBodyCount != nil {
		scannerCount = *survey.ScannerBodyCount
	}
	env.AllBodiesFound = fssComplete(survey.AllBodiesFound, scannerCount, len(env.Stars)+len(env.Planets))
	result := make(map[string][]fieldops.Candidate)
	for _, b := range survey.Bodies {
		if ctx.Err() != nil {
			return nil
		}
		env.Body = scans[b.BodyID]
		if canInferBiology(b, env.Body) {
			result[b.BodyID] = s.bioCandidates(bioContext{fid: fid, system: system, body: b.BodyID}, env, b.GenusIDs)
		}
	}
	s.mu.Lock()
	unchanged := fid == s.displayFIDLocked() && s.commanders[fid].systemAddress == system
	s.mu.Unlock()
	if !unchanged {
		return nil
	}
	return result
}

func (s *Service) fieldBio(body string, owner, legacyRadar bool) (map[string]any, error) {
	out := map[string]any{"version": fieldops.BioRuleVersion(), "candidates": []fieldops.Candidate{}, "samples": []history.BioSample{}, "body": body}
	s.mu.Lock()
	store := s.store
	c, found := s.bioContextLocked(body)
	s.mu.Unlock()
	if store == nil {
		return out, nil
	}
	if !store.BuiltinEnabled("bioscan") {
		out["notice"] = "BioScan module disabled; stored observations retained"
		return out, nil
	}
	if !found {
		return out, nil
	}
	v, err := store.BioBody(context.Background(), c.fid, c.system, body)
	if err != nil {
		return out, err
	}
	// Stable genus symbols only (Task 6); localized labels never identify
	// a genus.
	genera := c.survey.GenusIDs
	if len(genera) == 0 {
		genera, _ = v["genera"].([]string)
	}
	scan, _ := v["environment"].(map[string]any)
	if canInferBiology(c.survey, scan) {
		env, _ := v["system"].(fieldops.Environment)
		env.Body = scan
		// Absence of a star or body type is evidence only when the scans
		// retained here cover every body the FSS reported (G3J review F9).
		env.AllBodiesFound = fssComplete(c.allBodiesFound, c.scannerBodies, len(env.Stars)+len(env.Planets))
		v["candidates"] = s.bioCandidates(c, env, genera)
	}
	delete(v, "scan")
	delete(v, "environment")
	delete(v, "genera")
	delete(v, "system")
	v["body"] = body
	v["confirmed"] = c.survey.Organisms
	v["signals"] = c.survey.BioSignals
	v["bodyName"] = c.survey.Name
	samples := v["samples"].([]history.BioSample)
	s.mu.Lock()
	surface := s.bioSurfaceLocked(time.Now())
	s.mu.Unlock()
	if surface.Radar != nil && c.live && surface.System == c.system && surface.Body == body {
		if surface.Spacing.AllLocationsKnown {
			v["liveSpacing"] = surface.Spacing
		}
		if legacyRadar {
			v["legacyRadar"] = *surface.Radar
		}
	}

	if !owner {
		for i := range samples {
			samples[i].Position = nil
		}
		v["samples"] = samples
	}
	// Revalidate: if the displayed commander or system changed while this
	// ran, the reply belongs to a context that is no longer shown.
	s.mu.Lock()
	now, still := s.bioContextLocked(body)
	s.mu.Unlock()
	if !still || now.fid != c.fid || now.system != c.system {
		// Marked stale: clients keep what they show and read again.
		return map[string]any{"version": fieldops.BioRuleVersion(), "candidates": []fieldops.Candidate{}, "samples": []history.BioSample{}, "body": body, "stale": true, "notice": "Context changed while BioScan was computed; refreshed"}, nil
	}
	if now.live != c.live || now.activeSource != c.activeSource {
		delete(v, "liveSpacing") // the live source changed during the read
		delete(v, "legacyRadar")
	}
	return v, nil
}
