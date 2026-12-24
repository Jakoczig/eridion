package gamecontrol

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

// Route-targeting operation (maintainer's physical sequence, 13 December).
// Synthetic game: the map opens and closes on its key, the second UI Panel
// Select plots a route (16 December: the third, after the search-bar and
// result selections). Keys as resolved from a compatible General preset.
var readyTarget = TargetKeys{Up: "Key_W", Down: "Key_S", Right: "Key_D", Select: "Key_Space", YawRight: "Key_E", Ready: true}

// fastTiming keeps the sequence's shape with short waits; AfterSelect stays
// clearly longer than the ordinary gap so the two pauses can be measured.
// 16 December: the delay after Ctrl+V (AfterPaste) and the delay after the
// result selection (AfterSearch) are distinct from Gap and AfterSelect.
var fastTiming = TargetTiming{MapHold: MapKeyHold, Press: time.Millisecond, Gap: 2 * time.Millisecond, MapSettle: 3 * time.Millisecond,
	AfterSelect: 40 * time.Millisecond, AfterPaste: 25 * time.Millisecond, AfterSearch: 10 * time.Millisecond, Yaw: 4 * time.Millisecond,
	MapOpen: 300 * time.Millisecond, Plot: 300 * time.Millisecond, MapClose: 300 * time.Millisecond}

type fakeGame struct {
	mu      sync.Mutex
	state   *fakeActionContext
	selects int
	// plotTo is where the third select plots ("" plots nothing).
	plotTo string
	// at runs before the reaction to the n-th input (1-based).
	at    map[int]func()
	count int
}

func newFakeGame(input *fakeGameInput, state *fakeActionContext, plotTo string) *fakeGame {
	g := &fakeGame{state: state, plotTo: plotTo, at: map[int]func(){}}
	input.mu.Lock()
	input.onInput = g.react
	input.mu.Unlock()
	return g
}

func (g *fakeGame) react(e inputEvent) {
	g.mu.Lock()
	g.count++
	hook := g.at[g.count]
	g.mu.Unlock()
	if hook != nil {
		hook()
	}
	switch {
	case e.kind == "hold" && e.scan == ScanCode("Key_M"):
		g.state.change(func(v *Snapshot) {
			if v.GuiFocus == 6 {
				v.GuiFocus = 0
			} else {
				v.GuiFocus = 6
			}
			v.StatusAt = time.Now()
		})
	case e.kind == "hold" && e.scan == NavigationScanCode("Key_Space"):
		g.mu.Lock()
		g.selects++
		plot := g.selects == 3 && g.plotTo != ""
		g.mu.Unlock()
		if plot {
			g.state.change(func(v *Snapshot) { v.PlotDestination, v.PlotAt = g.plotTo, time.Now() })
		}
	}
}

func startRoute(t *testing.T, s *Service, id string) {
	t.Helper()
	if _, err := s.Start(context.Background(), Request{ID: id, Action: Route, Ticket: s.View().Ticket, Acknowledge: true}, func() bool { return true }, nil); err != nil {
		t.Fatal(err)
	}
}

// keyName names an input for comparisons.
func keyName(e inputEvent) string {
	if e.kind == "paste" {
		return "Ctrl+V"
	}
	for _, name := range []string{"Key_M", "Key_W", "Key_S", "Key_D", "Key_Space", "Key_E"} {
		if NavigationScanCode(name) == e.scan {
			return name
		}
	}
	if e.scan == scanDelete {
		return "Delete"
	}
	return "?"
}

func names(events []inputEvent) []string {
	out := []string{}
	for _, e := range events {
		out = append(out, keyName(e))
	}
	return out
}

var fullSequence = []string{"Key_M", "Key_W", "Key_Space", "Delete", "Ctrl+V", "Key_S", "Key_Space", "Key_E", "Key_D",
	"Key_S", "Key_S", "Key_S", "Key_S", "Key_S", "Key_S", "Key_S", "Key_Space", "Key_M"}

