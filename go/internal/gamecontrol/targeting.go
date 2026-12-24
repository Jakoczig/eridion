package gamecontrol

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strconv"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
)

// Route to next stop, 13 December: the typed route-targeting operation the
// maintainer verified physically. It copies the verified next Spansh
// waypoint to the gaming PC clipboard, then, in the verified foreground game
// window and with the keys of the game's own bindings:
//
//	 1. Galaxy Map Open (held MapHold), then waits for the game's Status
//	    to report the Galaxy Map
//	 2. UI Panel Up        highlight the search bar
//	 3. UI Panel Select    activate it (then AfterSelect)
//	 4. Delete             remove earlier search text
//	 5. Ctrl+V             paste the waypoint (the window's keyboard layout),
//	                       then AfterPaste while the search results appear
//	 6. UI Panel Down      highlight the first search result
//	    UI Panel Select    select it (then AfterSearch). 16 December: these
//	                       two replace Enter, at the maintainer's request
//	 7. Camera Yaw Right   briefly, so the map's interface updates
//	 8. UI Panel Right
//	 9. UI Panel Down ×7   seven separate presses
//	10. UI Panel Select    plot the route (then AfterSelect)
//	11. Galaxy Map Open    close the map, only after the game's NavRoute
//	    shows a new route whose last system is the waypoint
//
// Between inputs it rechecks focus, commander, session, ship, system,
// itinerary, bindings and the game state; on any change it stops at once,
// releases what it pressed and leaves the map for the player. It never
// restarts, repeats or continues a partial sequence, never sends a flight
// control and never brings the game to the foreground.

// TargetTiming collects every hold and pause of the sequence in one place,
// so each can be adjusted after a physical test (targetSteps applies them).
//
//	Input                    hold        after release
//	Galaxy Map Open          MapHold     verified opening + MapSettle
//	UI Panel Up              Press       Gap
//	UI Panel Select          Press       AfterSelect
//	Delete                   Press       Gap
//	Ctrl+V                   Press       AfterPaste
//	UI Panel Down            Press       Gap          (first search result)
//	UI Panel Select          Press       AfterSearch  (select it)
//	Galaxy Camera Yaw Right  Yaw         Gap
//	UI Panel Right           Press       Gap
//	UI Panel Down ×7         Press       Gap each
//	UI Panel Select          Press       AfterSelect
//	(destination)            —           up to Plot for the new NavRoute
//	Galaxy Map Close         MapHold     verified closure (up to MapClose)
type TargetTiming struct {
	MapHold     time.Duration // hold of the Galaxy Map key, opening and closing
	MapSettle   time.Duration // after the Status reports the open map
	Press       time.Duration // hold of an ordinary key press
	Gap         time.Duration // pause after an ordinary input
	AfterSelect time.Duration // after the search bar and plotting UI Panel Selects
	AfterPaste  time.Duration // after Ctrl+V, while the search results appear
	AfterSearch time.Duration // after the search result is selected
	Yaw         time.Duration // hold of the brief Camera Yaw Right
	MapOpen     time.Duration // longest wait for the map to open
	Plot        time.Duration // longest wait for the new NavRoute
	MapClose    time.Duration // longest wait for the map to close
}

// DefaultTargetTiming: the maintainer's table of 16 December, tuned
// physically (the diagnostics of 15 December show these values plotting
// the route). 14-15 December: Enter held 150 and then 50 ms, 200 ms before
// it; Enter is no longer part of the sequence.
var DefaultTargetTiming = TargetTiming{
	MapHold: MapKeyHold, MapSettle: 100 * time.Millisecond,
	Press: 25 * time.Millisecond, Gap: 40 * time.Millisecond, AfterSelect: 100 * time.Millisecond,
	AfterPaste: time.Second, AfterSearch: 100 * time.Millisecond, Yaw: 50 * time.Millisecond,
	MapOpen: 5 * time.Second, Plot: 8 * time.Second, MapClose: 5 * time.Second,
}

// targetStep is one typed input after the map has opened: its role (for
// the diagnostics), its key or the paste, its hold and the pause after it.
type targetStep struct {
	role        string
	scan        uint16
	paste       bool
	hold, after time.Duration
	plot        bool // the first input of the plotting part
}

