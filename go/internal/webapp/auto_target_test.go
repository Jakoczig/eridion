package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
)

// Auto-target (13 December): only after the launcher setup; one attempt at
// least the cooldown after a live arrival at the next planned waypoint;
// never for an intermediate jump; abandoned when switched off meanwhile.
func TestAutoTargetArrivalLifecycle(t *testing.T) {
	if AutoTargetCooldown != 5*time.Second {
		t.Fatalf("cooldown %v", AutoTargetCooldown)
	}
	dir := t.TempDir()
	base := time.Now().Add(-5 * time.Second)
	writeGameEvent(t, dir, `{"event":"Fileheader","timestamp":"`+stamp(base)+`","part":1}`)
	writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"`+stamp(base)+`","FID":"SYNTHETIC-A","Commander":"Fixture","Ship":"anaconda","ShipID":7}`)
	writeGameEvent(t, dir, `{"event":"Location","timestamp":"`+stamp(base.Add(time.Second))+`","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`)
	s := startG4IRouteServer(t, dir, t.TempDir(), nil)
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	raw, _ := json.Marshal(map[string]any{"multiple": true, "selected": "SYNTHETIC-A"})
	if _, e := s.accountRPC(context.Background(), "setGoAccounts", raw); e != nil {
		t.Fatal(e)
	}
	a := s.autoCopyState()
	a.wait = 3 * time.Second
	a.cooldown = 700 * time.Millisecond
	var mu sync.Mutex
	var started []string
	var at []time.Time
	a.start = func(_ context.Context, next string, authorized func() bool) error {
		if !authorized() {
			return errors.New("not authorized")
		}
		mu.Lock()
		defer mu.Unlock()
		started, at = append(started, next), append(at, time.Now())
		return nil
	}
	count := func() int { mu.Lock(); defer mu.Unlock(); return len(started) }
	outcome := func() string { a.mu.Lock(); defer a.mu.Unlock(); return a.last }
	ctx := context.Background()
	csv, _ := json.Marshal(map[string]any{"name": "Fixture plan", "csv": "System Name\nFixture Beta\nFixture Gamma\nFixture Delta\nFixture Epsilon\n"})
	if _, err := s.fieldRPC(ctx, "importGoItinerary", csv); err != nil {
		t.Fatal(err)
	}
	db, _ := s.game.History()
	plan, err := db.Itinerary(s.game.FieldCommander(), "")
	if err != nil {
		t.Fatal(err)
	}
	on, _ := json.Marshal(map[string]any{"id": plan.ID, "enabled": true})

	// Without the launcher setup it cannot be switched on.
	a.ready = func() string { return gamecontrol.SetUpFirst }
	if _, err := s.setAutoCopy(on); err == nil || err.Error() != gamecontrol.SetUpFirst {
		t.Fatalf("%v", err)
	}
	if v := s.fieldView(true); v["autoTargetReady"] == true || v["autoTargetNote"] != gamecontrol.SetUpFirst {
		t.Fatalf("view %v %v", v["autoTargetReady"], v["autoTargetNote"])
	}
	a.ready = func() string { return "" }
	if _, err := s.setAutoCopy(on); err != nil {
		t.Fatal(err)
	}

	// Arrival at the next waypoint: one start, not before the cooldown.
	arrived := time.Now()
	writeGameEvent(t, dir, `{"event":"FSDJump","timestamp":"`+stamp(time.Now())+`","StarSystem":"Fixture Beta","SystemAddress":9007199254740994,"StarPos":[5,0,0]}`)
	deadline := time.Now().Add(4 * time.Second)
	for count() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	if len(started) != 1 || started[0] != "Fixture Gamma" || at[0].Sub(arrived) < a.cooldown {
		t.Fatalf("started %v at %v after the arrival", started, at)
	}
	mu.Unlock()

	// An intermediate jump of a longer in-game route: nothing.
	writeGameEvent(t, dir, `{"event":"FSDJump","timestamp":"`+stamp(time.Now())+`","StarSystem":"Fixture Between","SystemAddress":9007199254740995,"StarPos":[7,0,0]}`)
	deadline = time.Now().Add(3 * time.Second)
	for outcome() != "skipped: intermediate jump, not a planned waypoint" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if outcome() != "skipped: intermediate jump, not a planned waypoint" || count() != 1 {
		t.Fatalf("intermediate jump: %q, %d starts", outcome(), count())
	}

	// Switched off during the cooldown: the pending arrival is abandoned.
	a.cooldown = 1500 * time.Millisecond
	writeGameEvent(t, dir, `{"event":"FSDJump","timestamp":"`+stamp(time.Now())+`","StarSystem":"Fixture Gamma","SystemAddress":9007199254740996,"StarPos":[9,0,0]}`)
	time.Sleep(700 * time.Millisecond)
	off, _ := json.Marshal(map[string]any{"id": plan.ID, "enabled": false})
	if _, err := s.setAutoCopy(off); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	if count() != 1 {
		t.Fatalf("started after Auto-target was switched off: %d", count())
	}

	// 1.0.1: a carrier that brings the player to the next waypoint refreshes
	// the displays, but starts no targeting.
	if _, err := s.setAutoCopy(on); err != nil {
		t.Fatal(err)
	}
	writeGameEvent(t, dir, `{"event":"CarrierJump","timestamp":"`+stamp(time.Now())+`","Docked":true,"StarSystem":"Fixture Delta","SystemAddress":9007199254740997,"StarPos":[11,0,0]}`)
	deadline = time.Now().Add(3 * time.Second)
	for s.game.Snapshot().CurrentSystem != "Fixture Delta" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(a.cooldown + 500*time.Millisecond)
	if current := s.game.Snapshot().CurrentSystem; current != "Fixture Delta" || count() != 1 {
		t.Fatalf("carrier arrival: in %s, %d starts", current, count())
	}
}
