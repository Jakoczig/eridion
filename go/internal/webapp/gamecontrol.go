package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

const gameControlsFile = "game-controls.json"

func validGameControls(config gamecontrol.Config) bool {
	return (config.Preset == "" || validLegacyPreset(config.Preset)) &&
		(config.GearKey == "" || gamecontrol.ScanCode(config.GearKey) != 0) &&
		(config.MapKey == "" || gamecontrol.ScanCode(config.MapKey) != 0) &&
		(config.LightsKey == "" || gamecontrol.ScanCode(config.LightsKey) != 0) &&
		(config.NightVisionKey == "" || gamecontrol.ScanCode(config.NightVisionKey) != 0)
}

// presetBindingNote explains an installed binding that cannot be sent: one
// that exists only on a controller or another device, or needs a modifier.
// ERIDION sends single keyboard keys only and installs no virtual drivers.
func presetBindingNote(control legacyControl) string {
	if presetGameKey(control) != "" {
		return ""
	}
	for _, slot := range []*legacyBinding{control.Primary, control.Secondary, control.Binding} {
		if slot == nil || slot.Key == "" || slot.Device == "{NoDevice}" {
			continue
		}
		if slot.Device != "Keyboard" {
			return "Bound only to " + slot.Device + ". ERIDION sends single keyboard keys only; add a keyboard binding in the game or choose a key here."
		}
		return "The keyboard binding uses a modifier or an unsupported key. Choose a single key here."
	}
	return "Not bound in the installed preset. Choose a key here."
}

func presetGameKey(control legacyControl) string {
	for _, slot := range []*legacyBinding{control.Primary, control.Secondary, control.Binding} {
		if slot != nil && slot.Device == "Keyboard" && slot.RawModifier == nil && gamecontrol.ScanCode(slot.Key) != 0 {
			return slot.Key
		}
	}
	return ""
}

func resolvedGameBindings(config gamecontrol.Config) gamecontrol.Bindings {
	keys, _ := resolvedGameBindingsWithNotes(config)
	// G4I: a lights or night vision key that collides with another action
	// stays unresolved, so it can neither send the wrong action nor disable
	// the landing gear and Galaxy Map actions.
	for _, other := range []string{keys.Gear, keys.Map} {
		if keys.Lights == other {
			keys.Lights = ""
		}
		if keys.NightVision == other {
			keys.NightVision = ""
		}
	}
	if keys.Lights == keys.NightVision {
		keys.Lights, keys.NightVision = "", ""
	}
	// Cargo hatch and hardpoints (G4I final refinement): a key shared with
	// any other action stays unresolved, so no switch can send another
	// action's input.
	for _, k := range []*string{&keys.CargoScoop, &keys.Hardpoints} {
		if *k == "" {
			continue
		}
		for _, other := range []string{keys.Gear, keys.Map, keys.Lights, keys.NightVision} {
			if *k == other {
				*k = ""
			}
		}
	}
	if keys.CargoScoop != "" && keys.CargoScoop == keys.Hardpoints {
		keys.CargoScoop, keys.Hardpoints = "", ""
	}
	return keys
}

// resolvedGameBindingsWithNotes also explains unusable lights and night
// vision bindings from the installed preset (G4I).
func resolvedGameBindingsWithNotes(config gamecontrol.Config) (gamecontrol.Bindings, [2]string) {
	keys := gamecontrol.Bindings{Gear: config.GearKey, Map: config.MapKey, Lights: config.LightsKey, NightVision: config.NightVisionKey}
	var notes [2]string
	if config.Preset == "" {
		return keys, notes
	}
	raw, _ := json.Marshal(map[string]string{"preset": config.Preset})
	value, err := legacyKeybinds("getKeybinds", raw)
	if err != nil {
		return keys, notes
	}
	preset, _ := value.(map[string]any)
	bindings, _ := preset["bindings"].(map[string]legacyControl)
	if keys.Gear == "" {
		keys.Gear = presetGameKey(bindings["LandingGearToggle"])
	}
	if keys.Map == "" {
		keys.Map = presetGameKey(bindings["GalaxyMapOpen"])
	}
	if keys.Lights == "" {
		keys.Lights = presetGameKey(bindings["ShipSpotLightToggle"])
		notes[0] = presetBindingNote(bindings["ShipSpotLightToggle"])
	}
	if keys.NightVision == "" {
		keys.NightVision = presetGameKey(bindings["NightVisionToggle"])
		notes[1] = presetBindingNote(bindings["NightVisionToggle"])
	}
	keys.CargoScoop = presetGameKey(bindings["ToggleCargoScoop"])
	keys.Hardpoints = presetGameKey(bindings["DeployHardpointToggle"])
	return keys, notes
}

