package webapp

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/navstate"
	"github.com/Jakoczig/eridion/go/internal/paritystate"
)

// chargedShip is a running host with a synthetic ship whose Status is live.
type chargedShip struct {
	t      *testing.T
	s      *Server
	dir    string
	viewer *http.Client
	url    string
}

// The two kinds of drive ERIDION tells apart: a neutron star charges any
// drive 4x and the Mk II SCO drive 6x; a white dwarf 1.5x and 3x.
const (
	ordinaryShip = `"Ship":"asp","ShipID":7,"ShipName":"","UnladenMass":350.0,"CargoCapacity":64,"MaxJumpRange":31.5,"FuelCapacity":{"Main":32.0,"Reserve":0.63},"Modules":[` +
		`{"Slot":"FrameShiftDrive","Item":"int_hyperdrive_size5_class5","On":true,"Priority":0,"Health":1.0,"Engineering":{"Engineer":"Felicity Farseer","EngineerID":300100,"BlueprintID":128673694,"BlueprintName":"FSD_LongRange","Level":5,"Quality":1.0,"Modifiers":[{"Label":"FSDOptimalMass","Value":1500.0,"OriginalValue":1050.0,"LessIsGood":0}]}}]`
	mkIIShip = `"Ship":"explorer_nx","ShipID":7,"ShipName":"","UnladenMass":1287.790039,"CargoCapacity":64,"MaxJumpRange":86.3,"FuelCapacity":{"Main":128.0,"Reserve":1.14},"Modules":[` +
		`{"Slot":"FrameShiftDrive","Item":"int_hyperdrive_overcharge_size8_class5_overchargebooster_mkii","On":true,"Priority":0,"Health":1.0,"Engineering":{"Engineer":"Felicity Farseer","EngineerID":300100,"BlueprintID":128673694,"BlueprintName":"FSD_LongRange","Level":5,"Quality":1.0,"Modifiers":[{"Label":"FSDOptimalMass","Value":7528.039551,"OriginalValue":4670.0,"LessIsGood":0}]}},` +
		`{"Slot":"Slot03_Size6","Item":"int_guardianfsdbooster_size5","On":true,"Priority":0,"Health":1.0}]`
	inMainShipFlag = 0x01000000
)

func (c chargedShip) event(body string) {
	c.t.Helper()
	writeGameEvent(c.t, c.dir, `{"timestamp":"`+stamp(time.Now())+`",`+body+`}`)
}

func startChargedShip(t *testing.T, loadout string, before ...string) chargedShip {
	t.Helper()
	dir := t.TempDir()
	base := time.Now().Add(-30 * time.Second)
	at := func(i int) string { return `{"timestamp":"` + stamp(base.Add(time.Duration(i)*time.Second)) + `",` }
	writeGameEvent(t, dir, at(0)+`"event":"Fileheader","part":1}`)
	writeGameEvent(t, dir, at(0)+`"event":"LoadGame","FID":"SYNTHETIC-A","Commander":"Fixture","Ship":"asp","ShipID":7}`)
	writeGameEvent(t, dir, at(1)+`"event":"Location","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`)
	writeGameEvent(t, dir, at(2)+`"event":"Loadout",`+loadout+`}`)
	for i, body := range before {
		writeGameEvent(t, dir, at(3+i)+body+`}`)
	}
	s, _, viewer, url, _ := startGameFixture(t, dir, true, "Fixture Alpha", true, true, true)
	c := chargedShip{t: t, s: s, dir: dir, viewer: viewer, url: url}
	c.wait("a live journal", func() bool { v := s.game.Snapshot(); return !v.ImportInProgress && v.SourceState == "live" })
	c.event(`"event":"Music","MusicTrack":"NoTrack"`)
	return c
}

func (c chargedShip) wait(what string, ok func() bool) {
	c.t.Helper()
	for deadline := time.Now().Add(15 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			v, _ := c.s.telemetry.current()
			raw, _ := json.Marshal(v)
			c.t.Fatalf("%s not reached: %s", what, raw)
		}
	}
}

func number(v *float64) float64 {
	if v == nil {
		return math.NaN()
	}
	return *v
}

func (c chargedShip) pushed() float64 {
	v, _ := c.s.telemetry.current()
	return number(v.CurrentJumpRange)
}

func (c chargedShip) page() float64 {
	r, _ := c.s.legacyShipStatus()["currentJumpRange"].(*float64)
	return number(r)
}

func (c chargedShip) spansh() float64 {
	c.t.Helper()
	view, err := c.s.spanshRPC("getGoSpanshPlan", nil, false)
	if err != nil {
		c.t.Fatal(err)
	}
	return number(view.(plannerView).CurrentRange)
}

