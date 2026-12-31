package history

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"time"
)

// Application updates (release preparation): a version can open databases of
// its own schema and older ones. Before an earlier version is put back, that
// version itself is asked whether it can use the database.

// Usable reports whether this version can open the database in dir. It
// changes nothing. A missing database is usable: it is created.
func Usable(dir string) (bool, error) {
	path := filepath.Join(dir, "daedalus.sqlite")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return true, nil
	} else if err != nil {
		return false, err
	}
	u := url.URL{Scheme: "file", Path: databaseURIPath(path)}
	db, err := sql.Open("sqlite3", u.String()+"?mode=ro&_busy_timeout=5000")
	if err != nil {
		return false, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	rows, err := db.Query("SELECT version,checksum FROM schema_migrations ORDER BY version")
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for want := 1; rows.Next(); want++ {
		var v int
		var checksum string
		if err = rows.Scan(&v, &checksum); err != nil {
			return false, err
		}
		if v != want || v > len(migrations) || checksum != digest([]byte(migrations[v-1])) {
			return false, nil
		}
	}
	return rows.Err() == nil, rows.Err()
}

var migrationBackup = regexp.MustCompile(`^pre-migration-v(\d+)-(\d{8}T\d{6}\.\d{9}Z)\.sqlite$`)

// ErrNoEarlierCopy: no copy from before the update that this version can use.
var ErrNoEarlierCopy = errors.New("no usable copy of the database from before the update")

// StageEarlier prepares the copy that a newer version made of the database
// before converting it, for this version to use at its next start. Only
// copies made since the update began count: an older one would lose what was
// recorded before it. The newer database is kept in backups by the restore.
func StageEarlier(ctx context.Context, dir string, since time.Time) error {
	entries, err := os.ReadDir(filepath.Join(dir, "backups"))
	if err != nil {
		return errors.Join(ErrNoEarlierCopy, err)
	}
	type copyOf struct {
		path   string
		schema int
	}
	var found []copyOf
	for _, e := range entries {
		m := migrationBackup.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		at, err := time.Parse("20060102T150405.000000000Z", m[2])
		schema, _ := strconv.Atoi(m[1])
		if err != nil || at.Before(since) || schema > len(migrations) {
			continue
		}
		found = append(found, copyOf{filepath.Join(dir, "backups", e.Name()), schema})
	}
	// The newest schema this version knows lost nothing to conversion.
	slices.SortFunc(found, func(a, b copyOf) int { return b.schema - a.schema })
	for _, c := range found {
		if err = StageRecovery(ctx, dir, c.path); err == nil {
			return nil
		}
	}
	return errors.Join(ErrNoEarlierCopy, err)
}
