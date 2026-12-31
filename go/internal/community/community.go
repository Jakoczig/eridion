// Package community is a read-only, fixed-host EDSM cache. It never receives raw
// journals, commander identities, credentials or surface positions.
package community

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Jakoczig/eridion/go/internal/buildinfo"
)

const ttl = 6 * time.Hour
const maxPayload = 2 << 20

type Station struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	DistanceLS *float64 `json:"distanceLS"`
	UpdatedAt  string   `json:"updatedAt"`
}
type View struct {
	Source             string                  `json:"source,omitempty"`
	ProviderUpdatedAt  string                  `json:"providerUpdatedAt,omitempty"`
	BodyCountSource    string                  `json:"bodyCountSource,omitempty"`
	BodyCountFetchedAt string                  `json:"bodyCountFetchedAt,omitempty"`
	ReportedBodyCount  *int                    `json:"reportedBodyCount"`
	Coordinates        *[3]float64             `json:"coordinates,omitempty"`
	CoordinateSource   string                  `json:"coordinateSource,omitempty"`
	Enabled            bool                    `json:"enabled"`
	Status             string                  `json:"status"`
	Notice             string                  `json:"notice"`
	SystemName         string                  `json:"systemName"`
	SystemAddress      string                  `json:"systemAddress"`
	FetchedAt          string                  `json:"fetchedAt"`
	ExpiresAt          string                  `json:"expiresAt"`
	StationsFetchedAt  string                  `json:"stationsFetchedAt"`
	Bodies             []explorestate.BodyView `json:"bodies"`
	Stations           []Station               `json:"stations"`
	Truncated          bool                    `json:"truncated"`
}
type entry struct {
	view    View
	expires time.Time
}
type Manager struct {
	history        *history.Store
	requireHistory bool
	addresses      map[string]string
	mu             sync.Mutex
	profile        string
	client         *http.Client
	enabled        bool
	notice         string
	cache          map[string]entry
	order          []string
	next           time.Time
	busy           bool
	generation     uint64
	cancel         context.CancelFunc
	now            func() time.Time
	cooldown       time.Duration
	pending        []*lookup
	activeLookup   *lookup
	lastLookup     time.Time // when the last system lookup started (wall clock)
	lookupTimer    *time.Timer
	protected      []string
	outcomes       map[string]lookupOutcome
	preferred      func(context.Context, string) ([]byte, error)
	// G4H: retry attempts per system and first conclusive evidence.
	attempts map[string]int
	evidence map[string]Evidence
	// G4I: route astronomy has its own short request spacing, separate from
	// the one-minute spacing of interactive reads and the authenticated
	// account quotas. These are ERIDION's own conservative choices; neither
	// provider documents a public API rate (docs/api-reference).
	astronomySpacing     time.Duration
	edsmAstronomySpacing time.Duration
	// edsmKnown records EDSM's answer to a multi-system metadata lookup
	// (api-v1/systems with systemName[]): address -> known, with its time.
	edsmKnown map[string]edsmPresence
	// route names the protected route systems (address -> name) for the
	// metadata batch.
	route map[string]string
	// summaries memoises RouteSummaries per record fetch time.
	summaries map[string]routeSummaryEntry
	// gate, consentKey and onOutcome: consent.go (21 December).
	gate       ConsentGate
	consentKey string
	onOutcome  func(status int, message string)
}

type edsmPresence struct {
	known bool
	at    time.Time
}

// AstronomySpacing is the minimum interval between automatic route
// astronomy lookups (one Spansh and at most two EDSM requests each).
const (
	AstronomySpacing      = 6 * time.Second
	EDSMAstronomySpacing  = 10 * time.Second
	SpanshAstronomyBudget = "spansh-astronomy"
	EDSMAstronomyBudget   = "edsm-astronomy"
	edsmMetadataBatch     = 25
)

func New(profile string, client *http.Client) *Manager {
	return NewWithClock(profile, client, time.Now)
}

func NewWithClock(profile string, client *http.Client, now func() time.Time) *Manager {
	if now == nil {
		now = time.Now
	}
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, MaxIdleConns: 2, MaxIdleConnsPerHost: 2, IdleConnTimeout: 30 * time.Second}, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect rejected") }}
	}
	m := &Manager{profile: profile, client: client, addresses: map[string]string{}, cache: map[string]entry{}, now: now, cooldown: time.Minute, astronomySpacing: AstronomySpacing, edsmAstronomySpacing: EDSMAstronomySpacing}
	if profile != "" {
		raw, err := privatefs.Read(profile, "community.json")
		if err == nil {
			var c struct {
				Enabled bool `json:"enabled"`
			}
			if json.Unmarshal(raw, &c) == nil {
				m.enabled = c.Enabled
			} else {
				m.notice = "EDSM disabled: community.json is damaged. Disable and save to recover; original file is preserved until you save."
			}
		} else if !os.IsNotExist(err) {
			m.notice = "EDSM disabled: community settings cannot be read safely. Check profile permissions."
		}
	}
	return m
}
func (m *Manager) SetEnabled(enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.profile != "" {
		raw, _ := json.Marshal(struct {
			Enabled bool `json:"enabled"`
		}{enabled})
		var err error
		if m.history != nil {
			err = m.history.SetSingleConsent("edsm-map", raw)
		} else if m.requireHistory {
			err = errors.New("Database not ready")
		} else {
			err = privatefs.Write(m.profile, "community.json", raw)
		}
		if err != nil {
			return errors.New("EDSM preference could not be saved in private storage")
		}
	}
	m.generation++
	m.clearLookupsLocked()
	if m.cancel != nil {
		m.cancel()
	}
	m.enabled = enabled
	m.notice = ""
	m.outcomes = nil
	m.cache = map[string]entry{}
	m.addresses = map[string]string{}
	m.order = nil
	return nil
}
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.generation++
	m.clearLookupsLocked()
	m.enabled = false
	if m.cancel != nil {
		m.cancel()
	}
	m.client.CloseIdleConnections()
}
func clone(v View) View {
	b, _ := json.Marshal(v)
	var out View
	_ = json.Unmarshal(b, &out)
	return out
}
func key(name, address string) string { return strings.ToLower(name) + "/" + address }
func (m *Manager) viewLocked(name, address string) View {
	v := View{Enabled: m.enabled, Status: "disabled", Notice: m.notice, SystemName: name, SystemAddress: address}
	if !m.enabled {
		return v
	}
	v.Status = "not_cached"
	if name == "" || exactID(address) == "" {
		v.Status = "waiting_for_journal"
		return v
	}
	if e, ok := m.cache[key(name, address)]; ok {
		v = clone(e.view)
		v.Enabled = true
		if !m.now().Before(e.expires) {
			v.Status = "stale"
			v.Stations = nil
			v.StationsFetchedAt = ""
		}
		return v
	}
	if m.history != nil {
		record, err := m.history.Astronomy(context.Background(), address, name)
		if err == nil {
			return astronomyView(record, m.now())
		}
	}
	return v
}

