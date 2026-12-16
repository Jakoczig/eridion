package webapp

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"

	"github.com/Jakoczig/eridion/go/internal/paritystate"
)

// Live Ship Status telemetry (17 December, review correction). Ship ›
// Status used to patch the fuel level from each raw Status broadcast while
// keeping the current jump range (and cargo) of its last full read, so the
// two could disagree. The host now derives fuel, reservoir, cargo and the
// current jump range from one parity view, in the same evaluation as the
// insufficient-fuel warning, with the same calculation getShipStatus and
// Spansh use (currentJumpRange). Displays receive it as a small push only
// when a value changes; the page never computes a range itself.
type shipTelemetryView struct {
	// State is "live" (values below), "vessel" (the Nomad is piloted: the
	// page's vessel view stays as read) or "unavailable" (no running
	// session: the page keeps its last full read).
	State string `json:"state"`
	// Ship identifies the commander, game session and ship (an opaque
	// digest, never the FID); a change asks the page for a full read.
	Ship                 string   `json:"ship,omitempty"`
	OnBoard              bool     `json:"onBoard"`
	FuelLevel            *float64 `json:"fuelLevel"`
	FuelReservoir        *float64 `json:"fuelReservoir"`
	CargoT               *float64 `json:"cargoT"`
	CurrentJumpRange     *float64 `json:"currentJumpRange"`
	CurrentJumpRangeNote string   `json:"currentJumpRangeNote,omitempty"`
}

func (v shipTelemetryView) equal(o shipTelemetryView) bool {
	same := func(a, b *float64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	return v.State == o.State && v.Ship == o.Ship && v.OnBoard == o.OnBoard && same(v.FuelLevel, o.FuelLevel) &&
		same(v.FuelReservoir, o.FuelReservoir) && same(v.CargoT, o.CargoT) && same(v.CurrentJumpRange, o.CurrentJumpRange) &&
		v.CurrentJumpRangeNote == o.CurrentJumpRangeNote
}

// shipTelemetry projects the fields of legacyShip that depend on live
// Status, from the same view and with the same rounding.
func shipTelemetry(key string, v paritystate.View) shipTelemetryView {
	if key == "" {
		return shipTelemetryView{State: "unavailable"}
	}
	digest := sha256.Sum256([]byte("eridion-ship-telemetry\x00" + key))
	out := shipTelemetryView{State: "live", Ship: hex.EncodeToString(digest[:8])}
	if v.Ship.Controlled == "vessel" && v.Ship.Vessel != nil {
		out.State = "vessel"
		return out
	}
	current, note := currentJumpRange(v)
	out.OnBoard = v.Status.Flags != nil && v.Status.Flags.InMainShip
	out.FuelLevel, out.FuelReservoir, out.CargoT = rounded(v.Status.FuelMainT), rounded(v.Status.FuelReservoirT), rounded(v.Status.CargoT)
	out.CurrentJumpRange, out.CurrentJumpRangeNote = rounded(current), note
	return out
}

// shipTelemetryWatch holds the host's current telemetry and wakes the
// connections that follow it.
type shipTelemetryWatch struct {
	mu      sync.Mutex
	view    shipTelemetryView
	changed chan struct{}
}

func newShipTelemetryWatch() *shipTelemetryWatch {
	return &shipTelemetryWatch{view: shipTelemetryView{State: "unavailable"}, changed: make(chan struct{})}
}

func (w *shipTelemetryWatch) current() (shipTelemetryView, <-chan struct{}) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.view, w.changed
}

func (w *shipTelemetryWatch) observe(next shipTelemetryView) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if next.equal(w.view) {
		return false
	}
	w.view = next
	close(w.changed)
	w.changed = make(chan struct{})
	return true
}
