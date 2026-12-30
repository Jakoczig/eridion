package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"time"
)

func (s *Store) CachedReference(provider, key string, now time.Time) (json.RawMessage, error) {
	var raw, expiry string
	err := s.reader.QueryRow("SELECT normalized_fields,expires_at FROM external_snapshots WHERE provider=? AND entity_type='public_reference' AND entity_id=? ORDER BY id DESC LIMIT 1", provider, key).Scan(&raw, &expiry)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	at, err := time.Parse(time.RFC3339Nano, expiry)
	if err != nil || !now.Before(at) {
		return nil, nil
	}
	return json.RawMessage(raw), nil
}
func (s *Store) SaveReference(ctx context.Context, provider, key string, raw json.RawMessage, now, expires time.Time) error {
	if len(provider) > 32 || len(key) > 256 || len(raw) > 256<<10 || !json.Valid(raw) || !expires.After(now) {
		return errors.New("Invalid bounded reference cache")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Public reference cache is bounded separately from indefinitely retained journals.
	_, err = tx.ExecContext(ctx, "DELETE FROM external_snapshots WHERE provider=? AND entity_type='public_reference' AND (entity_id=? OR expires_at<?)", provider, key, now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO external_snapshots(provider,entity_type,entity_id,fetched_at,expires_at,identity_verified,content_hash,normalized_fields) VALUES(?,'public_reference',?,?,?,?,?,?)", provider, key, now.UTC().Format(time.RFC3339Nano), expires.UTC().Format(time.RFC3339Nano), true, digest(raw), string(raw)); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM external_snapshots WHERE provider=? AND entity_type='public_reference' AND id NOT IN (SELECT id FROM external_snapshots WHERE provider=? AND entity_type='public_reference' ORDER BY id DESC LIMIT 128)", provider, provider); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) AuthorizeRead(provider, kind string, now time.Time) error {
	return s.recordReferenceRead(provider, kind, now, true, time.Minute, "")
}

// AuthorizeReadEvery admits one request on budget when its last request is at
// least spacing old and no provider backoff is active on the budget itself or
// on parent (the provider whose HTTP 429 also applies, for example "spansh"
// for "spansh-astronomy"). Route astronomy uses its own budgets so that the
// authenticated account quotas and interactive reads keep their one-minute
// spacing (G4I).
func (s *Store) AuthorizeReadEvery(budget, parent, kind string, now time.Time, spacing time.Duration) error {
	return s.recordReferenceRead(budget, kind, now, true, spacing, parent)
}

// AuthorizeDispatch is AuthorizeReadEvery for a request whose sending is
// recorded with RecordDispatch. Until release is called, which has to follow
// the sending or the decision not to send, no other lookup is admitted on
// budget, however much time passes: its spacing has not begun yet.
func (s *Store) AuthorizeDispatch(budget, parent, kind string, now time.Time, spacing time.Duration) (release func(), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.admit(budget, kind, now, true, spacing, parent); err != nil {
		return nil, err
	}
	own := new(int)
	if s.unsent == nil {
		s.unsent = map[string]*int{}
	}
	s.unsent[budget] = own
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.unsent[budget] == own {
			delete(s.unsent, budget)
		}
	}, nil
}

// ReadAvailabilityEvery is ReadAvailability for a budget with its own spacing
// and parent backoff. It records nothing.
func (s *Store) ReadAvailabilityEvery(budget, parent string, now time.Time, spacing time.Duration) (time.Time, string, error) {
	at, reason, err := s.readAvailability(budget, now, spacing)
	if err != nil || parent == "" {
		return at, reason, err
	}
	pat, preason, err := s.readAvailability(parent, now, 0)
	if err == nil && pat.After(at) {
		at, reason = pat, preason
	}
	return at, reason, err
}

// RecordNestedReadEvery is RecordNestedRead on a separate budget that also
// honours parent's provider backoff (16 December: Spansh planner polling).
func (s *Store) RecordNestedReadEvery(budget, parent, kind string, now time.Time) error {
	return s.recordReferenceRead(budget, kind, now, false, 0, parent)
}

// RecordNestedRead counts each extra HTTP request within an admitted lookup.
// The logical lookup cooldown already reserved the group.
func (s *Store) RecordNestedRead(provider, kind string, now time.Time) error {
	return s.recordReferenceRead(provider, kind, now, false, time.Minute, "")
}

var ErrProviderCooldown = errors.New("Persistent provider cooldown active")

// Reasons ReadAvailability reports for a wait.
const (
	// WaitLocalSpacing is ERIDION's own one-request-per-minute spacing.
	WaitLocalSpacing = "local_spacing"
	// WaitProviderBackoff is a wait the provider asked for (HTTP 429 or an
	// API-level rate-limit reply), recorded with RecordReadBackoff.
	WaitProviderBackoff = "provider_backoff"
)

