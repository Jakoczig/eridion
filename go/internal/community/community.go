// Package community is a read-only, fixed-host EDSM cache. It never receives raw
// journals, commander identities, credentials or surface positions.
package community

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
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
	lookupTimer    *time.Timer
	protected      []string
	outcomes       map[string]lookupOutcome
	preferred      func(context.Context, string) ([]byte, error)
	// G4H: retry attempts per system and first conclusive evidence.
	attempts map[string]int
	evidence map[string]Evidence
}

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
	m := &Manager{profile: profile, client: client, addresses: map[string]string{}, cache: map[string]entry{}, now: now, cooldown: time.Minute}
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

type RouteBodyReport struct {
	history.AstronomyCoverage
	Stale bool
}

func (m *Manager) RouteBodyReports(ctx context.Context, systems map[string]string) map[string]RouteBodyReport {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]RouteBodyReport)
	if !m.enabled || len(systems) == 0 {
		return out
	}
	now := m.now()
	set := func(address string, coverage history.AstronomyCoverage) {
		fetched, _ := time.Parse(time.RFC3339, coverage.FetchedAt)
		out[address] = RouteBodyReport{coverage, !fetched.IsZero() && !now.Before(fetched.Add(ttl))}
	}
	if m.history != nil {
		reports, _ := m.history.AstronomyCoverages(ctx, systems)
		for address, coverage := range reports {
			set(address, coverage)
		}
	}
	for _, entry := range m.cache {
		v := entry.view
		if strings.EqualFold(systems[v.SystemAddress], v.SystemName) && v.ReportedBodyCount != nil {
			fetched := v.BodyCountFetchedAt
			if fetched == "" {
				fetched = v.FetchedAt
			}
			set(v.SystemAddress, history.AstronomyCoverage{Count: v.ReportedBodyCount, Source: v.BodyCountSource, FetchedAt: fetched})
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
	m.next = m.now().Add(m.cooldown)
	gen := m.generation
	ctx, cancel := context.WithTimeout(ctx, 16*time.Second)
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
}

func (m *Manager) get(ctx context.Context, path, name string, out any) error {
	if err := checkLookup(ctx); err != nil {
		return err
	}
	params := url.Values{"systemName": {name}}
	if path == "api-v1/system" {
		params.Set("showCoordinates", "1")
		params.Set("showId", "1")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://www.edsm.net/"+path+"?"+params.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "ERIDION-Go-Preview/1 (read-only system lookup)")
	req.Header.Set("Accept", "application/json")
	account, _ := ctx.Value(lookupRequestsKey{}).(*lookupRequests)
	if account != nil && account.db != nil {
		var err error
		if account.admitted {
			err = account.db.RecordNestedRead("edsm", path, m.now())
		} else {
			err = account.db.AuthorizeRead("edsm", path, m.now())
			account.admitted = err == nil
		}
		if errors.Is(err, history.ErrProviderCooldown) {
			return providerFailure{status: http.StatusTooManyRequests, retry: time.Minute, local: true}
		}
		if err != nil {
			return err
		}
	}
	res, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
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
	Parents             []map[string]json.Number
	Rings               []struct {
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
	if astronomy && m.preferred != nil && checkLookup(ctx) == nil {
		// Spansh gets its own share of the lookup budget so a slow reply
		// still leaves time for the complementary EDSM lookup.
		preferredCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		bytes, err := m.preferred(preferredCtx, address)
		cancel()
		if err == nil {
			var dump struct{ System astronomyReply }
			if json.Unmarshal(bytes, &dump) == nil && dump.System.Bodies != nil &&
				history.EqualAstronomyIdentity(name, address, dump.System.Name, exactID(dump.System.ID64.String())) {
				return m.normalizeBodies(dump.System, name, address, "spansh"), nil
			}
			diaglog.Debug("astronomy.fallback", "Spansh reply unusable; trying EDSM", "address", address)
		} else {
			if errors.Is(err, history.ErrAstronomyNotRecorded) {
				if account, _ := ctx.Value(lookupRequestsKey{}).(*lookupRequests); account != nil {
					account.spanshMiss = true
				}
			}
			diaglog.Debug("astronomy.fallback", "Spansh unavailable for this lookup; trying EDSM", "address", address, "reason", err)
		}
	}
	var raw astronomyReply
	if err := m.get(ctx, "api-system-v1/bodies", name, &raw); err != nil {
		return View{}, err
	}
	if raw.Name == "" && raw.ID64 == "" && raw.Bodies == nil && raw.BodyCount == nil {
		return View{}, providerFailure{status: http.StatusNotFound}
	}
	if !history.EqualAstronomyIdentity(name, address, raw.Name, exactID(raw.ID64.String())) {
		return View{}, errors.New("system identity mismatch")
	}
	v := m.normalizeBodies(raw, name, address, "edsm")
	if astronomy {
		return v, nil
	}
	return m.loadStations(ctx, name, address, raw.ID, v), nil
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
		v.Bodies = append(v.Bodies, explorestate.BodyView{BodyID: id, Name: clean(r.Name), Kind: clean(r.SubType), Landable: r.IsLandable, DistanceLS: number(r.DistanceToArrival, 0, 1e12), GravityG: number(r.Gravity, 0, 1e9), Atmosphere: clean(r.AtmosphereType), Volcanism: clean(r.VolcanismType), BioSignals: signal(r.Signals.Counts, "$SAA_SignalType_Biological;"), GeoSignals: signal(r.Signals.Counts, "$SAA_SignalType_Geological;"), Details: d})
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
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.enabled {
		return "disabled"
	}
	at := ""
	var complete bool
	if e, ok := m.cache[key(name, address)]; ok {
		v := e.view
		at = v.FetchedAt
		complete = v.ReportedBodyCount != nil && *v.ReportedBodyCount <= len(v.Bodies) && !v.Truncated
	} else if m.history != nil {
		at, complete, _ = m.history.AstronomyAvailability(context.Background(), address, name)
	}
	if at != "" {
		fetched, _ := time.Parse(time.RFC3339, at)
		if m.now().Before(fetched.Add(ttl)) {
			if !complete {
				return "partial"
			}
			return "cached"
		}
	}
	if state, ok := m.outcomes[key(name, address)]; ok && m.now().Before(state.until) {
		return state.status
	}
	if at != "" {
		if !complete {
			return "stale_partial"
		}
		return "stale"
	}
	// A conclusive "no record" survives restarts for its 24-hour freshness.
	if m.evidence == nil {
		m.loadEvidenceLocked()
	}
	if e, ok := m.evidence[address]; ok && e.Status == "not_recorded" {
		if checked, err := time.Parse(time.RFC3339, e.At); err == nil && m.now().Before(checked.Add(24*time.Hour)) {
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
