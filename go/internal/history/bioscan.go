package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"slices"
)

type BioSample struct {
	Source     string             `json:"-"`
	Sequence   int64              `json:"-"`
	Offset     int64              `json:"-"`
	Event      int64              `json:"-"`
	Session    string             `json:"-"`
	Stage      string             `json:"stage"`
	Genus      string             `json:"genus"`
	Species    string             `json:"species"`
	Variant    string             `json:"variant"`
	At         string             `json:"at"`
	Position   *fieldops.Position `json:"position,omitempty"`
	Notice     string             `json:"notice"`
	DistanceM  *float64           `json:"distanceM"`
	RemainingM *float64           `json:"remainingM"`
}

// Notices stored with a correlated sample position. Neither is an exact pin.
// BioPositionAdjacent labels rows written by earlier builds; new rows use
// BioPositionLatest only (G4G re-audit B2: a later fix is never attributed).
const (
	BioPositionAdjacent = "Time-adjacent Status snapshot (up to 2s), not an exact sample pin"
	BioPositionLatest   = "Latest Status position before the sample with no movement reported in between, not an exact sample pin"
)

// BioEventRef names one committed ScanOrganic record exactly: its journal
// source, record sequence and byte offset, plus the organism identity the
// caller witnessed. RecordBioPosition writes only to that record.
type BioEventRef struct {
	Source                  string
	Sequence                uint64
	Offset                  int64
	System, Body, Stage     string
	Genus, Species, Variant string
}

