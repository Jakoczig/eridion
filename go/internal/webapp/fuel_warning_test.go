package webapp

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/paritystate"
)

// 16 December: the condition is insufficient main tank fuel for the drive's
// maximum fuel per jump, never a percentage of the tank or a comparison
// with the reported maximum range; cargo shortens both ranges but never
// raises the warning by itself.
func TestFuelWarningCondition(t *testing.T) {
	full, note := evaluateFuel(caspianView(128, 0))
	if note != "" || full.limited || !(full.requiredForJmp > 0) {
		t.Fatalf("full tank: %+v %q", full, note)
	}
	required := full.requiredForJmp
	// Heavy cargo with plenty of fuel: a shorter range, no warning.
	if laden, note := evaluateFuel(caspianView(128, 400)); note != "" || laden.limited || !(laden.current < full.current) {
		t.Fatalf("cargo: %+v %q", laden, note)
	}
	// Exactly the fuel for a full jump: no warning.
	if exact, note := evaluateFuel(caspianView(required, 50)); note != "" || exact.limited {
		t.Fatalf("exact fuel: %+v %q", exact, note)
	}
	// Less than that: the warning, with the range the same ship and cargo
	// reach with sufficient fuel.
	low, note := evaluateFuel(caspianView(required/3, 50))
	if note != "" || !low.limited || !(low.current > 0) || !(low.current < low.full) || low.mainFuel != required/3 || low.requiredForJmp != required {
		t.Fatalf("low fuel: %+v %q", low, note)
	}
	enough, _ := currentJumpRange(caspianView(required, 50))
	if enough == nil || math.Abs(*enough-low.full) > 1e-9 {
		t.Fatalf("range with sufficient fuel %v, want %v (same cargo)", low.full, enough)
	}
	// The low-fuel current range is the ship's current jump range.
	if now, _ := currentJumpRange(caspianView(required/3, 50)); now == nil || math.Abs(*now-low.current) > 1e-9 {
		t.Fatalf("current range %v, want %v", low.current, now)
	}
	// A tank far below capacity but above one jump's fuel is not low.
	if partial, _ := evaluateFuel(caspianView(required+0.5, 0)); partial.limited {
		t.Fatal("a partly filled tank with enough fuel for a jump warned")
	}
	// An empty main tank is real telemetry: the warning, with no range left.
	if empty, note := evaluateFuel(caspianView(0, 0)); note != "" || !empty.limited || empty.current != 0 || !(empty.full > 0) {
		t.Fatalf("empty tank: %+v %q", empty, note)
	}
}

// Missing or stale telemetry and other vehicles never produce a reading
// (and never zero fuel).
func TestFuelWarningNeedsVerifiedShipTelemetry(t *testing.T) {
	cases := map[string]func(*paritystate.View){
		"no fuel":         func(v *paritystate.View) { v.Status.FuelMainT = nil },
		"no cargo":        func(v *paritystate.View) { v.Status.CargoT = nil },
		"stale status":    func(v *paritystate.View) { v.Status.State = "stale_source" },
		"shutdown":        func(v *paritystate.View) { v.Status.Flags = &paritystate.StatusFlags{} },
		"in the SRV":      func(v *paritystate.View) { v.Status.Flags = &paritystate.StatusFlags{InSRV: true} },
		"in a fighter":    func(v *paritystate.View) { v.Status.Flags = &paritystate.StatusFlags{InFighter: true} },
		"on foot":         func(v *paritystate.View) { v.Status.Flags2 = &paritystate.StatusFlags2{OnFoot: true} },
		"multicrew":       func(v *paritystate.View) { v.Status.Flags2 = &paritystate.StatusFlags2{InMulticrew: true} },
		"no loadout":      func(v *paritystate.View) { v.ModulesState = "unknown" },
		"unknown drive":   func(v *paritystate.View) { v.Modules[0].Item = "int_hyperdrive_size9_class9" },
		"no unladen mass": func(v *paritystate.View) { v.Ship.UnladenMassT = nil },
	}
	for name, change := range cases {
		v := caspianView(0.5, 0)
		change(&v)
		if r, note := evaluateFuel(v); note == "" || r.limited {
			t.Errorf("%s: %+v %q", name, r, note)
		}
	}
}

