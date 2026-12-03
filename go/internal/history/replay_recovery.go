package history

import (
	"bytes"
	"context"
	"os"
	"strings"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

// RecoverReplayPayloads restores payloads of replay-input events that earlier
// builds retained only as "{}" (see replayInput). Each payload is read from
// the verified original journal at its recorded byte offset and length and
// is accepted only when its line hash and event type match. Unavailable or
// changed journals are skipped: those records stay incomplete and nothing is
// invented. Only raw_relevant_json of those rows changes; private history,
// sample positions, receipts and commander state are untouched. It returns
// the number of restored records.
func (s *Store) RecoverReplayPayloads(ctx context.Context) (int, error) {
	list := "'" + strings.Join(replayInputKinds, "','") + "'"
	s.mu.Lock()
	defer s.mu.Unlock()
	type source struct{ id, path string }
	var sources []source
	rows, err := s.writer.QueryContext(ctx, "SELECT DISTINCT j.source_id,j.canonical_path FROM journal_sources j JOIN journal_events e ON e.source_id=j.source_id WHERE j.state='verified' AND e.raw_relevant_json='{}' AND e.type IN ("+list+")")
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var src source
		if err = rows.Scan(&src.id, &src.path); err != nil {
			rows.Close()
			return 0, err
		}
		sources = append(sources, src)
	}
	rows.Close()
	restored := 0
	for _, src := range sources {
		if ctx.Err() != nil {
			return restored, ctx.Err()
		}
		n, err := s.recoverReplaySource(ctx, src.id, src.path, list)
		if err != nil {
			return restored, err
		}
		restored += n
	}
	return restored, nil
}

func (s *Store) recoverReplaySource(ctx context.Context, sourceID, path, list string) (int, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return 0, nil // original unavailable: keep the indexed history as it is
	}
	file, err := os.Open(path)
	if err != nil {
		return 0, nil
	}
	defer file.Close()
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	type row struct {
		id, offset, length int64
		hash, kind         string
	}
	var batch []row
	rows, err := tx.QueryContext(ctx, "SELECT event_id,byte_offset,byte_length,line_hash,type FROM journal_events WHERE source_id=? AND raw_relevant_json='{}' AND type IN ("+list+") ORDER BY event_id", sourceID)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var r row
		if err = rows.Scan(&r.id, &r.offset, &r.length, &r.hash, &r.kind); err != nil {
			rows.Close()
			return 0, err
		}
		batch = append(batch, r)
	}
	rows.Close()
	restored := 0
	for _, r := range batch {
		if r.length <= 0 || r.length > journal.MaxRecordBytes+2 || r.offset < 0 || r.offset+r.length > info.Size() {
			continue
		}
		raw := make([]byte, r.length)
		if _, err := file.ReadAt(raw, r.offset); err != nil {
			continue
		}
		raw = bytes.TrimSpace(raw)
		if digest(raw) != r.hash {
			continue // the journal changed since ingestion: not verified
		}
		ev, err := journal.ParseLine(raw, journal.SourcePosition{})
		if err != nil || ev.Type != r.kind {
			continue
		}
		if _, err = tx.ExecContext(ctx, "UPDATE journal_events SET raw_relevant_json=? WHERE event_id=? AND raw_relevant_json='{}'", string(raw), r.id); err != nil {
			return 0, err
		}
		restored++
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return restored, nil
}