func astronomyView(record history.AstronomyRecord, now time.Time) View {
	at, _ := time.Parse(time.RFC3339, record.FetchedAt)
	status := "cached"
	if !now.Before(at.Add(ttl)) {
		status = "stale"
	}
	return View{Enabled: true, Status: status, Source: record.Provider, SystemName: record.Name, SystemAddress: record.Address,
		FetchedAt: record.FetchedAt, ProviderUpdatedAt: record.UpdatedAt, ExpiresAt: at.Add(ttl).Format(time.RFC3339),
		ReportedBodyCount: record.BodyCount, BodyCountSource: record.BodyCountSource, BodyCountFetchedAt: record.BodyCountFetchedAt,
		Coordinates: record.Coordinates, CoordinateSource: record.CoordinateSource, Bodies: record.Bodies, Truncated: record.Truncated}
}

// Revision identifies the current consent state: it changes on every
// enable/disable, so open displays can drop community data immediately.
func (m *Manager) Revision() (uint64, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.generation, m.enabled
}
func (m *Manager) View(name, address string) View {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.viewLocked(name, address)
	if v.FetchedAt != "" && m.history != nil {
		m.history.TouchAstronomy(context.Background(), address)
	}
	return v
}

// CachedBodyCount exposes route metadata without cloning entire system snapshots.
func (m *Manager) CachedBodyCount(name, address string) (int, bool) {
	coverage, _ := m.CachedBodyReport(name, address)
	if coverage.Count == nil {
		return 0, false
	}
	return *coverage.Count, true
}

func (m *Manager) CachedBodyReport(name, address string) (history.AstronomyCoverage, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var coverage history.AstronomyCoverage
	if !m.enabled || exactID(address) == "" {
		return coverage, false
	}
	if e, ok := m.cache[key(name, address)]; ok {
		coverage = history.AstronomyCoverage{Count: e.view.ReportedBodyCount, Source: e.view.BodyCountSource, FetchedAt: e.view.FetchedAt}
		if e.view.BodyCountFetchedAt != "" {
			coverage.FetchedAt = e.view.BodyCountFetchedAt
		}
	} else if m.history != nil {
		coverage, _ = m.history.AstronomyCoverage(context.Background(), address, name)
	}
	fetched, _ := time.Parse(time.RFC3339, coverage.FetchedAt)
	return coverage, !fetched.IsZero() && !m.now().Before(fetched.Add(ttl))
}

// testAfterUnlockedRead lets tests change consent while a status or summary
// read runs without the manager mutex; nil in production.
var testAfterUnlockedRead func()

// RouteSummary is the compact community evidence for one route stop (G4I).
// Status is "complete", "incomplete" or "unrecorded"; a stop with no
// conclusive answer has no summary.
type RouteSummary struct {
	Status         string
	Source         string
	Bodies         int
	Reported       *int
	Stale          bool
	Value          float64
	ValuableBodies int
	// BioSignals sums the biological signal counts the record reports; nil
	// when no body carries a signal count.
	BioSignals *int
	Discoverer string
	// BioPotential is a prediction from the record (G4I); nil without
	// biological signals.
	BioPotential *BioPotential
}

type routeSummaryEntry struct {
	fetched string
	summary RouteSummary
}

func summarizeRoute(v View, now time.Time) RouteSummary {
	out := RouteSummary{Source: v.Source, Bodies: len(v.Bodies), Reported: v.ReportedBodyCount}
	if fetched, err := time.Parse(time.RFC3339, v.FetchedAt); err == nil {
		out.Stale = !now.Before(fetched.Add(ttl))
	}
	out.Status = "incomplete"
	if completeView(v) {
		out.Status = "complete"
	}
	bodies := make([]fieldops.SystemBody, 0, len(v.Bodies))
	for _, b := range v.Bodies {
		mass := 0.0
		kind := b.Kind
		if b.Details != nil {
			if b.Details.MassEarths != nil {
				mass = *b.Details.MassEarths
			} else if b.Details.MassSolar != nil {
				mass = *b.Details.MassSolar
			}
			if b.Details.MainStar && b.Details.Discoverer != "" && out.Discoverer == "" {
				out.Discoverer = b.Details.Discoverer
			}
			if kind == "" && b.Details.IsStar {
				kind = "Star"
			}
		}
		bodies = append(bodies, fieldops.SystemBody{Kind: kind, Terraformable: b.Terraformable != nil && *b.Terraformable, Mass: mass, MainStar: b.Details != nil && b.Details.MainStar})
		if b.BioSignals != nil {
			total := *b.BioSignals
			if out.BioSignals != nil {
				total += *out.BioSignals
			}
			out.BioSignals = &total
		}
	}
	reported := 0
	if v.ReportedBodyCount != nil {
		reported = *v.ReportedBodyCount
	}
	if len(bodies) > 0 {
		value := fieldops.SystemCartographic(bodies, reported)
		out.Value, out.ValuableBodies = value.Value, value.ValuableBodies
	}
	out.BioPotential = bioPotential(v)
	return out
}

