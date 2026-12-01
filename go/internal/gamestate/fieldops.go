package gamestate

import (
	"context"
	"encoding/json"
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
func (s *Service) captureBioLocked() {
	if s.store == nil || len(s.bioStatus) == 0 || s.active == "" || s.stopped {
		return
	}
	if !s.store.BuiltinEnabled("bioscan") {
		return
	}
	var v struct{ BodyName string }
	if json.Unmarshal(s.bioStatus, &v) != nil {
		return
	}
	state := s.commanders[s.active]
	if state.systemAddress == "" {
		return
	}
	survey := s.views.exploration.View(s.active, state.systemAddress)
	for _, b := range survey.Bodies {
		if b.Name == v.BodyName && b.BodyID != "" {
			if err := s.store.RecordBioPosition(s.active, state.systemAddress, b.BodyID, b.Name, s.bioStatus, time.Now(), s.activeSource); err != nil {
				s.bioStatus = nil
			}
			return
		}
	}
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
	status            []byte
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
			c.live = fid == s.active && !s.stopped && s.summary.SourceState == "live"
			c.activeSource = s.activeSource
			c.status = append([]byte(nil), s.bioStatus...)
			return c, true
		}
	}
	return c, false
}

// CurrentBioBody identifies the body from a fresh Status tied to the displayed
// live commander. It exposes no surface coordinates.
func (s *Service) CurrentBioBody() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	fid := s.displayFIDLocked()
	if fid == "" || fid != s.active || s.stopped || s.summary.SourceState != "live" {
		return ""
	}
	var status struct{ BodyName string }
	if json.Unmarshal(s.bioStatus, &status) != nil {
		return ""
	}
	now := time.Now()
	if _, ok := fieldops.StatusPosition(s.bioStatus, status.BodyName, now, now); !ok {
		return ""
	}
	for _, body := range s.views.exploration.View(fid, s.commanders[fid].systemAddress).Bodies {
		if body.Name == status.BodyName {
			return body.BodyID
		}
	}
	return ""
}

// FieldBio returns the BioScan view for a body of the displayed commander's
// current system. Private normalized scans and commander identity never
// cross the viewer boundary. The service mutex is held only to snapshot the
// context and to revalidate it: database reads and candidate inference run
// outside it, and identical concurrent inferences share one computation.
type LegacyBioRadar struct {
	Player  fieldops.Position
	Heading *float64
	Points  []fieldops.Position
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
	sampledAt := time.Now()
	current, currentKnown := fieldops.StatusPosition(c.status, c.survey.Name, sampledAt, sampledAt)
	radar := LegacyBioRadar{Player: current, Heading: fieldops.StatusHeading(c.status)}
	if c.live && len(samples) > 0 && (samples[0].Stage == "Log" || samples[0].Stage == "Sample") && samples[0].Session != "" && samples[0].Session == store.BioSession(c.fid, c.activeSource) && samples[0].Event == store.ActiveOrganicEvent(c.fid, c.activeSource) {
		if currentKnown {
			points := []fieldops.Position{}
			complete := false
			expected := 0
			for _, sample := range samples {
				if sample.Session != samples[0].Session || sample.Source != samples[0].Source || sample.Genus != samples[0].Genus || sample.Species != samples[0].Species || sample.Variant != samples[0].Variant {
					break
				}
				if sample.Stage == "Analyse" {
					break
				}
				expected++
				if sample.Position != nil {
					points = append(points, *sample.Position)
				}
				if sample.Stage == "Log" {
					complete = len(points) > 0 && len(points) == expected
					break
				}
			}
			spacing := fieldops.LiveSpacing(current, points, fieldops.MinimumDistance(samples[0].Genus), complete)
			v["liveSpacing"] = spacing
			if spacing.AllLocationsKnown {
				radar.Points = points
			}
		}
	}
	if legacyRadar && c.live && currentKnown {
		v["legacyRadar"] = radar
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
