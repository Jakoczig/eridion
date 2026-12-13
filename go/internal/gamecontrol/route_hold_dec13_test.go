package gamecontrol

import (
	"context"
	"errors"
	"testing"
	"time"
)

// holdingInput is a fake Windows input that can hold a key (Holder).
type holdingInput struct {
	*fakeGameInput
	holds   chan time.Duration
	holdErr error
}

func (h *holdingInput) Hold(expected Window, scan uint16, hold time.Duration) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if expected != h.window {
		return errors.New("game lost focus")
	}
	h.holds <- hold
	return h.holdErr
}

func holdingFixture() (*Service, *holdingInput, *fakeActionContext, chan string) {
	_, base, state, copied := fixture()
	input := &holdingInput{fakeGameInput: base, holds: make(chan time.Duration, 8)}
	copy := func(system string) error { copied <- system; return nil }
	s := New(input, copy, state.read, Config{Enabled: true}, Bindings{Gear: "Key_L", Map: "Key_M"}, func(Config) error { return nil })
	s.poll = 2 * time.Millisecond
	s.focusTimeout = 500 * time.Millisecond
	s.gearTimeout = 150 * time.Millisecond
	s.routeTimeout = 150 * time.Millisecond
	return s, input, state, copied
}

// 13 December: Route to next stop holds the Galaxy Map key for MapKeyHold
// (one press, released by the input), and only that action does: the five
// ship switches keep their accepted instantaneous tap.
func TestGalaxyMapKeyIsHeldOnceAndSwitchesStillTap(t *testing.T) {
	s, input, state, copied := holdingFixture()
	input.focus(testGameWindow)
	if _, err := s.Start(context.Background(), Request{ID: "waypoint-held-key", Action: Route, Ticket: s.View().Ticket, Acknowledge: true}, func() bool { return true }, nil); err != nil {
		t.Fatal(err)
	}
	if got := <-copied; got != "Fixture Beta" {
		t.Fatalf("copied %q", got)
	}
	select {
	case hold := <-input.holds:
		if hold != MapKeyHold || hold < 50*time.Millisecond || hold > 250*time.Millisecond {
			t.Fatalf("hold %v", hold)
		}
	case <-time.After(time.Second):
		t.Fatal("the map key was not held")
	}
	state.change(func(v *Snapshot) { v.GuiFocus = 6 })
	awaitOp(t, s, "confirmed")
	assertNoTap(t, input.fakeGameInput)
	if len(input.holds) != 0 {
		t.Fatal("the map key was sent twice")
	}

	// A ship switch still taps.
	req := Request{ID: "gear-still-taps", Action: Gear, Ticket: s.View().Ticket, Acknowledge: true}
	state.change(func(v *Snapshot) { v.GuiFocus = 0 })
	if _, err := s.Start(context.Background(), req, func() bool { return true }, nil); err != nil {
		t.Fatal(err)
	}
	waitTap(t, input.fakeGameInput, "Key_L")
	if len(input.holds) != 0 {
		t.Fatal("a ship switch held its key")
	}
}

// An unconfirmed or failed press is never repeated, and the controls are
// released; an already open map gets no input at all.
func TestGalaxyMapKeyIsNeverRepeated(t *testing.T) {
	for name, holdErr := range map[string]error{"unconfirmed": nil, "refused by Windows": errors.New("Windows did not insert the key press")} {
		t.Run(name, func(t *testing.T) {
			s, input, _, copied := holdingFixture()
			input.holdErr = holdErr
			input.focus(testGameWindow)
			if _, err := s.Start(context.Background(), Request{ID: "waypoint-once-" + name[:4], Action: Route, Ticket: s.View().Ticket, Acknowledge: true}, func() bool { return true }, nil); err != nil {
				t.Fatal(err)
			}
			<-copied
			<-input.holds
			want := "unconfirmed"
			if holdErr != nil {
				want = "failed"
			}
			awaitOp(t, s, want)
			time.Sleep(50 * time.Millisecond)
			if len(input.holds) != 0 {
				t.Fatal("the map key was repeated")
			}
			if v := s.View(); v.Busy || v.Ticket == "" {
				t.Fatalf("the controls were not released: %+v", v)
			}
		})
	}
	t.Run("map already open", func(t *testing.T) {
		s, input, state, copied := holdingFixture()
		state.change(func(v *Snapshot) { v.GuiFocus = 6 })
		input.focus(testGameWindow)
		if _, err := s.Start(context.Background(), Request{ID: "waypoint-open-map", Action: Route, Ticket: s.View().Ticket, Acknowledge: true}, func() bool { return true }, nil); err != nil {
			t.Fatal(err)
		}
		<-copied
		awaitOp(t, s, "confirmed")
		time.Sleep(20 * time.Millisecond)
		if len(input.holds) != 0 {
			t.Fatal("an open map was toggled")
		}
	})
}
