package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"
)

// 12 December: Remove route stops following the imported itinerary with
// the revision-checked lifecycle (suspend). The plan, its completed stops
// and the Spansh calculation stay; Import resumes it. Its Auto copy stops,
// and a copy already under way when the route is removed, or when the
// commander changes, never reaches the clipboard (audit: final side
// effect of Auto copy).
func TestRemoveRouteKeepsThePlanAndStopsAutoCopy(t *testing.T) {
	dir := t.TempDir()
	base := time.Now().Add(-5 * time.Second)
	writeGameEvent(t, dir, `{"event":"Fileheader","timestamp":"`+stamp(base)+`","part":1}`)
	writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"`+stamp(base)+`","FID":"SYNTHETIC-A","Commander":"Fixture","Ship":"anaconda","ShipID":7}`)
	writeGameEvent(t, dir, `{"event":"Location","timestamp":"`+stamp(base.Add(time.Second))+`","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`)
	s := startG4IRouteServer(t, dir, t.TempDir(), nil)
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	raw, _ := json.Marshal(map[string]any{"multiple": true, "selected": "SYNTHETIC-A"})
	// Enabling several commanders, then choosing the card, confirms the choice.
	for range 2 {
		if _, e := s.accountRPC(context.Background(), "setGoAccounts", raw); e != nil {
			t.Fatal(e)
		}
	}
	// 13 December (maintainer): Auto copy became Auto-target, which starts
	// the route-targeting operation instead of writing the clipboard. The
	// flow is unchanged; what is observed is each start (the operation
	// itself: internal/gamecontrol/targeting_test.go).
	var mu sync.Mutex
	var copied []string
	var startedAt []time.Time
	a := s.autoCopyState()
	a.ready = func() string { return "" }
	a.cooldown = 300 * time.Millisecond
	a.start = func(_ context.Context, name string, authorized func() bool) error {
		if !authorized() {
			return errors.New("not authorized")
		}
		mu.Lock()
		copied = append(copied, name)
		startedAt = append(startedAt, time.Now())
		mu.Unlock()
		return nil
	}
	got := func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), copied...) }
	_ = startedAt
	s.autoCopyState().wait = 3 * time.Second
	ctx := context.Background()
	csv, _ := json.Marshal(map[string]any{"name": "Fixture plan", "csv": "System Name\nFixture Beta\nFixture Gamma\nFixture Delta\nFixture Epsilon\n"})
	if _, err := s.fieldRPC(ctx, "importGoItinerary", csv); err != nil {
		t.Fatal(err)
	}
	db, _ := s.game.History()
	fid := s.game.FieldCommander()
	plan, err := db.Itinerary(fid, "")
	if err != nil {
		t.Fatal(err)
	}
	on := func() {
		t.Helper()
		raw, _ := json.Marshal(map[string]any{"id": plan.ID, "enabled": true})
		if _, err := s.setAutoCopy(raw); err != nil {
			t.Fatal(err)
		}
	}
	lifecycle := func(action string) error {
		current, err := db.Itinerary(fid, plan.ID)
		if err != nil {
			return err
		}
		raw, _ := json.Marshal(map[string]any{"id": plan.ID, "revision": current.Revision, "action": action, "acknowledge": true})
		_, err = s.spanshRPC("setGoRouteLifecycle", raw, true)
		return err
	}
	on()
	writeGameEvent(t, dir, `{"event":"FSDJump","timestamp":"`+stamp(time.Now())+`","StarSystem":"Fixture Beta","SystemAddress":9007199254740994,"StarPos":[5,0,0]}`)
	deadline := time.Now().Add(3 * time.Second)
	for len(got()) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if c := got(); len(c) != 1 || c[0] != "Fixture Gamma" {
		t.Fatalf("before removal: %v", c)
	}

	// Removed while a copy is under way: the copy is abandoned.
	removed := make(chan error, 1)
	s.autoCopyState().beforeWrite = func() { removed <- lifecycle("suspend") }
	writeGameEvent(t, dir, `{"event":"FSDJump","timestamp":"`+stamp(time.Now())+`","StarSystem":"Fixture Gamma","SystemAddress":9007199254740996,"StarPos":[9,0,0]}`)
	select {
	case err := <-removed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("the copy never reached its final check")
	}
	time.Sleep(300 * time.Millisecond)
	s.autoCopyState().beforeWrite = nil
	if c := got(); len(c) != 1 {
		t.Fatalf("a removed route reached the clipboard: %v", c)
	}
	if _, err := db.Itinerary(fid, ""); err == nil {
		t.Fatal("the route is still followed")
	}
	saved, err := db.Itinerary(fid, plan.ID)
	if err != nil || saved.Active || saved.Completed != 2 || len(saved.Stops) != 4 {
		t.Fatalf("saved plan after removal: active %v, %d of %d (%v)", saved.Active, saved.Completed, len(saved.Stops), err)
	}
	if s.fieldView(true)["plan"] != nil {
		t.Fatal("the removed route is still shown")
	}
	writeGameEvent(t, dir, `{"event":"FSDJump","timestamp":"`+stamp(time.Now())+`","StarSystem":"Fixture Delta","SystemAddress":9007199254740997,"StarPos":[12,0,0]}`)
	time.Sleep(800 * time.Millisecond)
	if c := got(); len(c) != 1 {
		t.Fatalf("Auto copy still ran for a removed route: %v", c)
	}

	// Import resumes it at its progress, with Auto copy off.
	if err := lifecycle("activate"); err != nil {
		t.Fatal(err)
	}
	resumed, err := db.Itinerary(fid, "")
	if err != nil || resumed.ID != plan.ID || resumed.Completed != 2 || s.autoCopyEnabled(plan.ID) {
		t.Fatalf("resumed: %+v %v, Auto copy %v", resumed, err, s.autoCopyEnabled(plan.ID))
	}

	// A commander switch at the moment of the write: nothing is copied.
	on()
	switched := make(chan struct{}, 1)
	s.autoCopyState().beforeWrite = func() { s.accountSwitched("SYNTHETIC-OTHER"); switched <- struct{}{} }
	writeGameEvent(t, dir, `{"event":"FSDJump","timestamp":"`+stamp(time.Now())+`","StarSystem":"Fixture Delta","SystemAddress":9007199254740997,"StarPos":[12,0,0]}`)
	select {
	case <-switched:
	case <-time.After(4 * time.Second):
		t.Fatal("the copy never reached its final check")
	}
	time.Sleep(300 * time.Millisecond)
	if c := got(); len(c) != 1 {
		t.Fatalf("a copy crossed a commander switch: %v", c)
	}
}
