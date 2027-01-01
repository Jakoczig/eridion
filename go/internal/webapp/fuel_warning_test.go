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

	"github.com/Jakoczig/eridion/go/internal/navstate"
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

// 17 December (review correction): Ship › Status, the fuel warning and
// Spansh's current range read one host evaluation of live evidence. Through
// fuel consumption, scooping, refuelling, cargo changes, an engineering
// change without a new Status, the fuel-limited transitions, the SRV and a
// ship change, the telemetry pushed to a display equals getShipStatus's
// fields for the same parity view, the warning's available range while it
// is active, and Spansh's current range (rounded down to 0.01 LY).
func TestShipTelemetryMatchesFuelWarningAndSpansh(t *testing.T) {
	dir := t.TempDir()
	base := time.Now().Add(-5 * time.Second)
	writeGameEvent(t, dir, `{"event":"Fileheader","timestamp":"`+stamp(base)+`","part":1}`)
	writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"`+stamp(base)+`","FID":"SYNTHETIC-A","Commander":"Fixture","Ship":"asp","ShipID":7}`)
	writeGameEvent(t, dir, `{"event":"Location","timestamp":"`+stamp(base.Add(time.Second))+`","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`)
	loadout := func(at time.Time, id int, optimal string) string {
		engineering := ""
		if optimal != "" {
			engineering = `,"Engineering":{"Engineer":"Felicity Farseer","EngineerID":300100,"BlueprintID":128673694,"BlueprintName":"FSD_LongRange","Level":5,"Quality":1.0,"Modifiers":[{"Label":"FSDOptimalMass","Value":` + optimal + `,"OriginalValue":1050.0,"LessIsGood":0}]}`
		}
		return `{"event":"Loadout","timestamp":"` + stamp(at) + `","Ship":"asp","ShipID":` + strconv.Itoa(id) + `,"ShipName":"","UnladenMass":350.0,"CargoCapacity":64,"MaxJumpRange":31.5,"FuelCapacity":{"Main":32.0,"Reserve":0.63},"Modules":[{"Slot":"FrameShiftDrive","Item":"int_hyperdrive_size5_class5","On":true,"Priority":0,"Health":1.0` + engineering + `}]}`
	}
	writeGameEvent(t, dir, loadout(base.Add(2*time.Second), 7, ""))
	s, _, _, _, _ := startGameFixture(t, dir, true, "Fixture Alpha", true, true, true)
	deadline := time.Now().Add(15 * time.Second)
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		for !ok() {
			if time.Now().After(deadline) {
				v, _ := s.telemetry.current()
				t.Fatalf("%s not reached: %+v", what, v)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	waitFor("live", func() bool { v := s.game.Snapshot(); return !v.ImportInProgress && v.SourceState == "live" })
	writeGameEvent(t, dir, `{"event":"Music","timestamp":"`+stamp(time.Now())+`","MusicTrack":"NoTrack"}`)
	main := collect(t, dialScoped(t, s, ""))
	read := func(name string, into any) {
		t.Helper()
		reply := main.rpc(t, name, map[string]any{})
		if err := json.Unmarshal(reply["message"], into); err != nil || len(reply["error"]) != 0 {
			t.Fatalf("%s: %s %v", name, reply, err)
		}
	}
	var first shipTelemetryView
	read("getGoShipTelemetry", &first)
	const inMainShip, scooping = 0x01000000, 0x00000800
	f := func(v *float64) float64 {
		if v == nil {
			return math.NaN()
		}
		return *v
	}
	// step writes a Status and checks every reader once the telemetry
	// shows it.
	step := func(name string, flags int, fuel, cargo float64, limited bool) shipTelemetryView {
		t.Helper()
		writeFuelStatus(t, dir, flags, 0, fuel, cargo)
		var tv shipTelemetryView
		waitFor(name, func() bool {
			tv, _ = s.telemetry.current()
			return tv.State == "live" && tv.FuelLevel != nil && *tv.FuelLevel == fuel && tv.CargoT != nil && *tv.CargoT == cargo
		})
		// The page's full read of the same evidence agrees.
		page := legacyShip(s.game.Workspace().Parity, navstate.JumpBoost{})
		if r, _ := page["currentJumpRange"].(*float64); f(r) != f(tv.CurrentJumpRange) {
			t.Fatalf("%s: getShipStatus range %v, telemetry %v", name, f(r), f(tv.CurrentJumpRange))
		}
		// The fuel warning, with the same evidence.
		fw, _ := s.fuel.current()
		waitFor(name+" warning", func() bool { fw, _ = s.fuel.current(); return (fw.State == "active") == limited })
		if limited && f(fw.CurrentRangeLY) != f(tv.CurrentJumpRange) {
			t.Fatalf("%s: warning range %v, Ship Status %v", name, f(fw.CurrentRangeLY), f(tv.CurrentJumpRange))
		}
		// Spansh's current range.
		var plan struct {
			CurrentRange *float64 `json:"currentRange"`
		}
		read("getGoSpanshPlan", &plan)
		if plan.CurrentRange == nil || *plan.CurrentRange > *tv.CurrentJumpRange || *tv.CurrentJumpRange-*plan.CurrentRange >= 0.011 {
			t.Fatalf("%s: Spansh %v, Ship Status %v", name, plan.CurrentRange, f(tv.CurrentJumpRange))
		}
		return tv
	}
	full := step("full tank", inMainShip, 20, 30, false)
	burned := step("fuel consumption", inMainShip, 18.5, 30, false)
	if !(*burned.CurrentJumpRange > *full.CurrentJumpRange) {
		t.Fatalf("burning fuel lightens the ship: %v then %v", *full.CurrentJumpRange, *burned.CurrentJumpRange)
	}
	low := step("into the fuel-limited condition", inMainShip, 3, 30, true)
	if !(*low.CurrentJumpRange < *burned.CurrentJumpRange) {
		t.Fatal("a fuel-limited range is shorter")
	}
	scoop1 := step("scooping", inMainShip|scooping, 4, 30, true)
	scoop2 := step("scooped out of the condition", inMainShip|scooping, 6, 30, false)
	if !(*scoop1.CurrentJumpRange > *low.CurrentJumpRange && *scoop2.CurrentJumpRange > *scoop1.CurrentJumpRange) {
		t.Fatal("scooping restores range")
	}
	writeGameEvent(t, dir, `{"event":"RefuelAll","timestamp":"`+stamp(time.Now())+`","Cost":100,"Amount":26}`)
	refuelled := step("refuelled", inMainShip, 32, 30, false)
	heavier := step("cargo loaded", inMainShip, 32, 60, false)
	if !(*heavier.CurrentJumpRange < *refuelled.CurrentJumpRange) {
		t.Fatal("cargo shortens the range")
	}
	// Engineering changes the range without a new Status.
	writeGameEvent(t, dir, loadout(time.Now(), 7, "1500.0"))
	waitFor("engineered drive", func() bool {
		tv, _ := s.telemetry.current()
		return tv.CurrentJumpRange != nil && *tv.CurrentJumpRange > *heavier.CurrentJumpRange+1
	})
	// Pushed to the display, the latest value.
	waitFor("pushed", func() bool {
		var pushed shipTelemetryView
		cur, _ := s.telemetry.current()
		return json.Unmarshal([]byte(main.payload("goShipTelemetryChanged")), &pushed) == nil && pushed.equal(cur)
	})
	// In the SRV: off board, no range (never zero).
	writeFuelStatus(t, dir, 0x04000000, 0, 0, 0)
	waitFor("SRV", func() bool {
		tv, _ := s.telemetry.current()
		return tv.State == "live" && !tv.OnBoard && tv.CurrentJumpRange == nil && tv.CurrentJumpRangeNote != ""
	})
	// Another ship: a new identity, which asks the page for a full read.
	before, _ := s.telemetry.current()
	writeGameEvent(t, dir, `{"event":"ShipyardSwap","timestamp":"`+stamp(time.Now())+`","ShipType":"asp","ShipID":8,"StoreOldShip":"asp","StoreShipID":7,"MarketID":1}`)
	writeGameEvent(t, dir, loadout(time.Now(), 8, ""))
	waitFor("the new ship", func() bool { return strings.HasSuffix(s.game.GameActionSnapshot().Session, "/8") })
	after := step("other ship", inMainShip, 25, 0, false)
	if after.Ship == before.Ship || after.Ship == "" || strings.Contains(after.Ship, "SYNTHETIC") {
		t.Fatalf("ship identity %q then %q", before.Ship, after.Ship)
	}
}

// 17 December: the reserve warnings need only verified main tank fuel and
// the current ship's fitted capacity (not the FSD calculation); anything
// missing or inconsistent is unknown, never zero.
func TestFuelReserveEvidence(t *testing.T) {
	ok := evaluateReserve(caspianView(32, 0))
	if !ok.valid || ok.fuel != 32 || ok.capacity != 128 {
		t.Fatalf("%+v", ok)
	}
	unknownDrive := caspianView(20, 0)
	unknownDrive.Modules[0].Item = "int_hyperdrive_size9_class9"
	if r := evaluateReserve(unknownDrive); !r.valid {
		t.Fatal("the reserve depends on the jump range calculation")
	}
	for name, change := range map[string]func(*paritystate.View){
		"no fuel":          func(v *paritystate.View) { v.Status.FuelMainT = nil },
		"no capacity":      func(v *paritystate.View) { v.Ship.FuelCapacityT = nil },
		"zero capacity":    func(v *paritystate.View) { z := 0.0; v.Ship.FuelCapacityT = &z },
		"another ship's":   func(v *paritystate.View) { f := 200.0; v.Status.FuelMainT = &f },
		"stale status":     func(v *paritystate.View) { v.Status.State = "stale_source" },
		"in the SRV":       func(v *paritystate.View) { v.Status.Flags = &paritystate.StatusFlags{InSRV: true} },
		"on foot":          func(v *paritystate.View) { v.Status.Flags2 = &paritystate.StatusFlags2{OnFoot: true} },
		"piloting a Nomad": func(v *paritystate.View) { v.Ship.Controlled = "vessel" },
	} {
		v := caspianView(10, 0)
		change(&v)
		if r := evaluateReserve(v); r.valid {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

// Each reserve warning has its own occurrence: it starts at or below its
// threshold, survives fluctuations up to two points above it, re-arms as a
// new occurrence after that, and resets on a ship, commander or session
// change. The 10 % warning is independent of the 25 % one.
func TestFuelReserveLifecycle(t *testing.T) {
	w := newFuelWatch()
	at := func(key string, fuel float64) *fuelReserveView {
		t.Helper()
		w.observe(key, fuelReading{}, "", reserveReading{valid: true, fuel: fuel, capacity: 100})
		v, _ := w.current()
		return v.Reserve
	}
	if r := at("A/s/1", 25.5); r != nil {
		t.Fatalf("above 25 %%: %+v", r)
	}
	low := at("A/s/1", 25)
	if low == nil || low.LowEpisode == "" || low.CriticalEpisode != "" || low.Percent != 25 || low.CapacityT != 100 {
		t.Fatalf("at 25 %%: %+v", low)
	}
	for _, fuel := range []float64{25.4, 26.9, 24} {
		if r := at("A/s/1", fuel); r == nil || r.LowEpisode != low.LowEpisode {
			t.Fatalf("%v: a fluctuation repeated or ended the warning: %+v", fuel, r)
		}
	}
	critical := at("A/s/1", 9.5)
	if critical.CriticalEpisode == "" || critical.LowEpisode != low.LowEpisode {
		t.Fatalf("at 9.5 %%: %+v", critical)
	}
	if r := at("A/s/1", 11.9); r.CriticalEpisode != critical.CriticalEpisode {
		t.Fatal("the critical warning ended within its margin")
	}
	if r := at("A/s/1", 12); r.CriticalEpisode != "" || r.LowEpisode != low.LowEpisode {
		t.Fatalf("12 %%: %+v", r)
	}
	again := at("A/s/1", 10)
	if again.CriticalEpisode == "" || again.CriticalEpisode == critical.CriticalEpisode {
		t.Fatalf("not re-armed: %+v", again)
	}
	// Telemetry loss: nothing shown, the occurrences kept.
	w.observe("A/s/1", fuelReading{}, "Waiting for the game's ship status", reserveReading{})
	if v, _ := w.current(); v.Reserve != nil {
		t.Fatal("shown without valid telemetry")
	}
	if r := at("A/s/1", 10); r.CriticalEpisode != again.CriticalEpisode {
		t.Fatal("a telemetry loss re-armed the warning")
	}
	if r := at("A/s/1", 27); r != nil {
		t.Fatalf("refuelled: %+v", r)
	}
	// Another ship: new occurrences although the fuel stays low.
	at("A/s/1", 20)
	before, _ := w.current()
	if r := at("A/s/2", 20); r == nil || r.LowEpisode == before.Reserve.LowEpisode {
		t.Fatalf("ship change: %+v", r)
	}
}

// On a live host the three conditions are evaluated together from the same
// Status: 25 % alone, then 10 % with insufficient fuel for a full jump and
// the 25 % warning, then a refuel clears them all.
func TestFuelReserveOnALiveHost(t *testing.T) {
	dir := t.TempDir()
	base := time.Now().Add(-5 * time.Second)
	writeGameEvent(t, dir, `{"event":"Fileheader","timestamp":"`+stamp(base)+`","part":1}`)
	writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"`+stamp(base)+`","FID":"SYNTHETIC-A","Commander":"Fixture","Ship":"asp","ShipID":7}`)
	writeGameEvent(t, dir, `{"event":"Location","timestamp":"`+stamp(base.Add(time.Second))+`","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`)
	writeGameEvent(t, dir, `{"event":"Loadout","timestamp":"`+stamp(base.Add(2*time.Second))+`","Ship":"asp","ShipID":7,"ShipName":"","UnladenMass":350.0,"CargoCapacity":64,"MaxJumpRange":31.5,"FuelCapacity":{"Main":32.0,"Reserve":0.63},"Modules":[{"Slot":"FrameShiftDrive","Item":"int_hyperdrive_size5_class5","On":true,"Priority":0,"Health":1.0}]}`)
	s, _, _, _, _ := startGameFixture(t, dir, true, "Fixture Alpha", true, true, true)
	deadline := time.Now().Add(15 * time.Second)
	until := func(what string, ok func(fuelWarningView) bool) fuelWarningView {
		t.Helper()
		for {
			v, _ := s.fuel.current()
			if ok(v) {
				return v
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: %+v %+v", what, v, v.Reserve)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	until("live", func(fuelWarningView) bool {
		v := s.game.Snapshot()
		return !v.ImportInProgress && v.SourceState == "live"
	})
	writeGameEvent(t, dir, `{"event":"Music","timestamp":"`+stamp(time.Now())+`","MusicTrack":"NoTrack"}`)
	writeFuelStatus(t, dir, 0x01000000, 0, 32, 0)
	until("full", func(v fuelWarningView) bool { return v.State == "clear" && v.Reserve == nil })
	writeFuelStatus(t, dir, 0x01000000, 0, 8, 0)
	low := until("25 %", func(v fuelWarningView) bool { return v.Reserve != nil && v.Reserve.LowEpisode != "" })
	if low.State != "clear" || low.Reserve.CriticalEpisode != "" || low.Reserve.Percent != 25 || low.Reserve.CapacityT != 32 {
		t.Fatalf("8 of 32 t: %+v %+v", low, low.Reserve)
	}
	writeFuelStatus(t, dir, 0x01000000, 0, 3, 0)
	all := until("10 %", func(v fuelWarningView) bool { return v.Reserve != nil && v.Reserve.CriticalEpisode != "" })
	if all.State != "active" || all.Reserve.LowEpisode != low.Reserve.LowEpisode || all.Reserve.MainFuelT != 3 {
		t.Fatalf("3 of 32 t: %+v %+v", all, all.Reserve)
	}
	writeFuelStatus(t, dir, 0x01000000, 0, 32, 0)
	until("refuelled", func(v fuelWarningView) bool { return v.State == "clear" && v.Reserve == nil })
}
