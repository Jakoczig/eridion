package webapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/community"
	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"github.com/Jakoczig/eridion/go/internal/gamestate"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/navcontext"
	"github.com/Jakoczig/eridion/go/internal/navstate"
	"github.com/Jakoczig/eridion/go/internal/paritystate"
	"github.com/Jakoczig/eridion/go/internal/shipstate"
	"github.com/coder/websocket"
)

func TestLegacyRouteFuelEvidenceUsesCurrentFittedDrive(t *testing.T) {
	fuel, reserve, cargo, mass, tank := 10.0, 0.5, 4.0, 200.0, 16.0
	optimal, maxJump := 1200.0, 5.0
	on := true
	view := paritystate.View{
		Status:       paritystate.StatusView{State: "known", Flags: &paritystate.StatusFlags{InMainShip: true}, FuelMainT: &fuel, FuelReservoirT: &reserve, CargoT: &cargo},
		Ship:         shipstate.View{UnladenMassT: &mass, FuelCapacityT: &tank},
		ModulesState: "journal_last_known",
		Modules: []paritystate.Module{{
			Slot: "FrameShiftDrive", Item: "int_hyperdrive_size5_class5", On: &on, Reference: &paritystate.ModuleReference{},
			Engineering: &paritystate.Engineering{Modifiers: []paritystate.Modifier{{Label: "FSDOptimalMass", Value: &optimal}, {Label: "FSDMaxFuelPerJump", Value: &maxJump}}},
		}},
	}
	evidence := legacyFuelEvidence(view)
	// 13 December (physical validation of ten FSDJump records): the jump
	// mass excludes the reserve tank; this previously expected 204.5
	// (unladen + cargo + reserve).
	if evidence["dryMass"] != 204.0 || evidence["availableFuel"] != 10.0 || evidence["optimalMass"] != optimal || evidence["maxFuelPerJump"] != maxJump {
		t.Fatalf("unexpected fuel inputs: %+v", evidence)
	}
	view.Modules = append(view.Modules, paritystate.Module{Item: "int_guardianfsdbooster_size5"})
	if evidence := legacyFuelEvidence(view); evidence != nil {
		t.Fatalf("unverified booster still enables forecast: %+v", evidence)
	}
}

func TestLegacyTrialBiologyKeepsCyclesAndInferenceSeparate(t *testing.T) {
	samples := []history.BioSample{
		{Species: "fixture", Session: "new", Source: "file", Stage: "Sample", At: "3"},
		{Species: "fixture", Session: "older", Source: "file", Stage: "Log", At: "2"},
	}
	v := map[string]any{
		"confirmed":  []explorestate.OrganismView{{Species: "Fixture", SpeciesID: "fixture", LastObservedAt: "3"}},
		"candidates": []fieldops.Candidate{{Name: "Possible", Inference: fieldops.Possible}, {Name: "Excluded", Inference: fieldops.Excluded}},
		"samples":    samples,
	}
	result := legacyBiology(v)
	predictions := result["predictions"].([]map[string]any)
	progress := result["organisms"].([]map[string]any)[0]["scanProgress"].([]map[string]any)
	if len(predictions) != 1 || predictions[0]["species"] != "Possible" || len(progress) != 0 {
		t.Fatalf("invalid cross-session projection: %+v", result)
	}
	samples[1].Session = "new"
	progress = legacyBiology(v)["organisms"].([]map[string]any)[0]["scanProgress"].([]map[string]any)
	if len(progress) != 2 || progress[0]["scanType"] != "Log" || progress[1]["timestamp"] != "3" {
		t.Fatalf("unexpected verified progression: %+v", progress)
	}
	distance, remaining := 65.0, 35.0
	v["liveSpacing"] = fieldops.Spacing{AllLocationsKnown: true, DistanceM: &distance, RemainingM: &remaining}
	active := legacyBiology(v)["organisms"].([]map[string]any)[0]
	if active["g4bDistanceRemaining"] != &remaining || len(active["scanPositions"].([]any)) != 0 {
		t.Fatalf("spacing distance or privacy invariant: %+v", active)
	}
	v["samples"] = append([]history.BioSample{{Species: "fixture", Session: "new", Source: "file", Stage: "Analyse", At: "4"}}, samples...)
	v["confirmed"] = []explorestate.OrganismView{{Species: "Fixture", SpeciesID: "fixture", Complete: true, LastObservedAt: "4"}}
	completed := legacyBiology(v)["organisms"].([]map[string]any)[0]
	if completed["isComplete"] != true || len(completed["scanProgress"].([]map[string]any)) != 3 || completed["g4bDistanceRemaining"] != nil {
		t.Fatalf("analysis should complete the cycle and clear spacing: %+v", completed)
	}
}

