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
}

// noteStatusLocked records one Status read. accepted reports that it became
// the current Status.
func (s *Service) noteStatusLocked(c sidecar.Change, accepted bool) {
	switch {
	case accepted:
		s.telemetry.seq++
		s.telemetry.uncertain = false
		// The game stamps Status with its own clock. A difference from this
		// PC's clock is recorded, and never used to judge freshness.
		if !c.Timestamp.IsZero() {
			skew := int(math.Round(c.Timestamp.Sub(time.Now()).Seconds()))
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