func TestTargetingSendsTheVerifiedSequenceAndConfirmsTheDestination(t *testing.T) {
	s, input, state, copied := fixture()
	newFakeGame(input, state, "9007199254741000")
	input.focus(testGameWindow)
	startRoute(t, s, "target-full-sequence")
	op := awaitOp(t, s, "confirmed")
	if got := <-copied; got != "Fixture Beta" {
		t.Fatalf("clipboard %q", got)
	}
	events := input.sent()
	if got := strings.Join(names(events), " "); got != strings.Join(fullSequence, " ") {
		t.Fatalf("sequence\n got %s\nwant %s", got, strings.Join(fullSequence, " "))
	}
	// Seven distinct UI Panel Down presses in the navigation panel, each its
	// own input, plus (16 December) the one highlighting the first result.
	downs := 0
	for _, e := range events {
		if keyName(e) == "Key_S" {
			downs++
		}
	}
	if downs != DownPresses+1 || DownPresses != 7 {
		t.Fatalf("%d down presses", downs)
	}
	// The map key is held for the accepted 50 ms (16 December), the others briefly.
	if events[0].hold != MapKeyHold || events[len(events)-1].hold != MapKeyHold || MapKeyHold != 50*time.Millisecond {
		t.Fatalf("map key holds %v %v", events[0].hold, events[len(events)-1].hold)
	}
	for _, e := range events[1 : len(events)-1] {
		if e.hold > 10*time.Millisecond {
			t.Fatalf("%s held %v", keyName(e), e.hold)
		}
	}
	// After the search-bar and plot UI Panel Select presses, the next input
	// waits at least AfterSelect (a pause after the press, not a hold); after
	// the result selection (16 December) it waits AfterSearch instead.
	selectNo := 0
	for i, e := range events[:len(events)-1] {
		if keyName(e) == "Key_Space" {
			selectNo++
			want := fastTiming.AfterSelect
			if selectNo == 2 {
				want = fastTiming.AfterSearch
			}
			if gap := events[i+1].at.Sub(e.at); gap < want {
				t.Fatalf("only %v after select %d", gap, selectNo)
			}
			if e.hold >= fastTiming.AfterSelect {
				t.Fatal("the select key was held instead of followed by a pause")
			}
		}
	}
	if !strings.Contains(op.Detail, "Route plotted to Fixture Beta") {
		t.Fatalf("detail %q", op.Detail)
	}
	if state.read().GuiFocus != 0 {
		t.Fatal("the map was not closed after the confirmed plot")
	}
	if v := s.View(); v.Busy || v.Ticket == "" {
		t.Fatalf("not released: %+v", v)
	}
}

// The production timing is the maintainer's table of 16 December: the
// values physically confirmed on 15 December become the defaults, the Enter
// hold is retired, and Ctrl+V is followed by AfterPaste before UI Panel Down
// and UI Panel Select pick the first search result (then AfterSearch).
func TestDefaultTargetTiming(t *testing.T) {
	ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
	want := TargetTiming{MapHold: ms(50), MapSettle: ms(100), Press: ms(25), Gap: ms(40), AfterSelect: ms(100),
		AfterPaste: ms(1000), AfterSearch: ms(100), Yaw: ms(50), MapOpen: ms(5000), Plot: ms(8000), MapClose: ms(5000)}
	if DefaultTargetTiming != want || MapKeyHold != ms(50) {
		t.Fatalf("%+v", DefaultTargetTiming)
	}
	type row struct {
		role        string
		hold, after time.Duration
	}
	var got []row
	for _, step := range targetSteps(DefaultTargetTiming, readyTarget) {
		got = append(got, row{step.role, step.hold, step.after})
	}
	expect := []row{{"UI Panel Up", ms(25), ms(40)}, {"UI Panel Select", ms(25), ms(100)}, {"Delete", ms(25), ms(40)},
		{"Ctrl+V", ms(25), ms(1000)}, {"UI Panel Down (first result)", ms(25), ms(40)}, {"UI Panel Select (result)", ms(25), ms(100)},
		{"Galaxy Camera Yaw Right", ms(50), ms(40)}, {"UI Panel Right", ms(25), ms(40)}}
	for i := 1; i <= 7; i++ {
		expect = append(expect, row{"UI Panel Down " + string(rune('0'+i)), ms(25), ms(40)})
	}
	expect = append(expect, row{"UI Panel Select (plot)", ms(25), ms(100)})
	if len(got) != len(expect) {
		t.Fatalf("%d steps: %+v", len(got), got)
	}
	for i := range expect {
		if got[i] != expect[i] {
			t.Fatalf("step %d: %+v, want %+v", i+1, got[i], expect[i])
		}
	}
}