func TestWishlistCommanderSwitchRejectsBoundWriter(t *testing.T) {
	s := twoCommanderServer(t)
	ctx := context.Background()
	first, fid, err := s.game.ReadEngineeringWishlist(ctx)
	if err != nil || fid != "SYNTHETIC-A" {
		t.Fatalf("initial wishlist commander: %q, %v", fid, err)
	}
	first.Data["daedalus_engineering_wishlist_fixture"] = []byte(`[{"id":"A only"}]`)
	if err := s.game.SaveEngineeringWishlist(ctx, fid, first.Wishlist); err != nil {
		t.Fatal(err)
	}
	if _, err := s.accountRPC(ctx, "setGoAccounts", []byte(`{"multiple":true,"selected":"SYNTHETIC-B"}`)); err != nil {
		t.Fatal(err)
	}
	next, nextFID, err := s.game.ReadEngineeringWishlist(ctx)
	if err != nil || nextFID != "SYNTHETIC-B" || next.Revision != 0 || len(next.Data) != 0 {
		t.Fatalf("switched wishlist: %+v, %q, %v", next, nextFID, err)
	}
	first.Revision = 1
	if err := s.game.SaveEngineeringWishlist(ctx, fid, first.Wishlist); err == nil {
		t.Fatal("the old commander-bound writer remained active")
	}
}