// ReadAvailability reports when AuthorizeRead would next admit a request for
// provider, and why it would refuse before then. It never records a request,
// so asking does not extend any cooldown.
func (s *Store) ReadAvailability(provider string, now time.Time) (time.Time, string, error) {
	return s.readAvailability(provider, now, time.Minute)
}

func (s *Store) readAvailability(provider string, now time.Time, spacing time.Duration) (time.Time, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var backoff, last string
	if err := s.writer.QueryRow("SELECT until_at FROM provider_read_backoff WHERE provider=?", provider).Scan(&backoff); err != nil && err != sql.ErrNoRows {
		return time.Time{}, "", err
	}
	if err := s.writer.QueryRow("SELECT requested_at FROM provider_requests WHERE provider=? ORDER BY id DESC LIMIT 1", provider).Scan(&last); err != nil && err != sql.ErrNoRows {
		return time.Time{}, "", err
	}
	at, reason := now, ""
	if t, err := time.Parse(time.RFC3339Nano, last); err == nil && spacing > 0 && now.Before(t.Add(spacing)) {
		at, reason = t.Add(spacing), WaitLocalSpacing
	} else if spacing > 0 && s.unsent[provider] != nil {
		at, reason = now.Add(spacing), WaitLocalSpacing // the last request is still to be sent
	}
	if t, err := time.Parse(time.RFC3339Nano, backoff); err == nil && t.After(at) {
		at, reason = t, WaitProviderBackoff
	}
	return at, reason, nil
}

func (s *Store) recordReferenceRead(provider, kind string, now time.Time, first bool, spacing time.Duration, parent string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.admit(provider, kind, now, first, spacing, parent)
}

// admit needs s.mu.
func (s *Store) admit(provider, kind string, now time.Time, first bool, spacing time.Duration, parent string) error {
	if first && s.unsent[provider] != nil {
		return ErrProviderCooldown
	}
	tx, err := s.writer.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var backoff string
	err = tx.QueryRow("SELECT until_at FROM provider_read_backoff WHERE provider=?", provider).Scan(&backoff)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if until, err := time.Parse(time.RFC3339Nano, backoff); err == nil && now.Before(until) {
		return ErrProviderCooldown
	}
	if parent != "" {
		var parentBackoff string
		if err = tx.QueryRow("SELECT until_at FROM provider_read_backoff WHERE provider=?", parent).Scan(&parentBackoff); err != nil && err != sql.ErrNoRows {
			return err
		}
		if until, err := time.Parse(time.RFC3339Nano, parentBackoff); err == nil && now.Before(until) {
			return ErrProviderCooldown
		}
	}
	if first {
		var last string
		err = tx.QueryRow("SELECT requested_at FROM provider_requests WHERE provider=? ORDER BY id DESC LIMIT 1", provider).Scan(&last)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if at, err := time.Parse(time.RFC3339Nano, last); err == nil && now.Before(at.Add(spacing)) {
			return ErrProviderCooldown
		}
	}
	if _, err = tx.Exec("INSERT INTO provider_requests(provider,kind,requested_at,outcome) VALUES(?,?,?,'requested')", provider, kind, now.UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM provider_requests WHERE id NOT IN (SELECT id FROM provider_requests ORDER BY id DESC LIMIT 1024)"); err != nil {
		return err
	}
	return tx.Commit()
}

// RecordDispatch notes when the request that was last admitted on budget was
// really sent, so that the next spacing counts from there: the transaction
// that admits a request comes before it and can be slow. The time of an
// admission only moves forward; nothing is admitted here.
func (s *Store) RecordDispatch(budget string, sent time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var id int64
	var admitted string
	if err := s.writer.QueryRow("SELECT id,requested_at FROM provider_requests WHERE provider=? ORDER BY id DESC LIMIT 1", budget).Scan(&id, &admitted); err != nil {
		return err
	}
	if at, err := time.Parse(time.RFC3339Nano, admitted); err == nil && !sent.After(at) {
		return nil
	}
	_, err := s.writer.Exec("UPDATE provider_requests SET requested_at=? WHERE id=?", sent.UTC().Format(time.RFC3339Nano), id)
	return err
}

func (s *Store) RecordReadBackoff(provider string, until time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	const precise = "2006-01-02T15:04:05.000000000Z"
	_, err := s.writer.Exec(`INSERT INTO provider_read_backoff VALUES(?,?)
		ON CONFLICT(provider) DO UPDATE SET until_at=excluded.until_at WHERE excluded.until_at>provider_read_backoff.until_at`, provider, until.UTC().Format(precise))
	return err
}