// 16 December: Enter is no longer sent. After Ctrl+V and AfterPaste, the
// resolved UI Panel Down highlights the first result and the resolved UI
// Panel Select chooses it; AfterSearch (not AfterSelect) follows, then the
// camera yaw. Every press uses the ordinary hold.
func TestTargetingSelectsTheFirstResultWithoutEnter(t *testing.T) {
	s, input, state, _ := fixture()
	newFakeGame(input, state, "9007199254741000")
	input.focus(testGameWindow)
	startRoute(t, s, "target-first-result")
	awaitOp(t, s, "confirmed")
	events := input.sent()
	if got := strings.Join(names(events), " "); got != strings.Join(fullSequence, " ") {
		t.Fatalf("sequence %s", got)
	}
	paste := -1
	for i, e := range events {
		if keyName(e) == "?" {
			t.Fatalf("unexpected input %d (scan %#x): Enter or another unresolved key", i, e.scan)
		}
		if keyName(e) == "Ctrl+V" {
			paste = i
		}
		switch keyName(e) {
		case "Key_M", "Key_E", "Ctrl+V":
		default:
			if e.hold != fastTiming.Press {
				t.Fatalf("%s held %v", keyName(e), e.hold)
			}
		}
	}
	down, sel, yaw := events[paste+1], events[paste+2], events[paste+3]
	if keyName(down) != "Key_S" || keyName(sel) != "Key_Space" || keyName(yaw) != "Key_E" {
		t.Fatalf("after Ctrl+V: %s %s %s", keyName(down), keyName(sel), keyName(yaw))
	}
	if gap := down.at.Sub(events[paste].at); gap < fastTiming.AfterPaste {
		t.Fatalf("only %v from Ctrl+V to UI Panel Down", gap)
	}
	if gap := sel.at.Sub(down.at); gap < fastTiming.Gap {
		t.Fatalf("only %v from UI Panel Down to UI Panel Select", gap)
	}
	if gap := yaw.at.Sub(sel.at); gap < fastTiming.AfterSearch || gap >= fastTiming.AfterSelect {
		t.Fatalf("%v after the result selection, want AfterSearch %v (not AfterSelect %v)", gap, fastTiming.AfterSearch, fastTiming.AfterSelect)
	}
}

// Physical finding of 14 December: the Galaxy Map closed after the final
// UI Panel Select, with no new route. The result says so; it never claims
// that a map which is already closed was left open, and nothing more is
// sent (no retry, no further Enter).
func TestTargetingMapClosedBeforeConfirmation(t *testing.T) {
	s, input, state, _ := fixture()
	g := newFakeGame(input, state, "")
	// The last typed input (the plotting select) closes the map instead.
	g.at[len(fullSequence)-1] = func() {
		state.change(func(v *Snapshot) { v.GuiFocus = 0; v.StatusAt = time.Now() })
	}
	input.focus(testGameWindow)
	startRoute(t, s, "target-map-closed")
	op := awaitOp(t, s, "cancelled")
	if strings.Contains(op.Detail, "left open") || !strings.Contains(op.Detail, "no longer open") || !strings.Contains(op.Detail, "before the game reported a route to Fixture Beta") {
		t.Fatalf("detail %q", op.Detail)
	}
	time.Sleep(30 * time.Millisecond)
	if got := names(input.sent()); len(got) != len(fullSequence)-1 {
		t.Fatalf("inputs %v", got)
	}
}