// RouteSummaries reads the persistent astronomy cache (and conclusive "no
// record" evidence) for route stops, so a route shows every stop's known
// community evidence across routes, restarts and displays. Summaries are
// memoised per record fetch time.
func (m *Manager) RouteSummaries(ctx context.Context, systems map[string]string) map[string]RouteSummary {
	out := make(map[string]RouteSummary)
	m.mu.Lock()
	if !m.enabled || len(systems) == 0 {
		m.mu.Unlock()
		return out
	}
	now := m.now()
	if m.evidence == nil {
		m.loadEvidenceLocked()
	}
	// G4I P0-01: database reads run outside the manager mutex, so lookups,
	// status reads and journal-driven work never wait behind a route read.
	views := map[string]View{}
	missing := map[string]string{}
	for address, name := range systems {
		if e, ok := m.cache[key(name, address)]; ok {
			views[address] = e.view
		} else {
			missing[address] = name
		}
	}
	store := m.history
	gen := m.generation // consent generation the reads belong to
	m.mu.Unlock()
	availability := map[string]history.Availability{}
	if store != nil && len(missing) > 0 {
		availability, _ = store.AstronomyAvailabilities(ctx, missing)
	}
	if testAfterUnlockedRead != nil {
		testAfterUnlockedRead()
	}
	type work struct {
		address, name, fetched string
		view                   *View
	}
	pending := []work{}
	m.mu.Lock()
	if !m.enabled || m.generation != gen {
		// Consent changed during the unlocked read: nothing it read may be
		// shown or remembered.
		m.mu.Unlock()
		return map[string]RouteSummary{}
	}
	if m.summaries == nil {
		m.summaries = map[string]routeSummaryEntry{}
	}
	for address, name := range systems {
		fetched := availability[address].Fetched
		var view *View
		if v, ok := views[address]; ok {
			view, fetched = &v, v.FetchedAt
		}
		if fetched == "" {
			if e, ok := m.evidence[address]; ok && e.Status == "not_recorded" {
				if at, err := time.Parse(time.RFC3339, e.At); err == nil && now.Before(at.Add(24*time.Hour)) {
					out[address] = RouteSummary{Status: "unrecorded"}
				}
			}
			continue
		}
		if entry, ok := m.summaries[key(name, address)]; ok && entry.fetched == fetched {
			s := entry.summary
			if at, err := time.Parse(time.RFC3339, fetched); err == nil {
				s.Stale = !now.Before(at.Add(ttl))
			}
			out[address] = s
			continue
		}
		pending = append(pending, work{address, name, fetched, view})
	}
	m.mu.Unlock()
	computed := map[string]routeSummaryEntry{}
	for _, w := range pending {
		if ctx.Err() != nil {
			break
		}
		view := w.view
		if view == nil {
			if store == nil {
				continue
			}
			record, err := store.Astronomy(ctx, w.address, w.name)
			if err != nil {
				continue
			}
			v := astronomyView(record, now)
			view = &v
		}
		s := summarizeRoute(*view, now)
		computed[key(w.name, w.address)] = routeSummaryEntry{w.fetched, s}
		out[w.address] = s
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.enabled || m.generation != gen {
		return map[string]RouteSummary{}
	}
	if len(computed) > 0 {
		if len(m.summaries)+len(computed) > 4096 {
			clear(m.summaries)
		}
		for k, e := range computed {
			m.summaries[k] = e
		}
	}
	return out
}

func (m *Manager) Named(name string) View {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.namedLocked(name)
}

func (m *Manager) namedLocked(name string) View {
	address, ok := m.addresses[strings.ToLower(name)]
	if !ok && m.enabled && m.history != nil {
		record, err := m.history.Astronomy(context.Background(), "", name)
		if err == nil {
			return astronomyView(record, m.now())
		}
	}
	if !ok || !m.enabled {
		return View{Enabled: m.enabled, Status: "not_cached", SystemName: name}
	}
	return m.viewLocked(name, address)
}
func (m *Manager) Lookup(ctx context.Context, name string) View {
	return m.refresh(ctx, name, "", true, "")
}
func (m *Manager) Refresh(ctx context.Context, name, address string) View {
	return m.refresh(ctx, name, address, false, "")
}

// Resolve looks up the coordinates of a system whose identity the journal
// already witnessed (Task 4 / F05). It uses the same consent, cache,
// cooldown and identity checks as Lookup, and additionally refuses any reply
// whose ID64 differs from expectedAddress: a mismatch is neither returned
// with coordinates nor cached.
func (m *Manager) Resolve(ctx context.Context, name, expectedAddress string) View {
	if exactID(expectedAddress) == "" {
		return m.View(name, expectedAddress)
	}
	return m.refresh(ctx, name, expectedAddress, true, expectedAddress)
}
func (m *Manager) refresh(ctx context.Context, name, address string, resolve bool, expected string) View {
	m.mu.Lock()
	if resolve && expected == "" {
		if known := m.namedLocked(name); known.SystemAddress != "" {
			address = known.SystemAddress
		}
	}
	v := m.viewLocked(name, address)
	if !m.enabled || (!resolve && v.Status == "waiting_for_journal") || (v.Status == "cached" && (!resolve || v.Coordinates != nil)) {
		m.mu.Unlock()
		return v
	}
	if !m.consentAllowsLocked() {
		m.mu.Unlock()
		return v
	}
	if m.busy || m.now().Before(m.next) {
		v.Notice = "Lookup cooling down; cached/offline data remains available."
		m.mu.Unlock()
		return v
	}
	if clean(name) != name || len(name) > 128 {
		v.Status = "unavailable"
		m.mu.Unlock()
		return v
	}
	requests := &lookupRequests{db: m.history}
	m.busy = true
	m.lastLookup = time.Now()
	_, astronomyJob := ctx.Value(astronomyOnlyKey{}).(astronomyQuery)
	timeout := 16 * time.Second
	if astronomyJob {
		// Route astronomy does not take the interactive one-minute slot; each
		// request waits (bounded) for its own provider budget instead.
		m.next = m.now().Add(m.astronomySpacing)
		timeout = 45 * time.Second
	} else {
		m.next = m.now().Add(m.cooldown)
	}
	gen := m.generation
	ctx, cancel := context.WithTimeout(ctx, timeout)
	ctx = withConsentGeneration(ctx, gen)
	m.cancel = cancel
	m.mu.Unlock()
	started := m.now()
	diaglog.Debug("astronomy.lookup", "Community lookup started", "system", name, "address", address, "astronomyOnly", ctx.Value(astronomyOnlyKey{}) != nil)
	ctx = context.WithValue(ctx, lookupRequestsKey{}, requests)
	query, astronomy := ctx.Value(astronomyOnlyKey{}).(astronomyQuery)
	coords := query.coordinates
	coordinateSource := "journal"
	var loaded View
	var err error
	if resolve {
		var resolved struct {
			Name   string
			ID64   json.Number
			Coords *struct{ X, Y, Z *float64 }
		}
		err = m.get(ctx, "api-v1/system", name, &resolved)
		if err == nil {
			resolvedAddress := exactID(resolved.ID64.String())
			if !strings.EqualFold(resolved.Name, name) || resolvedAddress == "" || resolvedAddress == "0" {
				err = errors.New("system identity unavailable")
			} else if expected != "" && resolvedAddress != expected {
				err = errors.New("system identity mismatch")
			} else {
				address = resolvedAddress
				name = resolved.Name
				if resolved.Coords != nil && number(resolved.Coords.X, -1e6, 1e6) != nil && number(resolved.Coords.Y, -1e6, 1e6) != nil && number(resolved.Coords.Z, -1e6, 1e6) != nil {
					coords = &[3]float64{*resolved.Coords.X, *resolved.Coords.Y, *resolved.Coords.Z}
					coordinateSource = "edsm"
				}
			}
		}
	}
	if err == nil {
		loaded, err = m.load(ctx, name, address, astronomy)
		if coords != nil {
			loaded.Coordinates = coords
			loaded.CoordinateSource = coordinateSource
		} else if loaded.Coordinates == nil && v.Coordinates != nil {
			loaded.Coordinates = v.Coordinates
			loaded.CoordinateSource = v.CoordinateSource
			if loaded.CoordinateSource == "" {
				loaded.CoordinateSource = v.Source
			}
		}
	}
	obsolete := checkLookup(ctx) != nil
	cancel()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.busy = false
	m.cancel = nil
	m.wakeLookupsLocked()
	if obsolete || !m.enabled || m.generation != gen {
		return m.viewLocked(name, address)
	}
	if err != nil {
		v = m.viewLocked(name, address)
		status, delay := m.classifyLookupLocked(key(name, address), err)
		switch status {
		case "rate_limited":
			if until := m.now().Add(delay); until.After(m.next) {
				m.next = until
			}
		case "not_recorded":
			delete(m.attempts, key(name, address))
			checked := map[string]string{"edsm": "no_record"}
			if errors.Is(err, history.ErrAstronomyNotRecorded) {
				checked = map[string]string{"spansh": "no_record"}
			} else if requests.spanshMiss {
				checked["spansh"] = "no_record"
			}
			m.recordEvidenceLocked(address, "not_recorded", checked, nil)
		}
		m.saveOutcomeLocked(key(name, address), status, delay)
		level := diaglog.Warn
		if status == "not_recorded" {
			level = diaglog.Info
		}
		level("astronomy.lookup", "Community lookup finished without a record", "system", name, "address", address, "status", status, "retryIn", delay, "latency", m.now().Sub(started), "error", err)
		if v.Status != "stale" {
			v.Status = status
		}
		v.Notice = "EDSM did not return fresh verified bodies."
		return v
	}
	if m.history != nil {
		if prior, err := m.history.Astronomy(context.Background(), address, name); err == nil {
			mergeAstronomy(&loaded, prior)
		}
		_ = m.history.SaveAstronomy(context.Background(), history.AstronomyRecord{
			Address: loaded.SystemAddress, Name: loaded.SystemName, Provider: loaded.Source,
			FetchedAt: loaded.FetchedAt, UpdatedAt: loaded.ProviderUpdatedAt, Coordinates: loaded.Coordinates, CoordinateSource: loaded.CoordinateSource,
			BodyCount: loaded.ReportedBodyCount, BodyCountSource: loaded.BodyCountSource, BodyCountFetchedAt: loaded.BodyCountFetchedAt,
			Bodies: loaded.Bodies, Truncated: loaded.Truncated,
		}, m.protected)
	}
	k := key(name, address)
	delete(m.outcomes, k)
	delete(m.attempts, k)
	bodyIDs := make([]string, 0, len(loaded.Bodies))
	for _, b := range loaded.Bodies {
		bodyIDs = append(bodyIDs, b.BodyID)
	}
	checked := map[string]string{loaded.Source: "record"}
	if loaded.Source == "edsm" && requests.spanshMiss {
		checked["spansh"] = "no_record"
	}
	if requests.spanshIncomplete {
		checked["spansh"] = "record"
	}
	m.recordEvidenceLocked(loaded.SystemAddress, "recorded", checked, bodyIDs)
	diaglog.Info("astronomy.lookup", "Community lookup stored", "system", loaded.SystemName, "address", loaded.SystemAddress, "provider", loaded.Source, "bodies", len(loaded.Bodies), "latency", m.now().Sub(started))
	for i, x := range m.order {
		if x == k {
			m.order = append(m.order[:i], m.order[i+1:]...)
			break
		}
	}
	if len(m.order) >= 16 {
		old := m.cache[m.order[0]].view
		oldName := strings.ToLower(old.SystemName)
		if m.addresses[oldName] == old.SystemAddress {
			delete(m.addresses, oldName)
		}
		delete(m.cache, m.order[0])
		m.order = m.order[1:]
	}
	m.order = append(m.order, k)
	m.cache[k] = entry{loaded, m.now().Add(ttl)}
	m.addresses[strings.ToLower(name)] = address
	return clone(loaded)
}

type lookupRequestsKey struct{}
type lookupRequests struct {
	db       *history.Store
	admitted bool
	// spanshMiss records a conclusive Spansh "no record" before falling back.
	spanshMiss bool
	// spanshIncomplete: Spansh has a record without (all of) its bodies.
	spanshIncomplete bool
}

func (m *Manager) get(ctx context.Context, path, name string, out any) error {
	params := url.Values{"systemName": {name}}
	if path == "api-v1/system" {
		params.Set("showCoordinates", "1")
		params.Set("showId", "1")
	}
	return m.getParams(ctx, path, params, out)
}

// waitAstronomySlot waits, bounded by ctx, until budget's next request slot.
// It records nothing; the caller authorizes afterwards.
func waitAstronomySlot(ctx context.Context, db *history.Store, budget, parent string, spacing time.Duration, now func() time.Time) error {
	at, reason, err := db.ReadAvailabilityEvery(budget, parent, now(), spacing)
	if err != nil || !at.After(now()) {
		return err
	}
	if reason == history.WaitProviderBackoff {
		// A provider rate-limit reply is not waited out inside a lookup.
		return history.ErrProviderCooldown
	}
	diaglog.Debug("astronomy.budget", "Waiting for ERIDION's own request spacing", "budget", budget, "until", at.UTC().Format(time.RFC3339))
	timer := time.NewTimer(at.Sub(now()))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (m *Manager) getParams(ctx context.Context, path string, params url.Values, out any) error {
	if err := checkLookup(ctx); err != nil {
		return err
	}
	if err := m.requestAllowed(ctx); err != nil {
		return err
	}
	_, astronomy := ctx.Value(astronomyOnlyKey{}).(astronomyQuery)
	account, _ := ctx.Value(lookupRequestsKey{}).(*lookupRequests)
	if astronomy && account != nil && account.db != nil && !account.admitted {
		if err := waitAstronomySlot(ctx, account.db, EDSMAstronomyBudget, "edsm", m.edsmAstronomySpacing, m.now); err != nil {
			if errors.Is(err, history.ErrProviderCooldown) {
				return providerFailure{status: http.StatusTooManyRequests, retry: time.Minute, local: true}
			}
			return err
		}
		if err := checkLookup(ctx); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://www.edsm.net/"+path+"?"+params.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", buildinfo.UserAgent("read-only system lookup"))
	req.Header.Set("Accept", "application/json")
	// An admitted request keeps its budget until it is sent, or given up.
	var release func()
	defer func() {
		if release != nil {
			release()
		}
	}()
	if account != nil && account.db != nil && astronomy {
		// One lookup may send a second EDSM request (metadata, then bodies);
		// it is recorded on the same budget without a second wait.
		var err error
		if account.admitted {
			err = account.db.RecordNestedRead(EDSMAstronomyBudget, path, m.now())
		} else {
			release, err = account.db.AuthorizeDispatch(EDSMAstronomyBudget, "edsm", path, m.now(), m.edsmAstronomySpacing)
			account.admitted = err == nil
		}
		if err != nil {
			if errors.Is(err, history.ErrProviderCooldown) {
				return providerFailure{status: http.StatusTooManyRequests, retry: m.edsmAstronomySpacing, local: true}
			}
			return err
		}
	} else if account != nil && account.db != nil {
		var err error
		if account.admitted {
			err = account.db.RecordNestedRead("edsm", path, m.now())
		} else {
			release, err = account.db.AuthorizeDispatch("edsm", "", path, m.now(), time.Minute)
			account.admitted = err == nil
		}
		if errors.Is(err, history.ErrProviderCooldown) {
			return providerFailure{status: http.StatusTooManyRequests, retry: time.Minute, local: true}
		}
		if err != nil {
			return err
		}
	}
	// 21 December: the consent is checked again just before sending.
	if err := m.requestAllowed(ctx); err != nil {
		return err
	}
	sent := m.now()
	res, err := m.client.Do(req)
	if account != nil && account.db != nil {
		// The next lookup is spaced from the moment of sending, not from the
		// admission above.
		budget := "edsm"
		if astronomy {
			budget = EDSMAstronomyBudget
		}
		if err := account.db.RecordDispatch(budget, sent); err != nil {
			diaglog.Warn("astronomy.budget", "The time of a request could not be recorded", "budget", budget, "error", err)
		}
	}
	if err != nil {
		if ctx.Err() == nil {
			m.reportOutcome(0, "system map lookup: no reply")
		}
		return err
	}
	defer res.Body.Close()
	m.reportOutcome(res.StatusCode, fmt.Sprintf("system map lookup: HTTP %d", res.StatusCode))
	if res.StatusCode != http.StatusOK {
		retry := retryAfter(res.Header.Get("Retry-After"), m.now())
		if res.StatusCode == http.StatusTooManyRequests {
			retry = max(time.Minute, retry)
			until := m.now().Add(retry)
			if account != nil && account.db != nil {
				_ = account.db.RecordReadBackoff("edsm", until)
			}
			m.mu.Lock()
			if until.After(m.next) {
				m.next = until
			}
			m.mu.Unlock()
		}
		return providerFailure{status: res.StatusCode, retry: retry}
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxPayload+1))
	if err != nil || len(raw) > maxPayload {
		return errors.New("payload budget")
	}
	return json.Unmarshal(raw, out)
}
func clean(s string) string {
	if len(s) > 128 {
		return ""
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return ""
		}
	}
	return strings.TrimSpace(s)
}
func exactID(s string) string {
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return ""
	}
	return strconv.FormatUint(n, 10)
}
func number(p *float64, min, max float64) *float64 {
	if p == nil || math.IsNaN(*p) || math.IsInf(*p, 0) || *p < min || *p > max {
		return nil
	}
	v := *p
	return &v
}
func scale(p *float64, f float64) *float64 {
	p = number(p, 0, 1e20)
	if p != nil {
		*p *= f
	}
	return p
}

