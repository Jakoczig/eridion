package gamestate

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"time"

	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/sidecar"
)

// BioSurface is the shared live projection. Only the canonical gameplay
// subscription receives it. Sample history and environmental data stay on
// the separate biological survey read.
//
// Body is the current body named by the latest valid Status, also before
// landing. Radar is present only while that Status reports a surface
// position. An unchanged Status stays current: the game rewrites Status.json
// only when a value changes, so standing still is not stale evidence.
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

// surfaceFix is one accepted surface position on the trail body.
type surfaceFix struct {
	at       time.Time
	position fieldops.Position
}

const (
	// Time-adjacent correlation keeps the previous two-second tolerance for a
	// Status written just after the sample (game timestamps have 1 s steps).
	bioAdjacent = 2 * time.Second
	bioTrailCap = 32
)

// surfaceState separates two lifetimes:
//
//   - telemetry (trail, view): the latest validated Status positions. A
//     Status without a surface position, a malformed Status or a context
//     boundary clears it; this is a temporary loss of the radar only.
//   - the sampling cycle (system/body, points, pending): ended only by a
//     context boundary, a body change, a new ScanOrganic, or a commander or
//     source change. Liftoff, Embark, Disembark and Touchdown keep it.
type surfaceState struct {
	changed          chan struct{}
	revision         uint64
	cycle            uint64
	barrier          time.Time
	fid, source      string
	view             BioSurface
	pending          time.Time
	system, body     string
	points           []fieldops.Position
	minimum          *float64
	species, variant string
	trail            []surfaceFix
	trailKey         string
	// restored records the body/cycle already checked for persisted progress,
	// so a restart reads SQLite once per body rather than on every movement.
	restored string
}

// clearBioSurfaceLocked ends telemetry and the sampling cycle. dropStatus
// also forgets the last Status snapshot (source or module change); context
// boundaries keep it because the barrier already rejects older snapshots.
func (s *Service) clearBioSurfaceLocked(dropStatus bool) {
	if dropStatus {
		s.bioStatus = nil
	}
	b := &s.bioSurface
	b.trail, b.trailKey = nil, ""
	if b.view.Body == "" && b.body == "" && b.pending.IsZero() && len(b.points) == 0 {
		return
	}
	s.endBioCycleLocked()
	s.setBioSurfaceLocked(BioSurface{}, "", "")
}

func (s *Service) endBioCycleLocked() {
	b := &s.bioSurface
	b.pending = time.Time{}
	b.system, b.body, b.species, b.variant = "", "", "", ""
	b.points = nil
	b.minimum = nil
	b.restored = ""
	b.cycle++
}

func (s *Service) setBioSurfaceLocked(view BioSurface, fid, source string) {
	b := &s.bioSurface
	if b.changed != nil {
		close(b.changed)
	}
	b.changed = make(chan struct{})
	b.revision++
	view.Revision, view.Cycle = b.revision, b.cycle
	b.view, b.fid, b.source = view, fid, source
}

// BioSurfaceSignal returns the current projection and a channel closed on the
// next change. The time value is always zero: telemetry has no wall-clock
// expiry (AUD-01); invalidation is event-driven.
func (s *Service) BioSurfaceSignal() (BioSurface, time.Time, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := &s.bioSurface
	if b.changed == nil {
		b.changed = make(chan struct{})
	}
	return s.bioSurfaceLocked(time.Now()), time.Time{}, b.changed
}

func (s *Service) bioSurfaceLocked(time.Time) BioSurface {
	b := &s.bioSurface
	fid := s.displayFIDLocked()
	if s.store == nil || !s.store.BuiltinEnabled("bioscan") || s.databaseError != "" ||
		s.stopped || s.summary.ImportInProgress || s.summary.SourceState != "live" ||
		fid == "" || fid != s.active || fid != b.fid || s.activeSource != b.source ||
		s.commanders[fid].systemAddress != b.view.System {
		return BioSurface{Revision: b.revision, Cycle: b.cycle}
	}
	return b.view
}

// BioModuleChanged publishes revocation immediately. Existing journal rows
// and previously correlated pins are left in the database.
func (s *Service) BioModuleChanged() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clearBioSurfaceLocked(false)
	s.captureBioLocked()
}