func TestLegacyTrialUsesAuthenticatedCommanderProjection(t *testing.T) {
	s, owner, viewer, remoteURL, dir := g2eFixture(t)
	s.legacyTrial = true
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var displays []*frames
	for _, test := range []struct {
		client *http.Client
		origin string
	}{
		{owner, s.URL()}, {viewer, remoteURL},
	} {
		url := "ws" + strings.TrimPrefix(test.origin, "http") + "/?compat=g4a"
		conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPClient: test.client, HTTPHeader: http.Header{"Origin": {test.origin}}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.CloseNow() })
		ship := string(rpcMessage(t, ctx, conn, "getShipStatus", nil)["message"])
		survey := string(rpcWithMessage(t, ctx, conn, "getExplorationSystem", map[string]any{})["message"])
		route := string(rpcWithMessage(t, ctx, conn, "getExplorationRoute", map[string]any{})["message"])
		if !strings.Contains(route, "Fixture Beta") || !strings.Contains(route, "\"jumpNumber\"") || strings.Contains(route, "PRIVATE") {
			t.Fatalf("unexpected compatibility route payload: %s", route)
		}
		mapInput := string(rpcWithMessage(t, ctx, conn, "getSystem", map[string]any{})["message"])
		if !strings.Contains(mapInput, "\"9007199254740997\"") || !strings.Contains(mapInput, "\"g4bOrbitalInput\":true") || strings.Contains(mapInput, "PRIVATE") {
			t.Fatalf("unexpected orbital input: %s", mapInput)
		}
		materials := string(rpcWithMessage(t, ctx, conn, "getMaterials", nil)["message"])
		if !strings.Contains(materials, "\"g4bEngineering\":true") || !strings.Contains(materials, "\"name\":\"iron\"") || strings.Contains(materials, "PRIVATE") {
			t.Fatalf("unexpected engineering input: %s", materials)
		}
		if !strings.Contains(survey, "Fixture Alpha") || !strings.Contains(survey, "\"bodies\"") || strings.Contains(survey, "PRIVATE") {
			t.Fatalf("unexpected compatibility survey payload: %s", survey)
		}
		// Changed on 17 December by maintainer requirement: Ship Status shows
		// the ship's own name and identifier (this previously expected no
		// private field at all). Nothing else private (commander, FID) is in
		// the payload.
		var shipFields struct{ Name, Ident string }
		_ = json.Unmarshal([]byte(ship), &shipFields)
		withoutShip := strings.NewReplacer(`"name":"PRIVATE_CUSTOM_NAME"`, "", `"ident":"PRIVATE_IDENT"`, "").Replace(ship)
		if !strings.Contains(ship, "FrameShiftDrive") || !strings.Contains(ship, "\"modules\"") || shipFields.Name != "PRIVATE_CUSTOM_NAME" || shipFields.Ident != "PRIVATE_IDENT" || strings.Contains(withoutShip, "PRIVATE") {
			t.Fatalf("unexpected compatibility ship payload: %s", ship)
		}
		locker := string(rpcMessage(t, ctx, conn, "getInventory", nil)["message"])
		mining := string(rpcMessage(t, ctx, conn, "getMiningStatus", nil)["message"])
		if !strings.Contains(mining, "Platinum") || !strings.Contains(mining, "\"isGood\":true") || strings.Contains(mining, "estimatedProfit") {
			t.Fatalf("unexpected legacy mining projection: %s", mining)
		}
		if !strings.Contains(ship, "Platinum") || !strings.Contains(locker, "Medkit") || strings.Contains(locker, "backpack") {
			t.Fatalf("unexpected manifest or locker projection: %s / %s", ship, locker)
		}
		if resp := rpcMessage(t, ctx, conn, "toggleSwitch", map[string]string{"switchName": "lights"}); len(resp["error"]) == 0 {
			t.Fatal("legacy command was enabled")
		}
		if resp := rpcMessage(t, ctx, conn, "getGoProviders", nil); len(resp["error"]) == 0 {
			t.Fatal("compatibility connection received launcher-only information")
		}
		if resp := rpcWithMessage(t, ctx, conn, "systemMediaTransport", map[string]string{"action": "seek"}); !strings.Contains(string(resp["error"]), "Unsupported media transport") {
			t.Fatalf("invalid transport action accepted: %+v", resp)
		}
		displays = append(displays, collect(t, conn))
	}
	ownerDisplay, pairedDisplay := displays[0], displays[1]
	if r := ownerDisplay.rpc(t, "getEngineeringWishlist", nil); r["message"] == nil {
		t.Fatalf("owner wishlist unavailable: %s", r["error"])
	}
	if r := pairedDisplay.rpc(t, "getEngineeringWishlist", nil); r["message"] == nil {
		t.Fatalf("paired wishlist unavailable: %s", r["error"])
	}
	first := map[string]any{"revision": 0, "data": map[string]any{"daedalus_engineering_wishlist_fixture": []string{"pairing-test"}}}
	if r := pairedDisplay.rpc(t, "saveEngineeringWishlist", first); r["message"] == nil {
		t.Fatalf("paired wishlist write denied: %s", r["error"])
	}
	if r := ownerDisplay.rpc(t, "saveEngineeringWishlist", first); r["error"] == nil {
		t.Fatal("stale owner write overwrote the paired edit")
	}
	if r := ownerDisplay.rpc(t, "getEngineeringWishlist", nil); !strings.Contains(string(r["message"]), "pairing-test") {
		t.Fatalf("owner did not see the paired edit: %+v", r)
	}
	writeGameEvent(t, dir, `{"event":"FSDJump","timestamp":"`+stamp(time.Now())+`","StarSystem":"Fixture Live Survey","SystemAddress":9007199254740995,"StarPos":[3,4,5]}`)
	for _, display := range displays {
		deadline := time.After(5 * time.Second)
	wait:
		for {
			select {
			case name := <-display.names:
				if name == "syncMessage" && strings.Contains(display.payload(name), "g4aSurveyChanged") {
					survey := string(display.rpc(t, "getExplorationSystem", map[string]any{})["message"])
					if strings.Contains(survey, "Fixture Live Survey") {
						break wait
					}
				}
			case <-deadline:
				t.Fatal("authenticated display did not receive live survey invalidation")
			}
		}
	}
	cargoStamp := stamp(time.Now().Add(time.Second))
	if err := os.WriteFile(filepath.Join(dir, "Cargo.json"), []byte(`{"event":"Cargo","Vessel":"Ship","Count":2,"Inventory":[{"Name":"copper","Name_Localised":"Fixture Copper","Count":2,"Stolen":0}],"timestamp":"`+cargoStamp+`"}`), 0600); err != nil {
		t.Fatal(err)
	}
	writeGameEvent(t, dir, `{"event":"Cargo","Vessel":"Ship","Count":2,"timestamp":"`+cargoStamp+`"}`)
	waitLegacyInventory := func(display *frames, sidecar, rpc, expected string) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case name := <-display.names:
				if name != "gameStateChange" {
					continue
				}
				if display.payload(name) == `{"_changedFile":"`+sidecar+`"}` && strings.Contains(string(display.rpc(t, rpc, nil)["message"]), expected) {
					return
				}
			case <-deadline:
				t.Fatalf("missing scoped %s invalidation and projection (last: %s)", sidecar, display.payload("gameStateChange"))
			}
		}
	}
	for _, display := range displays {
		waitLegacyInventory(display, "Cargo", "getShipStatus", "Fixture Copper")
	}
	writeGameEvent(t, dir, `{"event":"ShipLocker","timestamp":"`+stamp(time.Now().Add(2*time.Second))+`","Consumables":[{"Name":"healthpack","Name_Localised":"Updated Medkit","Count":7}],"Components":[],"Items":[],"Data":[]}`)
	for _, display := range displays {
		waitLegacyInventory(display, "ShipLocker", "getInventory", "Updated Medkit")
	}
	unmarked := dialScoped(t, s, "")
	if resp := rpcMessage(t, ctx, unmarked, "getShipStatus", nil); len(resp["error"]) == 0 {
		t.Fatal("legacy reads were enabled for the regular frontend")
	}
}

