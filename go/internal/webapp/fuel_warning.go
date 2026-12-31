package webapp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/fsdrange"
	"github.com/Jakoczig/eridion/go/internal/navstate"
	"github.com/Jakoczig/eridion/go/internal/paritystate"
)

// Insufficient fuel for a full jump (16 December). The host decides, from
// live evidence only, whether the main tank holds less fuel than the frame
// shift drive's normal maximum fuel per jump; if it does, the current jump
// range is shorter than the range with sufficient fuel. Both ranges come from
// the same calculation as the current jump range (rangeEvidence and
// fsdrange.Current): the current cargo, the game-reported unladen mass, the
// fitted drive with its engineering and a working Guardian booster. Neutron
// and synthesis supercharges are never included. The condition is not a
// percentage of the tank capacity and not a comparison with the reported
// maximum jump range. While Ship Status shows a range with an active charge,
// WithoutCharge says that these two are without it (1.0.2).
//
// The evaluation runs on the host, independently of any page, so that every
// display (also one that connects later) sees the same state. It is advisory
// only. Missing, stale or replayed telemetry is never read as zero fuel: the
// warning is then unavailable, as it is outside the main ship (SRV, fighter,
// on foot, taxi or multicrew) and without a running game session.

// fuelWarningView is what a display receives. Episode identifies one
// occurrence of the condition: it changes when the condition starts again
// after a refuel, or after a ship, commander or session change, so that a
// display's dismissal applies to one occurrence only.
type fuelWarningView struct {
	State          string   `json:"state"` // active, clear or unavailable
	Episode        string   `json:"episode,omitempty"`
	CurrentRangeLY *float64 `json:"currentRangeLY,omitempty"`
	FullRangeLY    *float64 `json:"fullRangeLY,omitempty"`
	MainFuelT      *float64 `json:"mainFuelT,omitempty"`
	RequiredFuelT  *float64 `json:"requiredFuelT,omitempty"`
	WithoutCharge  bool     `json:"withoutCharge,omitempty"`
	// Reserve: the main tank's fuel reserve warnings (17 December), present
	// while at least one of them is active.
	Reserve *fuelReserveView `json:"reserve,omitempty"`
}

// fuelReserveView: main tank fuel as a share of the fitted main tank's
// capacity (never the reservoir), with one occurrence per warning.
type fuelReserveView struct {
	Percent   float64 `json:"percent"`
	MainFuelT float64 `json:"mainFuelT"`
	CapacityT float64 `json:"capacityT"`
	// LowEpisode is set while the main tank is at or below 25 %,
	// CriticalEpisode while it is at or below 10 %.
	LowEpisode      string `json:"lowEpisode,omitempty"`
	CriticalEpisode string `json:"criticalEpisode,omitempty"`
}

