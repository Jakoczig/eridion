package journal

import (
	"os"
	"path/filepath"
	"testing"
)

// G4G re-audit H-03/B4: live versus replay is decided from file evidence.

// A journal with an older name that appears after startup (a copied or
// restored file) replays what it contains; records appended later are live.
func TestReaderOlderJournalAppearingLaterReplays(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "Journal.20260102.01.log")
	if err := os.WriteFile(current, []byte("{\"event\":\"Fileheader\"}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r, events, _, _ := startReader(t, dir)
	if nextEvent(t, events).Phase != Replay {
		t.Fatal("startup history reported live")
	}
	waitReader(t, func() bool { return !r.Stats().ImportInProgress })
	older := filepath.Join(dir, "Journal.20260101.01.log")
	if err := os.WriteFile(older, []byte("{\"event\":\"Location\",\"StarSystem\":\"Fixture Copied\",\"timestamp\":\"2099-01-01T00:00:00Z\"}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if e := nextEvent(t, events); e.Event.SystemName != "Fixture Copied" || e.Phase != Replay {
		t.Fatalf("copied history became live: %+v", e)
	}
	appendJournal(t, older, "{\"event\":\"Location\",\"StarSystem\":\"Fixture Appended\"}\n")
	if e := nextEvent(t, events); e.Event.SystemName != "Fixture Appended" || e.Phase != Live {
		t.Fatalf("append to a later-discovered journal not live: %+v", e)
	}
}

// A newer journal created after startup is the game's rollover: live from
// its first byte, whatever its event timestamps say.
func TestReaderRolloverIsLiveRegardlessOfTimestamps(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(journalPath(dir), []byte("{\"event\":\"Fileheader\",\"timestamp\":\"2099-01-01T00:00:00Z\"}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r, events, _, _ := startReader(t, dir)
	if nextEvent(t, events).Phase != Replay {
		t.Fatal("startup file reported live despite a future timestamp")
	}
	waitReader(t, func() bool { return !r.Stats().ImportInProgress })
	next := filepath.Join(dir, "Journal.20260101.02.log")
	if err := os.WriteFile(next, []byte("{\"event\":\"Fileheader\",\"timestamp\":\"2000-01-01T00:00:00Z\"}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if e := nextEvent(t, events); e.Phase != Live {
		t.Fatalf("rollover with an old game timestamp replayed: %+v", e)
	}
}

// A line partly written before startup and completed afterwards is live.
// The completed bytes before startup replay.
func TestReaderPartialLineSpanningStartup(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(journalPath(dir), []byte("{\"event\":\"Fileheader\"}\n{\"event\":\"Location\",\"StarSystem\":\"Fix"), 0600); err != nil {
		t.Fatal(err)
	}
	_, events, _, _ := startReader(t, dir)
	if e := nextEvent(t, events); e.Event.Type != "Fileheader" || e.Phase != Replay {
		t.Fatalf("complete startup record: %+v", e)
	}
	appendJournal(t, journalPath(dir), "ture Spanning\"}\n")
	if e := nextEvent(t, events); e.Event.SystemName != "Fixture Spanning" || e.Phase != Live {
		t.Fatalf("record completed after startup: %+v", e)
	}
}

// A replaced journal (same name, new file) replays its existing content;
// appended records are live.
func TestReaderReplacedJournalReplaysExistingContent(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(journalPath(dir), []byte("{\"event\":\"Fileheader\"}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r, events, _, _ := startReader(t, dir)
	nextEvent(t, events)
	waitReader(t, func() bool { return !r.Stats().ImportInProgress })
	replacement := filepath.Join(dir, "replacement.tmp")
	if err := os.WriteFile(replacement, []byte("{\"event\":\"Location\",\"StarSystem\":\"Fixture Replaced Content\"}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(journalPath(dir)); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, journalPath(dir)); err != nil {
		t.Fatal(err)
	}
	if e := nextEvent(t, events); e.Event.SystemName != "Fixture Replaced Content" || e.Phase != Replay {
		t.Fatalf("replaced content became live: %+v", e)
	}
	appendJournal(t, journalPath(dir), "{\"event\":\"Location\",\"StarSystem\":\"Fixture After Replace\"}\n")
	if e := nextEvent(t, events); e.Event.SystemName != "Fixture After Replace" || e.Phase != Live {
		t.Fatalf("append after replacement: %+v", e)
	}
}