func (s *Server) initGameControls(opts Options) {
	var input gamecontrol.Input
	if opts.GameInput != nil {
		input = opts.GameInput(legacyGameInstallations())
	}
	var config gamecontrol.Config
	if raw, err := privatefs.Read(opts.StorageDir, gameControlsFile); err == nil {
		if strictDecode(raw, &config) != nil || !validGameControls(config) {
			config = gamecontrol.Config{}
		}
	}
	bindings := resolvedGameBindings(config)
	if bindings.Gear != "" && bindings.Gear == bindings.Map {
		config.Enabled, bindings = false, gamecontrol.Bindings{}
	}

	observe := func() gamecontrol.Snapshot {
		epoch := s.account.current()
		snapshot := s.game.GameActionSnapshot()
		if snapshot.Epoch = epoch; epoch != s.account.current() || s.accountChoiceRequired() {
			return gamecontrol.Snapshot{Epoch: s.account.current()}
		}
		return snapshot
	}
	persist := func(value gamecontrol.Config) error {
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		return privatefs.Write(opts.StorageDir, gameControlsFile, raw)
	}
	s.gameControls = gamecontrol.New(input, opts.CopyWaypoint, observe, config, bindings, persist)
}

func (s *Server) gameControlSettings() gamecontrol.Settings {
	view := s.gameControls.Settings()
	_, notes := resolvedGameBindingsWithNotes(view.Config)
	if view.ResolvedLights == "" {
		view.LightsNote = notes[0]
	}
	if view.ResolvedNightVision == "" {
		view.NightVisionNote = notes[1]
	}
	value, err := legacyKeybinds("getKeybindFiles", nil)
	if err != nil {
		return view
	}
	presets, _ := value.(map[string]any)
	files, _ := presets["files"].([]map[string]any)
	for _, file := range files {
		if name, ok := file["name"].(string); ok {
			view.Presets = append(view.Presets, name)
		}
	}
	return view
}

func (s *Server) gameControlRPC(ctx context.Context, name string, raw json.RawMessage, principal socketPrincipal, epoch uint64) (any, error) {
	if s.gameControls == nil {
		return nil, errors.New("Game controls are unavailable")
	}
	switch name {
	case "getG4FGameControls":
		// Every authenticated display, main or paired, reads the same host
		// controls and shares one host ticket (G4I consolidated item 8).
		return s.gameControls.View(), nil
	case "getG4FGameSettings":
		return s.gameControlSettings(), nil
	case "setG4FGameSettings":
		var config gamecontrol.Config
		if strictDecode(raw, &config) != nil || !validGameControls(config) {
			return nil, errors.New("Choose a supported installed preset and unmodified keyboard keys")
		}
		if config.Preset != "" && strings.TrimSpace(config.Preset) != config.Preset {
			return nil, errors.New("Choose an installed preset")
		}
		bindings := resolvedGameBindings(config)
		if config.Enabled && bindings.Gear == "" && bindings.Map == "" {
			return nil, errors.New("Select a ship bindings preset or configure a supported action key")
		}
		if err := s.gameControls.Configure(config, bindings); err != nil {
			return nil, err
		}
		return s.gameControlSettings(), nil
	case "cancelG4FGameAction":
		s.gameControls.Cancel()
		return s.gameControlSettings(), nil
	case "runG4FGameAction":
		var request gamecontrol.Request
		if strictDecode(raw, &request) != nil {
			return nil, errors.New("Invalid typed game action")
		}
		authorized := func() bool {
			// The requesting connection must still be open (G4I): an action
			// never starts, or continues, for a display that disconnected.
			return ctx.Err() == nil && principal.valid() && s.account.current() == epoch && !s.accountChoiceRequired()
		}
		verifyBinding := func() bool {
			config := s.gameControls.Settings()
			current := resolvedGameBindings(config.Config)
			return current.Gear == config.ResolvedGear && current.Map == config.ResolvedMap &&
				current.Lights == config.ResolvedLights && current.NightVision == config.ResolvedNightVision &&
				current.CargoScoop == config.ResolvedCargoScoop && current.Hardpoints == config.ResolvedHardpoints
		}
		return s.gameControls.Start(ctx, request, authorized, verifyBinding)
	default:
		return nil, errors.New("Unknown game control request")
	}
}
