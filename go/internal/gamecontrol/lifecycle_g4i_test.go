package gamecontrol

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

var allToggles = []struct {
	action string
	key    string
	can    func(View) bool
	flip   func(*Snapshot)
	on     func(Snapshot) bool
}{
	{Lights, "Key_K", func(v View) bool { return v.CanToggleLights }, func(v *Snapshot) { v.LightsOn = !v.LightsOn }, func(v Snapshot) bool { return v.LightsOn }},
	{NightVision, "Key_N", func(v View) bool { return v.CanToggleNightVision }, func(v *Snapshot) { v.NightVision = !v.NightVision }, func(v Snapshot) bool { return v.NightVision }},
	{Gear, "Key_L", func(v View) bool { return v.CanToggleGear }, func(v *Snapshot) { v.GearDown = !v.GearDown }, func(v Snapshot) bool { return v.GearDown }},
	{CargoScoop, "Key_Home", func(v View) bool { return v.CanToggleCargoScoop }, func(v *Snapshot) { v.CargoScoop = !v.CargoScoop }, func(v Snapshot) bool { return v.CargoScoop }},
	{Hardpoints, "Key_U", func(v View) bool { return v.CanToggleHardpoints }, func(v *Snapshot) { v.Hardpoints = !v.Hardpoints }, func(v Snapshot) bool { return v.Hardpoints }},
}

func allKeys() Bindings {
	return Bindings{Gear: "Key_L", Map: "Key_M", Lights: "Key_K", NightVision: "Key_N", CargoScoop: "Key_Home", Hardpoints: "Key_U", Target: readyTarget}
}

// Physical finding of 11 December: a control could be switched on but not
// off again. Every toggle runs ten on/off cycles; the moment an operation
// reads as finished, the same view carries the ticket for the next click.
// Elite stamps Status in whole seconds, so several cycles share one stamp.
func TestTogglesRepeatWithoutLeavingThePage(t *testing.T) {
	for _, tc := range allToggles {
		t.Run(tc.action, func(t *testing.T) {
			s, input, state, _ := fixture()
			s.keys = allKeys()
			input.focus(testGameWindow)
			stamp := time.Now().Truncate(time.Second)
			state.change(func(v *Snapshot) { v.StatusAt = stamp })
			want := false
			for i := range 20 {
				view := s.View()
				if !tc.can(view) || view.Ticket == "" {
					t.Fatalf("click %d unavailable: %+v", i+1, view)
				}
				if _, err := s.Start(context.Background(), Request{ID: fmt.Sprintf("cycle-%s-%04d", tc.action[:6], i), Action: tc.action, Ticket: view.Ticket, Acknowledge: true}, func() bool { return true }, nil); err != nil {
					t.Fatalf("click %d: %v", i+1, err)
				}
				waitTap(t, input, tc.key)
				want = !want
				state.change(func(v *Snapshot) {
					tc.flip(v)
					// A new Status write the host accepted, also when the
					// game stamps it in the same second as the previous one.
					v.StatusSeq++
					if now := time.Now().Truncate(time.Second); now.After(v.StatusAt) {
						v.StatusAt = now
					}
				})
				deadline := time.Now().Add(time.Second)
				for view = s.View(); view.Operation.State == "waiting_focus" || view.Operation.State == "checking"; view = s.View() {
					if time.Now().After(deadline) {
						t.Fatalf("click %d never finished: %+v", i+1, view.Operation)
					}
				}
				if view.Operation.State != "confirmed" || view.Busy || view.Ticket == "" || !tc.can(view) {
					t.Fatalf("click %d finished as %+v, busy %v, ticket %v", i+1, view.Operation, view.Busy, view.Ticket != "")
				}
				if tc.on(state.read()) != want {
					t.Fatalf("click %d left the wrong state", i+1)
				}
			}
			assertNoTap(t, input)
		})
	}
}

// Elite writes Status only when something changes. An hour-old Status of a
// running session is still the ship's state; only the session, the focused
// game window and the flight conditions decide.
func TestUnchangedStatusKeepsControlsAvailable(t *testing.T) {
	s, _, state, _ := fixture()
	s.keys = allKeys()
	state.change(func(v *Snapshot) { v.StatusAt = time.Now().Add(-time.Hour) })
	v := s.View()
	for _, tc := range allToggles {
		if !tc.can(v) {
			t.Errorf("%s unavailable: %q", tc.action, v.Unavailable[tc.action])
		}
	}
	if !v.CanPrepareRoute {
		t.Errorf("route unavailable: %q", v.Unavailable[Route])
	}
	// Changed on 12 December (physical evidence): the game's clock ran about
	// 13 s ahead of the PC's, and a Status "from the future" disabled every
	// control. A Status ahead of the PC clock is now current; this
	// previously expected the controls withdrawn.
	state.change(func(v *Snapshot) { v.StatusAt = time.Now().Add(time.Minute) })
	if v = s.View(); v.Ticket == "" || !v.CanToggleLights {
		t.Errorf("a Status ahead of the PC clock withdrew the controls: %+v", v.Unavailable)
	}
	for name, change := range map[string]func(*Snapshot){
		"no Status":  func(v *Snapshot) { v.StatusAt = time.Time{} },
		"no session": func(v *Snapshot) { v.StatusAt, v.Session = time.Now(), "" },
	} {
		state.change(change)
		if v = s.View(); v.Ticket != "" || v.CanToggleLights {
			t.Errorf("%s: controls offered", name)
		}
	}
}

