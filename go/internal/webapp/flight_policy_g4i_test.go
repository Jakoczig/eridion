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

// G4I consolidated item 1: the ERIDION terminal owns automatic navigation.
// A profile carrying the old launcher switching rules (every display
// selected, charge and jump rules, map during FSD, restore) is restarted;
// canonical main and paired terminals receive renderer capabilities only,
// so those rules cannot switch their screens. The experimental terminal
// keeps its own policy unchanged.
func TestCanonicalTerminalsReceiveCapabilitiesNotNavigationRules(t *testing.T) {
	s, owner, viewer, remoteURL, _ := g2eFixture(t)
	s.legacyTrial = true
	off := false
	old := displayConfig{LocalAtlas: &off, MapDuringFSD: true, Charge: true, Jump: true, Restore: true, Owner: true, AllViewers: true, CloseMode: "tray"}
	raw, _ := json.Marshal(old)
	if err := s.saveDisplayConfig(raw); err != nil {
		t.Fatal(err)
	}
	// Restart with the stored profile: the old rules load unchanged. A
	// separate server value loads it, so the live server is not replaced
	// under its own background work.
	restarted := &Server{}
	restarted.initCompanion(Options{StorageDir: s.profile})
	loaded := restarted.companion.config
	if !loaded.MapDuringFSD || !loaded.Charge || !loaded.Jump || !loaded.Owner || !loaded.AllViewers {
		t.Fatalf("old launcher rules not preserved: %+v", loaded)
	}
	s.companion.mu.Lock()
	s.companion.config = loaded
	s.companion.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "wss"+strings.TrimPrefix(remoteURL, "https")+"/?compat=g4a", &websocket.DialOptions{HTTPClient: viewer, HTTPHeader: http.Header{"Origin": {remoteURL}}})
	if err != nil {
		t.Fatal(err)
	}
	for name, client := range map[string]*laneClient{"main": dialLane(t, s, owner), "paired": laneFrom(t, conn)} {
		client.send(t, "context", "getGoNavigationContext")
		reply, _ := client.wait(t, "context", 5*time.Second)
		var message struct {
			Policy map[string]any `json:"policy"`
		}
		if err := json.Unmarshal(reply["message"], &message); err != nil {
			t.Fatalf("%s: %s %s", name, reply["message"], reply["error"])
		}
		if len(message.Policy) != 2 || message.Policy["galaxyMap"] != true || message.Policy["localAtlas"] != false {
			t.Fatalf("%s terminal received navigation rules: %v", name, message.Policy)
		}
	}
	// 19 December (maintainer request: the launcher no longer shows these
	// rules, and hidden host settings must not override a display's own
	// behaviour): in the desktop build the experimental terminal receives
	// capabilities only as well. This previously expected the old rules
	// there; a build without the canonical terminal keeps them.
	legacy := s.displayPolicy(socketPrincipal{role: "owner"})
	if len(legacy) != 2 || legacy["galaxyMap"] != true || legacy["localAtlas"] != false {
		t.Fatalf("hidden launcher rules reach the experimental terminal: %v", legacy)
	}
	s.legacyTrial = false
	if old := s.displayPolicy(socketPrincipal{role: "owner"}); old["selected"] != true || old["charge"] != true || old["mapDuringFSD"] != true {
		t.Fatalf("experimental build policy changed: %v", old)
	}
}
