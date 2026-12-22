package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

const gameControlsFile = "game-controls.json"

func validGameControls(config gamecontrol.Config) bool {
	return (config.Preset == "" || validLegacyPreset(config.Preset)) &&
		(config.GearKey == "" || gamecontrol.ScanCode(config.GearKey) != 0) &&
		(config.MapKey == "" || gamecontrol.ScanCode(config.MapKey) != 0) &&
		(config.LightsKey == "" || gamecontrol.ScanCode(config.LightsKey) != 0) &&
		(config.NightVisionKey == "" || gamecontrol.ScanCode(config.NightVisionKey) != 0) &&
		(config.CargoScoopKey == "" || gamecontrol.ScanCode(config.CargoScoopKey) != 0) &&
		(config.HardpointsKey == "" || gamecontrol.ScanCode(config.HardpointsKey) != 0)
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
			return "Bound only to " + slot.Device + ". ERIDION sends single keyboard keys only; add a keyboard binding in the game or choose a key in Key Controls."
		}
		return "The keyboard binding uses a modifier or an unsupported key. Choose a single key in Key Controls."
	}
	return "Not bound in the game preset. Choose a key in Key Controls."
}

func presetGameKey(control legacyControl) string {
	for _, slot := range []*legacyBinding{control.Primary, control.Secondary, control.Binding} {
		if slot != nil && slot.Device == "Keyboard" && slot.RawModifier == nil && gamecontrol.ScanCode(slot.Key) != 0 {
			return slot.Key
		}
	}
	return ""
}

// resolvedGameBindings resolves manual keys alone (no preset).
func resolvedGameBindings(config gamecontrol.Config) gamecontrol.Bindings {
	keys, _ := resolveGameKeys(config, shipPreset{})
	return keys
}

func (s *Server) initGameControls(opts Options) {
	var input gamecontrol.Input
	if opts.GameInput != nil {
		s.gameInput = opts.GameInput
		input = opts.GameInput(s.gameInstallations())
	}
	s.targeting = &targetingSetup{dir: opts.StorageDir, running: opts.GameRunning, now: time.Now}
	s.bindings = &gameBindings{sources: opts.GameBindings, targeting: s.targeting}
	if s.bindings.sources == nil {
		s.bindings.sources = func() (*os.Root, *os.Root) { return installedBindingSources(s.gameInstallations()) }
	}
	var config gamecontrol.Config
	if raw, err := privatefs.Read(opts.StorageDir, gameControlsFile); err == nil {
		if strictDecode(raw, &config) != nil || !validGameControls(config) {
			config = gamecontrol.Config{}
		}
	}
	persist := func(value gamecontrol.Config) error {
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		return privatefs.Write(opts.StorageDir, gameControlsFile, raw)
	}
	// Earlier builds had to store a preset by file name. When that is the
	// one the game uses, the setting follows the game from now on; any other
	// choice was deliberate and stays.
	if config.Preset != "" {
		automatic := config
		automatic.Preset = ""
		if _, _, preset := s.bindings.resolve(automatic, true); preset.File == config.Preset && persist(automatic) == nil {
			config = automatic
		}
	}
	keys, notes, preset := s.bindings.resolve(config, true)
	logGameBindings(keys, notes, preset)

	observe := func() gamecontrol.Snapshot {
		epoch := s.account.current()
		snapshot := s.game.GameActionSnapshot()
		if snapshot.Epoch = epoch; epoch != s.account.current() || s.accountChoiceRequired() {
			return gamecontrol.Snapshot{Epoch: s.account.current(), Blocked: "Choose a commander first"}
		}
		return snapshot
	}
	s.gameControls = gamecontrol.New(input, opts.CopyWaypoint, observe, config, keys, persist)
	s.gameControls.SetBindings(keys, notes)
	s.loadTargetTiming(opts.StorageDir)
}

