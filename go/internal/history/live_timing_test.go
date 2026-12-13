package history

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

// 13 December (maintainer): Live is the standard publication timing. An
// existing profile with Never or After sale commanders is migrated by the
// versioned migration: every commander becomes Live, the old live
// exceptions lapse, and candidates held before stay held (never released).
// Nothing is sent until a new game session is shared (providers test).
// Replaces the After sale tests of the retired timing model.
func TestLiveTimingMigrationKeepsHeldCandidatesHeld(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	src := journal.Source{ID: "timing-source", Identity: "fixture"}
	cp, _ := s.Resume(src)
	var records []journal.Record
	for i, raw := range []string{`{"event":"LoadGame","FID":"SYNTHETIC-A"}`, `{"event":"FSDJump","timestamp":"2026-12-13T08:53:48Z","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993}`} {
		v, e := journal.ParseLine([]byte(raw), journal.SourcePosition{FileID: src.ID, Sequence: uint64(i + 1), Offset: int64(i * 100), Length: 100})
		if e != nil {
			t.Fatal(e)
		}
		records = append(records, journal.Record{Event: v, Phase: journal.Live})
	}
	cp.Offset, cp.Sequence = 200, 2
	if err = s.Commit(context.Background(), cp, records, nil); err != nil {
		t.Fatal(err)
	}
	if _, err = s.writer.Exec("INSERT OR IGNORE INTO commander VALUES('SYNTHETIC-B','B',?)", utc()); err != nil {
		t.Fatal(err)
	}
	// The profile before this round: A Never with a held candidate, B After
	// sale with an enabled live exception.
	for _, q := range []string{
		"INSERT INTO publication_policy VALUES('SYNTHETIC-A','Never','2026-12-01T00:00:00Z') ON CONFLICT(commander_fid) DO UPDATE SET mode='Never'",
		"INSERT INTO publication_policy VALUES('SYNTHETIC-B','After sale','2026-12-01T00:00:00Z') ON CONFLICT(commander_fid) DO UPDATE SET mode='After sale'",
		"INSERT INTO publication_exceptions VALUES('SYNTHETIC-B','eddn','travel',1)",
		"INSERT INTO publication_candidates(source_event_id,commander_fid,provider,category,status,reason,created_at) SELECT max(event_id),'SYNTHETIC-A','edsm','travel','held','Never: publication is private by default','2026-12-13T08:53:49Z' FROM journal_events",
		// The migration is reapplied as an upgrade does: remove its record
		// and the later ones. (13 December: previously the newest record,
		// which is now the native modules migration.)
		fmt.Sprintf("DELETE FROM schema_migrations WHERE version>=%d", slices.Index(migrations, liveTimingMigration)+1),
	} {
		if _, err = s.writer.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	s.Close()
	if s, err = Open(dir); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mode := func(fid string) string {
		var m string
		if err := s.reader.QueryRow("SELECT mode FROM publication_policy WHERE commander_fid=?", fid).Scan(&m); err != nil && err != sql.ErrNoRows {
			t.Fatal(err)
		}
		return m
	}
	if mode("SYNTHETIC-A") != "Live" || mode("SYNTHETIC-B") != "Live" {
		t.Fatalf("timings after migration: %s %s", mode("SYNTHETIC-A"), mode("SYNTHETIC-B"))
	}
	var enabled int
	if err = s.reader.QueryRow("SELECT count(*) FROM publication_exceptions WHERE enabled=1").Scan(&enabled); err != nil || enabled != 0 {
		t.Fatalf("live exceptions after migration: %d %v", enabled, err)
	}
	// The held candidate stays held, also when its record is evaluated again
	// (even within the freshness window).
	c, err := s.Candidate("SYNTHETIC-A", "edsm", "travel", records[1].Event, journal.Live, false, time.Date(2026, 12, 13, 8, 54, 0, 0, time.UTC))
	if err != nil || c.Status != "held" {
		t.Fatalf("a held candidate was released: %+v %v", c, err)
	}
	// A new fresh record of the same commander is eligible.
	v, _ := journal.ParseLine([]byte(`{"event":"FSDJump","timestamp":"2026-12-13T09:12:16Z","StarSystem":"Fixture Beta","SystemAddress":9007199254740994}`), journal.SourcePosition{FileID: src.ID, Sequence: 3, Offset: 200, Length: 100})
	cp, _ = s.Resume(src)
	cp.Offset, cp.Sequence = 300, 3
	if err = s.Commit(context.Background(), cp, []journal.Record{{Event: v, Phase: journal.Live}}, nil); err != nil {
		t.Fatal(err)
	}
	if c, err = s.Candidate("SYNTHETIC-A", "edsm", "travel", v, journal.Live, false, time.Date(2026, 12, 13, 9, 12, 20, 0, time.UTC)); err != nil || c.Status != "eligible" {
		t.Fatalf("a fresh record after migration: %+v %v", c, err)
	}
}