func TestTargetingNeedsLauncherSetup(t *testing.T) {
	s, input, state, copied := fixture()
	newFakeGame(input, state, "9007199254741000")
	s.SetBindings(Bindings{Gear: "Key_L", Map: "Key_M"}, nil) // not set up
	input.focus(testGameWindow)
	v := s.View()
	if v.CanPrepareRoute || v.TargetingReady || v.Unavailable[Route] != SetUpFirst || v.TargetingNote != SetUpFirst {
		t.Fatalf("%+v", v)
	}
	if _, err := s.Start(context.Background(), Request{ID: "target-not-set-up", Action: Route, Ticket: v.Ticket, Acknowledge: true}, func() bool { return true }, nil); err == nil || err.Error() != SetUpFirst {
		t.Fatalf("%v", err)
	}
	if _, err := s.StartAutomatic(context.Background(), func() bool { return true }, nil); err == nil {
		t.Fatal("Auto-target ran before setup")
	}
	time.Sleep(20 * time.Millisecond)
	if len(input.sent()) != 0 || len(copied) != 0 {
		t.Fatal("input or clipboard without setup")
	}
	// A preset changed after setup: unavailable again.
	s.SetBindings(Bindings{Gear: "Key_L", Map: "Key_M", Target: readyTarget}, nil)
	if !s.View().TargetingReady {
		t.Fatal("ready keys not offered")
	}
	broken := readyTarget
	broken.Ready, broken.Note = false, "Your bindings changed"
	s.SetBindings(Bindings{Gear: "Key_L", Map: "Key_M", Target: broken}, nil)
	if s.View().Unavailable[Route] != SetUpFirst {
		t.Fatal("changed bindings still offered targeting")
	}
}

// An open map has an unknown navigation position: nothing is sent.
func TestTargetingRefusesAnOpenGalaxyMap(t *testing.T) {
	s, input, state, copied := fixture()
	state.change(func(v *Snapshot) { v.GuiFocus = 6 })
	input.focus(testGameWindow)
	if got := s.View().Unavailable[Route]; got != "Close the Galaxy Map first" {
		t.Fatalf("%q", got)
	}
	if _, err := s.Start(context.Background(), Request{ID: "target-open-map", Action: Route, Ticket: s.View().Ticket, Acknowledge: true}, func() bool { return true }, nil); err == nil {
		t.Fatal("started with the map open")
	}
	if len(input.sent()) != 0 || len(copied) != 0 {
		t.Fatal("input or clipboard with the map open")
	}
}

func TestTargetingSkipsARouteAlreadyPlotted(t *testing.T) {
	s, input, state, copied := fixture()
	state.change(func(v *Snapshot) { v.PlotDestination, v.PlotAt = v.NextAddress, time.Now() })
	input.focus(testGameWindow)
	startRoute(t, s, "target-already-plotted")
	op := awaitOp(t, s, "confirmed")
	if !strings.Contains(op.Detail, "already ends at Fixture Beta") || len(input.sent()) != 0 || len(copied) != 0 {
		t.Fatalf("%+v %v", op, names(input.sent()))
	}
	if v := s.View(); v.Busy {
		t.Fatal("held the controls")
	}
}

// A failed search or plot, or a route to another system, leaves the map
// open for the player and is reported, never retried.
func TestTargetingFailedPlotLeavesTheMapOpen(t *testing.T) {
	for name, plotTo := range map[string]string{"no new route": "", "route to another system": "9007199254749999"} {
		t.Run(name, func(t *testing.T) {
			s, input, state, _ := fixture()
			newFakeGame(input, state, plotTo)
			input.focus(testGameWindow)
			startRoute(t, s, "target-failed-"+strings.ReplaceAll(name, " ", "-"))
			op := awaitOp(t, s, "unconfirmed")
			events := names(input.sent())
			if len(events) != len(fullSequence)-1 || events[len(events)-1] != "Key_Space" {
				t.Fatalf("%v", events)
			}
			if state.read().GuiFocus != 6 || !strings.Contains(op.Detail, "left open") {
				t.Fatalf("map closed or not reported: %+v", op)
			}
			time.Sleep(20 * time.Millisecond)
			if len(input.sent()) != len(events) {
				t.Fatal("input after the failure")
			}
		})
	}
}

