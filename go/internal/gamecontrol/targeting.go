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
//	 1. Galaxy Map Open (held MapKeyHold), then waits for the game's Status
//	    to report the Galaxy Map
//	 2. UI Panel Up        highlight the search bar
//	 3. UI Panel Select    activate it (then AfterSelect)
//	 4. Delete             remove earlier search text
//	 5. Ctrl+V             paste the waypoint (the window's keyboard layout)
//	 6. Enter              search and select the system (then AfterSearch)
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

// TargetTiming collects the sequence's timing, kept in one place so it can
// be adjusted after physical acceptance.
type TargetTiming struct {
	Press       time.Duration // hold of an ordinary key press
	Gap         time.Duration // pause after an ordinary input
	MapSettle   time.Duration // after the Status reports the open map
	AfterSelect time.Duration // after each UI Panel Select (a pause, not a hold)
	AfterSearch time.Duration // after Enter, for the search result
	Yaw         time.Duration // hold of the brief Camera Yaw Right
	MapOpen     time.Duration // longest wait for the map to open
	Plot        time.Duration // longest wait for the new NavRoute
	MapClose    time.Duration // longest wait for the map to close
}

// DefaultTargetTiming: short presses and intervals, the maintainer's one
// second after each UI Panel Select, and room for the search result.
var DefaultTargetTiming = TargetTiming{
	Press: 50 * time.Millisecond, Gap: 120 * time.Millisecond, MapSettle: 600 * time.Millisecond,
	AfterSelect: time.Second, AfterSearch: 1500 * time.Millisecond, Yaw: 150 * time.Millisecond,
	MapOpen: 5 * time.Second, Plot: 8 * time.Second, MapClose: 5 * time.Second,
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
	timing := s.timing
	keys := r.armed.target
	name := r.initial.NextName
	mapOpen := false
	stage := "before input"
	// check: everything that must still hold before the next input.
	check := func() string {
		settleBy := s.now().Add(s.statusSettle)
		for {
			current := s.observe()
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
	stop := func(reason string) {
		if mapOpen {
			r.cancelled(stage, reason+". The Galaxy Map is left open for you")
		} else {
			r.cancelled(stage, reason)
		}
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
	// press sends one key after the checks, then pauses.
	press := func(scan uint16, hold, after time.Duration) bool {
		if reason := check(); reason != "" {
			stop(reason)
			return false
		}
		if err := seq.Hold(r.target, scan, hold); err != nil {
			r.finish("failed", "The game did not accept an input ("+err.Error()+"). Stopped"+openNote(mapOpen)+".")
			return false
		}
		if pause(after) != nil {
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
	if !press(ScanCode(r.armed.key), MapKeyHold, 0) {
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

	// 2–6. Search for the waypoint.
	stage = "while searching"
	r.update("checking", "Searching for "+name+".")
	steps := []struct {
		scan        uint16
		hold, after time.Duration
	}{
		{NavigationScanCode(keys.Up), timing.Press, timing.Gap},
		{NavigationScanCode(keys.Select), timing.Press, timing.AfterSelect},
		{scanDelete, timing.Press, timing.Gap},
	}
	for _, step := range steps {
		if !press(step.scan, step.hold, step.after) {
			return
		}
	}
	if reason := check(); reason != "" {
		stop(reason)
		return
	}
	if err := seq.Paste(r.target, timing.Press); err != nil {
		r.finish("failed", "The game did not accept the paste ("+err.Error()+"). Stopped"+openNote(mapOpen)+".")
		return
	}
	if pause(timing.Gap) != nil {
		stop(r.changed(s.observe()))
		return
	}
	if !press(scanEnter, timing.Press, timing.AfterSearch) {
		return
	}

	// 7–10. Refresh the map's interface and plot.
	stage = "while plotting"
	r.update("checking", "Plotting the route to "+name+".")
	steps = []struct {
		scan        uint16
		hold, after time.Duration
	}{
		{NavigationScanCode(keys.YawRight), timing.Yaw, timing.Gap},
		{NavigationScanCode(keys.Right), timing.Press, timing.Gap},
	}
	for i := 0; i < DownPresses; i++ {
		steps = append(steps, struct {
			scan        uint16
			hold, after time.Duration
		}{NavigationScanCode(keys.Down), timing.Press, timing.Gap})
	}
	steps = append(steps, struct {
		scan        uint16
		hold, after time.Duration
	}{NavigationScanCode(keys.Select), timing.Press, timing.AfterSelect})
	for _, step := range steps {
		if !press(step.scan, step.hold, step.after) {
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
				r.finish("unconfirmed", "The game plotted a route that does not end at "+name+". The Galaxy Map is left open for you to correct it.")
				return
			}
			break
		}
		if reason := r.changed(current); reason != "" {
			stop(reason)
			return
		}
		if current.GuiFocus != 6 {
			stop("the Galaxy Map closed before the route was confirmed")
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
	if err := seq.Hold(r.target, ScanCode(r.armed.key), MapKeyHold); err != nil {
		r.finish("confirmed", "Route plotted to "+name+". Close the Galaxy Map yourself.")
		return
	}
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

func openNote(mapOpen bool) string {
	if mapOpen {
		return "; the Galaxy Map is left open for you"
	}
	return ""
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