// The host keeps one warning per occurrence: it stays while the condition
// lasts (fuel changes update the values, not the occurrence), clears on
// refuel and re-arms as a new occurrence when fuel is low again; a ship,
// commander or session change starts afresh; a telemetry loss makes it
// unavailable without re-arming it.
func TestFuelWatchLifecycle(t *testing.T) {
	w := newFuelWatch()
	low := func(fuel float64) fuelReading {
		return fuelReading{limited: true, current: 10 * fuel, full: 30, mainFuel: fuel, requiredForJmp: 3}
	}
	enough := fuelReading{current: 30, full: 30, mainFuel: 3, requiredForJmp: 3}
	if v, _ := w.current(); v.State != "unavailable" {
		t.Fatalf("initial %+v", v)
	}
	_, changed := w.current()
	if !w.observe("A/s1/ship1", low(1), "") {
		t.Fatal("no change reported")
	}
	select {
	case <-changed:
	default:
		t.Fatal("subscribers not woken")
	}
	first, _ := w.current()
	if first.State != "active" || first.Episode == "" || *first.CurrentRangeLY != 10 || *first.FullRangeLY != 30 || *first.MainFuelT != 1 || *first.RequiredFuelT != 3 {
		t.Fatalf("active %+v", first)
	}
	if w.observe("A/s1/ship1", low(1), "") {
		t.Fatal("an unchanged Status update counted as a change")
	}
	w.observe("A/s1/ship1", low(0.5), "")
	if v, _ := w.current(); v.Episode != first.Episode || *v.MainFuelT != 0.5 {
		t.Fatalf("same occurrence expected: %+v", v)
	}
	// Telemetry loss: unavailable, same occurrence afterwards.
	w.observe("A/s1/ship1", fuelReading{}, "Waiting for the game's ship status")
	if v, _ := w.current(); v.State != "unavailable" || v.Episode != "" || v.CurrentRangeLY != nil {
		t.Fatalf("telemetry loss %+v", v)
	}
	w.observe("", fuelReading{}, "Waiting for a running game session")
	w.observe("A/s1/ship1", low(0.5), "")
	if v, _ := w.current(); v.Episode != first.Episode {
		t.Fatalf("a telemetry loss re-armed the warning: %+v", v)
	}
	// Refuel clears; low again re-arms a new occurrence.
	w.observe("A/s1/ship1", enough, "")
	if v, _ := w.current(); v.State != "clear" || v.Episode != "" {
		t.Fatalf("refuelled %+v", v)
	}
	w.observe("A/s1/ship1", low(2), "")
	second, _ := w.current()
	if second.State != "active" || second.Episode == first.Episode {
		t.Fatalf("not re-armed: %+v", second)
	}
	// Ship, commander and session changes start a new occurrence even
	// though the fuel stays low.
	prev := second.Episode
	for _, key := range []string{"A/s1/ship2", "B/s1/ship2", "B/s2/ship2"} {
		w.observe(key, low(2), "")
		v, _ := w.current()
		if v.State != "active" || v.Episode == prev {
			t.Fatalf("%s: %+v", key, v)
		}
		prev = v.Episode
	}
}

