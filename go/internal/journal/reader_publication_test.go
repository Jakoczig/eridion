package journal

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// memoryDurable is a minimal durable store: checkpoints per source identity
// and every committed record, as the production history store receives them.
type memoryDurable struct {
	mu      sync.Mutex
	saved   map[string]Checkpoint
	records []Record
}

func (d *memoryDurable) Resume(src Source) (Checkpoint, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if cp, ok := d.saved[src.ID]; ok {
		return cp, nil
	}
	return Checkpoint{Source: src}, nil
}

func (d *memoryDurable) CommitRecords(records []Record, cp Checkpoint) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.saved[cp.Source.ID] = cp
	d.records = append(d.records, records...)
	return nil
}

func (d *memoryDurable) find(system string) (Record, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, r := range d.records {
		if r.Event.SystemName == system {
			return r, true
		}
	}
	return Record{}, false
}

func runDurable(t *testing.T, dir string, d *memoryDurable) (*Reader, func()) {
	t.Helper()
	r, err := NewReader(dir, ReaderOptions{PollInterval: 5 * time.Millisecond, Durable: d})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx, func(Event, Phase) error { return nil }) }()
	waitReader(t, func() bool { return !r.Stats().ImportInProgress })
	return r, func() { cancel(); <-done }
}

func expectRecord(t *testing.T, d *memoryDurable, system string, phase Phase, publishable bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if r, ok := d.find(system); ok {
			if r.Phase != phase || r.Publishable != publishable {
				t.Fatalf("%s: phase=%s publishable=%v, want %s/%v", system, r.Phase, r.Publishable, phase, publishable)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s was never committed", system)
}

// writeWhole makes a journal appear with its complete initial contents
// (written beside it, then renamed). os.WriteFile creates an empty file
// first: a poll in between sees that, and what follows is then rightly an
// append (failed once on CI, 26 December). Discovery ignores the .tmp name.
func writeWhole(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path+".tmp", []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		t.Fatal(err)
	}
}

func location(system string) string {
	return `{"event":"Location","StarSystem":"` + system + `","timestamp":"2026-12-03T10:00:00Z"}` + "\n"
}

// Final verification B4: gameplay phase and publication eligibility are
// separate. Only whole records appended to a file after this run first
// observed it may publish; every file's initial contents never do.
func TestReaderPublicationWatermark(t *testing.T) {
	dir := t.TempDir()
	d := &memoryDurable{saved: map[string]Checkpoint{}}
	startup := filepath.Join(dir, "Journal.2026-12-03T100000.01.log")
	if err := os.WriteFile(startup, []byte("{\"event\":\"Fileheader\",\"part\":1}\n"+location("Startup Content")+`{"event":"Location","StarSystem":"Spanning`), 0600); err != nil {
		t.Fatal(err)
	}
	_, stop := runDurable(t, dir, d)
	expectRecord(t, d, "Startup Content", Replay, false)
	appendJournal(t, startup, " Startup\"}\n")
	expectRecord(t, d, "Spanning Startup", Live, false) // gameplay live, provenance spans the watermark
	appendJournal(t, startup, location("Verified Append"))
	expectRecord(t, d, "Verified Append", Live, true)

	// Genuine rollover and a restored journal with the newest name are the
	// same evidence: initial contents are live for gameplay, never published.
	rollover := filepath.Join(dir, "Journal.2026-12-03T110000.01.log")
	writeWhole(t, rollover, "{\"event\":\"Fileheader\",\"part\":1}\n"+location("Rollover Content"))
	expectRecord(t, d, "Rollover Content", Live, false)
	appendJournal(t, rollover, location("Rollover Append"))
	expectRecord(t, d, "Rollover Append", Live, true)

	restored := filepath.Join(dir, "Journal.2026-12-03T120000.01.log")
	tmp := filepath.Join(dir, "restore.tmp")
	if err := os.WriteFile(tmp, []byte("{\"event\":\"Fileheader\",\"part\":1}\n"+location("Restored Newest")), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, restored); err != nil {
		t.Fatal(err)
	}
	expectRecord(t, d, "Restored Newest", Live, false)

	copied := filepath.Join(dir, "Journal.2026-12-01T100000.01.log")
	writeWhole(t, copied, "{\"event\":\"Fileheader\",\"part\":1}\n"+location("Copied Older"))
	expectRecord(t, d, "Copied Older", Replay, false)
	stop()

	// Restart: records written while closed catch up as history.
	appendJournal(t, restored, location("Written While Closed"))
	_, stop = runDurable(t, dir, d)
	defer stop()
	expectRecord(t, d, "Written While Closed", Replay, false)
	appendJournal(t, restored, location("After Restart Append"))
	expectRecord(t, d, "After Restart Append", Live, true)
}

// Truncated or replaced files in the plain reader replay their content; the
// durable reader refuses them outright (journal source changed).
func TestReaderPublicationNeverForReplacedFiles(t *testing.T) {
	dir := t.TempDir()
	d := &memoryDurable{saved: map[string]Checkpoint{}}
	path := filepath.Join(dir, "Journal.2026-12-03T100000.01.log")
	if err := os.WriteFile(path, []byte("{\"event\":\"Fileheader\",\"part\":1}\n"+location("Original Content")), 0600); err != nil {
		t.Fatal(err)
	}
	r, stop := runDurable(t, dir, d)
	defer stop()
	expectRecord(t, d, "Original Content", Replay, false)
	if err := os.WriteFile(path, []byte(location("Replacement Content")), 0600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if rec, ok := d.find("Replacement Content"); ok && rec.Publishable {
		t.Fatal("replaced content became publishable")
	}
	_ = r
}
