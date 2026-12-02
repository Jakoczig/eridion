package gamestate

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"time"

	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/sidecar"
)

// BioSurface is the shared live projection. Only the canonical gameplay
// subscription receives it. Sample history and environmental data stay on
// the separate biological survey read.
type BioSurface struct {
	System   string           `json:"systemAddress,omitempty"`
	Body     string           `json:"bodyId,omitempty"`
	Revision uint64           `json:"revision"`
	Cycle    uint64           `json:"cycle"`
	Radar    *LegacyBioRadar  `json:"-"`
	Spacing  fieldops.Spacing `json:"-"`
	Species  string           `json:"speciesId,omitempty"`
	Variant  string           `json:"variantId,omitempty"`
}

type surfaceState struct {
	changed          chan struct{}
	revision         uint64
	cycle            uint64
	barrier          time.Time
	fid, source      string
	view             BioSurface
	expires          time.Time
	pending          time.Time
	system, body     string
	points           []fieldops.Position
	minimum          *float64
	species, variant string
}

func (s *Service) clearBioSurfaceLocked() {
	s.bioStatus = nil
	b := &s.bioSurface
	if b.view.Body == "" && b.body == "" && b.pending.IsZero() {
		return
	}
	b.pending = time.Time{}
	b.system, b.body, b.species, b.variant = "", "", "", ""
	b.points = nil
	b.minimum = nil
	b.cycle++
	s.setBioSurfaceLocked(BioSurface{}, time.Time{}, "", "")
}

func (s *Service) setBioSurfaceLocked(view BioSurface, expiry time.Time, fid, source string) {
	b := &s.bioSurface
	if b.changed != nil {
		close(b.changed)
	}
	b.changed = make(chan struct{})
	b.revision++
	view.Revision, view.Cycle = b.revision, b.cycle
	b.view, b.expires, b.fid, b.source = view, expiry, fid, source
}

func (s *Service) BioSurfaceSignal() (BioSurface, time.Time, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := &s.bioSurface
	if b.changed == nil {
		b.changed = make(chan struct{})
	}
	v := s.bioSurfaceLocked(time.Now())
	if v.Radar == nil {
		return v, time.Time{}, b.changed
	}
	return v, b.expires, b.changed
}

func (s *Service) bioSurfaceLocked(now time.Time) BioSurface {
	b := &s.bioSurface
	fid := s.displayFIDLocked()
	if s.store == nil || !s.store.BuiltinEnabled("bioscan") || s.databaseError != "" ||
		s.stopped || s.summary.ImportInProgress || s.summary.SourceState != "live" ||
		fid == "" || fid != s.active || fid != b.fid || s.activeSource != b.source ||
		s.commanders[fid].systemAddress != b.view.System {
		return BioSurface{Revision: b.revision, Cycle: b.cycle}
	}
	v := b.view
	if !now.Before(b.expires) {
		v.Radar, v.Spacing = nil, fieldops.Spacing{}
	}
	return v
}

// BioModuleChanged publishes revocation immediately. Existing journal rows
// and previously correlated pins are left in the database.
func (s *Service) BioModuleChanged() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clearBioSurfaceLocked()
}

func bioContextBoundary(event string) bool {
	switch event {
	case "Fileheader", "LoadGame", "Shutdown", "FSDJump", "CarrierJump", "Location", "ApproachBody", "LeaveBody", "Liftoff":
		return true
	}
	return false
}

// Only committed live events can start or advance the projection's active
// sampling cycle. An expired or unmatched pending event does no database work.
func (s *Service) witnessBioSampleLocked(event journal.Event) {
	if event.Type != "ScanOrganic" {
		return
	}
	b := &s.bioSurface
	b.points, b.minimum = nil, nil
	b.species, b.variant = "", ""
	b.pending = time.Time{}
	b.cycle++
	var sample struct {
		Body     json.Number
		ScanType string
	}
	if json.Unmarshal(event.Raw, &sample) == nil {
		b.system, b.body = event.SystemAddress, sample.Body.String()
		if sample.ScanType == "Log" || sample.ScanType == "Sample" || sample.ScanType == "Analyse" {
			b.pending = event.Timestamp
		}
	}
	s.captureBioLocked()
}