// RecordBioPosition stores a position the caller correlated with one exact
// live Log or Sample (gamestate checks continuity, context generation and
// game time). The store re-checks that record: commander, source, record
// position, system, body, stage, organism and the verified current session.
// It never chooses "the newest ScanOrganic". Analyse carries no position.
func (s *Store) RecordBioPosition(fid string, ref BioEventRef, p fieldops.Position, notice, source string) error {
	if fid == "" || ref.System == "" || ref.Body == "" || ref.Source == "" || ref.Source != source || ref.Sequence == 0 ||
		(ref.Stage != "Log" && ref.Stage != "Sample") || notice != BioPositionLatest {
		return nil
	}
	if _, ok := fieldops.SurfaceDistance(p, p); !ok {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var id int64
	var raw string
	e := s.writer.QueryRow(`SELECT e.event_id,e.raw_relevant_json FROM journal_events e WHERE e.commander_fid=? AND e.source_id=? AND e.record_sequence=? AND e.byte_offset=? AND e.system_address=? AND e.type='ScanOrganic' AND e.session_id IS NOT NULL AND e.session_id=(SELECT context_session FROM journal_sources WHERE source_id=e.source_id AND context_fid=e.commander_fid AND state='verified')`, fid, ref.Source, ref.Sequence, ref.Offset, ref.System).Scan(&id, &raw)
	if e == sql.ErrNoRows {
		return nil
	}
	if e != nil {
		return e
	}
	v := object([]byte(raw))
	if identifier(v["Body"]) != ref.Body || text(v["ScanType"]) != ref.Stage || text(v["Genus"]) != ref.Genus || text(v["Species"]) != ref.Species || text(v["Variant"]) != ref.Variant {
		return nil
	}
	_, e = s.writer.Exec("INSERT OR IGNORE INTO bio_positions VALUES(?,?,?,?,?,?,?,?,?)", id, fid, ref.System, ref.Body, p.Latitude, p.Longitude, p.Radius, p.At, notice)
	return e
}

func sameOrganism(a, b BioSample) bool {
	return a.Session != "" && a.Session == b.Session && a.Source == b.Source && a.Genus == b.Genus && a.Species == b.Species && a.Variant == b.Variant
}

// bioPrefix returns the witnessed sampling cycle that ends at samples[i]
// (newest first): Log, one or two Samples and an optional Analyse. The game
// writes the third sample as a second Sample and Analyse follows separately;
// Log, Sample, Analyse is also accepted. Members share session, source and
// organism identity and, when requested, a position (Analyse never has one).
// An Analyse of another organism between members is not evidence about this
// cycle and is skipped; another organism's Log or Sample interrupts it.
func bioPrefix(samples []BioSample, i int, positions bool) ([]BioSample, bool) {
	if i < 0 || i >= len(samples) {
		return nil, false
	}
	target := samples[i]
	members := []BioSample{}
	sampled := 0
	for j := i; j < len(samples) && j-i < 16 && len(members) < 4; j++ {
		b := samples[j]
		if !sameOrganism(b, target) {
			if j > i && b.Stage == "Analyse" {
				continue
			}
			return nil, false
		}
		switch {
		case b.Stage == "Analyse" && j == i:
		case b.Stage == "Sample" && sampled < 2:
			sampled++
		case b.Stage == "Log" && (sampled > 0 || j == i):
			members = append(members, b)
			if target.Stage == "Analyse" && sampled == 0 {
				return nil, false
			}
			if positions {
				for _, m := range members {
					if m.Stage != "Analyse" && m.Position == nil {
						return nil, false
					}
				}
			}
			return members, true
		default:
			return nil, false
		}
		members = append(members, b)
	}
	return nil, false
}

func (s *Store) BioBody(ctx context.Context, fid, system, body string) (map[string]any, error) {
	systemAddress := system
	out := map[string]any{"version": fieldops.BioRuleVersion(), "candidates": []fieldops.Candidate{}, "samples": []BioSample{}, "notice": "Pinned community criteria may be outdated. Possible species are not confirmed. Sample location unknown unless a correlated Status snapshot exists."}
	var raw string
	e := s.reader.QueryRowContext(ctx, "SELECT raw_json FROM body_observations WHERE commander_fid=? AND system_address=? AND body_id=? AND json_extract(raw_json,'$.event')='Scan' ORDER BY source_event_id DESC LIMIT 1", fid, system, body).Scan(&raw)
	if e != nil && e != sql.ErrNoRows {
		return out, e
	}
	scan := object([]byte(raw))
	samples, genera, e := s.bioSamples(ctx, fid, system, body, 24)
	if e != nil {
		return out, e
	}
	for i := range samples {
		a := &samples[i]
		if a.Session == "" || a.Position == nil || (a.Stage != "Sample" && a.Stage != "Analyse") {
			continue
		}
		// A witnessed prefix Log->Sample[->Sample][->Analyse] is required.
		// Never borrow positions from an incomplete previous cycle.
		cycle, valid := bioPrefix(samples, i, true)
		if !valid {
			continue
		}
		log := cycle[len(cycle)-1]
		valid, err := s.bioCycleContinuous(ctx, fid, system, body, log, *a, len(cycle))
		if err != nil {
			return out, err
		}
		if !valid {
			continue
		}
		var nearest *float64
		for _, b := range cycle[1:] {
			d, ok := fieldops.SurfaceDistance(*a.Position, *b.Position)
			if !ok {
				valid = false
				break
			}
			if nearest == nil || d < *nearest {
				nearest = &d
			}
		}
		if !valid {
			continue
		}
		a.DistanceM = nearest
		if minimum := fieldops.MinimumDistance(a.Genus); minimum != nil && nearest != nil {
			remaining := *minimum - *nearest
			if remaining < 0 {
				remaining = 0
			}
			a.RemainingM = &remaining
		}
	}
	out["samples"] = samples
	systemEvidence, err := s.bioSystem(ctx, fid, systemAddress)
	if err != nil {
		return out, err
	}
	out["system"] = systemEvidence
	// A missing genus stays unknown. Observed signal evidence is needed before
	// environmental suggestions; the caller supplies it from the survey reducer.
	out["scan"] = json.RawMessage(raw)
	out["genera"] = genera
	out["environment"] = scan
	return out, nil
}
func (s *Store) bioSamples(ctx context.Context, fid, system, body string, limit int) ([]BioSample, []string, error) {
	rows, e := s.reader.QueryContext(ctx, `SELECT e.raw_relevant_json,coalesce(e.event_utc,''),p.latitude,p.longitude,p.radius,p.status_at,coalesce(e.session_id,''),e.event_id,e.source_id,e.record_sequence,e.byte_offset FROM bio_samples b JOIN journal_events e ON e.event_id=b.source_event_id LEFT JOIN bio_positions p ON p.source_event=e.event_id WHERE b.commander_fid=? AND b.system_address=? AND b.entity_id=? ORDER BY b.source_event_id DESC LIMIT ?`, fid, system, body, limit)
	if e != nil {
		return nil, nil, e
	}
	defer rows.Close()
	samples := []BioSample{}
	genera := []string{}
	for rows.Next() {
		var v BioSample
		var raw string
		var lat, lon, radius sql.NullFloat64
		var at sql.NullString
		if e = rows.Scan(&raw, &v.At, &lat, &lon, &radius, &at, &v.Session, &v.Event, &v.Source, &v.Sequence, &v.Offset); e != nil {
			return nil, nil, e
		}
		x := object([]byte(raw))
		v.Stage = text(x["ScanType"])
		v.Genus = text(x["Genus"])
		v.Species = text(x["Species"])
		v.Variant = text(x["Variant"])
		genera = append(genera, v.Genus)
		v.Notice = "sample location unknown"
		if lat.Valid && lon.Valid && radius.Valid && at.Valid {
			v.Position = &fieldops.Position{Latitude: lat.Float64, Longitude: lon.Float64, Radius: radius.Float64, At: at.String}
			v.Notice = "Derived from time-adjacent Status snapshots; not game-confirmed eligible or an exact pin"
		}
		samples = append(samples, v)
	}
	if e = rows.Err(); e != nil {
		return nil, nil, e
	}
	rows.Close()
	return samples, genera, nil
}

// bioCycleBoundaries end an in-game sampling cycle. Liftoff is deliberately
// absent: dismissing or recalling the ship (PlayerControlled false) and
// flying it to another sampling spot on the same body keep game progress.
// Upstream EDMC-BioScan and the original DAEDALUS tracker do not reset on it.
var bioCycleBoundaries = []string{"Fileheader", "LoadGame", "Shutdown", "FSDJump", "CarrierJump", "Location", "ApproachBody", "LeaveBody"}

// ActiveBioSamples reads only a committed, continuous live sampling prefix
// (G4I: members keep a nil Position when their location is unknown)
// (newest first): Log, Log+Sample or Log+Sample+Sample. A cycle completed by
// a matching Analyse has no active exclusion. An Analyse of another organism,
// body or session is ignored (G4G re-audit B3). Environment and historical
// sample calculations are outside this path.
func (s *Store) ActiveBioSamples(ctx context.Context, fid, system, body, source string) []BioSample {
	samples, _, err := s.bioSamples(ctx, fid, system, body, 12)
	if err != nil || len(samples) == 0 {
		return nil
	}
	head := -1
	for i, sample := range samples {
		if sample.Stage == "Log" || sample.Stage == "Sample" {
			head = i
			break
		}
	}
	if head < 0 {
		return nil
	}
	for _, newer := range samples[:head] {
		if newer.Stage == "Analyse" && sameOrganism(newer, samples[head]) {
			return nil // completed
		}
	}
	h := samples[head]
	if h.Source != source || h.Session == "" || h.Session != s.BioSession(fid, source) || h.Event != s.ActiveOrganicEvent(fid, source) {
		return nil
	}
	// G4I: the cycle is returned with positions where they are known. A
	// sample whose position is genuinely unavailable stays in the cycle with
	// no position, so located samples are never hidden because an earlier
	// one could not be located; nothing is ever given a borrowed position.
	cycle, ok := bioPrefix(samples, head, false)
	if !ok {
		return nil
	}
	if len(cycle) == 1 {
		return cycle
	}
	if continuous, err := s.bioCycleContinuous(ctx, fid, system, body, cycle[len(cycle)-1], h, len(cycle)); err != nil || !continuous {
		return nil
	}
	return cycle
}

// ActiveOrganicEvent returns the newest Log or Sample record when no context
// boundary followed it. Analyse is a completion record that can arrive late
// or for another organism, so it neither starts nor hides an active cycle.
func (s *Store) ActiveOrganicEvent(fid, source string) int64 {
	var event int64
	var kind string
	if e := s.reader.QueryRow("SELECT event_id,type FROM journal_events WHERE commander_fid=? AND source_id=? AND type IN ('ScanOrganic',"+quotedList(bioCycleBoundaries)+") AND NOT (type='ScanOrganic' AND coalesce(json_extract(raw_relevant_json,'$.ScanType'),'')='Analyse') ORDER BY event_id DESC LIMIT 1", fid, source).Scan(&event, &kind); e != nil || kind != "ScanOrganic" {
		return 0
	}
	return event
}

func quotedList(values []string) string {
	out := ""
	for i, v := range values {
		if i > 0 {
			out += ","
		}
		out += "'" + v + "'"
	}
	return out
}

func (s *Store) BioSession(fid, source string) string {
	var session string
	_ = s.reader.QueryRow("SELECT coalesce(context_session,'') FROM journal_sources WHERE source_id=? AND context_fid=? AND state='verified'", source, fid).Scan(&session)
	return session
}

// Metadata for every journal record is retained, even when its payload is not.
// Bound the proof work and fail closed on gaps or context/cycle boundaries.
// want is the number of ScanOrganic records from log to target inclusive.
func (s *Store) bioCycleContinuous(ctx context.Context, fid, system, body string, log, target BioSample, want int) (bool, error) {
	if target.Sequence <= log.Sequence || target.Sequence-log.Sequence > 4096 || want < 2 || want > 4 {
		return false, nil
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT e.record_sequence,coalesce(e.session_id,''),coalesce(e.commander_fid,''),e.type,e.raw_relevant_json FROM journal_events e JOIN journal_sources j ON j.source_id=e.source_id JOIN game_sessions g ON g.session_id=e.session_id AND g.commander_fid=e.commander_fid AND g.file_id=e.source_id WHERE e.source_id=? AND j.state='verified' AND e.byte_offset>=? AND e.byte_offset<=? ORDER BY e.byte_offset LIMIT 4097`, log.Source, log.Offset, target.Offset)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	next := log.Sequence
	organic, sampled, analysed := 0, 0, false
	for rows.Next() {
		var sequence int64
		var session, commander, kind, raw string
		if err = rows.Scan(&sequence, &session, &commander, &kind, &raw); err != nil {
			return false, err
		}
		if sequence != next || session != log.Session || commander != fid {
			return false, nil
		}
		next++
		if slices.Contains(bioCycleBoundaries, kind) {
			return false, nil
		}
		if kind != "ScanOrganic" {
			continue
		}
		v := object([]byte(raw))
		stage := text(v["ScanType"])
		same := identifier(v["Body"]) == body && identifier(v["SystemAddress"]) == system && text(v["Genus"]) == target.Genus && text(v["Species"]) == target.Species && text(v["Variant"]) == target.Variant
		if !same {
			// Another organism's Analyse is not evidence about this cycle;
			// another organism's Log or Sample interrupts it.
			if stage == "Analyse" {
				continue
			}
			return false, nil
		}
		if analysed {
			return false, nil
		}
		switch {
		case organic == 0 && stage == "Log":
		case organic > 0 && stage == "Sample" && sampled < 2:
			sampled++
		case organic > 0 && stage == "Analyse" && sampled > 0:
			analysed = true
		default:
			return false, nil
		}
		organic++
	}
	if err = rows.Err(); err != nil {
		return false, err
	}
	return next == target.Sequence+1 && organic == want, nil
}

// bioSystem returns the journal evidence about the body's system that the
// BioScan criteria use: name and coordinates (Location/FSDJump), and the
// latest Scan of each star and planet this commander observed there.
func (s *Store) bioSystem(ctx context.Context, fid, system string) (fieldops.Environment, error) {
	return s.readBioSystem(ctx, fid, system, nil)
}

// BioSurveyEnvironment returns the evidence shared by all currently displayed bodies.
func (s *Store) BioSurveyEnvironment(ctx context.Context, fid, system string) (fieldops.Environment, map[string]map[string]any, error) {
	scans := make(map[string]map[string]any)
	env, err := s.readBioSystem(ctx, fid, system, scans)
	return env, scans, err
}

func (s *Store) readBioSystem(ctx context.Context, fid, system string, scans map[string]map[string]any) (fieldops.Environment, error) {
	var env fieldops.Environment
	var name sql.NullString
	var x, y, z sql.NullFloat64
	e := s.reader.QueryRowContext(ctx, "SELECT name,x,y,z FROM systems WHERE system_address=?", system).Scan(&name, &x, &y, &z)
	if e != nil && e != sql.ErrNoRows {
		return env, e
	}
	env.SystemName = name.String
	if x.Valid && y.Valid && z.Valid {
		env.Coords = &[3]float64{x.Float64, y.Float64, z.Float64}
	}
	rows, e := s.reader.QueryContext(ctx, `SELECT o.body_id,o.raw_json FROM body_observations o WHERE o.commander_fid=? AND o.system_address=? AND json_extract(o.raw_json,'$.event')='Scan' AND o.source_event_id=(SELECT max(p.source_event_id) FROM body_observations p WHERE p.commander_fid=o.commander_fid AND p.system_address=o.system_address AND p.body_id=o.body_id AND json_extract(p.raw_json,'$.event')='Scan') LIMIT 512`, fid, system)
	if e != nil {
		return env, e
	}
	defer rows.Close()
	for rows.Next() {
		var id, raw string
		if e = rows.Scan(&id, &raw); e != nil {
			return env, e
		}
		v := object([]byte(raw))
		if scans != nil {
			scans[id] = v
		}
		bodyName := text(v["BodyName"])
		if star := text(v["StarType"]); star != "" {
			st := fieldops.StarEvidence{BodyName: bodyName, Type: star, Luminosity: text(v["Luminosity"])}
			if d, ok := v["DistanceFromArrivalLS"].(json.Number); ok {
				if f, err := d.Float64(); err == nil {
					st.DistanceLS = &f
				}
			}
			env.Stars = append(env.Stars, st)
		} else if class := text(v["PlanetClass"]); class != "" {
			env.Planets = append(env.Planets, fieldops.PlanetEvidence{BodyName: bodyName, Class: class})
		}
	}
	return env, rows.Err()
}