func TestLegacyLoadingStatusDistinguishesImportFromReadiness(t *testing.T) {
	s := &Server{}
	for _, importing := range []bool{true, false} {
		status := s.loadingStatus(importing)
		if status["loadingComplete"] != !importing || status["loadingInProgress"] != importing {
			t.Fatalf("incorrect loading status: %+v", status)
		}
	}
}

func TestLegacyOrbitalCacheKeepsJournalAndVerifiesIdentity(t *testing.T) {
	point := &navcontext.Point{Name: "Fixture", Address: "9007199254740993"}
	body := explorestate.BodyView{BodyID: "1", Name: "Observed", Details: &explorestate.BodyDetails{}}
	local := explorestate.ExplorationView{SystemName: "Fixture", Bodies: []explorestate.BodyView{body}}
	distance := 18.0
	external := community.View{
		Status: "cached", SystemName: point.Name, SystemAddress: point.Address,
		Bodies: []explorestate.BodyView{
			{BodyID: "1", Name: "Lower priority", Details: &explorestate.BodyDetails{}},
			{BodyID: "2", Name: "Cached body", Details: &explorestate.BodyDetails{}},
		},
		Stations: []community.Station{{Name: "Fixture station", Type: "Coriolis Starport", DistanceLS: &distance}},
	}
	v := legacyOrbitalWithCommunity(point, local, external)
	bodies := v["bodies"].([]map[string]any)
	if len(bodies) != 2 || bodies[0]["name"] != "Observed" || bodies[1]["name"] != "Cached body" || len(v["stations"].([]map[string]any)) != 1 {
		t.Fatalf("orbital input: %+v", v)
	}
	external.SystemAddress = "9007199254740992"
	if v := legacyOrbitalWithCommunity(point, local, external); v["stations"] != nil || len(v["bodies"].([]map[string]any)) != 1 {
		t.Fatalf("foreign system leaked into orbital input: %+v", v)
	}
}