// targetSteps is the exact typed sequence (steps 2 to 10), in order.
func targetSteps(t TargetTiming, keys TargetKeys) []targetStep {
	steps := []targetStep{
		{role: "UI Panel Up", scan: NavigationScanCode(keys.Up), hold: t.Press, after: t.Gap},
		{role: "UI Panel Select", scan: NavigationScanCode(keys.Select), hold: t.Press, after: t.AfterSelect},
		{role: "Delete", scan: scanDelete, hold: t.Press, after: t.Gap},
		{role: "Ctrl+V", paste: true, hold: t.Press, after: t.AfterPaste},
		{role: "UI Panel Down (first result)", scan: NavigationScanCode(keys.Down), hold: t.Press, after: t.Gap},
		{role: "UI Panel Select (result)", scan: NavigationScanCode(keys.Select), hold: t.Press, after: t.AfterSearch},
		{role: "Galaxy Camera Yaw Right", scan: NavigationScanCode(keys.YawRight), hold: t.Yaw, after: t.Gap, plot: true},
		{role: "UI Panel Right", scan: NavigationScanCode(keys.Right), hold: t.Press, after: t.Gap},
	}
	for i := 1; i <= DownPresses; i++ {
		steps = append(steps, targetStep{role: "UI Panel Down " + strconv.Itoa(i), scan: NavigationScanCode(keys.Down), hold: t.Press, after: t.Gap})
	}
	return append(steps, targetStep{role: "UI Panel Select (plot)", scan: NavigationScanCode(keys.Select), hold: t.Press, after: t.AfterSelect})
}

// DownPresses is the number of UI Panel Down presses from the panel's
// first control to the route plotting action (maintainer, 13 December).
const DownPresses = 7

// SetUpFirst is what Route to next stop says until the launcher setup.
const SetUpFirst = "Set up in launcher first."

// targetingUnavailable says why the route-targeting operation cannot run
// on this PC with these bindings ("" when it can). s.mu held.
func (s *Service) targetingUnavailable() string {
	if s.input == nil {
		return "Automated targeting is unavailable on this PC. Click system names to copy them."
	}
	if _, ok := s.input.(Sequencer); !ok {
		return "Automated targeting is unavailable on this platform. Click system names to copy them."
	}
	if !s.keys.Target.Ready {
		return SetUpFirst
	}
	t := s.keys.Target
	for _, key := range []string{t.Up, t.Down, t.Right, t.Select, t.YawRight} {
		if NavigationScanCode(key) == 0 {
			return SetUpFirst
		}
	}
	return ""
}

func validAddress(address string) bool {
	n, err := strconv.ParseUint(address, 10, 64)
	return err == nil && n > 0 && strconv.FormatUint(n, 10) == address
}

// alreadyPlotted: the game's verified live route already ends at the next
// stop (by SystemAddress). Its first jump may be another system.
func alreadyPlotted(v Snapshot) bool {
	return validAddress(v.NextAddress) && v.PlotDestination == v.NextAddress
}

// newPlot: the game reported a route after the one the operation started
// with (another NavRoute, whatever its destination).
func newPlot(initial, current Snapshot) bool {
	return current.PlotDestination != "" && !current.PlotAt.IsZero() && (initial.PlotAt.IsZero() || current.PlotAt.After(initial.PlotAt) || current.PlotDestination != initial.PlotDestination)
}

type targetRun struct {
	timing    TargetTiming // the operation's immutable snapshot
	target    Window
	op        Operation
	initial   Snapshot
	armed     armedKey
	update    func(state, detail string)
	finish    func(state, detail string)
	cancelled func(when, reason string)
	changed   func(Snapshot) string
	bound     func() bool
}

var errStopped = errors.New("stopped")