func (v fuelWarningView) equal(o fuelWarningView) bool {
	same := func(a, b *float64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	sameReserve := (v.Reserve == nil) == (o.Reserve == nil) && (v.Reserve == nil || *v.Reserve == *o.Reserve)
	return v.State == o.State && v.Episode == o.Episode && same(v.CurrentRangeLY, o.CurrentRangeLY) &&
		same(v.FullRangeLY, o.FullRangeLY) && same(v.MainFuelT, o.MainFuelT) && same(v.RequiredFuelT, o.RequiredFuelT) &&
		v.WithoutCharge == o.WithoutCharge && sameReserve
}

// Fuel reserve thresholds (percent of the main tank). A warning starts at
// or below its threshold and ends only two points above it, so small
// telemetry fluctuations around a threshold do not repeat it.
const (
	reserveLow, reserveCritical = 25.0, 10.0
	reserveHysteresis           = 2.0
)

// reserveReading is the verified main tank fuel and the fitted main tank
// capacity of the current ship, or why they are unknown.
type reserveReading struct {
	valid          bool
	fuel, capacity float64
}

// evaluateReserve needs only live main-ship fuel and the current ship's
// fitted capacity; it does not depend on the jump range calculation.
// Missing values are unknown, never zero; a capacity the reading exceeds
// belongs to another ship and is not used.
func evaluateReserve(v paritystate.View) reserveReading {
	status := v.Status
	if status.State != "known" || status.Flags == nil || !status.Flags.InMainShip || status.Flags.InSRV || status.Flags.InFighter {
		return reserveReading{}
	}
	if f2 := status.Flags2; f2 != nil && (f2.OnFoot || f2.InTaxi || f2.InMulticrew || f2.PhysicalMulticrew || f2.TelepresenceMulticrew) {
		return reserveReading{}
	}
	if v.Ship.Controlled != "" && v.Ship.Controlled != "ship" {
		return reserveReading{}
	}
	fuel, capacity := status.FuelMainT, v.Ship.FuelCapacityT
	if fuel == nil || capacity == nil || !(*capacity > 0) || *fuel < 0 || *fuel > *capacity+0.5 || math.IsNaN(*fuel) || math.IsInf(*capacity, 0) {
		return reserveReading{}
	}
	return reserveReading{valid: true, fuel: *fuel, capacity: *capacity}
}

// fuelReading is one evaluation of verified evidence.
type fuelReading struct {
	limited                  bool
	current, full            float64
	mainFuel, requiredForJmp float64
	charged                  bool // Ship Status shows the range with a charge
}

// evaluateFuel reads the condition from the live parity view, or gives the
// reason it is unknown.
func evaluateFuel(v paritystate.View) (fuelReading, string) {
	status := v.Status
	if status.State == "known" && status.Flags != nil && (status.Flags.InSRV || status.Flags.InFighter) {
		return fuelReading{}, "Only while you fly your ship"
	}
	if f2 := status.Flags2; f2 != nil && (f2.OnFoot || f2.InTaxi || f2.InMulticrew || f2.PhysicalMulticrew || f2.TelepresenceMulticrew) {
		return fuelReading{}, "Only while you fly your ship"
	}
	in, _, note := rangeEvidence(v)
	if note != "" {
		return fuelReading{}, note
	}
	now, err := fsdrange.Current(in)
	if err != nil {
		return fuelReading{}, strings.ToUpper(err.Error()[:1]) + err.Error()[1:]
	}
	out := fuelReading{limited: now.FuelLimited, current: now.RangeLY, mainFuel: in.MainFuel, requiredForJmp: now.MaxFuelPerJump}
	// The range with sufficient fuel: the same ship and cargo with exactly
	// the drive's maximum fuel per jump in the main tank.
	full := in
	full.MainFuel = math.Max(in.MainFuel, now.MaxFuelPerJump)
	enough, err := fsdrange.Current(full)
	if err != nil || !(enough.RangeLY > 0) {
		return fuelReading{}, "The range with sufficient fuel is unknown"
	}
	out.full = enough.RangeLY
	return out, ""
}

// fuelWatch keeps the host's single fuel-warning state.
type fuelWatch struct {
	mu      sync.Mutex
	nonce   string
	key     string // commander and game session (which includes the ship)
	active  bool
	seq     uint64
	view    fuelWarningView
	changed chan struct{}
	// The reserve warnings' occurrences (17 December).
	lowActive, criticalActive bool
	lowSeq, criticalSeq       uint64
}

func newFuelWatch() *fuelWatch {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return &fuelWatch{nonce: hex.EncodeToString(b), view: fuelWarningView{State: "unavailable"}, changed: make(chan struct{})}
}

// current returns the state and a channel closed at its next change.
func (w *fuelWatch) current() (fuelWarningView, <-chan struct{}) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.view, w.changed
}

// observe applies one evaluation. key is "" without a running session; the
// episode then survives (a brief telemetry loss does not re-arm it) but the
// warning is unavailable. A different key resets it.
func (w *fuelWatch) observe(key string, r fuelReading, note string, reserve ...reserveReading) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if key != "" && key != w.key {
		if w.key != "" {
			diaglog.Info("fuel.warning", "Fuel warning reset", "reason", "ship, commander or session changed")
		}
		w.key, w.active = key, false
		w.lowActive, w.criticalActive = false, false
	}
	next := fuelWarningView{State: "unavailable"}
	switch {
	case key == "" || note != "":
	case r.limited:
		if !w.active {
			w.active = true
			w.seq++
			diaglog.Info("fuel.warning", "Fuel-limited jump range", "episode", w.seq)
		}
		round := func(v float64) *float64 { x := math.Round(v*100) / 100; return &x }
		next = fuelWarningView{State: "active", Episode: w.nonce + "-" + strconv.FormatUint(w.seq, 10),
			CurrentRangeLY: round(r.current), FullRangeLY: round(r.full), MainFuelT: round(r.mainFuel), RequiredFuelT: round(r.requiredForJmp), WithoutCharge: r.charged}
	default:
		if w.active {
			diaglog.Info("fuel.warning", "Fuel sufficient for a full jump", "episode", w.seq)
		}
		w.active = false
		next = fuelWarningView{State: "clear"}
	}
	if key != "" && len(reserve) > 0 && reserve[0].valid {
		next.Reserve = w.reserveLocked(reserve[0])
	}
	if next.equal(w.view) {
		return false
	}
	w.view = next
	close(w.changed)
	w.changed = make(chan struct{})
	return true
}

