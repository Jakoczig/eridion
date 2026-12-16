package gamecontrol

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeGameInput struct {
	mu     sync.Mutex
	window Window
	tapErr error
	tapped chan uint16
	// 13 December: held keys and pastes of the route-targeting operation,
	// in order. onInput models the game's reaction (map opens, route plots).
	events   []inputEvent
	holdErr  error
	pasteErr error
	onInput  func(inputEvent)
}

type inputEvent struct {
	kind string // "hold" or "paste"
	scan uint16
	hold time.Duration
	at   time.Time
}

func (f *fakeGameInput) Hold(expected Window, scan uint16, hold time.Duration) error {
	return f.record(expected, inputEvent{kind: "hold", scan: scan, hold: hold, at: time.Now()}, &f.holdErr)
}

func (f *fakeGameInput) Paste(expected Window, hold time.Duration) error {
	return f.record(expected, inputEvent{kind: "paste", hold: hold, at: time.Now()}, &f.pasteErr)
}

func (f *fakeGameInput) record(expected Window, e inputEvent, failure *error) error {
	f.mu.Lock()
	if expected != f.window {
		f.mu.Unlock()
		return errors.New("game lost focus")
	}
	f.events = append(f.events, e)
	err, react := *failure, f.onInput
	f.mu.Unlock()
	if err == nil && react != nil {
		react(e)
	}
	return err
}

func (f *fakeGameInput) sent() []inputEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]inputEvent(nil), f.events...)
}

func (f *fakeGameInput) Foreground() Window {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.window
}

func (f *fakeGameInput) focus(window Window) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.window = window
}

func (f *fakeGameInput) Tap(expected Window, scan uint16) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if expected != f.window {
		return errors.New("game lost focus")
	}
	f.tapped <- scan
	return f.tapErr
}

type fakeActionContext struct {
	mu   sync.Mutex
	view Snapshot
}

func (f *fakeActionContext) read() Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.view
}

// change applies a new game state. A changed StatusAt models a Status
// observation the host accepted, which gamestate numbers; a change without
// one (stale evidence) keeps the number. Same-second observations number
// themselves explicitly (StatusSeq).
func (f *fakeActionContext) change(apply func(*Snapshot)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	before, seq := f.view.StatusAt, f.view.StatusSeq
	apply(&f.view)
	if !f.view.StatusAt.Equal(before) && f.view.StatusSeq == seq {
		f.view.StatusSeq++
	}
}

func fixture() (*Service, *fakeGameInput, *fakeActionContext, chan string) {
	input := &fakeGameInput{tapped: make(chan uint16, 8)}
	state := &fakeActionContext{view: Snapshot{
		Epoch: 1, Commander: "synthetic", Session: "test", System: "9007199254740128",
		Ready: true, StatusAt: time.Now().Add(-time.Second),
		RouteIdentity: "plan/0", NextName: "Fixture Beta", NextAddress: "9007199254741000",
	}}
	copied := make(chan string, 8)
	copy := func(system string) error { copied <- system; return nil }
	service := New(input, copy, state.read, Config{Enabled: true}, Bindings{Gear: "Key_L", Map: "Key_M", Target: readyTarget}, func(Config) error { return nil })
	service.poll = 2 * time.Millisecond
	service.focusTimeout = 500 * time.Millisecond
	service.gearTimeout = 150 * time.Millisecond
	service.timing = fastTiming
	return service, input, state, copied
}

var testGameWindow = Window{Handle: 1, Process: 1}

