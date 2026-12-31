package gamecontrol

import (
	"context"
	"testing"
	"time"
)

// 13 December: the Galaxy Map key is held for MapKeyHold (one press,
// released by the input); the five ship switches keep their accepted
// instantaneous tap. Maintainer specification of 13 December (later the
// same day): the map key opens the map as the first input of the full
// route-targeting operation; these tests previously ended the operation
// when the map opened.
func TestGalaxyMapKeyIsHeldOnceAndSwitchesStillTap(t *testing.T) {
	s, input, state, _ := fixture()
	newFakeGame(input, state, "9007199254741000")
	input.focus(testGameWindow)
	startRoute(t, s, "waypoint-held-key")
	awaitOp(t, s, "confirmed")
	events := input.sent()
	if keyName(events[0]) != "Key_M" || events[0].hold != MapKeyHold || MapKeyHold < 50*time.Millisecond || MapKeyHold > 250*time.Millisecond {
		t.Fatalf("first input %s held %v", keyName(events[0]), events[0].hold)
	}
	assertNoTap(t, input)

	// A ship switch still taps and is never held.
	sent := len(input.sent())
	req := Request{ID: "gear-still-taps", Action: Gear, Ticket: s.View().Ticket, Acknowledge: true}
	if _, err := s.Start(context.Background(), req, func() bool { return true }, nil); err != nil {
		t.Fatal(err)
	}
	waitTap(t, input, "Key_L")
	if len(input.sent()) != sent {
		t.Fatal("a ship switch held its key")
	}
}

// A map that does not open, or a press Windows refuses, is never repeated
// and nothing else is sent; the controls are released.
func TestGalaxyMapKeyIsNeverRepeated(t *testing.T) {
	for name, holdErr := range map[string]error{"unconfirmed": nil, "refused by Windows": errFake("Windows did not insert the key press")} {
		t.Run(name, func(t *testing.T) {
			s, input, _, _ := fixture()
			input.holdErr = holdErr
			input.focus(testGameWindow)
			startRoute(t, s, "waypoint-once-"+name[:4])
			want := "unconfirmed"
			if holdErr != nil {
				want = "failed"
			}
			awaitOp(t, s, want)
			time.Sleep(50 * time.Millisecond)
			if got := names(input.sent()); len(got) != 1 || got[0] != "Key_M" {
				t.Fatalf("inputs %v", got)
			}
			if v := s.View(); v.Busy || v.Ticket == "" {
				t.Fatalf("the controls were not released: %+v", v)
			}
		})
	}
}
