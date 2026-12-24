package webapp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// bindingFolders copies the representative preset files into a custom and a
// built-in folder, as the game lays them out.
func bindingFolders(t *testing.T, custom ...string) (string, bindingSources) {
	t.Helper()
	dir, builtIn := t.TempDir(), t.TempDir()
	for _, file := range append(custom, "builtin:KeyboardMouseOnly.binds") {
		target := dir
		if name, ok := strings.CutPrefix(file, "builtin:"); ok {
			file, target = name, builtIn
		}
		raw, err := os.ReadFile(filepath.Join("../../../tests/testdata/bindings", file))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(target, file), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir, func() (*os.Root, *os.Root) {
		c, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.OpenRoot(builtIn)
		if err != nil {
			t.Fatal(err)
		}
		return c, b
	}
}

func TestTheGamesShipPresetIsDetected(t *testing.T) {
	dir, sources := bindingFolders(t, "StartPreset.4.start", "StartPreset.start", "Custom.4.1.binds", "Custom.4.2.binds")
	g := &gameBindings{sources: sources}
	keys, notes, preset := g.resolve(gamecontrol.Config{}, true)
	// The ship line of the newer selection file, and the newest version of
	// that preset: not the general line and not Custom.4.1.
	want := gamecontrol.Bindings{Gear: "Key_L", Map: "Key_F8", Lights: "Key_Insert", NightVision: "Key_N", CargoScoop: "Key_Home", Hardpoints: "Key_U"}
	if preset.File != "Custom.4.2" || keys != want || len(notes) != 0 {
		t.Fatalf("preset %q, keys %+v, notes %v", preset.File, keys, notes)
	}
	// A manual key wins; every other action still follows the game.
	manual, _, _ := g.resolve(gamecontrol.Config{CargoScoopKey: "Key_C", GearKey: "Key_P"}, true)
	want.CargoScoop, want.Gear = "Key_C", "Key_P"
	if manual != want {
		t.Fatalf("manual keys: %+v", manual)
	}
	// The player edits a binding in the game.
	path := filepath.Join(dir, "Custom.4.2.binds")
	raw, _ := os.ReadFile(path)
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), `Key="Key_Insert"`, `Key="Key_K"`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if keys, _, _ = g.resolve(gamecontrol.Config{}, false); keys.Lights != "Key_Insert" {
		t.Fatal("the files were read again within the check interval")
	}
	g.checked = time.Time{}
	if keys, _, _ = g.resolve(gamecontrol.Config{}, false); keys.Lights != "Key_K" {
		t.Fatalf("an edited binding was not noticed: %+v", keys)
	}
	// And selects another preset, a built-in one.
	if err := os.WriteFile(filepath.Join(dir, "StartPreset.4.start"), []byte("Custom\nKeyboardMouseOnly\nCustom\nCustom\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	g.checked = time.Time{}
	keys, notes, preset = g.resolve(gamecontrol.Config{}, false)
	if preset.File != "KeyboardMouseOnly" || keys.Map != "" || !strings.Contains(notes[gamecontrol.Route], "Not bound") || keys.Gear != "Key_L" {
		t.Fatalf("after switching: %q %+v %v", preset.File, keys, notes)
	}
}

// A preset that cannot be used resolves nothing; no other preset stands in.
func TestAnUnusablePresetIsNeverReplacedByAnother(t *testing.T) {
	for name, c := range map[string]struct {
		start, note string
		broken      string
	}{
		"missing preset":  {"Deleted\nDeleted\nDeleted\nDeleted", "was not found", ""},
		"similar name":    {"Cust\nCust\nCust\nCust", "was not found", ""},
		"unsafe name":     {"..\\x\n..\\x\n..\\x\n..\\x", "selected preset was not found", ""},
		"empty selection": {"", "selected preset was not found", ""},
		"malformed file":  {"Custom\nBroken\nCustom\nCustom", "could not be read", "<Root PresetName=\"Broken\"><Landing"},
	} {
		dir, sources := bindingFolders(t, "Custom.4.2.binds")
		if err := os.WriteFile(filepath.Join(dir, "StartPreset.4.start"), []byte(c.start), 0o600); err != nil {
			t.Fatal(err)
		}
		if c.broken != "" {
			if err := os.WriteFile(filepath.Join(dir, "Broken.4.2.binds"), []byte(c.broken), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		keys, notes, preset := (&gameBindings{sources: sources}).resolve(gamecontrol.Config{LightsKey: "Key_K"}, true)
		if (keys != gamecontrol.Bindings{Lights: "Key_K"}) || !strings.Contains(preset.Note, c.note) || !strings.Contains(notes[gamecontrol.Gear], "Choose a key in Key Controls") {
			t.Errorf("%s: keys %+v, note %q", name, keys, preset.Note)
		}
		// These reasons reach displays and the log: no preset name in them.
		if preset.Name != "" && strings.Contains(notes[gamecontrol.Gear], preset.Name) {
			t.Errorf("%s: %q names the preset", name, notes[gamecontrol.Gear])
		}
	}
}

// Controller-only, modified, unsupported, moved and shared keys are
// explained, never guessed.
func TestKeysThatCannotBeSentAreExplained(t *testing.T) {
	dir, sources := bindingFolders(t, "Difficult.4.2.binds")
	if err := os.WriteFile(filepath.Join(dir, "StartPreset.4.start"), []byte("Difficult\r\nDifficult\r\nDifficult\r\nDifficult\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	keys, notes, _ := (&gameBindings{sources: sources}).resolve(gamecontrol.Config{}, true)
	for action, want := range map[string]string{
		gamecontrol.Gear:        "Bound only to 044F0402",
		gamecontrol.CargoScoop:  "modifier",
		gamecontrol.Lights:      "unsupported key",
		gamecontrol.NightVision: "hu-HU keyboard",
		gamecontrol.Hardpoints:  "F8 is also used for galaxy map",
	} {
		if !strings.Contains(notes[action], want) || *boundKey(&keys, action) != "" {
			t.Errorf("%s: %q, key %q", action, notes[action], *boundKey(&keys, action))
		}
	}
	if keys.Map != "Key_F8" {
		t.Errorf("the Galaxy Map lost its key: %+v", keys)
	}
}

// A stored configuration of an earlier build: the preset the game uses now
// follows the game, another one was a deliberate choice, and manual keys and
// the opt-in are untouched. The game's files are never written.
func TestExistingKeyControlsAreKept(t *testing.T) {
	for _, c := range []struct{ stored, want, file string }{{"Custom.4.2", "", "Custom.4.2"}, {"Custom.4.1", "Custom.4.1", "Custom.4.1"}} {
		dir, sources := bindingFolders(t, "StartPreset.4.start", "Custom.4.1.binds", "Custom.4.2.binds")
		before := bindingSignature(mustRoot(t, dir))
		profile := t.TempDir()
		if err := privatefs.Write(profile, gameControlsFile, []byte(`{"enabled":true,"preset":"`+c.stored+`","gearKey":"","mapKey":"Key_M","lightsKey":"Key_K"}`)); err != nil {
			t.Fatal(err)
		}
		s := &Server{}
		s.initGameControls(Options{StorageDir: profile, GameBindings: sources})
		view := s.gameControlSettings()
		if !view.Config.Enabled || view.Config.Preset != c.want || view.ActivePreset != c.file || view.ResolvedMap != "Key_M" || view.ResolvedLights != "Key_K" || view.ResolvedCargoScoop != "Key_Home" {
			t.Fatalf("%s: %+v", c.stored, view)
		}
		if len(view.Actions) != 6 || view.Actions[0].Label != "Ship lights" || !view.Actions[0].Manual || view.Actions[1].Manual || view.Actions[1].Key != "Key_N" {
			t.Fatalf("actions: %+v", view.Actions)
		}
		raw, err := privatefs.Read(profile, gameControlsFile)
		var stored gamecontrol.Config
		if err != nil || json.Unmarshal(raw, &stored) != nil || stored.Preset != c.want || stored.MapKey != "Key_M" {
			t.Fatalf("stored again as %s (%v)", raw, err)
		}
		if bindingSignature(mustRoot(t, dir)) != before {
			t.Fatal("a game file changed")
		}
	}
}

func mustRoot(t *testing.T, dir string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root
}
