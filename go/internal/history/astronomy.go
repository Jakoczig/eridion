package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"

	"github.com/Jakoczig/eridion/go/internal/explorestate"
)

const DefaultAstronomyBytes int64 = 5_000_000_000

const astronomySchema = `
CREATE TABLE astronomy_system (
	address TEXT PRIMARY KEY, name TEXT NOT NULL, provider TEXT NOT NULL,
	fetched_at TEXT NOT NULL, accessed_at TEXT NOT NULL,
	metadata TEXT NOT NULL CHECK(json_valid(metadata)), bytes INTEGER NOT NULL
);
CREATE INDEX astronomy_by_name ON astronomy_system(name COLLATE NOCASE);
CREATE INDEX astronomy_lru ON astronomy_system(accessed_at,address);
CREATE TABLE astronomy_body (
	address TEXT NOT NULL REFERENCES astronomy_system(address) ON DELETE CASCADE,
	body_id TEXT NOT NULL, data TEXT NOT NULL CHECK(json_valid(data)),
	PRIMARY KEY(address,body_id)
) WITHOUT ROWID;
CREATE TABLE astronomy_policy (
	id INTEGER PRIMARY KEY CHECK(id=1), max_bytes INTEGER NOT NULL, used_bytes INTEGER NOT NULL
);
INSERT INTO astronomy_policy VALUES(1,5000000000,0);
CREATE TABLE provider_read_backoff (
	provider TEXT PRIMARY KEY, until_at TEXT NOT NULL
);
CREATE TRIGGER astronomy_insert AFTER INSERT ON astronomy_system BEGIN
	UPDATE astronomy_policy SET used_bytes=used_bytes+new.bytes;
END;
CREATE TRIGGER astronomy_update AFTER UPDATE OF bytes ON astronomy_system BEGIN
	UPDATE astronomy_policy SET used_bytes=used_bytes+new.bytes-old.bytes;
END;
CREATE TRIGGER astronomy_delete AFTER DELETE ON astronomy_system BEGIN
	UPDATE astronomy_policy SET used_bytes=used_bytes-old.bytes;
END;`

// ErrAstronomyNotRecorded is a conclusive provider reply that it holds no
// record for the requested system (for example HTTP 404). Timeouts, refusals
// and policy limits are never reported with it.
var ErrAstronomyNotRecorded = errors.New("provider holds no record for this system")

type AstronomyRecord struct {
	Address, Name, Provider, FetchedAt string
	UpdatedAt                          string                  `json:"updatedAt,omitempty"`
	Coordinates                        *[3]float64             `json:"coordinates,omitempty"`
	CoordinateSource                   string                  `json:"coordinateSource,omitempty"`
	BodyCountSource                    string                  `json:"bodyCountSource,omitempty"`
	BodyCountFetchedAt                 string                  `json:"bodyCountFetchedAt,omitempty"`
	BodyCount                          *int                    `json:"bodyCount,omitempty"`
	Truncated                          bool                    `json:"truncated,omitempty"`
	Bodies                             []explorestate.BodyView `json:"-"`
}

type AstronomyUsage struct {
	MaxBytes          int64 `json:"maxBytes"`
	UsedBytes         int64 `json:"usedBytes"`
	Systems           int   `json:"systems"`
	DatabaseBytes     int64 `json:"databaseBytes"`
	WALBytes          int64 `json:"walBytes"`
	ReusablePageBytes int64 `json:"reusablePageBytes"`
}

func (s *Store) Astronomy(ctx context.Context, address, name string) (AstronomyRecord, error) {
	out := AstronomyRecord{}
	q := `SELECT address,name,provider,fetched_at,metadata FROM astronomy_system WHERE address=? AND name=? COLLATE NOCASE`
	args := []any{address, name}
	if address == "" {
		q = `SELECT min(address),name,provider,fetched_at,metadata FROM astronomy_system WHERE name=? COLLATE NOCASE GROUP BY name COLLATE NOCASE HAVING count(*)=1`
		args = []any{name}
	}
	tx, err := s.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	var metadata string
	if err := tx.QueryRowContext(ctx, q, args...).Scan(&out.Address, &out.Name, &out.Provider, &out.FetchedAt, &metadata); err != nil {
		return out, err
	}
	if err := json.Unmarshal([]byte(metadata), &out); err != nil {
		return out, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT data FROM astronomy_body WHERE address=? ORDER BY length(body_id),body_id`, out.Address)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		var b explorestate.BodyView
		if err := rows.Scan(&raw); err != nil {
			return out, err
		}
		if err := json.Unmarshal([]byte(raw), &b); err != nil {
			return out, err
		}
		out.Bodies = append(out.Bodies, b)
	}
	return out, rows.Err()
}

type AstronomyCoverage struct {
	Count             *int
	Source, FetchedAt string
}

// AstronomyCoverages takes one read snapshot for the exact systems displayed
// in the route. No individual body rows or private journal data are read.
func (s *Store) AstronomyCoverages(ctx context.Context, systems map[string]string) (map[string]AstronomyCoverage, error) {
	requested, err := json.Marshal(systems)
	if err != nil {
		return nil, err
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT a.address,json_extract(a.metadata,'$.bodyCount'),
		coalesce(json_extract(a.metadata,'$.bodyCountSource'),a.provider),
		coalesce(json_extract(a.metadata,'$.bodyCountFetchedAt'),a.fetched_at)
		FROM json_each(?) AS requested JOIN astronomy_system a
		ON a.address=requested.key AND a.name=requested.value COLLATE NOCASE
		WHERE json_extract(a.metadata,'$.bodyCount') IS NOT NULL`, string(requested))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	coverage := make(map[string]AstronomyCoverage)
	for rows.Next() {
		var address string
		var count int
		var item AstronomyCoverage
		if err := rows.Scan(&address, &count, &item.Source, &item.FetchedAt); err != nil {
			return nil, err
		}
		item.Count = &count
		coverage[address] = item
	}
	return coverage, rows.Err()
}