// reserveLocked updates the reserve warnings' occurrences from a valid
// reading; nil when neither is active. Without a valid reading the
// occurrences survive (as the jump warning's do) but nothing is shown.
func (w *fuelWatch) reserveLocked(r reserveReading) *fuelReserveView {
	percent := r.fuel / r.capacity * 100
	step := func(active *bool, seq *uint64, threshold float64, name string) string {
		switch {
		case !*active && percent <= threshold:
			*active = true
			*seq++
			diaglog.Info("fuel.warning", "Fuel reserve at or below "+strconv.FormatFloat(threshold, 'f', 0, 64)+" %", "level", name, "episode", *seq)
		case *active && percent >= threshold+reserveHysteresis:
			*active = false
			diaglog.Info("fuel.warning", "Fuel reserve above "+strconv.FormatFloat(threshold, 'f', 0, 64)+" %", "level", name)
		}
		if !*active {
			return ""
		}
		return w.nonce + "-" + name + "-" + strconv.FormatUint(*seq, 10)
	}
	low := step(&w.lowActive, &w.lowSeq, reserveLow, "low")
	critical := step(&w.criticalActive, &w.criticalSeq, reserveCritical, "critical")
	if low == "" && critical == "" {
		return nil
	}
	round := func(v float64, places float64) float64 { p := math.Pow(10, places); return math.Round(v*p) / p }
	return &fuelReserveView{Percent: round(percent, 1), MainFuelT: round(r.fuel, 2), CapacityT: round(r.capacity, 2), LowEpisode: low, CriticalEpisode: critical}
}

// evaluateFuelNow evaluates the live host state once, for the fuel warning
// and the Ship Status telemetry together (one parity view, so the two can
// never disagree). The evidence is read only when the session, the game's
// Status or the journal (a Loadout, module, engineering or cargo event)
// changed since the last evaluation, or after refresh has passed.
func (s *Server) evaluateFuelNow(last *fuelInput, refresh time.Duration) {
	snap := s.game.GameActionSnapshot()
	events := s.game.Snapshot().EventsRead
	key, note := "", "Waiting for a running game session"
	if snap.Session != "" && snap.Commander != "" {
		key = snap.Commander + "/" + snap.Session
	}
	now := time.Now()
	if last != nil && key == last.key && snap.StatusSeq == last.status && events == last.events && now.Sub(last.at) < refresh {
		return
	}
	var r fuelReading
	var parity paritystate.View
	var boost navstate.JumpBoost
	var reserve reserveReading
	if key != "" {
		workspace := s.game.Workspace()
		parity, boost = workspace.Parity, workspace.Boost
		r, note = evaluateFuel(parity)
		r.charged = chargedJumpRange(parity, boost).Multiplier > 0
		reserve = evaluateReserve(parity)
	}
	if last != nil {
		*last = fuelInput{key: key, status: snap.StatusSeq, events: events, at: now}
	}
	s.fuel.observe(key, r, note, reserve)
	if s.telemetry != nil {
		s.telemetry.observe(shipTelemetry(key, parity, boost))
	}
}

// fuelInput is what the last evaluation read.
type fuelInput struct {
	key    string
	status uint64
	events uint64
	at     time.Time
}

// watchFuel keeps the fuel warning and the Ship Status telemetry current
// while the game service runs, whether or not a display is connected: four
// times a second it notices a new game Status, journal event or session,
// and it re-reads the evidence at least every ten seconds.
func (s *Server) watchFuel(ctx context.Context) {
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	var last fuelInput
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		s.evaluateFuelNow(&last, 10*time.Second)
	}
}