// logGameBindings records how each key was resolved: action names, whether
// a key was found and why not. Never the keys themselves, nor the name a
// player gave a preset.
func logGameBindings(keys gamecontrol.Bindings, notes map[string]string, preset shipPreset) {
	kind := "named"
	if preset.File == "" {
		kind = "none"
	} else if preset.Name == "Custom" {
		kind = "custom"
	}
	for _, a := range gameActions {
		if note := notes[a.action]; note != "" {
			diaglog.Info("game.bindings", "No usable key", "action", a.action, "preset", kind, "reason", note)
			continue
		}
		diaglog.Debug("game.bindings", "Key resolved", "action", a.action, "preset", kind, "found", *boundKey(&keys, a.action) != "")
	}
}

// refreshGameBindings follows the game when it switches presets or a preset
// file is edited. It only changes which key an action would use.
func (s *Server) refreshGameBindings() {
	if s.bindings == nil {
		return
	}
	view := s.gameControls.Settings()
	keys, notes, preset := s.bindings.resolve(view.Config, false)
	if preset.absent {
		return // nothing to follow; the configured keys stay
	}
	if keys != s.gameControls.Bindings() {
		logGameBindings(keys, notes, preset)
	}
	s.gameControls.SetBindings(keys, notes)
}

func (s *Server) gameControlSettings() gamecontrol.Settings {
	s.refreshGameBindings()
	view := s.gameControls.Settings()
	if s.bindings != nil {
		keys, notes, preset := s.bindings.resolve(view.Config, false)
		view.ActivePreset, view.PresetNote = preset.File, preset.Note
		for _, a := range gameActions {
			manual := *configKey(&view.Config, a.action) != ""
			view.Actions = append(view.Actions, gamecontrol.ActionSetting{Action: a.action, Label: a.label, Field: a.field, Key: *boundKey(&keys, a.action), Manual: manual, Note: notes[a.action]})
		}
	}
	if s.bindings == nil {
		return view
	}
	custom, builtIn := s.bindings.sources()
	for _, root := range []*os.Root{custom, builtIn} {
		if root != nil {
			defer root.Close()
		}
	}
	value, err := projectLegacyBindings("getKeybindFiles", nil, custom, builtIn)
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
		s.refreshGameBindings()
		return s.gameControls.View(), nil
	case "getG4FGameSettings":
		return s.gameControlSettings(), nil
	case "getG4FTargetTiming", "setG4FTargetTiming":
		return s.targetTimingRPC(name, raw, principal)
	case "setG4FGameSettings":
		var config gamecontrol.Config
		if strictDecode(raw, &config) != nil || !validGameControls(config) {
			return nil, errors.New("Choose a supported installed preset and unmodified keyboard keys")
		}
		if config.Preset != "" && strings.TrimSpace(config.Preset) != config.Preset {
			return nil, errors.New("Choose an installed preset")
		}
		keys, notes, preset := resolvedGameBindings(config), map[string]string(nil), shipPreset{}
		if s.bindings != nil {
			keys, notes, preset = s.bindings.resolve(config, true)
		}
		if err := s.gameControls.Configure(config, keys); err != nil {
			return nil, err
		}
		s.gameControls.SetBindings(keys, notes)
		logGameBindings(keys, notes, preset)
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
			// Read the files again now: a key is sent only if the game still
			// binds it to this action.
			if s.bindings == nil {
				return true
			}
			current, _, preset := s.bindings.resolve(s.gameControls.Settings().Config, true)
			return preset.absent || current == s.gameControls.Bindings()
		}
		return s.gameControls.Start(ctx, request, authorized, verifyBinding)
	case "getG4FTargetingSetup":
		return s.targetingView(""), nil
	case "previewG4FTargeting":
		return s.previewTargeting(), nil
	case "setupG4FTargeting", "restoreG4FTargeting":
		var r struct {
			Acknowledge bool `json:"acknowledge"`
			// Preview: the digest of the changes the owner confirmed.
			Preview string `json:"preview"`
		}
		if strictDecode(raw, &r) != nil || !r.Acknowledge {
			return nil, errors.New("Confirm the change to the game's bindings first")
		}
		if name == "restoreG4FTargeting" {
			return s.restoreTargeting()
		}
		return s.setupTargeting(r.Preview)
	default:
		return nil, errors.New("Unknown game control request")
	}
}