// runTarget performs the sequence once. The focus wait, ticket and first
// binding check are done by execute.
func (s *Service) runTarget(ctx context.Context, r targetRun) {
	seq, ok := s.input.(Sequencer)
	if !ok {
		r.finish("failed", "Automated targeting is unavailable on this platform. No input was sent.")
		return
	}
	timing := r.timing
	keys := r.armed.target
	name := r.initial.NextName
	mapOpen := false
	stage := "before input"
	focus := -1 // the GuiFocus the last check saw (diagnostics)
	// check: everything that must still hold before the next input.
	check := func() string {
		settleBy := s.now().Add(s.statusSettle)
		for {
			current := s.observe()
			focus = current.GuiFocus
			if reason := r.changed(current); reason != "" {
				return reason
			}
			if current.InDanger {
				return "the ship is in danger"
			}
			if s.input.Foreground() != r.target {
				return "the game window lost focus"
			}
			if !r.bound() {
				return "the key bindings changed"
			}
			if current.StatusUncertain {
				if !s.now().Before(settleBy) {
					return "the game's Status file stayed unreadable"
				}
				if !s.wait(ctx) {
					return "cancelled"
				}
				continue
			}
			if mapOpen && current.GuiFocus != 6 {
				return "the Galaxy Map closed or another game panel opened"
			}
			if !mapOpen && current.GuiFocus != 0 {
				return "another game panel opened"
			}
			return ""
		}
	}
	// mapNote describes the Galaxy Map as the game reports it now: once it
	// has opened, a stop leaves it to the player only if it is still open.
	mapNote := func() string {
		if !mapOpen {
			return ""
		}
		if s.observe().GuiFocus == 6 {
			return ". The Galaxy Map is left open for you"
		}
		return ". The Galaxy Map is no longer open"
	}
	stop := func(reason string) {
		r.cancelled(stage, reason+mapNote())
	}
	pause := func(d time.Duration) error {
		if d <= 0 {
			return nil
		}
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
			return nil
		case <-ctx.Done():
			return errStopped
		}
	}
	// evidence: one concise line per typed input. "inserted" means Windows
	// accepted the input for the game window; it is not evidence that the
	// game acted on it (the Status and NavRoute are).
	evidence := func(role string, hold, after time.Duration, outcome string) {
		diaglog.Info("game.control", "Targeting input", "action", r.op.Action, "role", role, "holdMs", hold.Milliseconds(), "afterMs", after.Milliseconds(), "outcome", outcome, "guiFocusBefore", focus)
	}
	// send performs one step after the checks, then pauses.
	send := func(step targetStep) bool {
		if reason := check(); reason != "" {
			evidence(step.role, step.hold, step.after, "not sent: "+reason)
			stop(reason)
			return false
		}
		var err error
		if step.paste {
			err = seq.Paste(r.target, step.hold)
		} else {
			err = seq.Hold(r.target, step.scan, step.hold)
		}
		if err != nil {
			evidence(step.role, step.hold, step.after, "not inserted")
			r.finish("failed", "The game window did not accept "+step.role+" ("+err.Error()+"). Stopped"+mapNote()+".")
			return false
		}
		evidence(step.role, step.hold, step.after, "inserted")
		if pause(step.after) != nil {
			stop(r.changed(s.observe()))
			return false
		}
		return true
	}

	if reason := check(); reason != "" {
		stop(reason)
		return
	}
	if err := s.copy(name); err != nil {
		r.finish("failed", "Could not copy the verified waypoint to the host clipboard. No input was sent.")
		return
	}
	diaglog.Info("game.control", "Next stop copied to the clipboard", "action", r.op.Action)

	// 1. Open the Galaxy Map and wait for the game to report it.
	r.update("checking", "Opening the Galaxy Map.")
	diaglog.Info("game.control", "Targeting timings", "action", r.op.Action, "ms", timing.Millis().String())
	if !send(targetStep{role: "Galaxy Map Open", scan: ScanCode(r.armed.key), hold: timing.MapHold}) {
		return
	}
	stage = "while the Galaxy Map opened"
	deadline := s.now().Add(timing.MapOpen)
	for {
		current := s.observe()
		if current.GuiFocus == 6 {
			break
		}
		if reason := r.changed(current); reason != "" {
			stop(reason)
			return
		}
		if s.input.Foreground() != r.target {
			stop("the game window lost focus")
			return
		}
		if !s.now().Before(deadline) {
			r.finish("unconfirmed", "The game did not report an open Galaxy Map. Nothing else was sent.")
			return
		}
		if !s.wait(ctx) {
			stop(r.changed(s.observe()))
			return
		}
	}
	mapOpen = true
	diaglog.Info("game.control", "Targeting: Galaxy Map open", "action", r.op.Action)
	if pause(timing.MapSettle) != nil {
		stop(r.changed(s.observe()))
		return
	}

	// 2–10. Search for the waypoint, then plot the route.
	stage = "while searching"
	r.update("checking", "Searching for "+name+".")
	for _, step := range targetSteps(timing, keys) {
		if step.plot {
			stage = "while plotting"
			r.update("checking", "Plotting the route to "+name+".")
		}
		if !send(step) {
			return
		}
	}
	diaglog.Info("game.control", "Targeting: route plot selected", "action", r.op.Action)

	// 11. Confirm from a new NavRoute, then close the map.
	stage = "while confirming the route"
	deadline = s.now().Add(timing.Plot)
	for {
		current := s.observe()
		if newPlot(r.initial, current) {
			if current.PlotDestination != r.initial.NextAddress {
				diaglog.Info("game.control", "Targeting: the new route ends elsewhere", "action", r.op.Action)
				r.finish("unconfirmed", "The game plotted a route that does not end at "+name+mapNote()+".")
				return
			}
			break
		}
		if reason := r.changed(current); reason != "" {
			stop(reason)
			return
		}
		if current.GuiFocus != 6 {
			// 14 December: the map closed after the plot selection, without
			// a new route. It is not open, so nothing is left for the player
			// in it; the search result may not have been selected.
			stop("the Galaxy Map closed after the final UI Panel Select, before the game reported a route to " + name)
			return
		}
		if !s.now().Before(deadline) {
			r.finish("unconfirmed", "The game did not confirm a route to "+name+". The Galaxy Map is left open for you to check the search and plot.")
			return
		}
		if !s.wait(ctx) {
			stop(r.changed(s.observe()))
			return
		}
	}
	diaglog.Info("game.control", "Targeting: route confirmed by NavRoute", "action", r.op.Action)
	stage = "while closing the Galaxy Map"
	if reason := check(); reason != "" {
		r.finish("confirmed", "Route plotted to "+name+". The Galaxy Map was left open: "+reason+".")
		return
	}
	if err := seq.Hold(r.target, ScanCode(r.armed.key), timing.MapHold); err != nil {
		evidence("Galaxy Map Close", timing.MapHold, 0, "not inserted")
		r.finish("confirmed", "Route plotted to "+name+". Close the Galaxy Map yourself.")
		return
	}
	evidence("Galaxy Map Close", timing.MapHold, 0, "inserted")
	deadline = s.now().Add(timing.MapClose)
	for s.observe().GuiFocus == 6 {
		if !s.now().Before(deadline) {
			r.finish("confirmed", "Route plotted to "+name+". The game did not report the Galaxy Map closing.")
			return
		}
		if !s.wait(ctx) {
			r.finish("confirmed", "Route plotted to "+name+".")
			return
		}
	}
	r.finish("confirmed", "Route plotted to "+name+".")
}

