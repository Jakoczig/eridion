package webapp

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// 1.0.2 review (R02): the engineering pages compare a goal with the modules
// of the ship its wishlist belongs to. So the answers that contain modules
// name that ship with the wishlist's own key.
func TestEngineeringAnswersNameTheirShip(t *testing.T) {
	s, owner, _, _, dir := g2eFixture(t)
	s.legacyTrial = true
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(s.URL(), "http")+"/?compat=g4a", &websocket.DialOptions{HTTPClient: owner, HTTPHeader: http.Header{"Origin": {s.URL()}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	display := collect(t, conn)
	type module struct{ Symbol string }
	type answer struct {
		wishlist, status, blueprints string
		modules, shown               map[string]module
	}
	read := func() (a answer) {
		t.Helper()
		var wishlist, status, blueprints struct {
			ShipID  string
			Modules map[string]module
			Data    struct {
				ShipID string
				Ship   struct{ Modules map[string]module }
			}
		}
		for name, target := range map[string]any{"getEngineeringWishlist": &wishlist, "getShipStatus": &status, "getBlueprints": &blueprints} {
			reply := display.rpc(t, name, nil)
			// The stored wishlist has another `data`; only its ship matters here.
			if err := json.Unmarshal(reply["message"], target); err != nil {
				t.Fatalf("%s: %v (%s)", name, err, reply["error"])
			}
		}
		return answer{wishlist.ShipID, status.ShipID, blueprints.Data.ShipID, blueprints.Data.Ship.Modules, status.Modules}
	}
	// The three answers are read one after another, so a change of ship can fall
	// between them. Each of them has to be right on its own, at any moment: a
	// ship's key comes only with that ship's modules, and without a key there
	// are no modules of either ship.
	const firstOnly, secondOnly = "hpt_mininglaser_fixed_medium", "hpt_cannon_gimbal_large"
	firstShip := ""
	check := func(what, name, ship string, modules map[string]module) {
		t.Helper()
		has := map[string]bool{}
		for _, m := range modules {
			has[m.Symbol] = true
		}
		if has[firstOnly] != (ship != "" && ship == firstShip) || has[secondOnly] != (ship != "" && ship != firstShip) {
			t.Fatalf("%s: %s names ship %q (the first is %q) with %+v", what, name, ship, firstShip, modules)
		}
	}
	wait := func(what string, done func(answer) bool) answer {
		t.Helper()
		var last answer
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			last = read()
			if firstShip != "" {
				check(what, "getBlueprints", last.blueprints, last.modules)
				check(what, "getShipStatus", last.status, last.shown)
			}
			if done(last) {
				return last
			}
		}
		t.Fatalf("%s: %+v", what, last)
		return last
	}
	same := func(a answer) bool { return a.wishlist == a.blueprints && a.wishlist == a.status }

	first := wait("first ship", func(a answer) bool { return a.wishlist != "" && same(a) && len(a.modules) != 0 })
	firstShip = first.wishlist
	check("first ship", "getBlueprints", first.blueprints, first.modules)
	check("first ship", "getShipStatus", first.status, first.shown)

	at := time.Now()
	event := func(line string) {
		at = at.Add(time.Second)
		writeGameEvent(t, dir, strings.Replace(line, "{", `{"timestamp":"`+stamp(at)+`",`, 1))
	}
	event(`{"event":"ShipyardSwap","ShipType":"python","ShipID":124,"StoreOldShip":"Asp","StoreShipID":123}`)
	// Between the swap and the Loadout nothing is known about the new ship.
	between := wait("swap", func(a answer) bool { return same(a) && a.wishlist != first.wishlist })
	if between.wishlist != "" || len(between.modules) != 0 {
		t.Fatalf("modules without a known ship after the swap: %+v", between)
	}
	event(`{"event":"Loadout","Ship":"python","ShipID":124,"Modules":[{"Slot":"LargeHardpoint1","Item":"hpt_cannon_gimbal_large","On":true}]}`)
	second := wait("second ship", func(a answer) bool { return same(a) && len(a.modules) != 0 })
	if second.wishlist == "" || second.wishlist == first.wishlist || second.modules["LargeHardpoint1"].Symbol != "hpt_cannon_gimbal_large" {
		t.Fatalf("second ship: %+v", second)
	}

	// Piloting the Nomad: the wishlist is still the mothership's, and so are
	// the modules its goals are compared with. The Ship page shows the Nomad.
	event(`{"event":"LaunchVessel","VesselType":"lander01","ID":98,"PlayerControlled":true}`)
	event(`{"event":"Loadout","Ship":"lander01","ShipID":98,"Modules":[{"Slot":"MainEngines","Item":"int_engine_lander","On":true}]}`)
	nomad := wait("Nomad", func(a answer) bool { return a.shown["MainEngines"].Symbol == "int_engine_lander" })
	if nomad.wishlist != second.wishlist || nomad.blueprints != second.wishlist || nomad.modules["LargeHardpoint1"].Symbol != "hpt_cannon_gimbal_large" || nomad.modules["MainEngines"].Symbol != "" {
		t.Fatalf("goals of the mothership compared with the Nomad: %+v", nomad)
	}
	// These are the Nomad's modules: not those of the wishlist's ship.
	if nomad.status != "" {
		t.Fatalf("the Nomad's modules are named as the mothership's: %+v", nomad)
	}
}
