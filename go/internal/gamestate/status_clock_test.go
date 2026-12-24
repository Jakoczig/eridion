package gamestate

import (
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/sidecar"
)

// 23 December (physical log): "The game's clock differs from this PC's
// clock seconds -436284" came from a Status.json left by a game closed five
// days earlier. A stale file is reported as stale; a difference is measured
// against the file's write time on this PC's clock.
func TestStaleStatusIsNotAClockDifference(t *testing.T) {
	if err := diaglog.Init(t.TempDir(), false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(diaglog.Close)
	messages := func() string {
		var b strings.Builder
		for _, r := range diaglog.Recent(50) {
			if r.Event == "game.status" {
				b.WriteString(r.Message + "\n")
			}
		}
		return b.String()
	}
	s := &Service{}
	now := time.Now()
	old := now.Add(-436284 * time.Second)
	s.noteStatusLocked(sidecar.Change{Kind: "Status", Valid: true, Timestamp: old, Written: old.Add(time.Second)}, true)
	if got := messages(); strings.Contains(got, "clock differs") || !strings.Contains(got, "Status.json is stale") {
		t.Fatalf("stale file: %q", got)
	}
	if c := s.StatusClock(); !c.Known || !c.Stale || c.SkewSec != 0 {
		t.Fatalf("stale clock: %+v", c)
	}
	// The game running with its clock 30 s ahead: a real difference.
	s.noteStatusLocked(sidecar.Change{Kind: "Status", Valid: true, Timestamp: now.Add(30 * time.Second), Written: now}, true)
	if got := messages(); !strings.Contains(got, "clock differs") {
		t.Fatalf("clock difference not reported: %q", got)
	}
	if c := s.StatusClock(); c.Stale || c.SkewSec != 30 {
		t.Fatalf("running clock: %+v", c)
	}
	// In step: nothing more to report.
	before := strings.Count(messages(), "\n")
	s.noteStatusLocked(sidecar.Change{Kind: "Status", Valid: true, Timestamp: now.Add(time.Second), Written: now.Add(time.Second)}, true)
	if strings.Count(messages(), "\n") != before {
		t.Fatalf("in-step clock logged: %q", messages())
	}
}
