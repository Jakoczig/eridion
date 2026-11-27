package webapp

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/coder/websocket"
)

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
		if !strings.Contains(ship, "FrameShiftDrive") || !strings.Contains(ship, "\"modules\"") || strings.Contains(ship, "PRIVATE") {
			t.Fatalf("unexpected compatibility ship payload: %s", ship)
		}
		if resp := rpcMessage(t, ctx, conn, "toggleSwitch", map[string]string{"switchName": "lights"}); len(resp["error"]) == 0 {
			t.Fatal("legacy command was enabled")
		}
		if resp := rpcMessage(t, ctx, conn, "getGoProviders", nil); len(resp["error"]) == 0 {
			t.Fatal("compatibility connection received launcher-only information")
		}
		displays = append(displays, collect(t, conn))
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
	unmarked := dialScoped(t, s, "")
	if resp := rpcMessage(t, ctx, unmarked, "getShipStatus", nil); len(resp["error"]) == 0 {
		t.Fatal("legacy reads were enabled for the regular frontend")
	}
}
