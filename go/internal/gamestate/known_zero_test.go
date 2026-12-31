package gamestate

import (
	"bytes"
	"context"
	"encoding/gob"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/memento"
)

// surveyJSON is the whole survey of the recorded system as the reducer holds
// it, so any value that turns unknown shows as a difference.
func surveyJSON(t *testing.T, s *Service) string {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	view := s.views.exploration.View(s.displayFIDLocked(), "9007199254749001")
	raw, err := json.Marshal(view.Bodies)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// What is known to be false or zero stays known over a restart, and over the
// one-time rebuild of a profile whose derived state an earlier build wrote:
// no biology on a body, not terraformable, nobody had set foot there.
func TestKnownZeroSurvivesRestartAndUpgrade(t *testing.T) {
	raw, err := os.ReadFile("../../../tests/testdata/bio-signals/mining-only.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	dir, profile := t.TempDir(), t.TempDir()
	if err = os.WriteFile(filepath.Join(dir, "Journal.2026-12-11T173027.01.log"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	events := uint64(bytes.Count(raw, []byte("\n")))
	s, stop := durableService(t, profile, dir)
	waitState(t, s, func(v Summary) bool { return !v.ImportInProgress && uint64(v.EventsRead) == events })
	before := surveyJSON(t, s)
	var bodies []struct {
		BodyID               string
		BioSignals           *int
		Terraformable        *bool
		PreviouslyFootfalled *bool
	}
	if err = json.Unmarshal([]byte(before), &bodies); err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, b := range bodies {
		if b.BodyID == "7" || b.BodyID == "11" {
			checked++
			if b.BioSignals == nil || *b.BioSignals != 0 || b.Terraformable == nil || *b.Terraformable {
				t.Fatalf("fixture body %+v", b)
			}
		}
	}
	if checked != 2 {
		t.Fatalf("%d of the two recorded bodies: %s", checked, before)
	}
	stop()

	s, stop = durableService(t, profile, dir)
	waitState(t, s, func(v Summary) bool { return !v.ImportInProgress && uint64(v.EventsRead) == events })
	if after := surveyJSON(t, s); after != before {
		t.Fatalf("the restart changed the survey:\n%s\n%s", before, after)
	}

	// An earlier build stored the same state without its zeros.
	store, _ := s.History()
	cached, err := store.Cache()
	if err != nil {
		t.Fatal(err)
	}
	var c reducerCache
	if err = memento.Decode(cached, &c); err != nil {
		t.Fatal(err)
	}
	c.Format = "earlier-build"
	var old bytes.Buffer
	if err = gob.NewEncoder(&old).Encode(c); err != nil {
		t.Fatal(err)
	}
	if err = store.SaveCache(context.Background(), old.Bytes()); err != nil {
		t.Fatal(err)
	}
	stop()
	s, stop = durableService(t, profile, dir)
	defer stop()
	deadline := time.Now().Add(5 * time.Second)
	for surveyJSON(t, s) != before {
		if time.Now().After(deadline) {
			t.Fatalf("not rebuilt from history:\n%s\n%s", before, surveyJSON(t, s))
		}
		time.Sleep(10 * time.Millisecond)
	}
	store, _ = s.History()
	if n := store.Stats().Events; uint64(n) != events {
		t.Fatalf("%d journal events, want %d", n, events)
	}
}
