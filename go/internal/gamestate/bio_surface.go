package gamestate

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"maps"
	"strconv"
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

// pendingSample is one committed live Log or Sample still waiting for a
// position. It names the exact journal record, so the database write can
// never attach a position to a different ScanOrganic.
type pendingSample struct {
	ref        history.BioEventRef
	at         time.Time
	generation uint64
	// witness orders this sample against Status polls: only a poll that
	// started after the sample was committed can locate it.
	witness uint64
	// observation is the last Status observation delivered before this
	// sample's journal line was applied (G4I same-second estimate).
	observation uint64
}

// surfaceFix is one applied surface Status of the current body.
type surfaceFix struct {
	position   fieldops.Position
	at         time.Time
	body       string
	generation uint64
}

// stationaryEstimateM is the largest movement between the two latest fixes
// for which a same-second fix may serve as an estimated sample position.
const stationaryEstimateM = 5.0

// surfaceState keeps these identities apart (G4G re-audit B1-B3):
//
//   - context generation: incremented by every context boundary (session,
//     commander, system, body departure or approach) and source change.
//   - Status observation: every Status change the sidecar reader delivers
//     gets a new observation number (gamestate bioObservation). A boundary
//     invalidates all observations delivered before it (invalidObs);
//     re-evaluating such an observation never revives it.
//   - telemetry (view): the latest validated Status of the current body.
//   - the sampling cycle (system/body, points, pending): ended by a context
//     boundary, a body change, a new Log or Sample, or a commander or source
//     change. A matching Analyse completes it; an unrelated Analyse leaves it.
type surfaceState struct {
	changed          chan struct{}
	revision         uint64
	cycle            uint64
	generation       uint64
	barrier          time.Time
	invalidObs       uint64
	boundaryKind     string
	boundaryBody     string
	fid, source      string
	view             BioSurface
	pending          []*pendingSample
	system, body     string
	points           []fieldops.Position
	minimum          *float64
	species, variant string
	// unknown counts samples of the cycle left without a position; cycleKey
	// identifies the cycle (its Log record) so reloading the same cycle after
	// a later sample is located does not start a new display cycle (G4I).
	unknown  int
	cycleKey string
	// estimated holds positions for unlocated samples of this cycle taken
	// from a same-second fix that the host received before the sample's
	// journal line, while the commander stood still (G4I P1-02). They are
	// shown as estimates only: never exclusion evidence, never clearance,
	// never stored as a confirmed position.
	estimated []fieldops.Position
	// lastFix and prevFix are the two latest applied surface fixes.
	lastFix, prevFix *surfaceFix
	// restored records the body/cycle already checked for persisted progress,
	// so a restart reads SQLite once per body rather than on every movement.
	restored string
	// recapture asks the journal batch to re-evaluate the latest Status once
	// all of its events are applied (system, commander and body state).
	recapture bool
}

// clearBioSurfaceLocked ends telemetry and the sampling cycle. dropStatus
// also forgets the last Status snapshot (source change).
func (s *Service) clearBioSurfaceLocked(dropStatus bool) {
	if dropStatus {
		s.bioStatus = nil
		s.bioSurface.invalidObs = s.bioObservation
		s.bioSurface.generation++
	}
	b := &s.bioSurface
	if b.view.Body == "" && b.body == "" && len(b.pending) == 0 && len(b.points) == 0 {
		return
	}
	s.endBioCycleLocked()
	s.setBioSurfaceLocked(BioSurface{}, "", "")
}

func (s *Service) endBioCycleLocked() {
	b := &s.bioSurface
	b.pending = nil
	b.system, b.body, b.species, b.variant = "", "", "", ""
	b.points, b.estimated = nil, nil
	b.minimum = nil
	b.unknown, b.cycleKey = 0, ""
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
		s.stopped || !s.liveTailingLocked() ||
		fid == "" || fid != s.active || fid != b.fid || s.activeSource != b.source ||
		s.commanders[fid].systemAddress != b.view.System {
		return BioSurface{Revision: b.revision, Cycle: b.cycle}
	}
	return b.view
}

// BioModuleChanged publishes revocation immediately. Existing journal rows
// and previously correlated pins are left in the database. Re-evaluation
// keeps every context check: an invalidated observation stays invalid.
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

