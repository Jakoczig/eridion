package gamestate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

type phaseLog struct {
	mu   sync.Mutex
	seen map[string]journal.Phase
}

func (p *phaseLog) get(system string) (journal.Phase, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	v, ok := p.seen[system]
	return v, ok
}

// phaseService runs the durable pipeline and records the phase each event
// reaches the provider hook with (the publication eligibility input).
func phaseService(t *testing.T, profile, dir string) (*Service, *phaseLog, func()) {
	t.Helper()
	log := &phaseLog{seen: map[string]journal.Phase{}}
	s, err := NewService(Options{StorageDir: profile, Directory: dir, EnableParity: true, Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond,
		ProviderEvent: func(e journal.Event, p journal.Phase) {
			if e.SystemName != "" {
				log.mu.Lock()
				log.seen[e.SystemName] = p
				log.mu.Unlock()
			}
		}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	return s, log, func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("service did not stop")
		}
	}
}

func waitPhase(t *testing.T, log *phaseLog, system string) journal.Phase {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if p, ok := log.get(system); ok {
			return p
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s never reached the provider hook", system)
	return ""
}

// writeWhole makes a journal file appear with its complete initial
// contents (written beside it, then renamed): os.WriteFile can be read
// half-written, so a line of the initial contents was sometimes seen as a
// live append (rollover cases failed intermittently on CI, 13 and 15
// December). Discovery ignores the .tmp name.
func writeWhole(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path+".tmp", []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		t.Fatal(err)
	}
}

func appendTo(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err = f.WriteString(text + "\n"); err != nil {
		t.Fatal(err)
	}
}

func jump(system string, at time.Time) string {
	return fmt.Sprintf(`{"event":"FSDJump","timestamp":%q,"StarSystem":%q,"SystemAddress":%d,"StarPos":[0,0,0]}`, at.UTC().Format(time.RFC3339), system, 7000+len(system))
}

// G4G re-audit H-03 and final verification B4, as seen by the provider hook
// (publication phase): startup history and restart catch-up replay; records
// appended to an established source are live with the game clock 30 s
// behind or ahead; an older-named journal discovered later is history; a
// rollover's initial contents replay and its later appends are live.
func TestJournalPhaseUsesFileEvidence(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	path := filepath.Join(dir, "Journal.2026-12-01T100000.01.log")
	if err := os.WriteFile(path, []byte(`{"event":"LoadGame","timestamp":"2026-12-01T10:00:00Z","FID":"SYNTHETIC-A","Commander":"Fixture"}`+"\n"+jump("Phase Startup", time.Now().Add(time.Hour))+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	s, log, stop := phaseService(t, profile, dir)
	waitState(t, s, func(v Summary) bool { return !v.ImportInProgress && v.SourceState == "live" })
	if p := waitPhase(t, log, "Phase Startup"); p != journal.Replay {
		t.Fatalf("startup history with a future timestamp was live: %s", p)
	}
	appendTo(t, path, jump("Phase Behind", time.Now().Add(-30*time.Second)))
	if p := waitPhase(t, log, "Phase Behind"); p != journal.Live {
		t.Fatalf("appended record with the game clock behind replayed: %s", p)
	}
	appendTo(t, path, jump("Phase Ahead", time.Now().Add(30*time.Second)))
	if p := waitPhase(t, log, "Phase Ahead"); p != journal.Live {
		t.Fatalf("appended record with the game clock ahead replayed: %s", p)
	}
	rollover := filepath.Join(dir, "Journal.2026-12-01T120000.01.log")
	// The game starts the new journal after the previous events (game time).
	next := time.Now().Add(31 * time.Second).UTC().Format(time.RFC3339)
	writeWhole(t, rollover, `{"event":"Fileheader","timestamp":"`+next+`","part":1}`+"\n"+`{"event":"LoadGame","timestamp":"`+next+`","FID":"SYNTHETIC-A","Commander":"Fixture"}`+"\n"+jump("Phase Rollover", time.Now().Add(32*time.Second))+"\n")
	// Final verification B4: a new file's initial contents never publish,
	// even for a genuine rollover. Gameplay keeps them live (reader tests).
	if p := waitPhase(t, log, "Phase Rollover"); p != journal.Replay {
		t.Fatalf("rollover initial contents reached publication as %s", p)
	}
	appendTo(t, rollover, jump("Phase Rollover Append", time.Now().Add(33*time.Second)))
	if p := waitPhase(t, log, "Phase Rollover Append"); p != journal.Live {
		t.Fatalf("append to the established rollover journal: %s", p)
	}
	copied := filepath.Join(dir, "Journal.2026-11-01T100000.01.log")
	writeWhole(t, copied, `{"event":"LoadGame","timestamp":"2026-11-01T10:00:00Z","FID":"SYNTHETIC-A","Commander":"Fixture"}`+"\n"+jump("Phase Copied", time.Now())+"\n")
	read := s.Snapshot().EventsRead
	waitState(t, s, func(v Summary) bool { return v.EventsRead >= read+2 && !v.ImportInProgress })
	time.Sleep(100 * time.Millisecond)
	if p, ok := log.get("Phase Copied"); ok && p != journal.Replay {
		t.Fatalf("an older journal copied in after startup became live: %s", p)
	}
	stop()

	// Companion restart: records written while it was closed replay, and
	// nothing seen before is delivered again.
	appendTo(t, rollover, jump("Phase While Closed", time.Now().Add(34*time.Second)))
	s2, log2, stop2 := phaseService(t, profile, dir)
	defer stop2()
	waitState(t, s2, func(v Summary) bool { return !v.ImportInProgress && v.SourceState == "live" })
	if p := waitPhase(t, log2, "Phase While Closed"); p != journal.Replay {
		t.Fatalf("catch-up after restart was live: %s", p)
	}
	time.Sleep(100 * time.Millisecond)
	for _, old := range []string{"Phase Startup", "Phase Behind", "Phase Ahead", "Phase Copied", "Phase Rollover", "Phase Rollover Append"} {
		if p, ok := log2.get(old); ok {
			t.Fatalf("restart delivered %s again (%s)", old, p)
		}
	}
}