// AstronomyAvailability reads compact route status without decoding body payloads.
func (s *Store) AstronomyAvailability(ctx context.Context, address, name string) (fetched string, complete bool, err error) {
	err = s.reader.QueryRowContext(ctx, `SELECT fetched_at, coalesce(
		json_extract(metadata,'$.truncated') IS NOT 1 AND
		json_extract(metadata,'$.bodyCount') <= coalesce(json_extract(metadata,'$.returnedBodies'),
			(SELECT count(*) FROM astronomy_body WHERE astronomy_body.address=astronomy_system.address)) AND
		-- G4I: a record without bodies is incomplete; every system has one.
		coalesce(json_extract(metadata,'$.returnedBodies'),
			(SELECT count(*) FROM astronomy_body WHERE astronomy_body.address=astronomy_system.address)) > 0, 0)
		FROM astronomy_system WHERE address=? AND name=? COLLATE NOCASE`, address, name).Scan(&fetched, &complete)
	return
}

// Availability is the compact cache status of one system.
type Availability struct {
	Fetched  string
	Complete bool
}

// AstronomyAvailabilities reads compact cache status for many systems
// (address -> name) in bounded batches, one query per 400 systems, without
// decoding body payloads (G4I: route status for hundreds of stops).
func (s *Store) AstronomyAvailabilities(ctx context.Context, systems map[string]string) (map[string]Availability, error) {
	out := make(map[string]Availability, len(systems))
	addresses := make([]string, 0, len(systems))
	for address := range systems {
		if identifier(address) == address && address != "" {
			addresses = append(addresses, address)
		}
	}
	sort.Strings(addresses)
	for start := 0; start < len(addresses); start += 400 {
		chunk := addresses[start:min(start+400, len(addresses))]
		args := make([]any, len(chunk))
		for i, a := range chunk {
			args[i] = a
		}
		rows, err := s.reader.QueryContext(ctx, `SELECT address, name, fetched_at, coalesce(
		json_extract(metadata,'$.truncated') IS NOT 1 AND
		json_extract(metadata,'$.bodyCount') <= coalesce(json_extract(metadata,'$.returnedBodies'),
			(SELECT count(*) FROM astronomy_body WHERE astronomy_body.address=astronomy_system.address)) AND
		coalesce(json_extract(metadata,'$.returnedBodies'),
			(SELECT count(*) FROM astronomy_body WHERE astronomy_body.address=astronomy_system.address)) > 0, 0)
		FROM astronomy_system WHERE address IN (?`+strings.Repeat(",?", len(chunk)-1)+`)`, args...)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var address, name string
			var a Availability
			if err := rows.Scan(&address, &name, &a.Fetched, &a.Complete); err != nil {
				rows.Close()
				return out, err
			}
			if strings.EqualFold(systems[address], name) {
				out[address] = a
			}
		}
		if err := rows.Close(); err != nil {
			return out, err
		}
		if err := rows.Err(); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (s *Store) AstronomyCoverage(ctx context.Context, address, name string) (AstronomyCoverage, error) {
	out := AstronomyCoverage{}
	var count sql.NullInt32
	err := s.reader.QueryRowContext(ctx, `SELECT json_extract(metadata,'$.bodyCount'),coalesce(json_extract(metadata,'$.bodyCountSource'),provider),coalesce(json_extract(metadata,'$.bodyCountFetchedAt'),fetched_at)
		FROM astronomy_system WHERE address=? AND name=? COLLATE NOCASE`, address, name).Scan(&count, &out.Source, &out.FetchedAt)
	if count.Valid {
		n := int(count.Int32)
		out.Count = &n
	}
	return out, err
}

func (s *Store) SaveAstronomy(ctx context.Context, r AstronomyRecord, protected []string) error {
	if identifier(r.Address) == "" || r.Address == "0" || text(r.Name) != r.Name || r.Name == "" || (r.Provider != "edsm" && r.Provider != "spansh") || r.FetchedAt == "" || len(r.Bodies) > 512 {
		return errors.New("invalid astronomical record")
	}
	at := utc()
	metadata, err := json.Marshal(struct {
		AstronomyRecord
		ReturnedBodies int `json:"returnedBodies"`
	}{r, len(r.Bodies)})
	if err != nil {
		return err
	}
	size := int64(len(metadata) + len(r.Address) + len(r.Name) + len(r.Provider) + len(r.FetchedAt) + len(at))
	bodies := make([][]byte, len(r.Bodies))
	for i, b := range r.Bodies {
		if identifier(b.BodyID) == "" || b.Name == "" {
			return errors.New("invalid astronomical body identity")
		}
		bodies[i], err = json.Marshal(b)
		if err != nil {
			return err
		}
		size += int64(len(r.Address) + len(b.BodyID) + len(bodies[i]))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var limit int64
	if err := tx.QueryRowContext(ctx, `SELECT max_bytes FROM astronomy_policy`).Scan(&limit); err != nil {
		return err
	}
	if limit > 0 && size > limit {
		return nil
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO astronomy_system VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(address) DO UPDATE SET name=excluded.name,provider=excluded.provider,
		fetched_at=excluded.fetched_at,accessed_at=excluded.accessed_at,metadata=excluded.metadata,bytes=excluded.bytes`,
		r.Address, r.Name, r.Provider, r.FetchedAt, at, string(metadata), size)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM astronomy_body WHERE address=?`, r.Address); err != nil {
		return err
	}
	for i, b := range r.Bodies {
		if _, err := tx.ExecContext(ctx, `INSERT INTO astronomy_body VALUES(?,?,?)`, r.Address, b.BodyID, string(bodies[i])); err != nil {
			return err
		}
	}
	if err := trimAstronomy(ctx, tx, protected); err != nil {
		return err
	}
	return tx.Commit()
}

func trimAstronomy(ctx context.Context, tx *sql.Tx, protected []string) error {
	var limit, used int64
	if err := tx.QueryRowContext(ctx, `SELECT max_bytes,used_bytes FROM astronomy_policy`).Scan(&limit, &used); err != nil {
		return err
	}
	if limit == 0 || used <= limit {
		return nil
	}
	exempt, err := json.Marshal(protected)
	if err != nil {
		return err
	}
	// Remove ordinary LRU entries before active route entries. The size limit still applies if the route itself is larger.
	_, err = tx.ExecContext(ctx, `WITH candidates AS (
		SELECT address,bytes,coalesce(sum(bytes) OVER (
			ORDER BY address IN (SELECT value FROM json_each(?)),accessed_at,address
			ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),0) AS ahead
		FROM astronomy_system)
		DELETE FROM astronomy_system WHERE address IN (SELECT address FROM candidates WHERE ahead<?)`, string(exempt), used-limit)
	return err
}

func (s *Store) TouchAstronomy(ctx context.Context, address string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.writer.ExecContext(ctx, `UPDATE astronomy_system SET accessed_at=? WHERE address=? AND substr(accessed_at,1,13)<>?`,
		utc(), address, utc()[:13])
}

func (s *Store) AstronomyUsage(ctx context.Context) (AstronomyUsage, error) {
	out := AstronomyUsage{}
	err := s.reader.QueryRowContext(ctx, `SELECT max_bytes,used_bytes,(SELECT count(*) FROM astronomy_system),
		(SELECT freelist_count FROM pragma_freelist_count)*(SELECT page_size FROM pragma_page_size)
		FROM astronomy_policy`).Scan(&out.MaxBytes, &out.UsedBytes, &out.Systems, &out.ReusablePageBytes)
	if err != nil {
		return out, err
	}
	if info, statErr := os.Stat(s.path); statErr == nil {
		out.DatabaseBytes = info.Size()
	}
	if info, statErr := os.Stat(s.path + "-wal"); statErr == nil {
		out.WALBytes = info.Size()
	}
	return out, err
}

func (s *Store) ChangeAstronomy(ctx context.Context, bytes int64, clear bool, protected []string) error {
	if bytes < 0 {
		return errors.New("invalid astronomical cache size")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := `UPDATE astronomy_policy SET max_bytes=?`
	args := []any{bytes}
	if clear {
		q, args = `DELETE FROM astronomy_system`, nil
	}
	if _, err := tx.ExecContext(ctx, q, args...); err != nil {
		return err
	}
	if err := trimAstronomy(ctx, tx, protected); err != nil {
		return err
	}
	return tx.Commit()
}

// EqualAstronomyIdentity checks the provider name and exact decimal address without floating-point conversion.
func EqualAstronomyIdentity(name, address, otherName, otherAddress string) bool {
	return address != "" && address != "0" && address == otherAddress && strings.EqualFold(name, otherName)
}
