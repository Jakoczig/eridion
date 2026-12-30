package gamestate

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
)

// statusGame stands in for Elite Dangerous behind the real Status ingestion
// path: each key it receives flips the ship lights and rewrites Status.json
// on disk, stamped with the game's own clock (skew from the PC clock), the
// way the configured write pattern says.
type statusGame struct {
	mu     sync.Mutex
	t      *testing.T
	dir    string
	skew   time.Duration
	write  string // "atomic", "empty-first", "partial-first", "older-after"
	flags  uint32
	taps   int
	silent bool
	// writing is held for all writes of one key: the late older copy of one
	// press must not land on the newer record of the next one, which the
	// reader could then never see (CI under the race detector, 30 December).
	writing sync.Mutex
	// writers are waited for before the game's folder is removed.
	writers sync.WaitGroup
	// seen reports whether the host has taken in the given lights state
	// (set once the service runs; nil before).
	seen func(on bool) bool
}

const lightsBit = 1 << 8

func (g *statusGame) Foreground() gamecontrol.Window {
	return gamecontrol.Window{Handle: 1, Process: 1}
}

func (g *statusGame) status(at time.Time) []byte { return statusRecord(at, g.flags) }

func statusRecord(at time.Time, flags uint32) []byte {
	raw, _ := json.Marshal(map[string]any{"timestamp": at.UTC().Format("2006-01-02T15:04:05Z"), "event": "Status", "Flags": flags, "Flags2": 0, "Pips": []int{4, 4, 4}, "FireGroup": 0, "GuiFocus": 0, "Fuel": map[string]float64{"FuelMain": 30, "FuelReservoir": 0.5}, "Cargo": 0})
	return raw
}

func (g *statusGame) put(raw []byte) {
	if err := os.WriteFile(filepath.Join(g.dir, "Status.json"), raw, 0o600); err != nil {
		g.t.Error(err)
	}
}

func (g *statusGame) Tap(_ gamecontrol.Window, _ uint16) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.taps++
	if g.silent {
		return nil
	}
	g.flags ^= lightsBit
	now := time.Now().Add(g.skew)
	full := g.status(now)
	// Captured under the lock: the writer goroutine must not read g.flags
	// while the next Tap changes it.
	older := statusRecord(now.Add(-time.Hour), g.flags^lightsBit)
	on, seen := g.flags&lightsBit != 0, g.seen
	// The game writes in its own time; the host keeps going meanwhile.
	g.writers.Go(func() {
		g.writing.Lock()
		defer g.writing.Unlock()
		switch g.write {
		case "empty-first":
			g.put(nil)
			time.Sleep(40 * time.Millisecond)
		case "partial-first":
			g.put(full[:len(full)/2])
			time.Sleep(40 * time.Millisecond)
		}
		g.put(full)
		if g.write == "older-after" {
			// A late copy of an older record (another writer or a sync
			// tool) after the newer one: it must change nothing.
			// 13 December: written once the host has taken in the newer
			// record (at most 2 s), not after a fixed 40 ms. Under load the
			// older copy could replace the newer one before the reader
			// (25 ms debounce) opened the file, so the change was never
			// observable and the cycle failed as "unconfirmed" (about one
			// run in eight locally, also at 6a45bed, and twice on CI). The
			// assertions are unchanged.
			for deadline := time.Now().Add(2 * time.Second); seen != nil && !seen(on) && time.Now().Before(deadline); {
				time.Sleep(5 * time.Millisecond)
			}
			g.put(older)
		}
	})
	return nil
}

// liveStatusService starts the real journal and Status ingestion with a live
// session on a ship in normal space.
func liveStatusService(t *testing.T, game *statusGame) (*Service, func()) {
	t.Helper()
	dir, profile := t.TempDir(), t.TempDir()
	game.dir = dir
	game.flags = 1<<24 | 1<<3 // in main ship, shields up
	stamp := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }
	for _, line := range []string{
		`{"timestamp":"` + stamp(-time.Minute) + `","event":"Fileheader","part":1,"gameversion":"4.5.0.0"}`,
		`{"timestamp":"` + stamp(-time.Minute) + `","event":"LoadGame","FID":"SYNTHETIC-A","Commander":"Fixture","Ship":"explorer_nx","ShipID":8}`,
		`{"timestamp":"` + stamp(-time.Minute) + `","event":"Loadout","Ship":"explorer_nx","ShipID":8,"Modules":[]}`,
		`{"timestamp":"` + stamp(-time.Minute) + `","event":"Location","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`,
	} {
		appendEvent(t, dir, line)
	}
	game.put(game.status(time.Now().Add(game.skew - 30*time.Second)))
	s, stop := durableService(t, profile, dir)
	waitState(t, s, func(v Summary) bool { return !v.ImportInProgress })
	// The game writes again: the session is live.
	appendEvent(t, dir, `{"timestamp":"`+stamp(game.skew)+`","event":"Music","MusicTrack":"NoTrack"}`)
	game.mu.Lock()
	game.put(game.status(time.Now().Add(game.skew)))
	game.mu.Unlock()
	deadline := time.Now().Add(5 * time.Second)
	for v := s.GameActionSnapshot(); !v.Ready; v = s.GameActionSnapshot() {
		if time.Now().After(deadline) {
			t.Fatalf("the game never became ready: %+v", v)
		}
		time.Sleep(5 * time.Millisecond)
	}
	return s, func() { game.writers.Wait(); stop() }
}