// Any change during the sequence stops it at once: no further input, the
// map stays open, the controls are released.
func TestTargetingAbortsOnChange(t *testing.T) {
	for _, tc := range []struct {
		name  string
		after int // abort after this many inputs
		apply func(*Service, *fakeGameInput, *fakeActionContext)
	}{
		{"focus lost", 4, func(_ *Service, in *fakeGameInput, _ *fakeActionContext) { in.focus(Window{}) }},
		{"cancelled", 6, func(s *Service, _ *fakeGameInput, _ *fakeActionContext) { s.Cancel() }},
		{"itinerary changed", 5, func(_ *Service, _ *fakeGameInput, st *fakeActionContext) {
			st.change(func(v *Snapshot) { v.RouteIdentity = "plan/2" })
		}},
		{"commander changed", 3, func(_ *Service, _ *fakeGameInput, st *fakeActionContext) {
			st.change(func(v *Snapshot) { v.Commander = "other" })
		}},
		{"frame shift drive charging", 9, func(_ *Service, _ *fakeGameInput, st *fakeActionContext) {
			st.change(func(v *Snapshot) {
				v.Ready, v.Blocked = false, "Not available while the frame shift drive is charging or jumping"
			})
		}},
		{"another panel", 8, func(_ *Service, _ *fakeGameInput, st *fakeActionContext) {
			st.change(func(v *Snapshot) { v.GuiFocus = 2; v.StatusAt = time.Now() })
		}},
		{"in danger", 7, func(_ *Service, _ *fakeGameInput, st *fakeActionContext) {
			st.change(func(v *Snapshot) { v.InDanger = true })
		}},
		{"bindings changed", 10, func(s *Service, _ *fakeGameInput, _ *fakeActionContext) {
			changed := readyTarget
			changed.Up = "Key_UpArrow"
			s.SetBindings(Bindings{Gear: "Key_L", Map: "Key_M", Target: changed}, nil)
		}},
		{"telemetry unavailable", 12, func(_ *Service, _ *fakeGameInput, st *fakeActionContext) {
			st.change(func(v *Snapshot) { v.Ready, v.Blocked = false, "Waiting for the game's ship status" })
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, input, state, _ := fixture()
			g := newFakeGame(input, state, "9007199254741000")
			g.at[tc.after] = func() { tc.apply(s, input, state) }
			input.focus(testGameWindow)
			startRoute(t, s, "target-abort-"+strings.ReplaceAll(tc.name, " ", "-"))
			op := awaitOp(t, s, "cancelled")
			sent := len(input.sent())
			if sent != tc.after {
				t.Fatalf("%d inputs after a change at input %d: %v", sent, tc.after, names(input.sent()))
			}
			// 14 December: "left open" only while the game still reports the
			// map; another panel replaced it in that case (the test expected
			// "left open" for every abort after the map key).
			want := "left open"
			if tc.name == "another panel" {
				want = "no longer open"
			}
			if tc.after > 1 && !strings.Contains(op.Detail, want) {
				t.Fatalf("detail %q", op.Detail)
			}
			time.Sleep(30 * time.Millisecond)
			if len(input.sent()) != sent || s.View().Busy {
				t.Fatal("continued or kept the controls")
			}
		})
	}
}

// An input Windows refuses ends the operation; nothing is repeated.
func TestTargetingStopsWhenAnInputFails(t *testing.T) {
	s, input, state, _ := fixture()
	newFakeGame(input, state, "9007199254741000")
	input.pasteErr = errFake("a modifier is held")
	input.focus(testGameWindow)
	startRoute(t, s, "target-paste-refused")
	awaitOp(t, s, "failed")
	if got := names(input.sent()); got[len(got)-1] != "Ctrl+V" {
		t.Fatalf("%v", got)
	}
	time.Sleep(20 * time.Millisecond)
	if names(input.sent())[len(input.sent())-1] != "Ctrl+V" {
		t.Fatal("continued after the refused paste")
	}
}

type errFake string

func (e errFake) Error() string { return string(e) }