func near(a, b float64) bool { return math.Abs(a-b) <= 0.05 }

// B01 (1.0.2): the current jump range includes the charge the journal
// reports for the next jump, once, with the multiplier of the fitted drive;
// Spansh keeps receiving the ordinary range and the multiplier apart; the
// range returns to normal on arrival.
func TestCurrentJumpRangeIncludesTheActiveCharge(t *testing.T) {
	for name, tc := range map[string]struct {
		loadout    string
		fuel       float64
		charge     string
		multiplier float64
	}{
		"neutron star, ordinary drive": {ordinaryShip, 20, `"event":"JetConeBoost","BoostValue":4.000000`, 4},
		"neutron star, Mk II drive":    {mkIIShip, 100, `"event":"JetConeBoost","BoostValue":6.000000`, 6},
		"white dwarf, ordinary drive":  {ordinaryShip, 20, `"event":"JetConeBoost","BoostValue":1.500000`, 1.5},
		"white dwarf, Mk II drive":     {mkIIShip, 100, `"event":"JetConeBoost","BoostValue":3.000000`, 3},
		"premium FSD injection":        {ordinaryShip, 20, `"event":"Synthesis","Name":"FSD Premium","Materials":[]`, 2},
	} {
		t.Run(name, func(t *testing.T) {
			c := startChargedShip(t, tc.loadout)
			writeFuelStatus(t, c.dir, inMainShipFlag, 0, tc.fuel, 10)
			c.wait("the ordinary range", func() bool { return c.pushed() > 0 })
			ordinary, planned := c.pushed(), c.spansh()

			c.event(tc.charge)
			c.wait("the charged range ×"+strconv.FormatFloat(tc.multiplier, 'g', -1, 64), func() bool { return near(c.pushed(), ordinary*tc.multiplier) })
			if !near(c.page(), ordinary*tc.multiplier) {
				t.Fatalf("getShipStatus %v, want %v", c.page(), ordinary*tc.multiplier)
			}
			if got := c.spansh(); got != planned {
				t.Fatalf("Spansh would receive %v instead of the ordinary %v", got, planned)
			}
			// Fuel and cargo still count while charged, multiplied once.
			writeFuelStatus(t, c.dir, inMainShipFlag, 0, tc.fuel, 40)
			c.wait("a shorter charged range with cargo", func() bool {
				v, _ := c.s.telemetry.current()
				return v.CargoT != nil && *v.CargoT == 40 && c.pushed() < ordinary*tc.multiplier-0.05 && c.pushed() > ordinary*(tc.multiplier-0.5)
			})

			// The jump begins, still charged, and arrives without a charge.
			writeFuelStatus(t, c.dir, inMainShipFlag, 0, tc.fuel, 10)
			c.event(`"event":"StartJump","JumpType":"Hyperspace","StarSystem":"Fixture Beta","SystemAddress":9007199254740995,"StarClass":"N"`)
			c.wait("the charge kept until arrival", func() bool { return near(c.pushed(), ordinary*tc.multiplier) })
			c.event(`"event":"FSDJump","StarSystem":"Fixture Beta","SystemAddress":9007199254740995,"StarPos":[1,0,0],"JumpDist":1.0,"FuelUsed":0.1,"FuelLevel":19.9`)
			c.wait("the ordinary range after the jump", func() bool { return near(c.pushed(), ordinary) })
			if !near(c.page(), ordinary) || c.spansh() != planned {
				t.Fatalf("after the jump: getShipStatus %v, Spansh %v", c.page(), c.spansh())
			}
		})
	}
}