type providerBody struct {
	BodyID                json.Number `json:"bodyId"`
	ID64                  json.Number `json:"id64"`
	UpdateTime            string
	AtmosphereComposition map[string]float64
	SolidComposition      map[string]float64
	Materials             map[string]float64
	Signals               struct {
		Counts  map[string]int `json:"signals"`
		Updated string         `json:"updateTime"`
	}
	Name                string
	Type                string
	SubType             string
	IsLandable          *bool
	DistanceToArrival   *float64
	Gravity             *float64
	Radius              *float64
	SolarRadius         *float64
	SurfaceTemperature  *float64
	SurfacePressure     *float64
	EarthMasses         *float64
	SolarMasses         *float64
	OrbitalPeriod       *float64
	RotationalPeriod    *float64
	SemiMajorAxis       *float64
	OrbitalEccentricity *float64
	AxialTilt           *float64
	AtmosphereType      string
	VolcanismType       string
	TerraformingState   string
	IsMainStar          *bool
	// Discovery is EDSM's first submitter of the body. It appears in EDSM
	// bodies replies but is not in the saved documentation example
	// (docs/api-reference/edsm): an observed field, used only when present.
	Discovery *struct {
		Commander string
		Date      string
	}
	Parents []map[string]json.Number
	Rings   []struct {
		Name        string
		Type        string
		InnerRadius *float64
		OuterRadius *float64
	}
}