type StationReference struct {
	Provider      string          `json:"source"`
	MarketID      string          `json:"marketId"`
	SystemAddress string          `json:"systemAddress"`
	SystemName    string          `json:"systemName"`
	Name          string          `json:"name"`
	Type          string          `json:"type"`
	ArrivalLS     *float64        `json:"arrivalLS"`
	Coordinates   [3]float64      `json:"coordinates"`
	Services      map[string]bool `json:"services"`
	Observed      string          `json:"observedAt"`
	Fetched       string          `json:"fetchedAt"`
	Expires       string          `json:"expiresAt"`
}

func (s *Store) SaveStation(x StationReference) error { return s.SaveStations([]StationReference{x}) }
func (s *Store) SaveStations(values []StationReference) error {
	if len(values) > 512 {
		return errors.New("Station batch exceeds limit")
	}
	for _, x := range values {
		if identifier(x.MarketID) == "" || identifier(x.SystemAddress) == "" || x.Name == "" || x.SystemName == "" || len(x.Services) > 32 {
			return errors.New("Exact station/system identity required")
		}
		for _, v := range x.Coordinates {
			if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e6 {
				return errors.New("Invalid station coordinates")
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.writer.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO station_reference VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(provider,market_id) DO UPDATE SET system_address=excluded.system_address,system_name=excluded.system_name,name=excluded.name,station_type=excluded.station_type,arrival_ls=excluded.arrival_ls,x=excluded.x,y=excluded.y,z=excluded.z,services_json=excluded.services_json,observed_at=excluded.observed_at,fetched_at=excluded.fetched_at,expires_at=excluded.expires_at`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, x := range values {
		services, _ := json.Marshal(x.Services)
		if _, err = stmt.Exec(x.Provider, x.MarketID, x.SystemAddress, x.SystemName, x.Name, x.Type, x.ArrivalLS, x.Coordinates[0], x.Coordinates[1], x.Coordinates[2], string(services), x.Observed, x.Fetched, x.Expires); err != nil {
			return err
		}
	}
	if _, err = tx.Exec("DELETE FROM station_reference WHERE rowid NOT IN (SELECT rowid FROM station_reference ORDER BY fetched_at DESC LIMIT 4096)"); err != nil {
		return err
	}
	return tx.Commit()
}

type NearestStation struct {
	StationReference
	DistanceLY float64 `json:"distanceLY"`
	Stale      bool    `json:"stale"`
}

func (s *Store) Nearest(ctx context.Context, address, service string, radius float64, now time.Time) ([]NearestStation, error) {
	supported := map[string]bool{"repair": true, "outfitting": true, "shipyard": true, "large_pad": true, "material_trader": true, "technology_broker": true, "record_cleaner": true}
	if !supported[service] || radius <= 0 || radius > 100 || identifier(address) == "" {
		return nil, errors.New("Choose known system, service and radius <=100 LY")
	}
	var x, y, z sql.NullFloat64
	if err := s.reader.QueryRowContext(ctx, "SELECT x,y,z FROM systems WHERE system_address=?", address).Scan(&x, &y, &z); err != nil || !x.Valid || !y.Valid || !z.Valid {
		return nil, errors.New("Origin coordinates unknown")
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT provider,market_id,coalesce(system_address,''),system_name,name,coalesce(station_type,''),arrival_ls,x,y,z,services_json,coalesce(observed_at,''),fetched_at,expires_at FROM station_reference WHERE x BETWEEN ? AND ? AND y BETWEEN ? AND ? AND z BETWEEN ? AND ? AND json_extract(services_json,'$.'||?)=1 ORDER BY (x-?)*(x-?)+(y-?)*(y-?)+(z-?)*(z-?) LIMIT 512`, x.Float64-radius, x.Float64+radius, y.Float64-radius, y.Float64+radius, z.Float64-radius, z.Float64+radius, service, x.Float64, x.Float64, y.Float64, y.Float64, z.Float64, z.Float64)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NearestStation{}
	for rows.Next() {
		var v NearestStation
		var services string
		if err = rows.Scan(&v.Provider, &v.MarketID, &v.SystemAddress, &v.SystemName, &v.Name, &v.Type, &v.ArrivalLS, &v.Coordinates[0], &v.Coordinates[1], &v.Coordinates[2], &services, &v.Observed, &v.Fetched, &v.Expires); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(services), &v.Services) != nil || !v.Services[service] {
			continue
		}
		v.DistanceLY = math.Sqrt(math.Pow(v.Coordinates[0]-x.Float64, 2) + math.Pow(v.Coordinates[1]-y.Float64, 2) + math.Pow(v.Coordinates[2]-z.Float64, 2))
		if v.DistanceLY > radius {
			continue
		}
		expiry, e := time.Parse(time.RFC3339Nano, v.Expires)
		v.Stale = e != nil || !now.Before(expiry)
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DistanceLY < out[j].DistanceLY })
	if len(out) > 50 {
		out = out[:50]
	}
	return out, rows.Err()
}