// A charge whose strength is unknown, or that the fitted drive cannot give,
// is reported but never applied; without evidence for the range there is
// neither a range nor a charge.
func TestAnUncertainChargeNeverChangesTheRange(t *testing.T) {
	mkII := caspianView(100, 0)
	ordinary := caspianView(100, 0)
	ordinary.Modules[0].Item, ordinary.Modules[0].ModuleID = "int_hyperdrive_overcharge_size7_class5", ""
	noLoadout := caspianView(100, 0)
	noLoadout.ModulesState = "pending_loadout"
	empty := caspianView(0, 0)
	for name, tc := range map[string]struct {
		view       paritystate.View
		boost      navstate.JumpBoost
		charge     string
		multiplier float64
	}{
		"no charge":                        {mkII, navstate.JumpBoost{}, "", 0},
		"unknown strength":                 {mkII, navstate.JumpBoost{Kind: "unknown"}, "unknown", 0},
		"6x reported, ordinary drive":      {ordinary, navstate.JumpBoost{Kind: "neutron", Multiplier: 6}, "unknown", 0},
		"4x reported, Mk II drive":         {mkII, navstate.JumpBoost{Kind: "neutron", Multiplier: 4}, "unknown", 0},
		"white dwarf 3x, ordinary drive":   {ordinary, navstate.JumpBoost{Kind: "white_dwarf", Multiplier: 3}, "unknown", 0},
		"white dwarf 1.5x, Mk II drive":    {mkII, navstate.JumpBoost{Kind: "white_dwarf", Multiplier: 1.5}, "unknown", 0},
		"white dwarf 1.5x, ordinary drive": {ordinary, navstate.JumpBoost{Kind: "white_dwarf", Multiplier: 1.5}, "white_dwarf", 1.5},
		"injection, Mk II drive":           {mkII, navstate.JumpBoost{Kind: "basic", Multiplier: 1.25}, "basic", 1.25},
		"unknown loadout":                  {noLoadout, navstate.JumpBoost{Kind: "neutron", Multiplier: 6}, "", 0},
		"empty main tank":                  {empty, navstate.JumpBoost{Kind: "neutron", Multiplier: 6}, "", 0},
	} {
		without, note := currentJumpRange(tc.view)
		got := chargedJumpRange(tc.view, tc.boost)
		if got.Charge != tc.charge || got.Multiplier != tc.multiplier || got.Note != note || (got.RangeLY == nil) != (without == nil) {
			t.Errorf("%s: %+v", name, got)
			continue
		}
		if without == nil {
			continue
		}
		want := *without
		if tc.multiplier > 0 {
			want *= tc.multiplier
			if got.OrdinaryLY == nil || *got.OrdinaryLY != *without {
				t.Errorf("%s: ordinary range %v, want %v", name, got.OrdinaryLY, *without)
			}
		} else if got.OrdinaryLY != nil {
			t.Errorf("%s: a second range without an applied charge", name)
		}
		if math.Abs(*got.RangeLY-want) > 1e-9 {
			t.Errorf("%s: %v, want %v", name, *got.RangeLY, want)
		}
	}
}

func (c chargedShip) charge() (string, float64, float64) {
	v, _ := c.s.telemetry.current()
	return v.JumpCharge, v.JumpChargeMultiplier, number(v.OrdinaryJumpRange)
}

// Every display shows the charge: the one that is open, a paired terminal
// and one that connects while the ship is charged. All return to the
// ordinary range on arrival.
func TestEveryDisplayFollowsTheCharge(t *testing.T) {
	c := startChargedShip(t, ordinaryShip)
	writeFuelStatus(t, c.dir, inMainShipFlag, 0, 20, 10)
	c.wait("the ordinary range", func() bool { return c.pushed() > 0 })
	ordinary := c.pushed()
	displays := map[string]*frames{"main": collect(t, dialScoped(t, c.s, "")), "paired": collect(t, pairedSocket(t, c.viewer, c.url))}
	read := func(name string) shipTelemetryView {
		t.Helper()
		var v shipTelemetryView
		reply := displays[name].rpc(t, "getGoShipTelemetry", map[string]any{})
		if err := json.Unmarshal(reply["message"], &v); err != nil || len(reply["error"]) != 0 {
			t.Fatalf("%s: %s %v", name, reply, err)
		}
		return v
	}
	received := func(name string) (v shipTelemetryView) {
		_ = json.Unmarshal([]byte(displays[name].payload("goShipTelemetryChanged")), &v)
		return v
	}
	for name := range displays {
		if v := read(name); !near(number(v.CurrentJumpRange), ordinary) || v.JumpCharge != "" {
			t.Fatalf("%s before the charge: %+v", name, v)
		}
	}
	c.event(`"event":"JetConeBoost","BoostValue":4.000000`)
	for name := range displays {
		c.wait(name+" receives the charge", func() bool {
			v := received(name)
			return near(number(v.CurrentJumpRange), ordinary*4) && v.JumpCharge == "neutron" && v.JumpChargeMultiplier == 4 && near(number(v.OrdinaryJumpRange), ordinary)
		})
	}
	displays["reconnected"] = collect(t, pairedSocket(t, c.viewer, c.url))
	if v := read("reconnected"); !near(number(v.CurrentJumpRange), ordinary*4) || v.JumpCharge != "neutron" {
		t.Fatalf("reconnected while charged: %+v", v)
	}
	c.event(`"event":"FSDJump","StarSystem":"Fixture Beta","SystemAddress":9007199254740995,"StarPos":[1,0,0],"JumpDist":1.0,"FuelUsed":0.1,"FuelLevel":19.9`)
	for name := range displays {
		c.wait(name+" returns to normal", func() bool {
			v := received(name)
			return near(number(v.CurrentJumpRange), ordinary) && v.JumpCharge == "" && v.JumpChargeMultiplier == 0 && v.OrdinaryJumpRange == nil
		})
	}
}

