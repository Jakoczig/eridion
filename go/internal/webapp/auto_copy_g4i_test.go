package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gamestate"
)

// G4I final refinement, item 6: Auto copy is one host-owned switch, off by
// default. After a new live arrival it waits for the itinerary to resolve
// the next stop and puts it on the clipboard once; it ignores a Location,
// stops when turned off, and sends no game input.
func TestAutoCopyPreparesTheNextStopOncePerArrival(t *testing.T) {
	dir := t.TempDir()
	base := time.Now().Add(-5 * time.Second)
	writeGameEvent(t, dir, `{"event":"Fileheader","timestamp":"`+stamp(base)+`","part":1}`)
	writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"`+stamp(base)+`","FID":"SYNTHETIC-A","Commander":"Fixture","Ship":"anaconda","ShipID":7}`)
	writeGameEvent(t, dir, `{"event":"Location","timestamp":"`+stamp(base.Add(time.Second))+`","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`)
	s := startG4IRouteServer(t, dir, t.TempDir(), nil)
	// Close the host before the temporary profile is removed (Windows keeps
	// an open database file locked).
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	// The host account is chosen, as on a configured host; live transitions
	// belong to it.
	raw, _ := json.Marshal(map[string]any{"multiple": true, "selected": "SYNTHETIC-A"})
	if _, e := s.accountRPC(context.Background(), "setGoAccounts", raw); e != nil {
		t.Fatal(e)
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
	csv, _ := json.Marshal(map[string]any{"name": "Fixture plan", "csv": "System Name\nFixture Beta\nFixture Gamma\nFixture Delta\n"})
	if _, err := s.fieldRPC(ctx, "importGoItinerary", csv); err != nil {
		t.Fatal(err)
	}
	view := s.fieldView(true)
	plan, _ := view["plan"].(interface{})
	id := ""
	if raw, err := json.Marshal(plan); err == nil {
		var p struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(raw, &p)
		id = p.ID
	}
	if id == "" || view["autoCopy"] != false {
		t.Fatalf("active plan %q, autoCopy %v", id, view["autoCopy"])
	}
	// An arrival with Auto copy off prepares nothing.
	writeGameEvent(t, dir, `{"event":"FSDJump","timestamp":"`+stamp(time.Now())+`","StarSystem":"Fixture Beta","SystemAddress":9007199254740994,"StarPos":[5,0,0]}`)
	time.Sleep(600 * time.Millisecond)
	if c := got(); len(c) != 0 {
		t.Fatalf("Auto copy off copied %v", c)
	}
	on, _ := json.Marshal(map[string]any{"id": id, "enabled": true})
	if v, err := s.setAutoCopy(on); err != nil || v.(map[string]any)["autoCopy"] != true {
		t.Fatalf("enable: %v %v", v, err)
	}
	writeGameEvent(t, dir, `{"event":"FSDJump","timestamp":"`+stamp(time.Now())+`","StarSystem":"Fixture Gamma","SystemAddress":9007199254740996,"StarPos":[9,0,0]}`)
	deadline := time.Now().Add(3 * time.Second)
	for len(got()) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if c := got(); len(c) != 1 || c[0] != "Fixture Delta" {
		t.Fatalf("after arriving at Gamma, copied %v; want [Fixture Delta]", c)
	}
	// The same arrival handled twice (two terminals, a repeated push) still
	// prepares once.
	name, address := s.game.SystemIdentity()
	_ = name
	s.autoCopyArrival(ctx, gamestate.LegacyTransition{Event: "FSDJump", SystemAddress: address})
	s.autoCopyArrival(ctx, gamestate.LegacyTransition{Event: "FSDJump", SystemAddress: address})
	time.Sleep(800 * time.Millisecond)
	if c := got(); len(c) != 1 {
		t.Fatalf("a duplicate arrival prepared again: %v", c)
	}
	// A Location (login, respawn) is not an arrival.
	writeGameEvent(t, dir, `{"event":"Location","timestamp":"`+stamp(time.Now())+`","StarSystem":"Fixture Gamma","SystemAddress":9007199254740996,"StarPos":[9,0,0]}`)
	time.Sleep(600 * time.Millisecond)
	if c := got(); len(c) != 1 {
		t.Fatalf("a Location prepared again: %v", c)
	}
	// An arrival the itinerary never confirms (the host is in another
	// system) aborts when the wait expires: the unresolved snapshot still
	// names a next stop, and it must not reach the clipboard.
	s.autoCopyState().wait = 400 * time.Millisecond
	s.autoCopyArrival(ctx, gamestate.LegacyTransition{Event: "FSDJump", SystemAddress: "9007199254749999"})
	time.Sleep(900 * time.Millisecond)
	if c := got(); len(c) != 1 {
		t.Fatalf("an unconfirmed arrival prepared a stale stop: %v", c)
	}
	s.autoCopyState().mu.Lock()
	outcome := s.autoCopyState().last
	s.autoCopyState().mu.Unlock()
	if outcome != "aborted: the itinerary did not confirm the arrival in time" {
		t.Fatalf("unconfirmed arrival outcome %q", outcome)
	}
	s.autoCopyState().wait = 3 * time.Second
	off, _ := json.Marshal(map[string]any{"id": id, "enabled": false})
	if _, err := s.setAutoCopy(off); err != nil {
		t.Fatal(err)
	}
	writeGameEvent(t, dir, `{"event":"FSDJump","timestamp":"`+stamp(time.Now())+`","StarSystem":"Fixture Delta","SystemAddress":9007199254740997,"StarPos":[12,0,0]}`)
	time.Sleep(800 * time.Millisecond)
	if c := got(); len(c) != 1 {
		t.Fatalf("Auto copy off prepared again: %v", c)
	}
	if _, err := s.setAutoCopy([]byte(`{"id":"other","enabled":true}`)); err == nil {
		t.Fatal("Auto copy accepted a route that is not active")
	}
}