type astronomyReply struct {
	Date      string
	ID        json.Number
	Name      string
	ID64      json.Number
	Bodies    []providerBody
	BodyCount *int
	Coords    *struct{ X, Y, Z *float64 }
}

func (m *Manager) SetPreferredAstronomy(load func(context.Context, string) ([]byte, error)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.preferred = load
}

func (m *Manager) load(ctx context.Context, name, address string, astronomy bool) (View, error) {
	account, _ := ctx.Value(lookupRequestsKey{}).(*lookupRequests)
	var incomplete *View
	if astronomy && m.preferred != nil && checkLookup(ctx) == nil {
		// Spansh gets its own share of the lookup budget so a slow reply
		// still leaves time for the complementary EDSM lookup.
		preferredCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		bytes, err := m.preferred(preferredCtx, address)
		cancel()
		if err == nil {
			var dump struct{ System astronomyReply }
			if json.Unmarshal(bytes, &dump) == nil && dump.System.Bodies != nil &&
				history.EqualAstronomyIdentity(name, address, dump.System.Name, exactID(dump.System.ID64.String())) {
				v := m.normalizeBodies(dump.System, name, address, "spansh")
				if completeView(v) {
					return v, nil
				}
				// G4I: a recorded system without (all of) its bodies is
				// incomplete, not empty. The complementary provider is tried.
				diaglog.Debug("astronomy.fallback", "Spansh record incomplete; trying EDSM", "address", address, "bodies", len(v.Bodies), "reported", v.ReportedBodyCount)
				incomplete = &v
				if account != nil {
					account.spanshIncomplete = true
				}
			} else {
				diaglog.Debug("astronomy.fallback", "Spansh reply unusable; trying EDSM", "address", address)
			}
		} else {
			if errors.Is(err, history.ErrAstronomyNotRecorded) {
				if account != nil {
					account.spanshMiss = true
				}
			}
			diaglog.Debug("astronomy.fallback", "Spansh unavailable for this lookup; trying EDSM", "address", address, "reason", err)
		}
	}
	if astronomy {
		if known, ok := m.edsmPresence(ctx, name, address); ok && !known {
			// EDSM's documented multi-system lookup has no record of the
			// system, so its bodies endpoint is not asked.
			if incomplete != nil {
				return *incomplete, nil
			}
			return View{}, providerFailure{status: http.StatusNotFound}
		}
	}
	var raw astronomyReply
	if err := m.get(ctx, "api-system-v1/bodies", name, &raw); err != nil {
		if incomplete != nil {
			return *incomplete, nil
		}
		return View{}, err
	}
	if raw.Name == "" && raw.ID64 == "" && raw.Bodies == nil && raw.BodyCount == nil {
		if incomplete != nil {
			return *incomplete, nil
		}
		return View{}, providerFailure{status: http.StatusNotFound}
	}
	if !history.EqualAstronomyIdentity(name, address, raw.Name, exactID(raw.ID64.String())) {
		if incomplete != nil {
			return *incomplete, nil
		}
		return View{}, errors.New("system identity mismatch")
	}
	v := m.normalizeBodies(raw, name, address, "edsm")
	if incomplete != nil {
		v = combineAstronomy(*incomplete, v)
	}
	if astronomy {
		return v, nil
	}
	return m.loadStations(ctx, name, address, raw.ID, v), nil
}