func TestLegacyBiologyUsesExactBaseValueAndSeparatesPredictions(t *testing.T) {
	const species = "$Codex_Ent_Cone_Name;"
	v := map[string]any{
		"confirmed": []explorestate.OrganismView{{GenusID: species, SpeciesID: species, Species: "Observed Bark Mound", Complete: true}},
		"candidates": []fieldops.Candidate{
			{Genus: species, Symbol: species, Name: "Bark Mound", Inference: fieldops.Possible},
			{Symbol: "UnknownSpecies", Name: "Unknown", Inference: fieldops.Unknown},
		},
	}
	result := legacyBiology(v)
	predictions := result["predictions"].([]map[string]any)
	if len(predictions) != 1 || predictions[0]["speciesId"] != "UnknownSpecies" || predictions[0]["evidenceState"] != fieldops.Unknown {
		t.Fatal("expected only the explicitly uncertain prediction")
	}
	body := result["organisms"].([]map[string]any)[0]
	value, ok := body["reward"].(*float64)
	if !ok || value == nil || *value != 1471900 || body["speciesId"] != species || result["isFirstFootfall"] != nil {
		t.Fatalf("unverified reward or species identity: %+v", result)
	}
}

func TestLegacyModuleInspectorUsesFinalWitnessedModifiers(t *testing.T) {
	stock := 4.0
	final := 5.25
	mod := paritystate.Module{Slot: "MainEngines", Reference: &paritystate.ModuleReference{MassT: &stock, PowerMW: &stock},
		Engineering: &paritystate.Engineering{Modifiers: []paritystate.Modifier{{Label: "PowerDraw", Value: &final, OriginalValue: &stock}}},
	}
	inspect := func(mod paritystate.Module) map[string]any {
		projection := legacyShip(paritystate.View{Modules: []paritystate.Module{mod}}, navstate.JumpBoost{})
		return projection["modules"].(map[string]any)[mod.Slot].(map[string]any)
	}
	if entry := inspect(mod); entry["mass"] != nil || entry["power"] != &final {
		t.Fatalf("expected final draw and unknown modified mass: %+v", entry)
	}
	mod.Engineering.Truncated = true
	if entry := inspect(mod); entry["mass"] != nil || entry["power"] != nil {
		t.Fatalf("incomplete engineering reported performance: %+v", entry)
	}
}

func TestLegacyRouteValuesOnlyWitnessedSpecies(t *testing.T) {
	const barkMound = "$Codex_Ent_Cone_Name;"
	rows := []map[string]any{{"address": "1"}, {"address": "2"}, {"address": "3"}}
	addLegacyRouteBioValue(map[string]any{"route": rows}, map[string][]explorestate.RouteSpecies{
		"1": {{SpeciesID: barkMound, Complete: true}, {SpeciesID: barkMound}},
		"2": {{SpeciesID: "unsupported", Complete: true}},
		"3": {{SpeciesID: barkMound}},
	})
	if rows[0]["bioValue"] != 2943800.0 || rows[0]["bioValueExtracted"] != 1471900.0 ||
		rows[1]["bioValue"] != nil || rows[1]["bioValueExtracted"] != nil ||
		rows[2]["bioValue"] != 1471900.0 || rows[2]["bioValueExtracted"] != 0.0 {
		t.Fatalf("unexpected route estimates: %+v", rows)
	}
}