// StartAutomatic runs the route-targeting operation for Auto-target: the
// same operation, checks and lock as a click, without a display's ticket.
// authorized must stay true for it to continue (Auto-target on, same
// commander, itinerary and generation).
func (s *Service) StartAutomatic(ctx context.Context, authorized, verifyBinding func() bool) (Operation, error) {
	if authorized == nil || !authorized() {
		return Operation{}, errors.New("Auto-target was turned off or the itinerary changed")
	}
	v := s.observe()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return Operation{}, errors.New("A game action is already in progress")
	}
	if s.input == nil || !s.config.Enabled {
		return Operation{}, errors.New("Game actions require launcher opt-in and a supported game installation")
	}
	if reason := s.unavailable(Route, v); reason != "" {
		return Operation{}, errors.New(reason)
	}
	// Never waits for the player to focus the game (manual clicks do).
	if s.input.Foreground().Handle == 0 {
		return Operation{}, errors.New("the game was not in the foreground when the cooldown ended")
	}
	var id [18]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Operation{}, err
	}
	// A display's ticket is spent: the game is about to change.
	s.ticket = ""
	return s.beginLocked(ctx, "auto-"+base64.RawURLEncoding.EncodeToString(id[:]), Route, v, authorized, verifyBinding, true), nil
}

// CancelAutomatic stops a running operation that Auto-target started.
func (s *Service) CancelAutomatic() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil && s.automatic {
		s.cancel()
	}
}
