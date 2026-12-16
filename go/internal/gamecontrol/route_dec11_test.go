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

// Maintainer specification of 13 December: with the Galaxy Map already
// open its navigation position is unknown, so Route to next stop sends
// nothing and copies nothing (TestTargetingRefusesAnOpenGalaxyMap). These
// tests previously copied the stop and left the open map alone, and ended
// the operation as soon as the map opened.
