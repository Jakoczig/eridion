package webapp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/navstate"
)

// Game update 4.5 on a running host, through the journal and Status files.
// Every record is synthetic, in the shape of the community schemas; the
// system tokens and module symbols are the observed 4.5.0.0 ones.
func TestUpdate45LiveSession(t *testing.T) {
	dir := t.TempDir()
	base := time.Now().UTC().Add(-5 * time.Second)
	writeGameEvent(t, dir, `{"event":"Fileheader","timestamp":"`+stamp(base)+`","part":1,"gameversion":"4.5.0.0"}`)
	writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"`+stamp(base)+`","FID":"SYNTHETIC-A","Commander":"Fixture","Ship":"mediumsmuggler01","ShipID":21}`)
	writeGameEvent(t, dir, `{"event":"Loadout","timestamp":"`+stamp(base.Add(500*time.Millisecond))+`","Ship":"mediumsmuggler01","ShipID":21,"ShipName":"","HullHealth":1.0,"UnladenMass":412.5,"CargoCapacity":96,"MaxJumpRange":31.5,"FuelCapacity":{"Main":32.0,"Reserve":0.63},"Rebuy":3500000,"UnknownIn45":[1,2],"Modules":[{"Slot":"PowerPlant","Item":"int_powerplant_size6_class5","On":true,"Priority":1,"Health":1.0,"Engineering":{"EngineerID":300001,"BlueprintID":1,"BlueprintName":"PowerPlant_Boosted","Level":5,"Quality":1.0,"Modifiers":[{"Label":"PowerCapacity","Value":35.0,"OriginalValue":25.2,"LessIsGood":0}]}},{"Slot":"FrameShiftDrive","Item":"int_hyperdrive_overcharge_size5_class5","On":true,"Priority":0,"Health":1.0},{"Slot":"TinyHardpoint1","Item":"hpt_manifestscanneutraliser","On":true,"Priority":0,"Health":1.0},{"Slot":"Slot09_Size2","Item":"int_silentrunning_mkii_size2_class3","On":true,"Priority":0,"Health":1.0},{"Slot":"Slot10_Size1","Item":"int_unseen_module_size1_class1","On":true,"Priority":0,"Health":1.0}]}`)
	writeGameEvent(t, dir, `{"event":"Location","timestamp":"`+stamp(base.Add(time.Second))+`","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0],"SystemAllegiance":"Independent","SystemGovernment":"$government_Anarchy;","SystemGovernment_Localised":"Criminal","SystemSecurity":"$GALAXY_MAP_SECURITY_high_criminal;"}`)
	s := startG4IRouteServer(t, dir, t.TempDir(), nil)
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	raw, _ := json.Marshal(map[string]any{"multiple": true, "selected": "SYNTHETIC-A"})
	if _, e := s.accountRPC(context.Background(), "setGoAccounts", raw); e != nil {
		t.Fatal(e)
	}

	ship := legacyShip(s.game.Workspace().Parity, navstate.JumpBoost{})
	modules := ship["modules"].(map[string]any)
	field := func(slot, key string) any {
		m, _ := modules[slot].(map[string]any)
		return m[key]
	}
	if ship["type"] != "Copperhead" || len(modules) != 5 {
		t.Fatalf("Ship page: %v with %d modules", ship["type"], len(modules))
	}
	if field("PowerPlant", "name") != "Power Plant" || field("PowerPlant", "engineering") == nil || field("PowerPlant", "rating") != "A" {
		t.Fatalf("engineered power plant: %v", modules["PowerPlant"])
	}
	if field("TinyHardpoint1", "name") != "Manifest Scan Neutraliser" || field("TinyHardpoint1", "description") != "Fits the Copperhead only." || field("Slot09_Size2", "name") != "Emissions Sink Stabiliser" {
		t.Fatalf("new modules: %v %v", modules["TinyHardpoint1"], modules["Slot09_Size2"])
	}
	if unknown := field("Slot10_Size1", "name"); unknown == "" || field("Slot10_Size1", "mass") != nil {
		t.Fatalf("an unknown module got facts: %v", modules["Slot10_Size1"])
	}
	system := legacySystem(s.game.NavigationContext().Current)
	if system["government"] != "Criminal" || system["security"] != "High Criminal" || system["allegiance"] != "Independent" {
		t.Fatalf("System page: %v", system)
	}

	legal := func() (string, []history.CrimeRecord) {
		t.Helper()
		v, err := s.legalStatus(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		out := v.(map[string]any)
		return out["status"].(string), out["records"].([]history.CrimeRecord)
	}
	// Nothing reported yet: unknown, not Clean.
	if status, records := legal(); status != "" || len(records) != 0 {
		t.Fatalf("before any report: %q %v", status, records)
	}
	writeGameEvent(t, dir, `{"event":"EventFromTheFuture","timestamp":"`+stamp(time.Now())+`","Nested":{"a":[{"b":null}]}}`)
	writeGameEvent(t, dir, `{"event":"CommitCrime","timestamp":"`+stamp(time.Now())+`","CrimeType":"assault","Victim":"Private Name","Jurisdictions":[{"Type":"Faction","Name":"Fixture Syndicate","FactionID":1001,"Bounty":1000,"Confirmed":false,"Hostile":true}]}`)
	status := func(state, extra string) {
		t.Helper()
		body := `{"timestamp":"` + stamp(time.Now()) + `","event":"Status","Flags":16777224,"Flags2":0,"Pips":[4,4,4],"GuiFocus":0,"Fuel":{"FuelMain":20.0,"FuelReservoir":0.5},"Cargo":0.0` + state + extra + `}`
		if err := os.WriteFile(filepath.Join(dir, "Status.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	status(`,"LegalState":"Wanted"`, `,"FutureField":{"x":1}`)
	deadline := time.Now().Add(5 * time.Second)
	word, records := legal()
	for ; (word != "Wanted" || len(records) != 1) && time.Now().Before(deadline); word, records = legal() {
		time.Sleep(20 * time.Millisecond)
	}
	if word != "Wanted" || len(records) != 1 || records[0].Status != history.CrimeUnconfirmed || *records[0].Bounty != 1000 || records[0].Fine != nil {
		t.Fatalf("after the crime: %q %+v", word, records)
	}
	if encoded, _ := json.Marshal(records); strings.Contains(string(encoded), "Private Name") {
		t.Fatalf("the victim reached the display: %s", encoded)
	}
	// A Status without LegalState is unknown again.
	status("", "")
	deadline = time.Now().Add(5 * time.Second)
	for word, _ = legal(); word != "" && time.Now().Before(deadline); word, _ = legal() {
		time.Sleep(20 * time.Millisecond)
	}
	if word != "" {
		t.Fatalf("an unreported status is shown as %q", word)
	}
	// The pipeline is still live after the unknown records.
	writeGameEvent(t, dir, `{"event":"FSDJump","timestamp":"`+stamp(time.Now())+`","StarSystem":"Fixture Empty","SystemAddress":9007199254740994,"StarPos":[5,0,0],"SystemGovernment":"$government_None;","SystemSecurity":"$GAlAXY_MAP_INFO_state_anarchy;","SystemSecurity_Localised":"Anarchy"}`)
	deadline = time.Now().Add(5 * time.Second)
	for s.game.NavigationContext().Current == nil || s.game.NavigationContext().Current.Name != "Fixture Empty" {
		if time.Now().After(deadline) {
			t.Fatal("the live pipeline stopped")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if system = legacySystem(s.game.NavigationContext().Current); system["security"] != "Un-policed" {
		t.Fatalf("uninhabited system: %v", system)
	}
}