type routeLookupTransport func(*http.Request) (*http.Response, error)

func (transport routeLookupTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestLegacyRouteOrbitalLookupSharesVerifiedCache(t *testing.T) {
	point := navcontext.Point{Name: "Unvisited Fixture", Address: "9007199254740993", Source: "verified_route"}
	var requests int
	manager := community.New("", &http.Client{Transport: routeLookupTransport(func(request *http.Request) (*http.Response, error) {
		requests++
		identity := `"name":"Unvisited Fixture","id64":9007199254740993`
		var details string
		switch request.URL.Path {
		case "/api-v1/system":
			details = `,"coords":{"x":0,"y":1,"z":2}`
		case "/api-system-v1/bodies":
			details = `,"bodyCount":1,"bodies":[{"bodyId":1,"name":"Unvisited Fixture A","type":"Star","subType":"G (White-Yellow) Star"}]`
		case "/api-system-v1/stations":
			details = `,"stations":[]`
		default:
			t.Fatalf("unexpected endpoint: %s", request.URL.Path)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{" + identity + details + "}"))}, nil
	})})
	defer manager.Close()
	if err := manager.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	server := Server{community: manager}
	ctx := context.Background()
	survey := explorestate.ExplorationView{}
	<-manager.Schedule(ctx, "main", point.Name, point.Address, true, nil).Done
	if count, ok := manager.CachedBodyCount(point.Name, point.Address); requests != 3 || !ok || count != 1 {
		t.Fatalf("verified route body count not cached: requests=%d count=%d ok=%t", requests, count, ok)
	}
	view := server.legacyOrbitalView(&point, survey)
	bodies, ok := view["bodies"].([]map[string]any)
	if requests != 3 || !ok || len(bodies) != 1 || bodies[0]["name"] != "Unvisited Fixture A" {
		t.Fatalf("viewer did not receive shared cached result: requests=%d result=%+v", requests, view)
	}
}

func TestLegacyPairedDisplayCanFillSharedVerifiedRouteCache(t *testing.T) {
	const identity = `"name":"Fixture Beta","id64":9007199254740994`
	var calls atomic.Int32
	client := &http.Client{Transport: routeLookupTransport(func(request *http.Request) (*http.Response, error) {
		calls.Add(1)
		if request.URL.Host != "www.edsm.net" || request.URL.Query().Get("systemName") != "Fixture Beta" || request.Header.Get("Authorization") != "" {
			t.Errorf("unexpected outbound request: %s", request.URL)
		}
		data := `,"bodyCount":1,"bodies":[{"bodyId":1,"name":"Fixture Beta A","type":"Star","subType":"G (White-Yellow) Star"}]`
		if request.URL.Path == "/api-system-v1/stations" {
			data = `,"stations":[]`
		}
		if request.URL.Path == "/api-v1/system" {
			data = `,"coords":{"x":1,"y":2,"z":3}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{" + identity + data + "}"))}, nil
	})}
	server, owner, paired, remoteURL, _ := g2eFixture(t, client)
	server.legacyTrial = true
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, address := server.game.SystemIdentity(); address == "" {
		t.Fatal("test does not have a verified origin")
	}
	dial := func(client *http.Client, origin string) *websocket.Conn {
		t.Helper()
		conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(origin, "http")+"/?compat=g4a", &websocket.DialOptions{
			HTTPClient: client, HTTPHeader: http.Header{"Origin": {origin}},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.CloseNow() })
		return conn
	}
	viewer := dial(paired, remoteURL)
	query := map[string]any{"name": "Fixture Beta"}
	rpcMessage(t, ctx, viewer, "getSystem", query)
	if calls.Load() != 0 {
		t.Fatal("paired display initiated a lookup without consent")
	}
	grantEDSMLookups(t, server) // 21 December: EDSM public reference's Read permission (previously only SetEnabled)
	if got := rpcMessage(t, ctx, viewer, "getSystem", query); !strings.Contains(string(got["message"]), "Fixture Beta A") {
		t.Fatalf("paired lookup returned no verified community body: %s (%d outbound requests)", got["message"], calls.Load())
	}
	main := dial(owner, server.URL())
	before := calls.Load()
	got := rpcMessage(t, ctx, main, "getSystem", map[string]any{"name": "Fixture Beta", "useCache": true})
	if !strings.Contains(string(got["message"]), "Fixture Beta A") || calls.Load() != before {
		t.Fatalf("main display did not reuse paired cache: %s (%d outbound requests)", got["message"], calls.Load())
	}
}

func TestLegacyBiologyMatchesFixedAndShortJournalTimestamps(t *testing.T) {
	const stamp = "2026-12-01T04:30:00"
	genus := "$Codex_Ent_Bacterial_Genus_Name;"
	species := "$Codex_Ent_Bacterial_01_Name;"
	organism := explorestate.OrganismView{GenusID: genus, SpeciesID: species, Species: "Bacterium", VariantID: "lime", LastObservedAt: stamp + ".1234567Z"}
	remaining := 500.0
	input := map[string]any{
		"confirmed":   []explorestate.OrganismView{organism},
		"samples":     []history.BioSample{{At: stamp + ".123456700Z", Stage: "Log", Session: "session", Source: "journal", Genus: genus, Species: species, Variant: "lime"}},
		"liveSpacing": fieldops.Spacing{RemainingM: &remaining, AllLocationsKnown: true},
		"legacyRadar": gamestate.LegacyBioRadar{Player: fieldops.Position{Radius: 1_000_000}, Points: []fieldops.Position{{Radius: 1_000_000}}},
	}
	result := legacyBiology(input)
	row := result["organisms"].([]map[string]any)[0]
	if len(row["scanProgress"].([]map[string]any)) != 1 || row["g4bDistanceRemaining"] != &remaining || len(row["scanPositions"].([]map[string]float64)) != 1 {
		t.Fatalf("the same journal instant lost the sample cycle: %+v", row)
	}
	if sameJournalInstant(stamp+".123456700Z", stamp+".123456701Z") || sameJournalInstant("", "") ||
		!sameJournalInstant(stamp+".000000000Z", stamp+"Z") {
		t.Fatal("journal timestamp identity was weakened")
	}
}

// 17 December: Targeting mode comes from verified Status: Analysis for the
// analysis HUD, Combat for a known false flag (no combat needed), and no
// mode when the telemetry is unknown or stale.
func TestLegacyCmdrStatusHUDMode(t *testing.T) {
	mode := func(v paritystate.StatusView) any {
		flags, _ := legacyCmdrStatus(v)["flags"].(map[string]any)
		if flags == nil {
			return "no flags"
		}
		value, ok := flags["hudInAnalysisMode"]
		if !ok {
			return "unknown"
		}
		return value
	}
	known := func(analysis bool) paritystate.StatusView {
		return paritystate.StatusView{State: "known", Flags: &paritystate.StatusFlags{InMainShip: true, AnalysisMode: analysis}}
	}
	if got := mode(known(true)); got != true {
		t.Fatalf("analysis: %v", got)
	}
	if got := mode(known(false)); got != false {
		t.Fatalf("combat: %v", got)
	}
	stale := known(true)
	stale.State = "stale_source"
	if got := mode(stale); got != "unknown" {
		t.Fatalf("stale: %v", got)
	}
	if got := mode(paritystate.StatusView{State: "known"}); got != "no flags" {
		t.Fatalf("no flags: %v", got)
	}
	flags, _ := legacyCmdrStatus(known(false))["flags"].(map[string]any)
	if flags["lightsOn"] != false || flags["inMainShip"] != true {
		t.Fatalf("the other flags changed: %v", flags)
	}
}