func controls(s *Service, game *statusGame) *gamecontrol.Service {
	c := gamecontrol.New(game, nil, s.GameActionSnapshot, gamecontrol.Config{Enabled: true}, gamecontrol.Bindings{Lights: "Key_K"}, func(gamecontrol.Config) error { return nil })
	return c
}

func press(t *testing.T, c *gamecontrol.Service, id string) gamecontrol.Operation {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second) // an ignored key takes the 4 s confirmation window
	view := c.View()
	for !view.CanToggleLights || view.Ticket == "" {
		if time.Now().After(deadline) {
			t.Fatalf("%s: lights unavailable: %q", id, view.Unavailable[gamecontrol.Lights])
		}
		time.Sleep(10 * time.Millisecond)
		view = c.View()
	}
	if _, err := c.Start(context.Background(), gamecontrol.Request{ID: id, Action: gamecontrol.Lights, Ticket: view.Ticket, Acknowledge: true}, func() bool { return true }, nil); err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	for {
		view = c.View()
		if op := view.Operation; op != nil && op.ID == id && op.State != "waiting_focus" && op.State != "checking" && !view.Busy {
			return *op
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never finished: %+v", id, view.Operation)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Physical finding of 12 December: the lights worked a few times, then every
// control showed "Waiting for the game's ship status" for 11 to 15 seconds
// after each key. The game's clock ran ahead of the PC's, and a fresh Status
// "from the future" was refused. Twenty consecutive on/off cycles, through
// the real Status file, with the game's clock ahead, behind and in step,
// and with writes caught in progress or followed by an older record.
func TestNativeControlsThroughStatusIngestion(t *testing.T) {
	// Every write pattern with the game's clock ahead (the physical case);
	// in step and behind with plain and interrupted writes.
	for skew, writes := range map[time.Duration][]string{
		13 * time.Second:  {"atomic", "empty-first", "partial-first", "older-after"},
		0:                 {"atomic", "empty-first"},
		-13 * time.Second: {"atomic", "partial-first"},
	} {
		for _, write := range writes {
			t.Run(fmt.Sprintf("clock %+ds, %s", int(skew.Seconds()), write), func(t *testing.T) {
				game := &statusGame{t: t, skew: skew, write: write}
				s, stop := liveStatusService(t, game)
				defer stop()
				game.mu.Lock()
				game.seen = func(on bool) bool { return s.GameActionSnapshot().LightsOn == on }
				game.mu.Unlock()
				c := controls(s, game)
				for i := range 20 {
					if op := press(t, c, fmt.Sprintf("cycle-%02d-%s", i, write)); op.State != "confirmed" {
						t.Fatalf("cycle %d: %s: %s", i+1, op.State, op.Detail)
					}
					game.mu.Lock()
					on := game.flags&lightsBit != 0
					game.mu.Unlock()
					if v := s.GameActionSnapshot(); v.LightsOn != on {
						// The completed write may still be on its way.
						deadline := time.Now().Add(time.Second)
						for v.LightsOn != on && time.Now().Before(deadline) {
							time.Sleep(5 * time.Millisecond)
							v = s.GameActionSnapshot()
						}
						if v.LightsOn != on {
							t.Fatalf("cycle %d: the switch shows %v, the game %v", i+1, v.LightsOn, on)
						}
					}
				}
				if game.taps != 20 {
					t.Fatalf("%d keys for 20 clicks", game.taps)
				}
			})
		}
	}
}

// A ship parked for a long time keeps its controls, and a key the game
// ignores is reported once and never repeated.
func TestNativeControlsStationaryAndIgnoredKey(t *testing.T) {
	game := &statusGame{t: t, skew: 13 * time.Second, write: "atomic"}
	s, stop := liveStatusService(t, game)
	defer stop()
	c := controls(s, game)
	time.Sleep(2500 * time.Millisecond) // no Status write at all meanwhile
	if op := press(t, c, "after-a-quiet-while"); op.State != "confirmed" {
		t.Fatalf("%s: %s", op.State, op.Detail)
	}
	game.mu.Lock()
	game.silent = true
	game.mu.Unlock()
	if op := press(t, c, "ignored-key-once"); op.State != "unconfirmed" {
		t.Fatalf("an ignored key ended as %s: %s", op.State, op.Detail)
	}
	time.Sleep(300 * time.Millisecond)
	game.mu.Lock()
	taps := game.taps
	game.silent = false
	game.mu.Unlock()
	if taps != 2 {
		t.Fatalf("%d keys for 2 clicks", taps)
	}
	if op := press(t, c, "after-an-ignored-key"); op.State != "confirmed" {
		t.Fatalf("%s: %s", op.State, op.Detail)
	}
}
