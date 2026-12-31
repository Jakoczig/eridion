package gamestate

import (
	"math"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/paritystate"
	"github.com/Jakoczig/eridion/go/internal/sidecar"
)

// statusTelemetry separates, for native game input (12 December):
//   - the last accepted Status, which the parity view keeps for display;
//   - whether the newest read was a write in progress (uncertain): input
//     waits for a completed read, confirmation tolerates it;
//   - the order of accepted Status observations on this host (seq), which
//     confirms an action without comparing the game's clock with the PC's.
type statusTelemetry struct {
	seq       uint64
	uncertain bool
	skew      int // last logged game-minus-PC difference, whole seconds
	// 21 December (clean installation): the last accepted Status's write time, its timestamp,
	// and whether it was stale (left by a game that no longer writes).
	written, stamped time.Time
	stale            bool
	staleLogged      time.Time
}

// staleStatusAfter: a Status written longer ago than this was left by a
// game that is not running (it rewrites the file at least every few
// seconds while running); its timestamp says nothing about the clocks.
const staleStatusAfter = 2 * time.Minute

// StatusClock describes the last accepted Status for the diagnostics:
// when this PC wrote it, the game-minus-PC clock difference at that write
// (whole seconds), and whether the file is stale.
type StatusClock struct {
	Written time.Time
	SkewSec int
	Stale   bool
	Known   bool
}

func (s *Service) StatusClock() StatusClock {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.telemetry
	if t.stamped.IsZero() {
		return StatusClock{}
	}
	stale := t.stale || (!t.written.IsZero() && time.Since(t.written) > staleStatusAfter)
	return StatusClock{Written: t.written, SkewSec: t.skew, Stale: stale, Known: true}
}

// noteStatusLocked records one Status read. accepted reports that it became
// the current Status.
func (s *Service) noteStatusLocked(c sidecar.Change, accepted bool) {
	switch {
	case accepted:
		s.telemetry.seq++
		s.telemetry.uncertain = false
		// The game stamps Status with its own clock. A difference from this
		// PC's clock is recorded, and never used to judge freshness. It is
		// measured against the file's write time: a Status left by a closed
		// game is stale, not evidence of a clock difference (the 21 December
		// clean-installation log reported -436284 s for a five-day-old file).
		if !c.Timestamp.IsZero() {
			now := time.Now()
			written := c.Written
			if written.IsZero() || written.After(now) {
				written = now
			}
			s.telemetry.written, s.telemetry.stamped = written, c.Timestamp
			s.telemetry.stale = now.Sub(written) > staleStatusAfter
			if s.telemetry.stale {
				if !written.Equal(s.telemetry.staleLogged) {
					s.telemetry.staleLogged = written
					diaglog.Info("game.status", "Status.json is stale: the game last wrote it earlier and is probably not running", "ageSeconds", int(math.Round(now.Sub(written).Seconds())))
				}
				break
			}
			skew := int(math.Round(c.Timestamp.Sub(written).Seconds()))
			if (skew > 2 || skew < -2) && skew != s.telemetry.skew {
				diaglog.Info("game.status", "The game's clock differs from this PC's clock", "seconds", skew)
			}
			s.telemetry.skew = skew
		}
	case paritystate.TransientRead(c):
		s.telemetry.uncertain = true
	default:
		s.telemetry.uncertain = false
	}
}
