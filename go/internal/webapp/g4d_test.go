package webapp

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestG4DCanonicalDisplayAuthority(t *testing.T) {
	server, owner, paired, remoteURL, _ := g2eFixture(t)
	server.legacyTrial = true
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dial := func(client *http.Client, origin string) *websocket.Conn {
		t.Helper()
		socket, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(origin, "http")+"/?compat=g4a", &websocket.DialOptions{
			HTTPClient: client,
			HTTPHeader: http.Header{"Origin": {origin}},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { socket.CloseNow() })
		return socket
	}
	main := dial(owner, server.URL())
	viewer := dial(paired, remoteURL)
	for _, request := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"getG4DExplorationLog", map[string]any{"view": "visits"}, "Fixture Alpha"},
		{"getG4DLocalActivity", map[string]any{"context": "missions"}, ""},
	} {
		t.Run(request.name, func(t *testing.T) {
			allowed := rpcMessage(t, ctx, main, request.name, request.args)
			if len(allowed["error"]) != 0 || !strings.Contains(string(allowed["message"]), request.want) {
				t.Fatalf("main display response %v", allowed)
			}
			// Changed on 12 December by maintainer requirement: a paired
			// display reads the exploration history and the Local Activity
			// page like the main display. This previously expected both to
			// be refused; the export below still is.
			paired := rpcMessage(t, ctx, viewer, request.name, request.args)
			if len(paired["error"]) != 0 || string(paired["message"]) != string(allowed["message"]) {
				t.Fatalf("paired display response %v", paired)
			}
		})
	}
	t.Run("G4F private BGS export scope", func(t *testing.T) {
		args := map[string]any{"context": "powerplay", "ticks": true, "acknowledge": true}
		denied := rpcMessage(t, ctx, viewer, "exportG4FLocalActivity", args)
		if len(denied["message"]) != 0 || !strings.Contains(string(denied["error"]), "main display") {
			t.Fatalf("paired export granted: %v", denied)
		}
		delete(args, "acknowledge")
		noAck := rpcMessage(t, ctx, main, "exportG4FLocalActivity", args)
		if len(noAck["message"]) != 0 || !strings.Contains(string(noAck["error"]), "acknowledgment") {
			t.Fatalf("unreviewed export granted: %v", noAck)
		}
		args["acknowledge"] = true
		result := rpcMessage(t, ctx, main, "exportG4FLocalActivity", args)
		if len(result["error"]) != 0 || !strings.Contains(string(result["message"]), "Commander,Event,SystemAddress,Faction,Category,ObservedAt,Amount,Unit,Qualifier,Period") {
			t.Fatalf("typed main export unavailable: %v", result)
		}
		args["fid"] = "OTHER"
		mismatch := rpcMessage(t, ctx, main, "exportG4FLocalActivity", args)
		if len(mismatch["message"]) != 0 || len(mismatch["error"]) == 0 {
			t.Fatalf("different commander export granted: %v", mismatch)
		}
	})
	raw := base64.StdEncoding.EncodeToString([]byte(`<Root PresetName="Fixture"><LandingGearToggle><Primary Device="Keyboard" Key="Key_L"/></LandingGearToggle></Root>`))
	for _, request := range []struct {
		name string
		args map[string]any
	}{
		{"getG4DSessionEvidence", map[string]any{}},
		{"getG4DMarketQuotes", map[string]any{"commodity": "gold"}},
		{"getG4DBindingGuide", map[string]any{"base64": raw}},
	} {
		t.Run(request.name, func(t *testing.T) {
			a := rpcMessage(t, ctx, main, request.name, request.args)
			b := rpcMessage(t, ctx, viewer, request.name, request.args)
			if len(a["error"]) != 0 || len(b["error"]) != 0 || string(a["message"]) != string(b["message"]) {
				t.Fatalf("gameplay reads differ, main %v, paired %v", a, b)
			}
		})
	}
}