func bioContextBoundary(event string) bool {
	switch event {
	case "Fileheader", "LoadGame", "Shutdown", "FSDJump", "CarrierJump", "Location", "ApproachBody", "LeaveBody":
		return true
	}
	return false
}

// bioBoundaryLocked ends the cycle at a context boundary. The barrier only
// moves forward: a replayed backlog may apply older batches later.
func (s *Service) bioBoundaryLocked(at time.Time) {
	s.clearBioSurfaceLocked(false)
	if at.After(s.bioSurface.barrier) {
		s.bioSurface.barrier = at
	}
}

// Only committed live events can start or advance the projection's active
// sampling cycle.
func (s *Service) witnessBioSampleLocked(event journal.Event) {
	if event.Type != "ScanOrganic" {
		return
	}
	b := &s.bioSurface
	b.points, b.minimum = nil, nil
	b.species, b.variant = "", ""
	b.pending = time.Time{}
	b.restored = ""
	b.cycle++
	var sample struct {
		Body     json.Number
		ScanType string
	}
	if json.Unmarshal(event.Raw, &sample) == nil {
		b.system, b.body = event.SystemAddress, sample.Body.String()
		// Analyse is a completion record without a usable position: the game
		// may write it later, even on another body.
		if sample.ScanType == "Log" || sample.ScanType == "Sample" {
			b.pending = event.Timestamp
		}
	}
	s.captureBioLocked()
}

// captureBioLocked consumes the latest Status snapshot. It is called for each
// Status change, each live ScanOrganic and when the source becomes live. Only
// a sample correlation or the first resolution of a body after start reads
// the journal store; ordinary movement does no database work.
func (s *Service) captureBioLocked() {
	b := &s.bioSurface
	fid := s.displayFIDLocked()
	system := s.commanders[fid].systemAddress
	publishEmpty := func() {
		b.trail, b.trailKey = nil, ""
		if b.view.Body != "" || b.view.Radar != nil || b.view.Cycle != b.cycle {
			s.setBioSurfaceLocked(BioSurface{}, fid, s.activeSource)
		}
	}
	if s.store == nil || !s.store.BuiltinEnabled("bioscan") || fid == "" || fid != s.active ||
		s.stopped || s.summary.ImportInProgress || s.summary.SourceState != "live" || system == "" {
		publishEmpty()
		return
	}
	status, valid := fieldops.ParseStatus(s.bioStatus)
	// A snapshot older than the latest context boundary belongs to an earlier
	// context (previous body, system, session or commander).
	if !valid || status.At.Before(b.barrier) || status.BodyName == "" {
		publishEmpty()
		return
	}
	body := s.views.exploration.BodyIDByName(fid, system, status.BodyName)
	if body == "" {
		publishEmpty()
		return
	}
	if b.body != "" && (b.system != system || b.body != body) && (b.pending.IsZero() || !status.At.Before(b.pending)) {
		s.endBioCycleLocked()
	}
	key := system + "/" + body
	if b.trailKey != key {
		b.trail, b.trailKey = nil, key
	}
	if !status.Surface {
		// Before landing or in orbit: the body is known, the radar is not.
		// The sampling cycle survives this temporary loss of telemetry.
		b.trail = nil
		if b.view.Body != body || b.view.System != system || b.view.Radar != nil || b.view.Cycle != b.cycle || b.fid != fid || b.source != s.activeSource {
			s.setBioSurfaceLocked(BioSurface{System: system, Body: body}, fid, s.activeSource)
		}
		return
	}
	if n := len(b.trail); n == 0 || !status.At.Before(b.trail[n-1].at) {
		if n > 0 && status.At.Equal(b.trail[n-1].at) {
			b.trail[n-1] = surfaceFix{status.At, status.Position}
		} else {
			b.trail = append(b.trail, surfaceFix{status.At, status.Position})
			if len(b.trail) > bioTrailCap {
				b.trail = append([]surfaceFix(nil), b.trail[len(b.trail)-bioTrailCap:]...)
			}
		}
	}
	if !b.pending.IsZero() && b.system == system && b.body == body {
		s.correlateBioLocked(fid, system, body)
	}
	if len(b.points) == 0 && b.pending.IsZero() {
		if marker := key + "/" + uitoa(b.cycle); b.restored != marker {
			b.restored = marker
			s.loadActiveBioLocked(fid, system, body)
		}
	}
	radar := &LegacyBioRadar{Player: status.Position, Heading: status.Heading}
	v := BioSurface{System: system, Body: body, Radar: radar}
	if b.system == system && b.body == body && len(b.points) > 0 {
		v.Spacing = fieldops.LiveSpacing(status.Position, b.points, b.minimum, true)
		if v.Spacing.AllLocationsKnown {
			radar.Points = b.points
			v.Species, v.Variant = b.species, b.variant
		}
	}
	v.Cycle = b.cycle
	if b.fid == fid && b.source == s.activeSource && sameBioView(b.view, v) {
		return // Status changed outside position, heading and spacing.
	}
	s.setBioSurfaceLocked(v, fid, s.activeSource)
}