// bioBoundaryLocked ends the cycle at a context boundary and starts a new
// context generation. Every Status observation delivered so far becomes
// invalid. The barrier only moves forward: a replayed backlog may apply
// older batches later.
func (s *Service) bioBoundaryLocked(event journal.Event) {
	s.clearBioSurfaceLocked(false)
	b := &s.bioSurface
	b.generation++
	b.invalidObs = s.bioObservation
	b.recapture = true
	if !event.Timestamp.Before(b.barrier) {
		b.barrier = event.Timestamp
		var v struct{ Body string }
		_ = json.Unmarshal(event.Raw, &v)
		b.boundaryKind, b.boundaryBody = event.Type, v.Body
	}
}

// statusCurrentLocked decides whether the latest Status observation belongs
// to the current context. Game timestamps have one-second resolution and
// Status and journal files are read independently, so the order is decided
// conservatively:
//
//   - older than the latest boundary: an earlier context;
//   - delivered before the boundary: valid only if its game time is strictly
//     later than the boundary (it was written after it);
//   - delivered after the boundary with the same game second: a genuinely new
//     observation, unless it still names the body a LeaveBody departed or a
//     different body than an ApproachBody approached.
func (s *Service) statusCurrentLocked(status fieldops.StatusObservation) bool {
	b := &s.bioSurface
	switch {
	case status.At.Before(b.barrier):
		return false
	case s.bioStatusObservation <= b.invalidObs:
		return status.At.After(b.barrier)
	case status.At.Equal(b.barrier):
		switch b.boundaryKind {
		case "LeaveBody":
			return status.BodyName == "" || status.BodyName != b.boundaryBody
		case "ApproachBody":
			return status.BodyName == b.boundaryBody
		}
	}
	return true
}

type organicRecord struct {
	Body                              json.Number
	ScanType, Genus, Species, Variant string
}

