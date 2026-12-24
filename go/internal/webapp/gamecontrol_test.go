package webapp

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
)

type noPhysicalInput struct {
	foreground atomic.Bool
	taps       atomic.Int32
}

func (input *noPhysicalInput) Foreground() gamecontrol.Window {
	if input.foreground.Load() {
		return gamecontrol.Window{Handle: 1, Process: 1}
	}
	return gamecontrol.Window{}
}
func (input *noPhysicalInput) Tap(gamecontrol.Window, uint16) error {
	input.taps.Add(1)
	return nil
}

func TestG4FGameActionsHaveEqualGameplayScopeAndLauncherOnlyConfiguration(t *testing.T) {
	s, _, paired, remoteURL, _ := g2eFixture(t)
	input := &noPhysicalInput{}
	s.gameControls = gamecontrol.New(input, nil, func() gamecontrol.Snapshot {
		return gamecontrol.Snapshot{
			Epoch: s.account.current(), Commander: "Fixture", Session: "Synthetic",
			System: "9007199254740993", Ready: true, StatusAt: time.Now(),
		}
	}, gamecontrol.Config{}, gamecontrol.Bindings{}, func(gamecontrol.Config) error { return nil })
	t.Cleanup(s.gameControls.Cancel)
	main, viewer := dialScoped(t, s, ""), pairedSocket(t, paired, remoteURL)
	launcher := dialScoped(t, s, scopeLauncher)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, name := range []string{"getG4FGameSettings", "setG4FGameSettings", "cancelG4FGameAction"} {
		for _, denied := range []map[string]json.RawMessage{
			rpcMessage(t, ctx, main, name, map[string]any{}),
			rpcMessage(t, ctx, viewer, name, map[string]any{}),
		} {
			if !strings.Contains(string(denied["error"]), launcherOnlyError) {
				t.Fatalf("gameplay reached launcher-only method %s: %v", name, denied)
			}
		}
	}
	type view = gamecontrol.View
	args := map[string]any{"id": "fixture-game-action", "action": gamecontrol.Gear, "acknowledge": true}
	if denied := rpcMessage(t, ctx, viewer, "runG4FGameAction", args); len(denied["error"]) == 0 {
		t.Fatal("native action armed before global owner opt-in")
	}
	cfg := map[string]any{"enabled": true, "gearKey": "Key_L"}
	if reply := rpcMessage(t, ctx, launcher, "setG4FGameSettings", cfg); len(reply["error"]) != 0 {
		t.Fatalf("launcher could not configure controls: %v", reply)
	}
	var shared [2]view
	for i, response := range []map[string]json.RawMessage{
		rpcMessage(t, ctx, main, "getG4FGameControls", nil),
		rpcMessage(t, ctx, viewer, "getG4FGameControls", nil),
	} {
		if err := json.Unmarshal(response["message"], &shared[i]); err != nil {
			t.Fatalf("invalid gameplay control view: %v", response)
		}
	}
	if !shared[0].CanToggleGear || shared[0].Ticket == "" || shared[0].Ticket != shared[1].Ticket || !shared[1].CanToggleGear {
		t.Fatalf("different readiness on trusted displays: %+v", shared)
	}
	args["ticket"] = shared[0].Ticket
	if reply := rpcMessage(t, ctx, viewer, "runG4FGameAction", args); len(reply["error"]) != 0 || !strings.Contains(string(reply["message"]), "waiting_focus") {
		t.Fatalf("paired display could not arm the shared action: %v", reply)
	}
	if retry := rpcMessage(t, ctx, main, "runG4FGameAction", args); len(retry["error"]) != 0 || !strings.Contains(string(retry["message"]), "waiting_focus") {
		t.Fatalf("duplicate action did not reuse the same operation: %v", retry)
	}
	if result := rpcMessage(t, ctx, launcher, "cancelG4FGameAction", nil); len(result["error"]) != 0 {
		t.Fatalf("launcher could not cancel: %v", result)
	}
	// Only after cancelling do we simulate the expected game gaining focus.
	input.foreground.Store(true)
	until := time.Now().Add(time.Second)
	for {
		response := rpcMessage(t, ctx, main, "getG4FGameControls", nil)
		if strings.Contains(string(response["message"]), "cancelled") {
			break
		}
		if !time.Now().Before(until) {
			t.Fatalf("cancel not visible: %v", response)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if input.taps.Load() != 0 {
		t.Fatal("launcher cancellation leaked input")
	}
}

func TestG4FInstalledPresetOnlyUsesUnmodifiedKeyboardSlots(t *testing.T) {
	preset, err := parseLegacyBindings([]byte(`<Root PresetName="Fixture">
		<LandingGearToggle><Primary Device="Keyboard" Key="Key_F4"><Modifier Device="Keyboard" Key="Key_LeftAlt"/></Primary><Secondary Device="Keyboard" Key="Key_G"/></LandingGearToggle>
		<GalaxyMapOpen><Primary Device="GamePad" Key="Joy_3"/><Secondary Device="Keyboard" Key="Key_DownArrow"/></GalaxyMapOpen>
	</Root>`))
	if err != nil {
		t.Fatal(err)
	}
	rows := preset.(map[string]any)["bindings"].(map[string]legacyControl)
	if presetGameKey(rows["LandingGearToggle"]) != "Key_G" || presetGameKey(rows["GalaxyMapOpen"]) != "" {
		t.Fatal("found a modified, unsupported or non-keyboard action")
	}
	for _, config := range []gamecontrol.Config{{Preset: "../other"}, {GearKey: "PowerOff"}, {MapKey: "Key_LeftAlt"}} {
		if validGameControls(config) {
			t.Fatalf("invalid binding config accepted: %+v", config)
		}
	}
}