// ERIDION restarted between the charge and the jump reads the charge again
// from the journal; restarted after the jump, it finds none. A supercruise
// jump keeps the charge; leaving the game ends it.
func TestTheChargeSurvivesARestartOnlyUntilTheJump(t *testing.T) {
	const charge = `"event":"JetConeBoost","BoostValue":4.000000`
	const jump = `"event":"FSDJump","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0],"JumpDist":1.0,"FuelUsed":0.1,"FuelLevel":19.9`
	const supercruise = `"event":"StartJump","JumpType":"Supercruise"`
	const relog = `"event":"LoadGame","FID":"SYNTHETIC-A","Commander":"Fixture","Ship":"asp","ShipID":7`
	const back = `"event":"Location","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]`
	for name, tc := range map[string]struct {
		before     []string
		charge     string
		multiplier float64
	}{
		"while charged":          {[]string{charge, supercruise}, "neutron", 4},
		"after the jump":         {[]string{charge, jump}, "", 1},
		"after leaving the game": {[]string{charge, `"event":"Shutdown"`, relog, back, `"event":"Loadout",` + ordinaryShip}, "", 1},
	} {
		t.Run(name, func(t *testing.T) {
			c := startChargedShip(t, ordinaryShip, tc.before...)
			writeFuelStatus(t, c.dir, inMainShipFlag, 0, 20, 10)
			c.wait("a range", func() bool { return c.pushed() > 0 })
			ordinary := c.spansh()
			if kind, multiplier, _ := c.charge(); kind != tc.charge || math.Max(multiplier, 1) != tc.multiplier || !near(c.pushed(), ordinary*tc.multiplier) || !near(c.page(), ordinary*tc.multiplier) {
				t.Fatalf("charge %q ×%v: %v from %v, page %v", kind, multiplier, c.pushed(), ordinary, c.page())
			}
		})
	}
}

// Another ship does not inherit a charge the journal reported for the
// previous one: its range is the ordinary one.
func TestAnotherShipDoesNotInheritTheCharge(t *testing.T) {
	c := startChargedShip(t, ordinaryShip, `"event":"JetConeBoost","BoostValue":4.000000`)
	writeFuelStatus(t, c.dir, inMainShipFlag, 0, 20, 10)
	c.wait("the charge", func() bool { kind, _, _ := c.charge(); return kind == "neutron" })
	c.event(`"event":"ShipyardSwap","ShipType":"asp","ShipID":8,"StoreOldShip":"asp","StoreShipID":7,"MarketID":1`)
	c.event(`"event":"Loadout",` + strings.Replace(ordinaryShip, `"ShipID":7`, `"ShipID":8`, 1))
	c.wait("the other ship", func() bool { return strings.HasSuffix(c.s.game.GameActionSnapshot().Session, "/8") })
	writeFuelStatus(t, c.dir, inMainShipFlag, 0, 20, 10)
	c.wait("its ordinary range", func() bool { return c.pushed() > 0 && near(c.pushed(), c.spansh()) })
	if kind, multiplier, _ := c.charge(); kind != "unknown" || multiplier != 0 {
		t.Fatalf("charge %q ×%v", kind, multiplier)
	}
}

// The insufficient-fuel warning compares ordinary ranges (approved 16
// December). While Ship Status shows a charged range, the warning says that
// its two ranges are without the charge.
func TestTheFuelWarningSaysItsRangesAreWithoutTheCharge(t *testing.T) {
	c := startChargedShip(t, ordinaryShip)
	writeFuelStatus(t, c.dir, inMainShipFlag, 0, 3, 10)
	warning := func() fuelWarningView { v, _ := c.s.fuel.current(); return v }
	c.wait("the warning", func() bool { return warning().State == "active" })
	first := warning()
	if first.WithoutCharge {
		t.Fatalf("no charge yet: %+v", first)
	}
	c.event(`"event":"JetConeBoost","BoostValue":4.000000`)
	c.wait("the charge", func() bool { return warning().WithoutCharge })
	charged := warning()
	if charged.Episode != first.Episode || *charged.CurrentRangeLY != *first.CurrentRangeLY || *charged.FullRangeLY != *first.FullRangeLY {
		t.Fatalf("the charge changed the warning: %+v then %+v", first, charged)
	}
	if !near(c.pushed(), *first.CurrentRangeLY*4) {
		t.Fatalf("Ship Status %v", c.pushed())
	}
}