// completeView reports whether a provider record lists every body it
// reports. A system always has at least one body, so a record with none is
// incomplete (G4I).
func completeView(v View) bool {
	return len(v.Bodies) > 0 && !v.Truncated && (v.ReportedBodyCount == nil || *v.ReportedBodyCount <= len(v.Bodies))
}

// combineAstronomy merges two providers' records of the same system: the one
// listing more bodies leads and the other fills missing bodies and fields.
func combineAstronomy(a, b View) View {
	lead, other := b, a
	if len(a.Bodies) > len(b.Bodies) {
		lead, other = a, b
	}
	mergeAstronomy(&lead, history.AstronomyRecord{Address: other.SystemAddress, Name: other.SystemName, Provider: other.Source,
		FetchedAt: other.FetchedAt, UpdatedAt: other.ProviderUpdatedAt, Coordinates: other.Coordinates, CoordinateSource: other.CoordinateSource,
		BodyCount: other.ReportedBodyCount, BodyCountSource: other.BodyCountSource, BodyCountFetchedAt: other.BodyCountFetchedAt,
		Bodies: other.Bodies, Truncated: other.Truncated})
	return lead
}

type edsmSystem struct {
	Name     string
	ID64     json.Number `json:"id64"`
	HiddenAt string      `json:"hidden_at"`
	MergedTo json.Number `json:"mergedTo"`
}