func awaitOp(t *testing.T, s *Service, want string) Operation {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		view := s.View()
		if view.Operation != nil && view.Operation.State == want {
			return *view.Operation
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("operation didn't become %s: %+v", want, s.View().Operation)
	return Operation{}
}

func waitTap(t *testing.T, input *fakeGameInput, want string) {
	t.Helper()
	select {
	case got := <-input.tapped:
		if got != ScanCode(want) {
			t.Fatalf("unexpected key 0x%x", got)
		}
	case <-time.After(time.Second):
		t.Fatal("no recorded synthetic input")
	}
}

func assertNoTap(t *testing.T, input *fakeGameInput) {
	t.Helper()
	select {
	case scan := <-input.tapped:
		t.Fatalf("unexpected input 0x%x", scan)
	default:
	}
}

func TestG4FGearNeedsFreshEvidenceAndDoesNotReplay(t *testing.T) {
	s, input, state, _ := fixture()
	view := s.View()
	if !view.CanToggleGear || view.Ticket == "" {
		t.Fatalf("valid synthetic flight denied: %+v", view)
	}
	req := Request{ID: "synthetic-gear-one", Action: Gear, Ticket: view.Ticket, Acknowledge: true}
	authorized := func() bool { return true }
	if _, err := s.Start(context.Background(), req, authorized, nil); err != nil {
		t.Fatal(err)
	}
	if op, err := s.Start(context.Background(), req, authorized, nil); err != nil || op.State != "waiting_focus" {
		t.Fatalf("duplicate didn't reuse reservation: %+v %v", op, err)
	}
	req2 := req
	req2.ID = "synthetic-other-display"
	if _, err := s.Start(context.Background(), req2, authorized, nil); err == nil {
		t.Fatal("second display entered the host executor while it was busy")
	}
	assertNoTap(t, input)
	input.focus(testGameWindow)
	waitTap(t, input, "Key_L")
	awaitOp(t, s, "checking")
	state.change(func(v *Snapshot) { v.GearDown = true })
	time.Sleep(10 * time.Millisecond)
	if s.View().Operation.State != "checking" {
		t.Fatal("stale Status confirmed the action")
	}
	state.change(func(v *Snapshot) { v.StatusAt = time.Now() })
	awaitOp(t, s, "confirmed")
	if op, err := s.Start(context.Background(), req, authorized, nil); err != nil || op.State != "confirmed" {
		t.Fatalf("duplicate didn't retain outcome: %+v %v", op, err)
	}
	assertNoTap(t, input)
}

func TestG4FUnacknowledgedGearIsSingleUse(t *testing.T) {
	s, input, _, _ := fixture()
	input.focus(testGameWindow)
	req := Request{ID: "gear-unconfirmed", Action: Gear, Ticket: s.View().Ticket, Acknowledge: true}
	if _, err := s.Start(context.Background(), req, func() bool { return true }, nil); err != nil {
		t.Fatal(err)
	}
	waitTap(t, input, "Key_L")
	awaitOp(t, s, "unconfirmed")
	req.ID = "gear-must-not-repeat"
	if _, err := s.Start(context.Background(), req, func() bool { return true }, nil); err == nil {
		t.Fatal("accepted another toggle against unchanged flight evidence")
	}
	assertNoTap(t, input)
}

func TestG4FCancelConditionsLeaveGameplayUntouched(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Service, *fakeActionContext, *atomic.Bool, context.CancelFunc)
	}{
		{"commander switched", func(_ *Service, state *fakeActionContext, _ *atomic.Bool, _ context.CancelFunc) {
			state.change(func(v *Snapshot) { v.Commander = "other" })
		}},
		{"waypoint changed", func(_ *Service, state *fakeActionContext, _ *atomic.Bool, _ context.CancelFunc) {
			state.change(func(v *Snapshot) { v.RouteIdentity = "plan/1" })
		}},
		{"launcher disabled", func(s *Service, _ *fakeActionContext, _ *atomic.Bool, _ context.CancelFunc) {
			_ = s.Configure(Config{}, Bindings{})
		}},
		{"pairing revoked", func(_ *Service, _ *fakeActionContext, grant *atomic.Bool, _ context.CancelFunc) { grant.Store(false) }},
		{"socket disconnected", func(_ *Service, _ *fakeActionContext, _ *atomic.Bool, cancel context.CancelFunc) { cancel() }},
		{"emergency stop", func(s *Service, _ *fakeActionContext, _ *atomic.Bool, _ context.CancelFunc) { s.Cancel() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, input, state, copied := fixture()
			var grant atomic.Bool
			grant.Store(true)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			req := Request{ID: "synthetic-route", Action: Route, Ticket: s.View().Ticket, Acknowledge: true}
			if _, err := s.Start(ctx, req, grant.Load, nil); err != nil {
				t.Fatal(err)
			}
			tc.change(s, state, &grant, cancel)
			input.focus(testGameWindow)
			awaitOp(t, s, "cancelled")
			assertNoTap(t, input)
			select {
			case system := <-copied:
				t.Fatalf("unexpected clipboard write %s", system)
			default:
			}
		})
	}
}

func TestG4FBindingChangeFocusLossAndBlockedInput(t *testing.T) {
	t.Run("binding changed", func(t *testing.T) {
		s, input, _, _ := fixture()
		input.focus(testGameWindow)
		req := Request{ID: "binding-changed", Action: Gear, Ticket: s.View().Ticket, Acknowledge: true}
		if _, err := s.Start(context.Background(), req, func() bool { return true }, func() bool { return false }); err != nil {
			t.Fatal(err)
		}
		awaitOp(t, s, "cancelled")
		assertNoTap(t, input)
	})
	t.Run("focus lost after input", func(t *testing.T) {
		s, input, _, _ := fixture()
		input.focus(testGameWindow)
		req := Request{ID: "game-focus-loss", Action: Gear, Ticket: s.View().Ticket, Acknowledge: true}
		if _, err := s.Start(context.Background(), req, func() bool { return true }, nil); err != nil {
			t.Fatal(err)
		}
		waitTap(t, input, "Key_L")
		input.focus(Window{})
		awaitOp(t, s, "cancelled")
		assertNoTap(t, input)
	})
	t.Run("held modifier blocks driver", func(t *testing.T) {
		s, input, _, _ := fixture()
		input.tapErr = errors.New("held modifier")
		input.focus(testGameWindow)
		req := Request{ID: "modifier-conflict", Action: Gear, Ticket: s.View().Ticket, Acknowledge: true}
		if _, err := s.Start(context.Background(), req, func() bool { return true }, nil); err != nil {
			t.Fatal(err)
		}
		waitTap(t, input, "Key_L")
		awaitOp(t, s, "failed")
		assertNoTap(t, input)
	})
}

// Maintainer specification of 13 December: Route to next stop is the full
// targeting operation, confirmed only by a new NavRoute that ends at the
// host's waypoint. This test previously expected the operation to end when
// the map opened (11 December). An earlier route, here to another system,
// is never evidence for the new one.
func TestG4FRouteUsesHostWaypointAndOnlyFreshDestinationEvidence(t *testing.T) {
	s, input, state, copied := fixture()
	state.change(func(v *Snapshot) { v.PlotDestination, v.PlotAt = "9007199254749999", time.Now().Add(-time.Minute) })
	newFakeGame(input, state, "")
	input.focus(testGameWindow)
	req := Request{ID: "waypoint-preparation", Action: Route, Ticket: s.View().Ticket, Acknowledge: true}
	if _, err := s.Start(context.Background(), req, func() bool { return true }, nil); err != nil {
		t.Fatal(err)
	}
	if got := <-copied; got != "Fixture Beta" {
		t.Fatalf("copied unexpected system %q", got)
	}
	awaitOp(t, s, "unconfirmed")
	if state.read().GuiFocus != 6 {
		t.Fatal("closed the map without a confirmed route")
	}
	assertNoTap(t, input)
}