// captureBioLocked consumes the accepted Status snapshot. Only the first
// time-adjacent position for a pending sample accesses the journal store.
func (s *Service) captureBioLocked() {
	b := &s.bioSurface
	fid := s.displayFIDLocked()
	system := s.commanders[fid].systemAddress
	if s.store == nil || !s.store.BuiltinEnabled("bioscan") || fid == "" || fid != s.active ||
		s.stopped || s.summary.ImportInProgress || s.summary.SourceState != "live" || system == "" {
		if b.view.Radar != nil {
			s.setBioSurfaceLocked(BioSurface{}, time.Time{}, "", "")
		}
		return
	}
	now := time.Now()
	if !b.pending.IsZero() && now.After(b.pending.Add(5*time.Second)) {
		b.pending = time.Time{}
	}
	var status struct{ BodyName string }
	if json.Unmarshal(s.bioStatus, &status) != nil {
		if b.view.Radar != nil || b.view.Cycle != b.cycle {
			s.setBioSurfaceLocked(BioSurface{}, time.Time{}, "", "")
		}
		return
	}
	current, known := fieldops.StatusPosition(s.bioStatus, status.BodyName, now, now)
	body := s.views.exploration.BodyIDByName(fid, system, status.BodyName)
	at, _ := time.Parse(time.RFC3339Nano, current.At)
	if !known || body == "" || at.Before(b.barrier) {
		if b.view.Radar != nil || b.view.Cycle != b.cycle {
			s.setBioSurfaceLocked(BioSurface{}, time.Time{}, "", "")
		}
		return
	}
	if b.body != "" && (b.system != system || b.body != body) && (b.pending.IsZero() || !at.Before(b.pending)) {
		b.system, b.body, b.species, b.variant = "", "", "", ""
		b.pending = time.Time{}
		b.points, b.minimum = nil, nil
		b.cycle++
	}
	if !b.pending.IsZero() && b.system == system && b.body == body {
		if _, adjacent := fieldops.StatusPosition(s.bioStatus, status.BodyName, b.pending, now); adjacent {
			b.pending = time.Time{}
			if err := s.store.RecordBioPosition(fid, system, body, status.BodyName, s.bioStatus, now, s.activeSource); err == nil {
				if samples := s.store.ActiveBioSamples(context.Background(), fid, system, body, s.activeSource); len(samples) > 0 {
					points := make([]fieldops.Position, 0, len(samples))
					for _, sample := range samples {
						points = append(points, *sample.Position)
					}
					b.points, b.minimum = points, fieldops.MinimumDistance(samples[0].Genus)
					b.species, b.variant = samples[0].Species, samples[0].Variant
					b.cycle++
				}
			}
		}
	}
	radar := &LegacyBioRadar{Player: current, Heading: fieldops.StatusHeading(s.bioStatus)}
	v := BioSurface{System: system, Body: body, Radar: radar}
	if b.system == system && b.body == body && len(b.points) > 0 {
		v.Spacing = fieldops.LiveSpacing(current, b.points, b.minimum, true)
		if v.Spacing.AllLocationsKnown {
			radar.Points = b.points
			v.Species, v.Variant = b.species, b.variant
		}
	}
	s.setBioSurfaceLocked(v, at.Add(2*time.Second), fid, s.activeSource)
}

// Save general gameplay sidecar changes as before. Surface-only fields are
// volatile and never enter the derived progress cache.
func sameGameplayStatus(previous []byte, change sidecar.Change) bool {
	if !change.Valid || len(previous) == 0 {
		return false
	}
	var old, next map[string]json.RawMessage
	if json.Unmarshal(previous, &old) != nil || json.Unmarshal(change.Raw, &next) != nil ||
		old["Latitude"] == nil || next["Latitude"] == nil || !bytes.Equal(old["BodyName"], next["BodyName"]) ||
		!bytes.Equal(old["PlanetRadius"], next["PlanetRadius"]) {
		return false
	}
	for _, name := range []string{"Latitude", "Longitude", "Altitude", "Heading", "timestamp"} {
		delete(old, name)
		delete(next, name)
	}
	return maps.EqualFunc(old, next, func(a, b json.RawMessage) bool { return bytes.Equal(a, b) })
}
