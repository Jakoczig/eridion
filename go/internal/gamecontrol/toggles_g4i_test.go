package gamecontrol

import (
	"context"
	"testing"
	"time"
)

// G4I item 10: ship lights and night vision use the typed, armed,
// binding-aware pipeline: one key per click, sent only to the focused game,
// confirmed only by a newer Status with the changed flag.
func TestLightsAndNightVisionAreConfirmedByStatus(t *testing.T) {
	s, input, state, _ := fixture()
	s.keys = Bindings{Gear: "Key_L", Map: "Key_M", Lights: "Key_K", NightVision: "Key_N"}
	allowed := func() bool { return true }
	for _, tc := range []struct {
		action string
		scan   uint16
		apply  func(*Snapshot)
	}{
		{Lights, ScanCode("Key_K"), func(v *Snapshot) { v.LightsOn = true }},
		{NightVision, ScanCode("Key_N"), func(v *Snapshot) { v.NightVision = true }},
	} {
		view := s.View()
		if !view.CanToggleLights || !view.CanToggleNightVision || view.Ticket == "" {
			t.Fatalf("%s unavailable: %+v", tc.action, view)
		}
		op, err := s.Start(context.Background(), Request{ID: "fixture-" + tc.action[:6] + "-0001", Action: tc.action, Ticket: view.Ticket, Acknowledge: true}, allowed, nil)
		if err != nil || op.State != "waiting_focus" {
			t.Fatalf("%s: %+v %v", tc.action, op, err)
		}
		// A second click on the same ticket is refused: one action per click.
		if _, err := s.Start(context.Background(), Request{ID: "fixture-" + tc.action[:6] + "-0002", Action: tc.action, Ticket: view.Ticket, Acknowledge: true}, allowed, nil); err == nil {
			t.Fatalf("%s: a second action ran on the same click", tc.action)
		}
		input.focus(testGameWindow)
		if got := <-input.tapped; got != tc.scan {
			t.Fatalf("%s sent scan %#x", tc.action, got)
		}
		awaitOp(t, s, "checking")
		state.change(func(v *Snapshot) { tc.apply(v); v.StatusAt = time.Now().Add(time.Second) })
		awaitOp(t, s, "confirmed")
		input.focus(Window{})
		// The finished operation releases its slot just after recording the
		// confirmation; the next click needs the fresh ticket.
		deadline := time.Now().Add(2 * time.Second)
		for s.View().Ticket == "" && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
	}
	if v := s.View(); !v.LightsOn || !v.NightVisionOn {
		t.Fatalf("Status-confirmed state not reported: %+v", v)
	}
}

func TestToggleWithoutKeyboardBindingIsUnavailable(t *testing.T) {
	s, _, _, _ := fixture()
	if v := s.View(); v.CanToggleLights || v.CanToggleNightVision {
		t.Fatalf("toggles offered without a keyboard binding: %+v", v)
	}
	view := s.View()
	if _, err := s.Start(context.Background(), Request{ID: "fixture-lights-nokey", Action: Lights, Ticket: view.Ticket, Acknowledge: true}, func() bool { return true }, nil); err == nil {
		t.Fatal("lights ran without a binding")
	}
	if err := s.Configure(Config{Enabled: true}, Bindings{Gear: "Key_L", Lights: "Key_L"}); err == nil {
		t.Fatal("conflicting bindings accepted")
	}
}
