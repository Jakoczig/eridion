package history

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Final verification (persistence): reducer inputs such as the LaunchDrone
// subtype are retained, and older rows stored as "{}" are restored only from
// the verified original journal record. Otherwise they stay incomplete.
func TestReplayPayloadRetentionAndVerifiedRecovery(t *testing.T) {
	s := operationFixture(t, `{"event":"LaunchDrone","Type":"Collection"}`)
	var raw string
	var id, offset, length int64
	if e := s.reader.QueryRow("SELECT event_id,raw_relevant_json,byte_offset,byte_length FROM journal_events WHERE type='LaunchDrone'").Scan(&id, &raw, &offset, &length); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(raw, `"Collection"`) {
		t.Fatalf("LaunchDrone subtype not retained: %s", raw)
	}
	stored := raw
	payload := func() string {
		var v string
		if e := s.reader.QueryRow("SELECT raw_relevant_json FROM journal_events WHERE event_id=?", id).Scan(&v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	blank := func() {
		if _, e := s.writer.Exec("UPDATE journal_events SET raw_relevant_json='{}' WHERE event_id=?", id); e != nil {
			t.Fatal(e)
		}
	}
	path := filepath.Join(t.TempDir(), "Journal.synthetic.log")
	original := append(make([]byte, offset), []byte(stored+"\n")...)
	if e := os.WriteFile(path, original, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := s.writer.Exec("UPDATE journal_sources SET canonical_path=? WHERE source_id='ops'", path); e != nil {
		t.Fatal(e)
	}

	blank()
	if n, e := s.RecoverReplayPayloads(context.Background()); e != nil || n != 1 || payload() != stored {
		t.Fatalf("verified recovery: n=%d err=%v payload=%s", n, e, payload())
	}
	if n, e := s.RecoverReplayPayloads(context.Background()); e != nil || n != 0 {
		t.Fatalf("recovery not idempotent: n=%d err=%v", n, e)
	}

	// Changed original (same length, different bytes): hash mismatch, skipped.
	blank()
	changed := append(make([]byte, offset), []byte(strings.Replace(stored, "Collection", "Prospector", 1)+"\n")...)
	if e := os.WriteFile(path, changed, 0600); e != nil {
		t.Fatal(e)
	}
	if n, e := s.RecoverReplayPayloads(context.Background()); e != nil || n != 0 || payload() != "{}" {
		t.Fatalf("changed original accepted: n=%d err=%v payload=%s", n, e, payload())
	}

	// Original unavailable: nothing restored, nothing invented, no error.
	if e := os.Remove(path); e != nil {
		t.Fatal(e)
	}
	if n, e := s.RecoverReplayPayloads(context.Background()); e != nil || n != 0 || payload() != "{}" {
		t.Fatalf("unavailable original: n=%d err=%v payload=%s", n, e, payload())
	}

	// Quarantined sources are never read.
	if e := os.WriteFile(path, original, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := s.writer.Exec("UPDATE journal_sources SET state='quarantined' WHERE source_id='ops'"); e != nil {
		t.Fatal(e)
	}
	if n, e := s.RecoverReplayPayloads(context.Background()); e != nil || n != 0 || payload() != "{}" {
		t.Fatalf("quarantined source read: n=%d err=%v", n, e)
	}
}