func writeFuelStatus(t *testing.T, dir string, flags, flags2 int, fuel, cargo float64) {
	t.Helper()
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	raw := `{"event":"Status","timestamp":"` + stamp(time.Now()) + `","Flags":` + strconv.Itoa(flags) + `,"Flags2":` + strconv.Itoa(flags2) +
		`,"Fuel":{"FuelMain":` + f(fuel) + `,"FuelReservoir":0.5},"Cargo":` + f(cargo) + `}`
	if err := os.WriteFile(filepath.Join(dir, "Status.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
}

// End to end on a running host: the warning is evaluated from the journal
// and Status without any page, reaches the main and a paired display with
// the same occurrence, is served to a display that connects later, clears
// on refuel, re-arms, starts afresh after a ship change and is unavailable
// in the SRV.
func TestFuelWarningOnALiveHost(t *testing.T) {
	dir := t.TempDir()
	base := time.Now().Add(-5 * time.Second)
	writeGameEvent(t, dir, `{"event":"Fileheader","timestamp":"`+stamp(base)+`","part":1}`)
	writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"`+stamp(base)+`","FID":"SYNTHETIC-A","Commander":"Fixture","Ship":"asp","ShipID":7}`)
	writeGameEvent(t, dir, `{"event":"Location","timestamp":"`+stamp(base.Add(time.Second))+`","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`)
	loadout := func(at time.Time, id int) string {
		return `{"event":"Loadout","timestamp":"` + stamp(at) + `","Ship":"asp","ShipID":` + strconv.Itoa(id) + `,"ShipName":"","UnladenMass":350.0,"CargoCapacity":64,"MaxJumpRange":31.5,"FuelCapacity":{"Main":32.0,"Reserve":0.63},"Modules":[{"Slot":"FrameShiftDrive","Item":"int_hyperdrive_size5_class5","On":true,"Priority":0,"Health":1.0}]}`
	}
	writeGameEvent(t, dir, loadout(base.Add(2*time.Second), 7))
	s, _, viewer, url, _ := startGameFixture(t, dir, true, "Fixture Alpha", true, true, true)
	deadline := time.Now().Add(10 * time.Second)
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		for !ok() {
			if time.Now().After(deadline) {
				v, _ := s.fuel.current()
				t.Fatalf("%s not reached: %+v", what, v)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	waitFor("live", func() bool { v := s.game.Snapshot(); return !v.ImportInProgress && v.SourceState == "live" })
	writeGameEvent(t, dir, `{"event":"Music","timestamp":"`+stamp(time.Now())+`","MusicTrack":"NoTrack"}`)
	const inMainShip = 0x01000000
	writeFuelStatus(t, dir, inMainShip, 0, 20, 30)
	waitFor("clear with cargo", func() bool { v, _ := s.fuel.current(); return v.State == "clear" })

	main := collect(t, dialScoped(t, s, ""))
	paired := collect(t, pairedSocket(t, viewer, url))
	read := func(f *frames) fuelWarningView {
		t.Helper()
		var v fuelWarningView
		reply := f.rpc(t, "getGoFuelWarning", map[string]any{})
		if err := json.Unmarshal(reply["message"], &v); err != nil || len(reply["error"]) != 0 {
			t.Fatalf("read %s %v", reply, err)
		}
		return v
	}
	pushed := func(f *frames, want func(fuelWarningView) bool) fuelWarningView {
		t.Helper()
		timeout := time.After(5 * time.Second)
		for {
			select {
			case n := <-f.names:
				if n != "goFuelWarningChanged" {
					continue
				}
				var v fuelWarningView
				if json.Unmarshal([]byte(f.payload(n)), &v) == nil && want(v) {
					return v
				}
			case <-timeout:
				t.Fatal("no fuel warning push")
			}
		}
	}
	for _, f := range []*frames{main, paired} {
		if v := read(f); v.State != "clear" {
			t.Fatalf("display read %+v", v)
		}
	}
	// Low fuel (the drive needs 5 t for a full jump).
	writeFuelStatus(t, dir, inMainShip, 0, 2, 30)
	a := pushed(main, func(v fuelWarningView) bool { return v.State == "active" })
	b := pushed(paired, func(v fuelWarningView) bool { return v.State == "active" })
	if a.Episode == "" || a.Episode != b.Episode || *a.MainFuelT != 2 || *a.RequiredFuelT != 5 || !(*a.CurrentRangeLY < *a.FullRangeLY) {
		t.Fatalf("main %+v, paired %+v", a, b)
	}
	// A display that connects later receives the same occurrence.
	late := collect(t, dialScoped(t, s, ""))
	if v := read(late); v.State != "active" || v.Episode != a.Episode {
		t.Fatalf("reconnected display %+v", v)
	}
	// Further Status updates keep the occurrence.
	writeFuelStatus(t, dir, inMainShip, 0, 1.5, 30)
	if v := pushed(main, func(v fuelWarningView) bool { return v.MainFuelT != nil && *v.MainFuelT == 1.5 }); v.Episode != a.Episode {
		t.Fatalf("occurrence changed on a Status update: %+v", v)
	}
	// In the SRV: unavailable.
	writeFuelStatus(t, dir, 0x04000000, 0, 1.5, 0)
	pushed(main, func(v fuelWarningView) bool { return v.State == "unavailable" })
	// Refuel clears; low again re-arms a new occurrence.
	writeFuelStatus(t, dir, inMainShip, 0, 32, 30)
	pushed(main, func(v fuelWarningView) bool { return v.State == "clear" })
	writeFuelStatus(t, dir, inMainShip, 0, 3, 30)
	again := pushed(main, func(v fuelWarningView) bool { return v.State == "active" })
	if again.Episode == a.Episode {
		t.Fatal("not re-armed after the refuel")
	}
	// Another ship: a new occurrence although the fuel stays low.
	writeGameEvent(t, dir, `{"event":"ShipyardSwap","timestamp":"`+stamp(time.Now())+`","ShipType":"asp","ShipID":8,"StoreOldShip":"asp","StoreShipID":7,"MarketID":1}`)
	writeGameEvent(t, dir, loadout(time.Now(), 8))
	// The previous ship's Status no longer applies: the warning waits for
	// the game's Status of the new ship.
	waitFor("the new ship", func() bool { return strings.HasSuffix(s.game.GameActionSnapshot().Session, "/8") })
	writeFuelStatus(t, dir, inMainShip, 0, 2.5, 30)
	other := pushed(main, func(v fuelWarningView) bool { return v.State == "active" && v.Episode != again.Episode })
	if *other.MainFuelT != 2.5 {
		t.Fatalf("other ship %+v", other)
	}
}