// Manual and automatic targeting share one host lock; Auto-target's
// cancellation stops only its own operation.
func TestManualAndAutomaticTargetingNeverOverlap(t *testing.T) {
	s, input, state, _ := fixture()
	g := newFakeGame(input, state, "9007199254741000")
	release := make(chan struct{})
	g.at[2] = func() { <-release }
	input.focus(testGameWindow)
	if _, err := s.StartAutomatic(context.Background(), func() bool { return true }, nil); err != nil {
		t.Fatal(err)
	}
	for len(input.sent()) < 2 {
		time.Sleep(time.Millisecond)
	}
	if _, err := s.Start(context.Background(), Request{ID: "manual-during-auto", Action: Route, Ticket: s.View().Ticket, Acknowledge: true}, func() bool { return true }, nil); err == nil {
		t.Fatal("a click started a second operation")
	}
	if _, err := s.StartAutomatic(context.Background(), func() bool { return true }, nil); err == nil {
		t.Fatal("a second automatic operation started")
	}
	s.CancelAutomatic()
	close(release)
	awaitOp(t, s, "cancelled")

	// A clicked operation is not Auto-target's to cancel.
	s2, input2, state2, _ := fixture()
	g2 := newFakeGame(input2, state2, "9007199254741000")
	hold := make(chan struct{})
	g2.at[1] = func() { <-hold }
	input2.focus(testGameWindow)
	startRoute(t, s2, "manual-not-auto")
	for len(input2.sent()) < 1 {
		time.Sleep(time.Millisecond)
	}
	s2.CancelAutomatic()
	close(hold)
	awaitOp(t, s2, "confirmed")
}

// The Status reports another panel or an unknown map position: the
// automatic run is refused at the start, without input.
func TestAutomaticTargetingChecksTheGameFirst(t *testing.T) {
	s, input, state, copied := fixture()
	input.focus(testGameWindow)
	state.change(func(v *Snapshot) {
		v.Ready, v.Blocked = false, "Not available while the frame shift drive is charging or jumping"
	})
	if _, err := s.StartAutomatic(context.Background(), func() bool { return true }, nil); err == nil {
		t.Fatal("started while the drive was charging")
	}
	if _, err := s.StartAutomatic(context.Background(), func() bool { return false }, nil); err == nil {
		t.Fatal("started after Auto-target was turned off")
	}
	if len(input.sent()) != 0 || len(copied) != 0 {
		t.Fatal("input or clipboard")
	}
}

func TestPlotEvidenceMustBeNew(t *testing.T) {
	initial := Snapshot{PlotDestination: "1", PlotAt: time.Unix(100, 0)}
	if newPlot(initial, initial) {
		t.Fatal("the route already plotted counted as new")
	}
	if !newPlot(initial, Snapshot{PlotDestination: "1", PlotAt: time.Unix(101, 0)}) || !newPlot(Snapshot{}, Snapshot{PlotDestination: "2", PlotAt: time.Unix(1, 0)}) {
		t.Fatal("a new route was not recognised")
	}
	if newPlot(initial, Snapshot{}) {
		t.Fatal("a cleared route counted as a plot")
	}
}

// 13 December (second round): Auto-target never waits for focus. A game
// that is not in the foreground when the cooldown ends is skipped at once,
// with nothing copied or sent; a click still waits for focus.
func TestAutomaticTargetingSkipsWithoutForeground(t *testing.T) {
	s, input, state, copied := fixture()
	newFakeGame(input, state, "9007199254741000")
	input.focus(Window{})
	started := time.Now()
	if _, err := s.StartAutomatic(context.Background(), func() bool { return true }, nil); err == nil || !strings.Contains(err.Error(), "not in the foreground") {
		t.Fatalf("%v", err)
	}
	if time.Since(started) > 100*time.Millisecond || s.View().Busy || len(input.sent()) != 0 || len(copied) != 0 {
		t.Fatal("waited, held the controls, sent or copied")
	}
	// Focus lost between the check and the first input: failed at once,
	// not after the manual six-second wait.
	input.focus(testGameWindow)
	s.focusTimeout = time.Minute
	calls := 0
	if _, err := s.StartAutomatic(context.Background(), func() bool {
		if calls++; calls > 1 {
			input.focus(Window{}) // after the start check
		}
		return true
	}, nil); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for s.View().Busy && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if s.View().Busy {
		t.Fatal("the automatic operation waited for focus")
	}
	if len(input.sent()) != 0 {
		t.Fatal("input without focus")
	}
}