// edsmPresence answers whether EDSM knows the system, from a fresh earlier
// answer or one documented multi-system request (api-v1/systems with
// systemName[] and showId) covering this system and other route systems
// without a fresh answer. ok is false when EDSM could not be asked.
func (m *Manager) edsmPresence(ctx context.Context, name, address string) (known, ok bool) {
	m.mu.Lock()
	now := m.now()
	if p, found := m.edsmKnown[address]; found && now.Before(p.at.Add(24*time.Hour)) {
		m.mu.Unlock()
		return p.known, true
	}
	batch := map[string]string{address: name}
	for a, n := range m.route {
		if len(batch) >= edsmMetadataBatch {
			break
		}
		if p, found := m.edsmKnown[a]; !found || !now.Before(p.at.Add(24*time.Hour)) {
			batch[a] = n
		}
	}
	m.mu.Unlock()
	if len(batch) < 2 {
		// For one system the bodies request answers presence as well, so a
		// metadata request would only add traffic.
		return false, false
	}
	params := url.Values{"showId": {"1"}}
	names := make([]string, 0, len(batch))
	for _, n := range batch {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		params.Add("systemName[]", n)
	}
	var raw json.RawMessage
	if err := m.getParams(ctx, "api-v1/systems", params, &raw); err != nil {
		diaglog.Debug("astronomy.metadata", "EDSM multi-system lookup unavailable", "systems", len(batch), "error", err)
		return false, false
	}
	var found []edsmSystem
	if trimmed := strings.TrimSpace(string(raw)); trimmed != "{}" && trimmed != "[]" {
		if err := json.Unmarshal(raw, &found); err != nil {
			return false, false
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.edsmKnown == nil {
		m.edsmKnown = map[string]edsmPresence{}
	}
	at := m.now()
	knownCount := 0
	for a, n := range batch {
		present := slices.ContainsFunc(found, func(f edsmSystem) bool {
			return f.HiddenAt == "" && f.MergedTo == "" && history.EqualAstronomyIdentity(n, a, f.Name, exactID(f.ID64.String()))
		})
		if present {
			knownCount++
		}
		m.edsmKnown[a] = edsmPresence{known: present, at: at}
	}
	if len(m.edsmKnown) > 4096 {
		for a, p := range m.edsmKnown {
			if !at.Before(p.at.Add(24 * time.Hour)) {
				delete(m.edsmKnown, a)
			}
		}
	}
	diaglog.Info("astronomy.metadata", "EDSM multi-system lookup", "systems", len(batch), "known", knownCount)
	return m.edsmKnown[address].known, true
}

func (m *Manager) normalizeBodies(raw astronomyReply, name, address, provider string) View {
	at := m.now().UTC()
	v := View{Enabled: true, Status: "cached", Source: provider, ProviderUpdatedAt: providerTimestamp(raw.Date), SystemName: name, SystemAddress: address, FetchedAt: at.Format(time.RFC3339), ExpiresAt: at.Add(ttl).Format(time.RFC3339)}
	if raw.Coords != nil && number(raw.Coords.X, -1e6, 1e6) != nil && number(raw.Coords.Y, -1e6, 1e6) != nil && number(raw.Coords.Z, -1e6, 1e6) != nil {
		v.Coordinates = &[3]float64{*raw.Coords.X, *raw.Coords.Y, *raw.Coords.Z}
		v.CoordinateSource = provider
	}
	if raw.BodyCount != nil && *raw.BodyCount >= 0 && *raw.BodyCount <= 100000 {
		count := *raw.BodyCount
		v.ReportedBodyCount = &count
		v.BodyCountSource = provider
		v.BodyCountFetchedAt = v.FetchedAt
	}
	if len(raw.Bodies) > 256 {
		raw.Bodies = raw.Bodies[:256]
		v.Truncated = true
	}
	ids := map[string]bool{}
	for _, r := range raw.Bodies {
		id := exactID(r.BodyID.String())
		if id == "" || ids[id] || clean(r.Name) == "" {
			continue
		}
		ids[id] = true
		d := &explorestate.BodyDetails{IsStar: r.Type == "Star", RadiusKM: number(r.Radius, 0, 1e12), TemperatureK: number(r.SurfaceTemperature, 0, 1e12), PressureATM: number(r.SurfacePressure, 0, 1e12), MassEarths: number(r.EarthMasses, 0, 1e12), MassSolar: number(r.SolarMasses, 0, 1e12), OrbitalDays: number(r.OrbitalPeriod, 0, 1e12), RotationHours: signedRotation(r.RotationalPeriod), SemiMajorAU: number(r.SemiMajorAxis, 0, 1e12), Eccentricity: number(r.OrbitalEccentricity, 0, 1), AxialTiltDegrees: number(r.AxialTilt, -360, 360)}
		d.AtmosphereComposition = fractions(r.AtmosphereComposition)
		d.Composition = fractions(r.SolidComposition)
		d.Materials = fractions(r.Materials)
		d.Provider = provider
		d.MainStar = r.IsMainStar != nil && *r.IsMainStar
		if provider == "edsm" && r.Discovery != nil && clean(r.Discovery.Commander) != "" && len(r.Discovery.Commander) <= 64 {
			d.Discoverer = clean(r.Discovery.Commander)
		}
		d.ProviderBodyID = exactID(r.ID64.String())
		d.ProviderUpdatedAt = providerTimestamp(r.UpdateTime)
		d.ProviderSignalsAt = providerTimestamp(r.Signals.Updated)
		if len(r.Signals.Counts) > 0 {
			d.SignalProvider = provider
		}
		if d.IsStar && d.RadiusKM == nil {
			d.RadiusKM = scale(r.SolarRadius, 695700)
		}
		for i, p := range r.Parents {
			if i >= 8 {
				break
			}
			for k, n := range p {
				if k != "Star" && k != "Planet" && k != "Null" {
					continue
				}
				if parent := exactID(n.String()); parent != "" {
					d.Parents = append(d.Parents, explorestate.ParentView{Kind: k, BodyID: parent})
				}
			}
		}
		for i, x := range r.Rings {
			if i >= 16 {
				break
			}
			d.Rings = append(d.Rings, explorestate.RingView{Name: clean(x.Name), Class: clean(x.Type), InnerKM: number(x.InnerRadius, 0, 1e12), OuterKM: number(x.OuterRadius, 0, 1e12)})
		}
		var terraformable *bool
		switch r.TerraformingState {
		case "Candidate for terraforming", "Terraformable", "Being terraformed", "Terraformed", "Terraforming":
			t := true
			terraformable = &t
		case "Not terraformable":
			f := false
			terraformable = &f
		}
		v.Bodies = append(v.Bodies, explorestate.BodyView{BodyID: id, Name: clean(r.Name), Kind: clean(r.SubType), Landable: r.IsLandable, Terraformable: terraformable, DistanceLS: number(r.DistanceToArrival, 0, 1e12), GravityG: number(r.Gravity, 0, 1e9), Atmosphere: clean(r.AtmosphereType), Volcanism: clean(r.VolcanismType), BioSignals: signal(r.Signals.Counts, "$SAA_SignalType_Biological;"), GeoSignals: signal(r.Signals.Counts, "$SAA_SignalType_Geological;"), Details: d})
	}
	return v
}

func (m *Manager) loadStations(ctx context.Context, name, address string, id json.Number, v View) View {
	// Stations are independently timestamped and may fail without discarding bodies.
	var stations struct {
		ID       json.Number
		Name     string
		ID64     json.Number
		Stations []struct {
			Name              string
			Type              string
			DistanceToArrival *float64
			UpdateTime        struct{ Information string }
		}
	}
	if err := m.get(ctx, "api-system-v1/stations", name, &stations); err == nil && strings.EqualFold(stations.Name, name) && ((stations.ID64 != "" && exactID(stations.ID64.String()) == address) || (stations.ID64 == "" && exactID(id.String()) != "" && exactID(stations.ID.String()) == exactID(id.String()))) {
		v.StationsFetchedAt = m.now().UTC().Format(time.RFC3339)
		if len(stations.Stations) > 64 {
			stations.Stations = stations.Stations[:64]
			v.Truncated = true
		}
		for _, s := range stations.Stations {
			if clean(s.Name) != "" {
				v.Stations = append(v.Stations, Station{Name: clean(s.Name), Type: clean(s.Type), DistanceLS: number(s.DistanceToArrival, 0, 1e12), UpdatedAt: clean(s.UpdateTime.Information)})
			}
		}
	} else {
		v.Notice = "Community stations unavailable; body lookup succeeded."
	}
	return v
}

func signedRotation(days *float64) *float64 {
	hours := number(days, -1e12, 1e12)
	if hours != nil {
		*hours *= 24
	}
	return hours
}

func providerTimestamp(s string) string {
	for _, format := range []string{time.RFC3339Nano, "2006-01-02 15:04:05"} {
		if at, err := time.Parse(format, s); err == nil {
			return at.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

func signal(counts map[string]int, key string) *int {
	if n, ok := counts[key]; ok && n >= 0 && n <= 1000 {
		return &n
	}
	return nil
}

func fractions(raw map[string]float64) []explorestate.FractionView {
	if len(raw) > 64 {
		return nil
	}
	out := make([]explorestate.FractionView, 0, len(raw))
	for k, v := range raw {
		if clean(k) == k && k != "" && number(&v, 0, 100) != nil {
			out = append(out, explorestate.FractionView{Name: k, Percent: v})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

type providerFailure struct {
	status int
	retry  time.Duration
	// local: ERIDION's own request budget refused the request; nothing was
	// sent and the provider did not ask for a wait.
	local bool
}

func (e providerFailure) Error() string { return "EDSM request unavailable" }

func retryAfter(value string, now time.Time) time.Duration {
	if seconds, err := strconv.ParseUint(value, 10, 31); err == nil {
		return min(24*time.Hour, time.Duration(seconds)*time.Second)
	}
	if at, err := http.ParseTime(value); err == nil {
		return min(24*time.Hour, max(0, at.Sub(now)))
	}
	return 0
}

type lookupOutcome struct {
	status string
	until  time.Time
}

func (m *Manager) saveOutcomeLocked(key, status string, duration time.Duration) {
	if m.outcomes == nil {
		m.outcomes = make(map[string]lookupOutcome)
	}
	if len(m.outcomes) >= 4096 {
		for id, entry := range m.outcomes {
			if !m.now().Before(entry.until) {
				delete(m.outcomes, id)
			}
			if len(m.outcomes) < 4096 {
				break
			}
		}
		if len(m.outcomes) >= 4096 {
			return
		}
	}
	m.outcomes[key] = lookupOutcome{status, m.now().Add(duration)}
}

// AstronomyStatus reads only compact progress metadata, including for old route stops.
func (m *Manager) AstronomyStatus(name, address string) string {
	return m.AstronomyStatuses(context.Background(), map[string]string{address: name})[address]
}

// AstronomyStatuses reads compact progress metadata for many systems
// (address -> name) with one batched database read outside the manager
// mutex (G4I: a 200-stop route used to take 200 reads under the lock).
func (m *Manager) AstronomyStatuses(ctx context.Context, systems map[string]string) map[string]string {
	out := make(map[string]string, len(systems))
	m.mu.Lock()
	if !m.enabled {
		m.mu.Unlock()
		for address := range systems {
			out[address] = "disabled"
		}
		return out
	}
	known := map[string]history.Availability{}
	missing := map[string]string{}
	for address, name := range systems {
		if e, ok := m.cache[key(name, address)]; ok {
			v := e.view
			known[address] = history.Availability{Fetched: v.FetchedAt, Complete: v.ReportedBodyCount != nil && *v.ReportedBodyCount <= len(v.Bodies) && !v.Truncated && len(v.Bodies) > 0}
		} else {
			missing[address] = name
		}
	}
	store := m.history
	gen := m.generation // consent generation the reads belong to
	m.mu.Unlock()
	if store != nil && len(missing) > 0 {
		found, _ := store.AstronomyAvailabilities(ctx, missing)
		for address, a := range found {
			known[address] = a
		}
	}
	if testAfterUnlockedRead != nil {
		testAfterUnlockedRead()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.enabled || m.generation != gen {
		// Consent changed during the unlocked read (G4I).
		for address := range systems {
			if m.enabled {
				out[address] = "not_cached"
			} else {
				out[address] = "disabled"
			}
		}
		return out
	}
	if m.evidence == nil {
		m.loadEvidenceLocked()
	}
	now := m.now()
	for address, name := range systems {
		a := known[address]
		out[address] = m.statusLocked(name, address, a.Fetched, a.Complete, now)
	}
	return out
}

func (m *Manager) statusLocked(name, address, at string, complete bool, now time.Time) string {
	if at != "" {
		fetched, _ := time.Parse(time.RFC3339, at)
		if now.Before(fetched.Add(ttl)) {
			if !complete {
				return "partial"
			}
			return "cached"
		}
	}
	if state, ok := m.outcomes[key(name, address)]; ok && now.Before(state.until) {
		return state.status
	}
	if at != "" {
		if !complete {
			return "stale_partial"
		}
		return "stale"
	}
	// A conclusive "no record" survives restarts for its 24-hour freshness.
	if e, ok := m.evidence[address]; ok && e.Status == "not_recorded" {
		if checked, err := time.Parse(time.RFC3339, e.At); err == nil && now.Before(checked.Add(24*time.Hour)) {
			return "not_recorded"
		}
	}
	return "not_cached"
}

func (m *Manager) ProtectRoute(addresses []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.protected = append(m.protected[:0], addresses...)
}

// SetAstronomySpacing shortens route astronomy spacing for fixtures and
// tests. Production uses AstronomySpacing and EDSMAstronomySpacing.
func (m *Manager) SetAstronomySpacing(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.astronomySpacing, m.edsmAstronomySpacing = d, d
}

// SetRouteSystems names the current route's systems (address -> name) so one
// EDSM multi-system request can cover several stops (G4I).
func (m *Manager) SetRouteSystems(systems map[string]string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.route = make(map[string]string, len(systems))
	for a, n := range systems {
		if exactID(a) == a && a != "" && clean(n) == n && n != "" {
			m.route[a] = n
		}
	}
}

func (m *Manager) CacheUsage(ctx context.Context) (history.AstronomyUsage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.history == nil {
		return history.AstronomyUsage{}, errors.New("Database not ready")
	}
	return m.history.AstronomyUsage(ctx)
}

func (m *Manager) ChangeCache(ctx context.Context, maxBytes int64, clear bool) (history.AstronomyUsage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.history == nil {
		return history.AstronomyUsage{}, errors.New("Database not ready")
	}
	if err := m.history.ChangeAstronomy(ctx, maxBytes, clear, m.protected); err != nil {
		return history.AstronomyUsage{}, err
	}
	m.generation++
	m.clearLookupsLocked()
	if m.cancel != nil {
		m.cancel()
	}
	m.cache, m.addresses, m.order = map[string]entry{}, map[string]string{}, nil
	return m.history.AstronomyUsage(ctx)
}

func (m *Manager) RequireHistory() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requireHistory = true
	m.enabled = false
}
func (m *Manager) AttachHistory(db *history.Store) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var initial struct {
		Enabled bool `json:"enabled"`
	}
	raw, err := privatefs.Read(m.profile, "community.json")
	if err == nil {
		_ = json.Unmarshal(raw, &initial)
	}
	raw, _ = json.Marshal(initial)
	raw, err = db.SingleConsent("edsm-map", raw)
	if err != nil {
		m.enabled = false
		m.notice = "Database EDSM consent unavailable"
		return err
	}
	if json.Unmarshal(raw, &initial) != nil {
		m.enabled = false
		return errors.New("Invalid database EDSM consent")
	}
	m.history = db
	m.enabled = initial.Enabled
	return nil
}