// witnessBioSampleLocked applies one committed live ScanOrganic. A Log or
// Sample starts a pending position for that exact record. An Analyse never
// carries a position and only completes the cycle it matches: the store
// decides with the commander, session, system, body and organism evidence.
func (s *Service) witnessBioSampleLocked(event journal.Event) {
	if event.Type != "ScanOrganic" {
		return
	}
	b := &s.bioSurface
	var sample organicRecord
	if json.Unmarshal(event.Raw, &sample) != nil {
		return
	}
	b.restored = ""
	if sample.ScanType == "Analyse" {
		if b.body != "" && s.store != nil && s.displayFIDLocked() != "" {
			s.reloadActiveBioLocked(s.displayFIDLocked(), b.system, b.body)
		}
		b.cycle++
		s.captureBioLocked()
		return
	}
	// A Sample of the organism already being sampled on this body continues
	// its cycle: markers, exclusion and the display cycle are kept. A Log, or
	// a sample of another organism or body, starts a new cycle (G4I).
	continuing := sample.ScanType == "Sample" && b.species != "" && b.system == event.SystemAddress &&
		b.body == sample.Body.String() && b.species == sample.Species && b.variant == sample.Variant
	if !continuing {
		b.points, b.minimum, b.estimated = nil, nil, nil
		b.unknown, b.cycleKey = 0, ""
		b.cycle++
	}
	b.system, b.body = event.SystemAddress, sample.Body.String()
	if sample.ScanType == "Log" || sample.ScanType == "Sample" {
		b.species, b.variant = sample.Species, sample.Variant
		if b.minimum == nil {
			b.minimum = fieldops.MinimumDistance(sample.Genus)
		}
		s.bioWitness++
		diaglog.Debug("bioscan.sample", "Sample witnessed; waiting for post-commit Status evidence", "stage", sample.ScanType, "body", sample.Body.String())
		b.pending = append(b.pending, &pendingSample{
			ref: history.BioEventRef{Source: event.Position.FileID, Sequence: event.Position.Sequence, Offset: event.Position.Offset,
				System: event.SystemAddress, Body: sample.Body.String(), Stage: sample.ScanType,
				Genus: sample.Genus, Species: sample.Species, Variant: sample.Variant},
			at: event.Timestamp, generation: b.generation, witness: s.bioWitness, observation: s.bioObservation,
		})
		if len(b.pending) > 8 {
			b.pending = b.pending[len(b.pending)-8:]
		}
		// Ask for a Status poll that starts after this commit.
		select {
		case s.bioPollRequest <- struct{}{}:
		default:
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
		if b.view.Body != "" || b.view.Radar != nil || b.view.Cycle != b.cycle {
			s.setBioSurfaceLocked(BioSurface{}, fid, s.activeSource)
		}
	}
	if s.store == nil || !s.store.BuiltinEnabled("bioscan") || fid == "" || fid != s.active ||
		s.stopped || !s.liveTailingLocked() || system == "" {
		publishEmpty()
		return
	}
	status, valid := fieldops.ParseStatus(s.bioStatus)
	if !valid || status.BodyName == "" || !s.statusCurrentLocked(status) {
		if valid {
			s.abandonPendingLocked(status.At)
		}
		publishEmpty()
		return
	}
	body := s.views.exploration.BodyIDByName(fid, system, status.BodyName)
	if body == "" {
		s.abandonPendingLocked(status.At)
		publishEmpty()
		return
	}
	if b.body != "" && (b.system != system || b.body != body) {
		s.endBioCycleLocked()
	}
	key := system + "/" + body + "/" + uitoa(b.generation)
	if !status.Surface {
		// Before landing or in orbit: the body is known, the radar is not.
		// The sampling cycle survives this temporary loss of telemetry.
		s.abandonPendingLocked(status.At)
		if b.view.Body != body || b.view.System != system || b.view.Radar != nil || b.view.Cycle != b.cycle || b.fid != fid || b.source != s.activeSource {
			s.setBioSurfaceLocked(BioSurface{System: system, Body: body}, fid, s.activeSource)
		}
		return
	}
	if len(b.points) == 0 && len(b.pending) == 0 {
		if marker := key + "/" + uitoa(b.cycle); b.restored != marker {
			b.restored = marker
			s.loadActiveBioLocked(fid, system, body)
		}
	}
	if fix := (surfaceFix{status.Position, status.At, body, b.generation}); b.lastFix == nil || *b.lastFix != fix {
		b.prevFix, b.lastFix = b.lastFix, &fix
	}
	radar := &LegacyBioRadar{Player: status.Position, Heading: status.Heading}
	v := BioSurface{System: system, Body: body, Radar: radar}
	if b.system == system && b.body == body && b.species != "" {
		// Located samples are always markers; exclusion evidence (Points) and
		// clearance need every sample located. An unlocated sample is counted,
		// never given a position (G4I).
		v.Spacing = fieldops.LiveSpacing(status.Position, b.points, b.minimum, b.unknown == 0)
		v.Spacing.Unknown = b.unknown
		radar.Markers = b.points
		if b.unknown == 0 {
			radar.Points = b.points
		}
		radar.Estimated = b.estimated
		v.Spacing.Estimated = len(b.estimated)
		v.Species, v.Variant = b.species, b.variant
	}
	v.Cycle = b.cycle
	if b.fid == fid && b.source == s.activeSource && sameBioView(b.view, v) {
		return // Status changed outside position, heading and spacing.
	}
	s.setBioSurfaceLocked(v, fid, s.activeSource)
}

// abandonPendingLocked leaves a pending sample's position unknown once an
// observation without a usable surface fix is later than the sample. The
// sidecar never delivers an older Status after a newer one, so no fix from
// before the sample can still arrive. Its witnessed progress stays in the
// journal history.
func (s *Service) abandonPendingLocked(observed time.Time) {
	b := &s.bioSurface
	kept := b.pending[:0]
	for _, p := range b.pending {
		if !observed.After(p.at) {
			kept = append(kept, p)
		} else if p.generation == b.generation && p.ref.System == b.system && p.ref.Body == b.body {
			b.unknown++
			diaglog.Debug("bioscan.sample", "Sample position left unknown", "stage", p.ref.Stage, "reason", "no usable surface fix before a later observation", "sampleAt", p.at, "observedAt", observed)
		}
	}
	b.pending = kept
}

// sameBioView compares everything a display receives except the revision.
func sameBioView(a, b BioSurface) bool {
	if a.System != b.System || a.Body != b.Body || a.Cycle != b.Cycle || a.Species != b.Species || a.Variant != b.Variant || a.Spacing.Unknown != b.Spacing.Unknown || a.Spacing.Estimated != b.Spacing.Estimated ||
		(a.Radar == nil) != (b.Radar == nil) || !sameFloat(a.Spacing.DistanceM, b.Spacing.DistanceM) ||
		!sameFloat(a.Spacing.RemainingM, b.Spacing.RemainingM) || a.Spacing.AllLocationsKnown != b.Spacing.AllLocationsKnown {
		return false
	}
	if a.Radar == nil {
		return true
	}
	pa, pb := a.Radar.Player, b.Radar.Player
	return pa.Latitude == pb.Latitude && pa.Longitude == pb.Longitude && pa.Radius == pb.Radius &&
		sameFloat(a.Radar.Heading, b.Radar.Heading) && len(a.Radar.Points) == len(b.Radar.Points) && len(a.Radar.Markers) == len(b.Radar.Markers)
}

func sameFloat(a, b *float64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

// resolveBioPendingLocked locates committed samples from causal Status
// evidence (AUD-03, re-audit B2, final verification B2). Status.json holds
// only the latest snapshot. A poll that started after the sample record was
// committed reads the snapshot that was current at a moment after the
// sample. If that snapshot is a valid surface fix of the sample's body, in
// the sample's context generation, and its game time is strictly earlier
// than the sample, nothing was written between the fix and the sample: the
// commander stood there. A fix from the same game second (ordering
// ambiguous), a later fix (movement), a telemetry gap or any context change
// leaves the position unknown; the sample keeps its witnessed progress.
// started is the witness sequence observed when the poll began.
func (s *Service) resolveBioPendingLocked(started uint64) {
	b := &s.bioSurface
	if len(b.pending) == 0 {
		return
	}
	var due []*pendingSample
	kept := b.pending[:0]
	for _, p := range b.pending {
		if p.witness <= started {
			due = append(due, p)
		} else {
			kept = append(kept, p)
		}
	}
	b.pending = kept
	if len(due) == 0 {
		return
	}
	fid := s.displayFIDLocked()
	system := s.commanders[fid].systemAddress
	if s.store == nil || !s.store.BuiltinEnabled("bioscan") || fid == "" || fid != s.active ||
		s.stopped || !s.liveTailingLocked() || system == "" {
		return
	}
	if s.bioStatusUnreadable {
		// The latest write could not be read; its content is unknown. Keep
		// the samples pending for the next valid read.
		b.pending = append(due, b.pending...)
		return
	}
	status, valid := fieldops.ParseStatus(s.bioStatus)
	if !valid || !status.Surface || !s.statusCurrentLocked(status) {
		return
	}
	body := s.views.exploration.BodyIDByName(fid, system, status.BodyName)
	located := false
	unknownBefore, estimatedBefore := b.unknown, len(b.estimated)
	for _, p := range due {
		if p.generation != b.generation || p.ref.System != system || p.ref.Body != body || !status.At.Before(p.at) {
			diaglog.Debug("bioscan.sample", "Sample position left unknown", "stage", p.ref.Stage, "reason", bioUnlocatedReason(p.generation != b.generation, p.ref.Body != body, !status.At.Before(p.at)), "sampleAt", p.at, "statusAt", status.At, "generation", p.generation, "currentGeneration", b.generation)
			if p.generation == b.generation && p.ref.System == b.system && p.ref.Body == b.body {
				b.unknown++
				if s.sameSecondEstimateLocked(p, status, body) {
					b.estimated = append(b.estimated, status.Position)
					diaglog.Debug("bioscan.sample", "Sample position estimated from a same-second fix received before the sample while stationary", "stage", p.ref.Stage, "sampleAt", p.at)
				}
			}
			continue
		}
		if err := s.store.RecordBioPosition(fid, p.ref, status.Position, history.BioPositionLatest, s.activeSource); err == nil {
			located = true
			diaglog.Debug("bioscan.sample", "Sample located from post-commit Status evidence", "stage", p.ref.Stage)
		}
	}
	if located && body != "" {
		s.loadActiveBioLocked(fid, system, body)
		s.captureBioLocked()
	} else if b.unknown != unknownBefore || len(b.estimated) != estimatedBefore {
		// Publish the unknown or estimated sample now rather than with the
		// next Status change (G4I).
		s.captureBioLocked()
	}
}

// sameSecondEstimateLocked decides whether status, the post-commit fix,
// may serve as an estimated position for p (G4I P1-02). Whole-second journal
// time cannot order a fix and a sample from the same second. The estimate
// needs all of: the same game second; the fix was delivered to the host
// before the sample's journal line was applied; the same body, context and
// cycle; and no movement beyond 5 m between the two latest fixes, so a fix
// written after the commander moved is never assigned to the earlier
// sample. Anything else stays unknown.
func (s *Service) sameSecondEstimateLocked(p *pendingSample, status fieldops.StatusObservation, body string) bool {
	b := &s.bioSurface
	if !status.At.Equal(p.at) || s.bioStatusObservation > p.observation || b.lastFix == nil || b.prevFix == nil {
		return false
	}
	last, prev := b.lastFix, b.prevFix
	if !last.at.Equal(status.At) || last.position != status.Position || last.body != body || prev.body != body ||
		last.generation != b.generation || prev.generation != b.generation {
		return false
	}
	moved, ok := fieldops.SurfaceDistance(prev.position, last.position)
	return ok && moved <= stationaryEstimateM && len(b.estimated) < b.unknown
}

// resolveBioCommittedLocked runs right after samples are committed. It reads
// Status.json once; that read starts after the commit. If the file still
// holds exactly the snapshot already applied, nothing was written since that
// snapshot, so it is post-commit evidence and the samples resolve now under
// the rules above. Any other content (a newer write, a write in progress, an
// unreadable file) leaves them to the post-commit poll, which applies the
// change first.
func (s *Service) resolveBioCommittedLocked() {
	if len(s.bioSurface.pending) == 0 || s.bioSidecar == nil || len(s.bioStatus) == 0 {
		return
	}
	raw, ok := s.bioSidecar.Peek("Status")
	if !ok || !bytes.Equal(raw, s.bioStatus) {
		return
	}
	s.resolveBioPendingLocked(s.bioWitness)
}

// loadActiveBioLocked restores the committed, continuous active cycle for the
// current body from SQLite (live correlation or after an ERIDION restart).
func (s *Service) loadActiveBioLocked(fid, system, body string) {
	b := &s.bioSurface
	samples := s.store.ActiveBioSamples(context.Background(), fid, system, body, s.activeSource)
	if len(samples) == 0 {
		return
	}
	// The cycle started by a witnessed Log has no store identity yet; the
	// first reload of that same organism on that body adopts it.
	adopt := b.cycleKey == "" && b.system == system && b.body == body && b.species == samples[0].Species && b.variant == samples[0].Variant
	key := s.setActiveBioLocked(system, body, samples)
	if key != b.cycleKey {
		if !adopt {
			b.cycle++
		}
		b.cycleKey = key
	}
	b.restored = system + "/" + body + "/" + uitoa(b.generation) + "/" + uitoa(b.cycle)
}

// reloadActiveBioLocked re-reads the active cycle after an Analyse: a
// matching Analyse completes it (no active samples remain); an unrelated or
// ambiguous Analyse leaves the same samples.
func (s *Service) reloadActiveBioLocked(fid, system, body string) {
	b := &s.bioSurface
	samples := s.store.ActiveBioSamples(context.Background(), fid, system, body, s.activeSource)
	if len(samples) == 0 {
		if len(b.points) > 0 || b.species != "" {
			b.points, b.minimum, b.estimated = nil, nil, nil
			b.species, b.variant = "", ""
			b.unknown, b.cycleKey = 0, ""
		}
		return
	}
	b.cycleKey = s.setActiveBioLocked(system, body, samples)
}

// setActiveBioLocked applies a committed cycle (newest first, ending with
// its Log) and returns the cycle's identity. Located samples become points;
// samples without a position are counted as unknown.
func (s *Service) setActiveBioLocked(system, body string, samples []history.BioSample) string {
	b := &s.bioSurface
	points := make([]fieldops.Position, 0, len(samples))
	unknown := 0
	for _, sample := range samples {
		if sample.Position == nil {
			unknown++
			continue
		}
		points = append(points, *sample.Position)
	}
	b.system, b.body = system, body
	b.points, b.minimum = points, fieldops.MinimumDistance(samples[0].Genus)
	b.species, b.variant = samples[0].Species, samples[0].Variant
	b.unknown = unknown
	if len(b.estimated) > unknown {
		b.estimated = b.estimated[:unknown]
	}
	log := samples[len(samples)-1]
	return log.Source + "/" + strconv.FormatInt(log.Event, 10)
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

func bioUnlocatedReason(generation, body, sameOrLater bool) string {
	switch {
	case generation:
		return "context changed after the sample"
	case body:
		return "Status names another body"
	case sameOrLater:
		return "no fix strictly earlier than the sample"
	}
	return "unknown"
}
