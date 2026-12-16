// Package explorestate retains only bounded, journal-attested survey observations.
// The enclosing ingestion service serializes access. There is no IO or inference.
package explorestate

import (
	"bytes"
	"encoding/json"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

const (
	MaxSystems   = 8
	MaxBodies    = 512
	earthGravity = 9.80665
)

type BodyView struct {
	Details       *BodyDetails   `json:"details,omitempty"`
	Organisms     []OrganismView `json:"organisms,omitempty"`
	Name          string         `json:"name"`
	Kind          string         `json:"kind"`
	BodyID        string         `json:"bodyId"`
	Atmosphere    string         `json:"atmosphere"`
	Volcanism     string         `json:"volcanism"`
	Landable      *bool          `json:"landable"`
	Terraformable *bool          `json:"terraformable"`
	GravityG      *float64       `json:"gravityG"`
	DistanceLS    *float64       `json:"distanceLS"`
	BioSignals    *int           `json:"bioSignals"`
	GeoSignals    *int           `json:"geoSignals"`
	// MiningSignals counts Planetary Mining Locations (Rhino update). They
	// are neither biology nor geology.
	MiningSignals        *int  `json:"miningSignals,omitempty"`
	PreviouslyDiscovered *bool `json:"previouslyDiscovered"`
	// PreviouslyFootfalled is the game's WasFootfalled on Scan: whether
	// anyone had set foot on the body. It is biological evidence, separate
	// from astronomical discovery (G4I).
	PreviouslyFootfalled *bool `json:"previouslyFootfalled,omitempty"`
	// CodexSpecies are species identified on this body by a biological
	// CodexEntry naming its BodyID (G4I P1-03), with their localised names.
	// A Codex entry is written only for a discovery new to the commander's
	// Codex: it identifies a species on the body, it is not a sample, and
	// its absence proves nothing.
	CodexSpecies     []string `json:"codexSpecies,omitempty"`
	CodexNames       []string `json:"codexNames,omitempty"`
	PreviouslyMapped *bool    `json:"previouslyMapped"`
	DSSMapped        bool     `json:"dssMapped"`
	// Genuses are localized display labels paired by index with GenusIDs,
	// the stable journal genus symbols used for identity and inference.
	Genuses  []string `json:"genuses"`
	GenusIDs []string `json:"genusIds"`
}
type ExplorationView struct {
	SystemName        string     `json:"systemName"`
	SurveyState       string     `json:"surveyState"`
	ReportedBodyCount *int       `json:"reportedBodyCount"`
	FSSProgress       *float64   `json:"fssProgress"`
	AllBodiesFound    bool       `json:"allBodiesFound"`
	ScannerBodyCount  *int       `json:"scannerBodyCount"`
	Bodies            []BodyView `json:"bodies"`
	Truncated         bool       `json:"truncated"`
}
type contextState struct {
	activeOrganic                                *organismState
	verified, arrived, pending, continuous, seen bool
	address, name, fileID                        string
	// session is fixed at LoadGame/Fileheader: source and record position.
	session  string
	offset   int64
	sequence uint64
}
type systemKey struct{ commander, address string }
type bodyState struct {
	view      BodyView
	scanned   bool
	organisms []*organismState
}
type systemState struct {
	name                   string
	count, scannerCount    *int
	progress               *float64
	all, partial, overflow bool
	bodies                 map[string]*bodyState
}
type Model struct {
	cached   *surveyCache
	touched  bool // a system was accessed for mutation during ApplyEvent
	sessions map[string]*contextState
	order    []string
	systems  map[systemKey]*systemState
	lru      []systemKey
}

// BodyIDByName identifies an unambiguous exact body in the current system
// without cloning the full survey projection.
func (m *Model) BodyIDByName(commander, address, name string) string {
	context := m.sessions[commander]
	system := m.systems[systemKey{commander, address}]
	if context == nil || !context.verified || !context.arrived || context.address != address || system == nil || name == "" {
		return ""
	}
	var id string
	for candidate, body := range system.bodies {
		if body.view.Name == name && (body.scanned || len(body.organisms) > 0 || biologyReported(body.view) || len(body.view.Genuses) > 0) {
			if id != "" {
				return ""
			}
			id = candidate
		}
	}
	return id
}

// SignalCounts returns the biological and mining signal counts recorded for
// one body, nil when unknown.
func (m *Model) SignalCounts(key, address, body string) (bio, mining *int) {
	if system := m.systems[systemKey{key, address}]; system != nil {
		if b := system.bodies[body]; b != nil {
			return copyPtr(b.view.BioSignals), copyPtr(b.view.MiningSignals)
		}
	}
	return nil, nil
}

// biologyReported: a body without a Scan is listed only for biology that is
// there; a known zero is no reason to show a ring or an unscanned body.
func biologyReported(b BodyView) bool { return b.BioSignals != nil && *b.BioSignals > 0 }

func NewModel() *Model { m := &Model{}; m.ResetSource(); return m }
func (m *Model) ResetSource() {
	m.cached = nil
	m.sessions = map[string]*contextState{}
	m.order = nil
	m.systems = map[systemKey]*systemState{}
	m.lru = nil
}
func (m *Model) context(key string) *contextState {
	if s := m.sessions[key]; s != nil {
		return s
	}
	if len(m.order) >= 64 {
		old := m.order[0]
		delete(m.sessions, old)
		m.order = m.order[1:]
	}
	s := &contextState{}
	m.sessions[key] = s
	m.order = append(m.order, key)
	return s
}
func (m *Model) system(key systemKey, name string) *systemState {
	m.touched = true
	s := m.systems[key]
	for i, k := range m.lru {
		if k == key {
			m.lru = append(m.lru[:i], m.lru[i+1:]...)
			break
		}
	}
	if s == nil {
		if len(m.lru) >= MaxSystems {
			delete(m.systems, m.lru[0])
			m.lru = m.lru[1:]
		}
		s = &systemState{name: name, bodies: map[string]*bodyState{}}
		m.systems[key] = s
	}
	m.lru = append(m.lru, key)
	return s
}

// sessionFingerprint captures the session fields the survey view and its
// evidence handling depend on. Position bookkeeping is excluded: it changes
// on every event without changing what the view shows.
type sessionFingerprint struct {
	verified, arrived, pending, continuous bool
	address, name                          string
	activeOrganic                          *organismState
}

func fingerprint(s *contextState) sessionFingerprint {
	return sessionFingerprint{s.verified, s.arrived, s.pending, s.continuous, s.address, s.name, s.activeOrganic}
}

// ApplyEvent keeps the cached survey view when an event changes neither the
// session state nor any system: irrelevant continuous events reuse it, while
// continuity breaks, new sessions, arrivals and survey evidence invalidate it.
func (m *Model) ApplyEvent(key string, e journal.Event) {
	sessions := len(m.order)
	existing := m.sessions[key] != nil
	s := m.context(key)
	before := fingerprint(s)
	m.touched = false
	m.applyEvent(key, s, e)
	if m.touched || !existing || len(m.order) != sessions || fingerprint(s) != before {
		m.cached = nil
	}
}

func (m *Model) applyEvent(key string, s *contextState, e journal.Event) {
	// Only a new explicit session restores identity after unordered source data.
	if e.Type == "LoadGame" || e.Type == "Fileheader" {
		*s = contextState{verified: e.Type == "LoadGame" && key != "" && e.FID != "", continuous: true, seen: true, fileID: e.Position.FileID, offset: e.Position.Offset, sequence: e.Position.Sequence,
			session: e.Position.FileID + "@" + strconv.FormatInt(e.Position.Offset, 10)}
		return
	}
	if s.seen && (e.Position.FileID == "" || e.Position.FileID != s.fileID || e.Position.Offset <= s.offset || (s.sequence != 0 && e.Position.Sequence != 0 && e.Position.Sequence != s.sequence+1)) {
		s.continuous = false
		s.verified = false
		s.arrived = false
	}
	s.seen = true
	s.fileID = e.Position.FileID
	s.offset = e.Position.Offset
	s.sequence = e.Position.Sequence
	switch e.Type {
	case "Shutdown":
		s.verified = false
		s.arrived = false
		return
	case "StartJump":
		var jump struct{ JumpType string }
		if json.Unmarshal(e.Raw, &jump) == nil && jump.JumpType == "Supercruise" {
			return
		}
		s.pending = true
		return
	case "Location", "FSDJump", "CarrierJump":
		s.pending = false
		s.address = ""
		s.name = ""
		s.arrived = false
		if !s.verified || !text(e.SystemName) || e.SystemAddress == "" {
			return
		}
		s.address = e.SystemAddress
		s.name = e.SystemName
		s.arrived = true
		s.continuous = true
		m.system(systemKey{key, s.address}, s.name)
		return
	}
	if !s.verified || !s.arrived {
		return
	}
	switch e.Type {
	case "Scan", "SAAScanComplete", "FSSBodySignals", "SAASignalsFound", "FSSDiscoveryScan", "FSSAllBodiesFound", "ScanOrganic", "CodexEntry":
	default:
		return
	}
	if e.Type == "FSSDiscoveryScan" {
		if !s.continuous || s.pending || (e.SystemAddress != "" && e.SystemAddress != s.address) {
			return
		}
	} else if e.SystemAddress == "" || e.SystemAddress != s.address {
		return
	}
	target := m.system(systemKey{key, s.address}, s.name)
	if len(e.Raw) > journal.MaxRecordBytes || !utf8.Valid(e.Raw) {
		target.partial = true
		return
	}
	if e.Type == "ScanOrganic" {
		if !s.pending {
			m.organic(target, s, e)
		}
		return
	}
	if e.Type == "CodexEntry" {
		m.codex(target, e)
		return
	}
	var data struct {
		BodyID                                json.Number
		BodyName, StarType, PlanetClass       string
		Atmosphere, Volcanism                 *string
		Landable, WasDiscovered, WasMapped    *bool
		WasFootfalled                         *bool
		TerraformState                        *string
		SurfaceGravity, DistanceFromArrivalLS *json.Number
		BodyCount, Progress, Count            *json.Number
		Signals                               []struct {
			Type  string
			Count json.Number
		}
		Genuses []struct{ Genus, Genus_Localised string }
	}
	d := json.NewDecoder(bytes.NewReader(e.Raw))
	d.UseNumber()
	if len(e.Raw) > journal.MaxRecordBytes || !utf8.Valid(e.Raw) || d.Decode(&data) != nil {
		target.partial = true
		return
	}
	switch e.Type {
	case "FSSDiscoveryScan":
		if data.BodyCount != nil {
			if n, ok := count(*data.BodyCount, 100000); ok {
				target.count = &n
			} else {
				target.partial = true
			}
		}
		if data.Progress != nil {
			if n, ok := number(*data.Progress, 0, 1); ok {
				target.progress = &n
			} else {
				target.partial = true
			}
		}
		return
	case "FSSAllBodiesFound":
		if data.Count == nil {
			target.partial = true
			return
		}
		n, ok := count(*data.Count, 100000)
		if !ok {
			target.partial = true
			return
		}
		target.all = true
		target.scannerCount = &n
		return
	}
	id, ok := identifier(data.BodyID)
	if !ok {
		target.partial = true
		return
	}
	if len(data.Signals) > 32 || len(data.Genuses) > 32 {
		target.partial = true
		return
	}
	if e.Type == "Scan" && !text(data.BodyName) {
		target.partial = true
		return
	}
	body := target.bodies[id]
	if body == nil {
		if len(target.bodies) >= MaxBodies {
			target.overflow = true
			return
		}
		body = &bodyState{view: BodyView{BodyID: id, Genuses: []string{}, GenusIDs: []string{}}}
		target.bodies[id] = body
	}
	b := &body.view
	switch e.Type {
	case "SAAScanComplete":
		b.DSSMapped = true
	case "Scan":
		if !physical(e.Raw, b) {
			target.partial = true
		}
		body.scanned = true
		b.Name = data.BodyName
		if data.StarType != "" {
			if text(data.StarType) {
				b.Kind = data.StarType
			} else {
				target.partial = true
			}
		}
		if data.PlanetClass != "" {
			if text(data.PlanetClass) {
				b.Kind = data.PlanetClass
			} else {
				target.partial = true
			}
		}
		if data.Atmosphere != nil {
			if *data.Atmosphere == "" || text(*data.Atmosphere) {
				b.Atmosphere = *data.Atmosphere
			} else {
				target.partial = true
			}
		}
		if data.Volcanism != nil {
			if *data.Volcanism == "" || text(*data.Volcanism) {
				b.Volcanism = *data.Volcanism
			} else {
				target.partial = true
			}
		}
		if data.Landable != nil {
			b.Landable = copyPtr(data.Landable)
		}
		if data.WasDiscovered != nil {
			b.PreviouslyDiscovered = copyPtr(data.WasDiscovered)
		}
		if data.WasFootfalled != nil {
			b.PreviouslyFootfalled = copyPtr(data.WasFootfalled)
		}
		if data.WasMapped != nil {
			b.PreviouslyMapped = copyPtr(data.WasMapped)
		}
		if data.TerraformState != nil {
			switch *data.TerraformState {
			case "":
				x := false
				b.Terraformable = &x
			case "Terraformable", "Terraforming", "Terraformed":
				x := true
				b.Terraformable = &x
			default:
				target.partial = true
			}
		}
		if data.SurfaceGravity != nil {
			if n, ok := number(*data.SurfaceGravity, 0, 1e6); ok {
				g := n / earthGravity
				b.GravityG = &g
			} else {
				target.partial = true
			}
		}
		if data.DistanceFromArrivalLS != nil {
			if n, ok := number(*data.DistanceFromArrivalLS, 0, 1e10); ok {
				b.DistanceLS = &n
			} else {
				target.partial = true
			}
		}
	case "SAASignalsFound", "FSSBodySignals":
		// Both events list every signal type the scanner reports for the
		// body ("to list the number of SAA signals found"), so a complete
		// list without biology says there is none. A missing, null or
		// malformed list, or one that names a genus all the same, says
		// nothing. Observed on 11 December 2026 for mining-only bodies: the
		// Detailed Surface Scan confirmed what the FSS list already said.
		complete := data.Signals != nil && len(data.Genuses) == 0
		// The surface scan is the closer look: a later FSS list never
		// replaces its answer.
		settled := e.Type == "FSSBodySignals" && b.DSSMapped && b.BioSignals != nil
		var biology *int
		for _, signal := range data.Signals {
			n, ok := count(signal.Count, 100000)
			if !ok || !text(signal.Type) {
				target.partial = true
				complete = false
				continue
			}
			switch signal.Type {
			case "$SAA_SignalType_Biological;":
				biology = &n
			case "$SAA_SignalType_Geological;":
				b.GeoSignals = &n
			case "$PlanetaryMiningLocation_Name;":
				b.MiningSignals = &n
			}
		}
		if biology == nil && complete {
			biology = new(int)
		}
		if biology != nil && !settled {
			b.BioSignals = biology
		}
		if data.Genuses != nil {
			// Identity is the genus symbol (Task 6); the localized label is
			// presentation only and falls back to the symbol when missing.
			genuses, ids := []string{}, []string{}
			seen := map[string]bool{}
			for _, g := range data.Genuses {
				if !text(g.Genus) || !strings.HasPrefix(g.Genus, "$") {
					target.partial = true
					continue
				}
				name := g.Genus_Localised
				if !text(name) {
					name = g.Genus
				}
				if !seen[g.Genus] {
					ids = append(ids, g.Genus)
					genuses = append(genuses, name)
					seen[g.Genus] = true
				}
			}
			b.Genuses, b.GenusIDs = genuses, ids
		}
	}
}
func (m *Model) buildView(key, address string) ExplorationView {
	v := ExplorationView{SurveyState: "unknown", Bodies: []BodyView{}}
	s := m.sessions[key]
	if s == nil {
		return v
	}
	v.SystemName = s.name
	if !s.verified || !s.arrived || address == "" || address != s.address {
		v.SurveyState = "unverified"
		return v
	}
	state := m.systems[systemKey{key, address}]
	if state == nil {
		return v
	}
	v.ReportedBodyCount = copyPtr(state.count)
	v.FSSProgress = copyPtr(state.progress)
	v.ScannerBodyCount = copyPtr(state.scannerCount)
	v.AllBodiesFound = state.all
	v.Truncated = state.overflow
	ids := []string{}
	for id, b := range state.bodies {
		if b.scanned || len(b.organisms) > 0 || biologyReported(b.view) || len(b.view.Genuses) > 0 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		if len(ids[i]) != len(ids[j]) {
			return len(ids[i]) < len(ids[j])
		}
		return ids[i] < ids[j]
	})
	budget := 1024
	for _, id := range ids {
		b := state.bodies[id].view
		b = CloneBody(b)
		for _, o := range state.bodies[id].organisms {
			v := o.view
			v.Samples = copyPtr(v.Samples)
			b.Organisms = append(b.Organisms, v)
		}
		encoded, err := json.Marshal(b)
		if err != nil || budget+len(encoded)+1 > 256<<10 {
			v.Truncated = true
			break
		}
		budget += len(encoded) + 1
		v.Bodies = append(v.Bodies, b)
	}
	if len(v.Bodies) > 0 || state.count != nil || state.progress != nil {
		v.SurveyState = "observed"
	}
	if state.all {
		v.SurveyState = "scanner_complete"
	}
	if state.partial || v.Truncated {
		v.SurveyState = "partial"
	}
	if s.pending {
		v.SurveyState = "in_transit_last_known"
	}
	return v
}
func copyPtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
func identifier(n json.Number) (string, bool) {
	s := string(n)
	if s == "" || strings.ContainsAny(s, "+-.eE") {
		return "", false
	}
	x, err := strconv.ParseUint(s, 10, 64)
	return strconv.FormatUint(x, 10), err == nil
}
func count(n json.Number, max int) (int, bool) {
	id, ok := identifier(n)
	if !ok {
		return 0, false
	}
	x, err := strconv.ParseUint(id, 10, 64)
	return int(x), err == nil && x <= uint64(max)
}
func number(n json.Number, min, max float64) (float64, bool) {
	x, err := n.Float64()
	return x, err == nil && !math.IsNaN(x) && !math.IsInf(x, 0) && x >= min && x <= max
}
func text(s string) bool {
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > 128 {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// CachedSystem returns only the active commander's already retained public
// survey. A lookup never changes the current commander/system or scan state.
func (m *Model) CachedSystem(key, address string) ExplorationView {
	state := m.systems[systemKey{key, address}]
	if state == nil {
		return ExplorationView{SurveyState: "unavailable", Bodies: []BodyView{}}
	}
	copy := *m
	copy.sessions = map[string]*contextState{key: {verified: true, arrived: true, continuous: true, name: state.name, address: address}}
	return copy.buildView(key, address)
}

// RouteSpecies is a compact journal observation for the legacy route estimate.
type RouteSpecies struct {
	SpeciesID string
	Complete  bool
	// BodyID and PreviouslyDiscovered (the game's WasDiscovered on Scan)
	// refine first-logged eligibility per body (G4H).
	BodyID               string
	PreviouslyDiscovered *bool
	PreviouslyFootfalled *bool
}

// RouteSpeciesByAddress snapshots retained, commander-scoped survey evidence.
// It does not clone full bodies or enumerate systems outside the given route.
func (m *Model) RouteSpeciesByAddress(commander string, hops map[string]string) map[string][]RouteSpecies {
	result := make(map[string][]RouteSpecies)
	if commander == "" {
		return result
	}
	for key, system := range m.systems {
		if key.commander != commander || key.address == "" || system.name == "" || !strings.EqualFold(system.name, hops[key.address]) {
			continue
		}
		for _, body := range system.bodies {
			species := make(map[string]bool)
			for _, organism := range body.organisms {
				if id := organism.view.SpeciesID; id != "" {
					species[id] = species[id] || organism.view.Complete
				}
			}
			for id, complete := range species {
				result[key.address] = append(result[key.address], RouteSpecies{SpeciesID: id, Complete: complete, BodyID: body.view.BodyID, PreviouslyDiscovered: copyPtr(body.view.PreviouslyDiscovered), PreviouslyFootfalled: copyPtr(body.view.PreviouslyFootfalled)})
			}
		}
	}
	return result
}

// CodexSpeciesSymbol maps a Codex variant symbol
// ("$Codex_Ent_Tubus_01_A_Name;") to its species symbol
// ("$Codex_Ent_Tubus_01_Name;"); "" when the form is not a variant. Callers
// accept the result only for a species in the biological catalogue.
func CodexSpeciesSymbol(variant string) string {
	if !strings.HasPrefix(variant, "$Codex_Ent_") || !strings.HasSuffix(variant, "_Name;") {
		return ""
	}
	core := strings.TrimSuffix(variant, "_Name;")
	i := strings.LastIndex(core, "_")
	if i < 0 {
		return ""
	}
	letter := core[i+1:]
	if len(letter) < 1 || len(letter) > 2 || strings.Trim(letter, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return ""
	}
	return core[:i] + "_Name;"
}

// codex records a biological CodexEntry for a body of the current system.
func (m *Model) codex(target *systemState, e journal.Event) {
	var data struct {
		Name, Name_Localised, SubCategory string
		BodyID                            *json.Number
	}
	d := json.NewDecoder(bytes.NewReader(e.Raw))
	d.UseNumber()
	if d.Decode(&data) != nil || data.SubCategory != "$Codex_SubCategory_Organic_Structures;" || data.BodyID == nil {
		return // geology, anomalies, or an entry without a body (older journals)
	}
	id, ok := identifier(*data.BodyID)
	species := CodexSpeciesSymbol(data.Name)
	if !ok || species == "" {
		return
	}
	body := target.bodies[id]
	if body == nil {
		if len(target.bodies) >= MaxBodies {
			target.overflow = true
			return
		}
		body = &bodyState{view: BodyView{BodyID: id, Genuses: []string{}, GenusIDs: []string{}}}
		target.bodies[id] = body
	}
	b := &body.view
	if slices.Contains(b.CodexSpecies, species) || len(b.CodexSpecies) >= 16 {
		return
	}
	name := data.Name_Localised
	if i := strings.Index(name, " - "); i > 0 {
		name = name[:i] // "Tubus Conifer - Indigo" names the variant
	}
	if !text(name) {
		name = species
	}
	b.CodexSpecies = append(b.CodexSpecies, species)
	b.CodexNames = append(b.CodexNames, name)
}
