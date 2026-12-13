package webapp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/docking"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/coder/websocket"
)

func TestG4FLandingPadLiveLifecycleAcrossDisplays(t *testing.T) {
	server, _, viewer, remote, dir := g2eFixture(t)
	main := dialScoped(t, server, "")
	paired := pairedSocket(t, viewer, remote)
	launcher := dialScoped(t, server, scopeLauncher)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	config := func(enabled bool) map[string]any {
		return map[string]any{"id": history.LandingPadModule, "enabled": enabled, "acknowledge": true}
	}
	read := func(display *websocket.Conn) docking.Assignment {
		t.Helper()
		reply := rpcWithMessage(t, ctx, display, "getGoLandingPad", map[string]any{})
		var value docking.Assignment
		if err := json.Unmarshal(reply["message"], &value); err != nil || len(reply["error"]) != 0 {
			t.Fatalf("unexpected read %s %v", reply, err)
		}
		return value
	}
	await := func(display *websocket.Conn, hasGrant bool) docking.Assignment {
		t.Helper()
		for {
			_, raw, err := display.Read(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var frame struct {
				Name    string
				Message docking.Assignment
			}
			if json.Unmarshal(raw, &frame) == nil && frame.Name == "goLandingPadChanged" && (frame.Message.GrantID != "") == hasGrant {
				if strings.Contains(string(raw), "PRIVATE_") {
					t.Fatal("docking notice leaked journal fields")
				}
				return frame.Message
			}
		}
	}
	write := func(kind, more string) {
		t.Helper()
		writeGameEvent(t, dir, fmt.Sprintf(`{"timestamp":%q,"event":%q%s}`, time.Now().UTC().Format(time.RFC3339Nano), kind, more))
	}
	// 13 December (physical acceptance mandate): LandingPad has no host
	// setting. The former test enabled it through setGoBuiltinModule (a
	// hidden backend switch, disabled by default, that blocked every grant
	// in the physical test); now the RPC is refused for LandingPad, and an
	// older profile's disabled record does not block grants.
	if got := rpcWithMessage(t, ctx, paired, "setGoBuiltinModule", config(true)); !strings.Contains(string(got["error"]), launcherOnlyError) {
		t.Fatalf("paired setting allowed: %v", got)
	}
	if got := rpcWithMessage(t, ctx, launcher, "setGoBuiltinModule", config(false)); !strings.Contains(string(got["error"]), "no host setting") {
		t.Fatalf("host LandingPad switch accepted: %v", got)
	}
	if first, second := read(main), read(paired); first.GrantID != "" || second.GrantID != "" {
		t.Fatalf("grant displayed before any docking: %v / %v", first, second)
	}
	write("DockingRequested", `,"StationName":"Fixture Station","StationType":"Ocellus"`)
	write("DockingGranted", `,"StationName":"Fixture Station","StationType":"Ocellus","LandingPad":7,"Private":"PRIVATE_TOKEN"`)
	first, second := await(main, true), await(paired, true)
	if first != second || first.Layout != "starport" || first.Pad != 7 {
		t.Fatalf("main and paired did not see the same verified assignment: %#v / %#v", first, second)
	}
	reconnected := dialScoped(t, server, "")
	if got := read(reconnected); got != first {
		t.Fatalf("reconnect lost live assignment: %+v", got)
	}
	write("Docked", "")
	await(main, false)
	await(paired, false)
	write("DockingGranted", `,"StationName":"Fixture Outpost","StationType":"Outpost","LandingPad":3`)
	if got := await(main, true); got.Layout != "unknown" || got.Pad != 3 || got.GrantID == first.GrantID {
		t.Fatalf("unexpected outpost evidence: %+v", got)
	}
	await(paired, true)
	// The approach: DockingComputer music and unrelated events keep it.
	write("Music", `,"MusicTrack":"DockingComputer"`)
	write("ReceiveText", `,"Channel":"npc","Message":"Fixture"`)
	write("DockingTimeout", `,"StationName":"Fixture Outpost"`)
	await(main, false)
	await(paired, false)
	if got := read(reconnected); got.GrantID != "" {
		t.Fatalf("timeout did not clear assignment: %+v", got)
	}
}
