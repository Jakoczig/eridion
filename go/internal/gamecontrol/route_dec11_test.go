package gamecontrol

import (
	"context"
	"testing"
	"time"
)

// An operation waiting for game focus keeps the key it was armed with. When
// the game's binding for the action changes meanwhile, nothing is sent, also
// when the latest resolved keys agree with the binding files again.
func TestChangedBindingCancelsTheArmedAction(t *testing.T) {
	for name, change := range map[string]func(*Service){
		// The preset was edited: the host follows it and cancels.
		"followed": func(s *Service) { s.SetBindings(Bindings{Gear: "Key_G", Map: "Key_M"}, nil) },
		// The keys moved after arming without SetBindings (another path):
		// the check before input still compares the armed key.
		"silent": func(s *Service) {
			s.mu.Lock()
			s.keys.Gear = "Key_G"
			s.mu.Unlock()
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, input, _, _ := fixture()
			req := Request{ID: "armed-binding-" + name, Action: Gear, Ticket: s.View().Ticket, Acknowledge: true}
			// The binding files agree with whatever keys are current.
			if _, err := s.Start(context.Background(), req, func() bool { return true }, func() bool { return true }); err != nil {
				t.Fatal(err)
			}
			awaitOp(t, s, "waiting_focus")
			change(s)
			input.focus(testGameWindow)
			awaitOp(t, s, "cancelled")
			time.Sleep(20 * time.Millisecond)
			assertNoTap(t, input)
		})
	}
}

// With the Galaxy Map already open, the next stop is copied and no key is
// sent: a tap would close the map.
func TestOpenGalaxyMapIsLeftOpen(t *testing.T) {
	s, input, state, copied := fixture()
	state.change(func(v *Snapshot) { v.GuiFocus = 6 })
	input.focus(testGameWindow)
	if _, err := s.Start(context.Background(), Request{ID: "waypoint-map-open", Action: Route, Ticket: s.View().Ticket, Acknowledge: true}, func() bool { return true }, nil); err != nil {
		t.Fatal(err)
	}
	if got := <-copied; got != "Fixture Beta" {
		t.Fatalf("copied %q", got)
	}
	awaitOp(t, s, "confirmed")
	time.Sleep(20 * time.Millisecond)
	assertNoTap(t, input)
	if v := s.View(); v.Busy || v.Ticket == "" {
		t.Fatalf("the controls were not released: %+v", v)
	}
}

// Preparing the next stop releases the controls as soon as the map opens,
// not after the player plots.
func TestRoutePreparationReleasesPromptly(t *testing.T) {
	s, input, state, copied := fixture()
	s.routeTimeout = time.Minute // the map opening ends it, not the timeout
	input.focus(testGameWindow)
	started := time.Now()
	if _, err := s.Start(context.Background(), Request{ID: "waypoint-prompt", Action: Route, Ticket: s.View().Ticket, Acknowledge: true}, func() bool { return true }, nil); err != nil {
		t.Fatal(err)
	}
	<-copied
	waitTap(t, input, "Key_M")
	state.change(func(v *Snapshot) { v.GuiFocus = 6 })
	awaitOp(t, s, "confirmed")
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("released after %v", elapsed)
	}
	if v := s.View(); v.Busy || v.Ticket == "" {
		t.Fatalf("the controls were not released: %+v", v)
	}
}
