package gamecontrol

import (
	"context"
	"testing"
	"time"
)

// G4I final refinement, item 2: landing gear, cargo hatch and hardpoints
// use the same armed, Status-confirmed pipeline as lights; hardpoints are
// never offered in supercruise.
func TestGearCargoHatchAndHardpointsAreConfirmedByStatus(t *testing.T) {
	s, input, state, _ := fixture()
	s.keys = Bindings{Gear: "Key_L", Map: "Key_M", CargoScoop: "Key_Home", Hardpoints: "Key_U"}
	allowed := func() bool { return true }
	for _, tc := range []struct {
		action string
		scan   uint16
		can    func(View) bool
		apply  func(*Snapshot)
	}{
		{Gear, ScanCode("Key_L"), func(v View) bool { return v.CanToggleGear }, func(v *Snapshot) { v.GearDown = true }},
		{CargoScoop, ScanCode("Key_Home"), func(v View) bool { return v.CanToggleCargoScoop }, func(v *Snapshot) { v.CargoScoop = true }},
		{Hardpoints, ScanCode("Key_U"), func(v View) bool { return v.CanToggleHardpoints }, func(v *Snapshot) { v.Hardpoints = true }},
	} {
		view := s.View()
		if !tc.can(view) || view.Ticket == "" {
			t.Fatalf("%s unavailable: %+v", tc.action, view)
		}
		op, err := s.Start(context.Background(), Request{ID: "fixture-final-" + tc.action[:5], Action: tc.action, Ticket: view.Ticket, Acknowledge: true}, allowed, nil)
		if err != nil || op.State != "waiting_focus" {
			t.Fatalf("%s: %+v %v", tc.action, op, err)
		}
		input.focus(testGameWindow)
		if got := <-input.tapped; got != tc.scan {
			t.Fatalf("%s sent scan %#x", tc.action, got)
		}
		awaitOp(t, s, "checking")
		state.change(func(v *Snapshot) { tc.apply(v); v.StatusAt = time.Now().Add(time.Second) })
		awaitOp(t, s, "confirmed")
		input.focus(Window{})
		deadline := time.Now().Add(2 * time.Second)
		for s.View().Ticket == "" && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
	}
	state.change(func(v *Snapshot) { v.Supercruise = true; v.StatusAt = time.Now().Add(2 * time.Second) })
	if v := s.View(); v.CanToggleHardpoints || v.CanToggleGear {
		t.Fatalf("hardpoints or gear offered in supercruise: %+v", v)
	}
	if err := s.Configure(Config{Enabled: true}, Bindings{Gear: "Key_L", CargoScoop: "Key_L"}); err == nil {
		t.Fatal("a cargo hatch key shared with the gear key was accepted")
	}
}

func TestNavigationKeysAreExtendedScanCodes(t *testing.T) {
	for key, want := range map[string]uint16{"Key_Home": 0xe047, "Key_Insert": 0xe052, "Key_PageDown": 0xe051} {
		if got := ScanCode(key); got != want || !ExtendedKey(got) {
			t.Fatalf("%s: %#x", key, got)
		}
	}
	if ExtendedKey(ScanCode("Key_L")) {
		t.Fatal("a letter key marked extended")
	}
}

// A plot never sends input. Maintainer specification of 11 December: the
// map stays open for the player; this test previously covered the map-close
// tap that followed a verified plot.
func TestPlottingNeverSendsInput(t *testing.T) {
	s, input, state, copied := fixture()
	input.focus(testGameWindow)
	if _, err := s.Start(context.Background(), Request{ID: "waypoint-closed-map", Action: Route, Ticket: s.View().Ticket, Acknowledge: true}, func() bool { return true }, nil); err != nil {
		t.Fatal(err)
	}
	waitTap(t, input, "Key_M")
	<-copied
	state.change(func(v *Snapshot) { v.GuiFocus = 6 })
	awaitOp(t, s, "confirmed")
	for _, gui := range []int{6, 0} {
		state.change(func(v *Snapshot) { v.GuiFocus = gui; v.PlotDestination, v.PlotAt = v.NextAddress, time.Now() })
		time.Sleep(20 * time.Millisecond)
		assertNoTap(t, input)
	}
}