// An unconfirmed or failed input is never repeated by itself, and its click
// is spent; the player can deliberately click again.
func TestManualRetryNeedsANewClick(t *testing.T) {
	for _, action := range []string{Lights, Route} {
		s, input, _, copied := fixture()
		s.keys = allKeys()
		input.focus(testGameWindow)
		key := "Key_K"
		if action == Route {
			key = "Key_M"
		}
		first := Request{ID: "retry-first-click", Action: action, Ticket: s.View().Ticket, Acknowledge: true}
		if _, err := s.Start(context.Background(), first, func() bool { return true }, nil); err != nil {
			t.Fatal(err)
		}
		sentKey := func() {
			t.Helper()
			if action != Route {
				waitTap(t, input, key)
				return
			}
			// 13 December: Route to next stop holds the map key as the
			// first input of the targeting operation (previously a tap).
			deadline := time.Now().Add(time.Second)
			for len(input.sent()) == 0 && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if got := names(input.sent()); len(got) == 0 || got[len(got)-1] != key {
				t.Fatalf("route input %v", got)
			}
		}
		sentKey()
		if action == Route {
			// A map that does not open within a few seconds ends the
			// operation as unconfirmed; nothing else is sent.
			<-copied
		}
		awaitOp(t, s, "unconfirmed")
		time.Sleep(20 * time.Millisecond)
		assertNoTap(t, input)
		inputs := len(input.sent())
		stale := first
		stale.ID = "retry-stale-ticket"
		if _, err := s.Start(context.Background(), stale, func() bool { return true }, nil); err == nil {
			t.Fatalf("%s: a spent ticket was accepted", action)
		}
		assertNoTap(t, input)
		if len(input.sent()) != inputs {
			t.Fatalf("%s: input repeated without a click", action)
		}
		again := Request{ID: "retry-second-click", Action: action, Ticket: s.View().Ticket, Acknowledge: true}
		if _, err := s.Start(context.Background(), again, func() bool { return true }, nil); err != nil {
			t.Fatalf("%s: a deliberate retry was refused: %v", action, err)
		}
		sentKey()
		if action == Route {
			if got := <-copied; got != "Fixture Beta" {
				t.Fatalf("retry copied %q", got)
			}
		}
		s.Cancel()
	}
}

// Each control says why it is unavailable: a gameplay rule, a missing key
// and an open game panel are different things.
func TestUnavailableControlsSayWhy(t *testing.T) {
	s, _, state, _ := fixture()
	s.SetBindings(Bindings{Gear: "Key_L", Lights: "Key_K", NightVision: "Key_N", CargoScoop: "Key_Home", Target: readyTarget}, map[string]string{Hardpoints: "Bound only to a controller"})
	for _, tc := range []struct {
		name   string
		change func(*Snapshot)
		want   map[string]string // "" means available
	}{
		{"normal flight", func(*Snapshot) {}, map[string]string{Lights: "", Gear: "", CargoScoop: "", Hardpoints: "controller", Route: "Galaxy Map key"}},
		{"supercruise", func(v *Snapshot) { v.Supercruise = true }, map[string]string{Lights: "", NightVision: "", Gear: "supercruise", CargoScoop: "supercruise"}},
		{"landed", func(v *Snapshot) { v.Landed = true }, map[string]string{Lights: "", NightVision: "", Gear: "landed", CargoScoop: ""}},
		{"docked", func(v *Snapshot) { v.Docked = true }, map[string]string{Lights: "", Gear: "docked", CargoScoop: "docked"}},
		{"panel open", func(v *Snapshot) { v.GuiFocus = 2 }, map[string]string{Lights: "panel", Gear: "panel"}},
		// 13 December: Route to next stop no longer works into an open map
		// (previously available: it copied the stop). These bindings have no
		// map key, which is reported first; with one it asks to close the
		// map (TestTargetingRefusesAnOpenGalaxyMap).
		{"map open", func(v *Snapshot) { v.GuiFocus = 6 }, map[string]string{Lights: "panel", Route: "Galaxy Map key"}},
		{"no next stop", func(v *Snapshot) { v.GuiFocus, v.RouteIdentity, v.RouteNote = 6, "", "No active itinerary" }, map[string]string{Route: "No active itinerary"}},
		{"not flying", func(v *Snapshot) { v.Ready, v.Blocked = false, "Only while you fly your ship" }, map[string]string{Lights: "fly your ship", Route: "fly your ship"}},
	} {
		base := state.read()
		state.change(tc.change)
		v := s.View()
		for action, want := range tc.want {
			got := v.Unavailable[action]
			if (want == "") != (got == "") || !strings.Contains(got, want) {
				t.Errorf("%s: %s says %q, want %q", tc.name, action, got, want)
			}
		}
		state.change(func(v *Snapshot) { *v = base })
	}
}