// 15 December: the launcher's diagnostic controls in whole milliseconds.
// Holds are refused above the input driver's 250 ms, values outside their
// bounded ranges are refused (never clamped), and the defaults convert both
// ways.
func TestTimingMillisValidation(t *testing.T) {
	d := DefaultTargetTiming.Millis()
	if d != (TimingMillis{MapHold: 50, MapSettle: 100, Press: 25, Gap: 40, AfterSelect: 100, AfterPaste: 1000, AfterSearch: 100, Yaw: 50, MapOpen: 5000, Plot: 8000, MapClose: 5000}) {
		t.Fatalf("%+v", d)
	}
	if back, err := d.Timing(); err != nil || back != DefaultTargetTiming {
		t.Fatalf("%+v %v", back, err)
	}
	for name, change := range map[string]func(*TimingMillis){
		"hold above the driver": func(m *TimingMillis) { m.Yaw = 251 },
		"zero hold":             func(m *TimingMillis) { m.Press = 0 },
		"negative delay":        func(m *TimingMillis) { m.AfterPaste = -1 },
		"excessive delay":       func(m *TimingMillis) { m.AfterSearch = 10001 },
		"short timeout":         func(m *TimingMillis) { m.Plot = 999 },
		"excessive timeout":     func(m *TimingMillis) { m.MapOpen = 30001 },
		"missing value":         func(m *TimingMillis) { m.MapClose = 0 },
	} {
		m := d
		change(&m)
		if _, err := m.Timing(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	for _, l := range TimingLimits {
		if v := *d.field(l.Name); v < l.Min || v > l.Max {
			t.Errorf("default %s=%d outside %d..%d", l.Name, v, l.Min, l.Max)
		}
	}
	if len(TimingLimits) != 11 {
		t.Fatalf("%d limits", len(TimingLimits))
	}
}

// A timing change applies to the next operation only: the running one keeps
// its snapshot to the end.
func TestTimingChangeAppliesToTheNextOperation(t *testing.T) {
	s, input, state, _ := fixture()
	g := newFakeGame(input, state, "9007199254741000")
	changed := fastTiming
	changed.Press = 3 * time.Millisecond
	g.at[3] = func() { s.SetTargetTiming(changed) }
	input.focus(testGameWindow)
	startRoute(t, s, "target-timing-first")
	awaitOp(t, s, "confirmed")
	first := input.sent()
	for _, e := range first {
		if keyName(e) == "Key_D" && e.hold != fastTiming.Press {
			t.Fatalf("the running operation changed its timing: %v", e.hold)
		}
	}
	if s.TargetTiming() != changed {
		t.Fatal("the change was not kept for the next operation")
	}
	// The next operation (a new route plotted elsewhere) uses the change.
	state.change(func(v *Snapshot) {
		v.NextAddress, v.NextName, v.RouteIdentity = "9007199254741001", "Fixture Gamma", "plan/2/stop-2"
	})
	newFakeGame(input, state, "9007199254741001")
	before := len(first)
	startRoute(t, s, "target-timing-second")
	awaitOp(t, s, "confirmed")
	for _, e := range input.sent()[before:] {
		if keyName(e) == "Key_D" && e.hold != changed.Press {
			t.Fatalf("the next operation used %v", e.hold)
		}
	}
}

// 16 December: the exact ranges of the maintainer's table, in its order of
// holds, delays and timeouts; Enter's hold is gone.
func TestTimingLimitsMatchTheMaintainerTable(t *testing.T) {
	want := []TimingLimit{
		{"mapHold", "holds", "Galaxy Map key hold", 10, 250},
		{"press", "holds", "Ordinary key hold", 10, 250},
		{"yaw", "holds", "Camera yaw hold", 10, 250},
		{"mapSettle", "delays", "Map initialization delay", 10, 5000},
		{"gap", "delays", "Ordinary input delay", 20, 2000},
		{"afterSelect", "delays", "Delay after UI Select", 10, 5000},
		{"afterPaste", "delays", "Paste-to-result-selection delay", 20, 5000},
		{"afterSearch", "delays", "Search result delay", 10, 10000},
		{"mapOpen", "timeouts", "Map opening timeout", 1000, 30000},
		{"plot", "timeouts", "Route confirmation timeout", 1000, 30000},
		{"mapClose", "timeouts", "Map closing timeout", 1000, 30000},
	}
	if len(TimingLimits) != len(want) {
		t.Fatalf("%d limits", len(TimingLimits))
	}
	for i := range want {
		if TimingLimits[i] != want[i] {
			t.Errorf("limit %d: %+v, want %+v", i, TimingLimits[i], want[i])
		}
		if strings.Contains(strings.ToLower(TimingLimits[i].Label), "enter") {
			t.Errorf("Enter still configurable: %+v", TimingLimits[i])
		}
	}
	// Each range accepts its bounds and refuses one beyond them.
	for _, l := range TimingLimits {
		for v, ok := range map[int]bool{l.Min: true, l.Max: true, l.Min - 1: false, l.Max + 1: false} {
			m := DefaultTargetTiming.Millis()
			*m.field(l.Name) = v
			if _, err := m.Timing(); (err == nil) != ok {
				t.Errorf("%s=%d accepted=%v", l.Name, v, err == nil)
			}
		}
	}
}

// 16 December: a configuration of the first schema is migrated, never
// refused as a whole. Customised in-range values whose meaning is unchanged
// are kept, beforeEnter becomes afterPaste, enterHold is discarded, and
// values left at the old defaults (or now out of range) take the new
// defaults.
func TestMigrateTiming(t *testing.T) {
	// Untouched old defaults: the new defaults throughout.
	old := map[string]int{"mapHold": 150, "mapSettle": 600, "press": 50, "gap": 120, "afterSelect": 1000,
		"beforeEnter": 200, "enterHold": 50, "afterSearch": 1500, "yaw": 150, "mapOpen": 5000, "plot": 8000, "mapClose": 5000}
	if m, kept := MigrateTiming(old); m != DefaultTargetTiming.Millis() || len(kept) != 0 {
		t.Fatalf("defaults: %+v kept %v", m, kept)
	}
	// The maintainer's tuned values of 15 December, plus customised
	// timeouts, an Enter hold and one value now out of range.
	tuned := map[string]int{"mapHold": 60, "mapSettle": 120, "press": 30, "gap": 45, "afterSelect": 110,
		"beforeEnter": 1200, "enterHold": 80, "afterSearch": 150, "yaw": 55, "mapOpen": 6000, "plot": 9000, "mapClose": 7000}
	m, kept := MigrateTiming(tuned)
	want := TimingMillis{MapHold: 60, MapSettle: 120, Press: 30, Gap: 45, AfterSelect: 110, AfterPaste: 1200,
		AfterSearch: 150, Yaw: 55, MapOpen: 6000, Plot: 9000, MapClose: 7000}
	if m != want || len(kept) != 11 {
		t.Fatalf("tuned: %+v kept %v", m, kept)
	}
	if _, err := m.Timing(); err != nil {
		t.Fatal(err)
	}
	// Partial, out-of-range and unknown values: only the valid customised
	// one survives; the rest take the new defaults.
	m, kept = MigrateTiming(map[string]int{"beforeEnter": 15, "gap": 300, "press": 400, "enterHold": 90, "mystery": 7})
	want = DefaultTargetTiming.Millis()
	want.Gap = 300
	if m != want || strings.Join(kept, ",") != "gap" {
		t.Fatalf("partial: %+v kept %v", m, kept)
	}
	if _, err := m.Timing(); err != nil {
		t.Fatal(err)
	}
}