// sameBioView compares everything a display receives except the revision.
func sameBioView(a, b BioSurface) bool {
	if a.System != b.System || a.Body != b.Body || a.Cycle != b.Cycle || a.Species != b.Species || a.Variant != b.Variant ||
		(a.Radar == nil) != (b.Radar == nil) || !sameFloat(a.Spacing.DistanceM, b.Spacing.DistanceM) ||
		!sameFloat(a.Spacing.RemainingM, b.Spacing.RemainingM) || a.Spacing.AllLocationsKnown != b.Spacing.AllLocationsKnown {
		return false
	}
	if a.Radar == nil {
		return true
	}
	pa, pb := a.Radar.Player, b.Radar.Player
	return pa.Latitude == pb.Latitude && pa.Longitude == pb.Longitude && pa.Radius == pb.Radius &&
		sameFloat(a.Radar.Heading, b.Radar.Heading) && len(a.Radar.Points) == len(b.Radar.Points)
}

func sameFloat(a, b *float64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

// correlateBioLocked attributes a position to the pending live sample using
// only game timestamps (AUD-03). Status is written whenever the position
// changes, so the newest surface fix at or before the sample, with no
// surface gap since (a gap clears the trail), is where the commander stood.
// Otherwise the first fix within two seconds after the sample is used.
// A later fix means the commander moved before any evidence arrived: the
// sample keeps an unknown position.
func (s *Service) correlateBioLocked(fid, system, body string) {
	b := &s.bioSurface
	sample := b.pending
	var chosen *surfaceFix
	notice := ""
	for i := len(b.trail) - 1; i >= 0; i-- {
		if !b.trail[i].at.After(sample) {
			chosen, notice = &b.trail[i], history.BioPositionLatest
			break
		}
	}
	if chosen == nil {
		for i := range b.trail {
			if b.trail[i].at.After(sample) && !b.trail[i].at.After(sample.Add(bioAdjacent)) {
				chosen, notice = &b.trail[i], history.BioPositionAdjacent
				break
			}
		}
	}
	if chosen == nil {
		if n := len(b.trail); n > 0 && b.trail[n-1].at.After(sample.Add(bioAdjacent)) {
			b.pending = time.Time{}
		}
		return
	}
	b.pending = time.Time{}
	if err := s.store.RecordBioPosition(fid, system, body, chosen.position, notice, s.activeSource); err == nil {
		s.loadActiveBioLocked(fid, system, body)
	}
}

// loadActiveBioLocked restores the committed, continuous active cycle for the
// current body from SQLite (live correlation or after an ERIDION restart).
func (s *Service) loadActiveBioLocked(fid, system, body string) {
	b := &s.bioSurface
	samples := s.store.ActiveBioSamples(context.Background(), fid, system, body, s.activeSource)
	if len(samples) == 0 {
		return
	}
	points := make([]fieldops.Position, 0, len(samples))
	for _, sample := range samples {
		points = append(points, *sample.Position)
	}
	b.system, b.body = system, body
	b.points, b.minimum = points, fieldops.MinimumDistance(samples[0].Genus)
	b.species, b.variant = samples[0].Species, samples[0].Variant
	b.cycle++
	b.restored = system + "/" + body + "/" + uitoa(b.cycle)
}

func uitoa(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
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
