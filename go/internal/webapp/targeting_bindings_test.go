package webapp

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
)

// Spansh auto-targeting setup (13 December), on synthetic presets in the
// game's format (tests/testdata/targeting).
type targetingRig struct {
	t               *testing.T
	s               *Server
	custom, builtIn string
	storage         string
	running         bool
	runningErr      error
}

func newTargetingRig(t *testing.T, start string, customFiles ...string) *targetingRig {
	t.Helper()
	r := &targetingRig{t: t, custom: t.TempDir(), builtIn: t.TempDir(), storage: t.TempDir()}
	copyFixture := func(name, dir, as string) {
		raw, err := os.ReadFile(filepath.Join("../../../tests/testdata/targeting", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, as), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	copyFixture("KeyboardMouseOnly.binds", r.builtIn, "KeyboardMouseOnly.binds")
	copyFixture("StartPreset.4.start."+start, r.custom, "StartPreset.4.start")
	for _, f := range customFiles {
		copyFixture(f, r.custom, f)
	}
	s := &Server{}
	s.targeting = &targetingSetup{dir: r.storage, running: func() (bool, error) { return r.running, r.runningErr }, now: time.Now}
	s.bindings = &gameBindings{targeting: s.targeting, sources: func() (*os.Root, *os.Root) {
		c, err := os.OpenRoot(r.custom)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.OpenRoot(r.builtIn)
		if err != nil {
			t.Fatal(err)
		}
		return c, b
	}}
	keys, notes, _ := s.bindings.resolve(gamecontrol.Config{}, true)
	s.gameControls = gamecontrol.New(nil, nil, func() gamecontrol.Snapshot { return gamecontrol.Snapshot{} }, gamecontrol.Config{Enabled: true}, keys, func(gamecontrol.Config) error { return nil })
	s.gameControls.SetBindings(keys, notes)
	r.s = s
	return r
}

func (r *targetingRig) read(dir, name string) []byte {
	r.t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		r.t.Fatal(err)
	}
	return raw
}

func (r *targetingRig) write(dir, name string, raw []byte) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *targetingRig) target() gamecontrol.TargetKeys {
	return r.s.refreshGameBindingsNow().Target
}

func controlsOf(t *testing.T, raw []byte) map[string]legacyControl {
	t.Helper()
	v, err := parseLegacyBindings(raw)
	if err != nil {
		t.Fatal(err)
	}
	return v.(map[string]any)["bindings"].(map[string]legacyControl)
}

func slotKey(c legacyControl) (string, string) {
	p, s := "", ""
	if c.Primary != nil {
		p = c.Primary.Device + ":" + c.Primary.Key
	}
	if c.Secondary != nil {
		s = c.Secondary.Device + ":" + c.Secondary.Key
	}
	return p, s
}

// setControl rewrites one control's slots ("Keyboard:Key_W", "" for none)
// in a preset, adding the control when it is missing.
func setControl(t *testing.T, raw []byte, element, primary, secondary string) []byte {
	t.Helper()
	slot := func(tag, v string) string {
		device, key, _ := strings.Cut(v, ":")
		if v == "" {
			device, key = "{NoDevice}", ""
		}
		return "\t\t<" + tag + ` Device="` + device + `" Key="` + key + "\" />\r\n"
	}
	block := "\t<" + element + ">\r\n" + slot("Primary", primary) + slot("Secondary", secondary) + "\t</" + element + ">\r\n"
	re := regexp.MustCompile(`\t<` + element + `>\r?\n[\s\S]*?</` + element + `>\r?\n`)
	if re.Match(raw) {
		return re.ReplaceAll(raw, []byte(strings.ReplaceAll(block, "$", "$$")))
	}
	return bytes.Replace(raw, []byte("</Root>"), []byte(block+"</Root>"), 1)
}

func (r *targetingRig) editFile(dir, name string, edit func([]byte) []byte) {
	r.t.Helper()
	r.write(dir, name, edit(r.read(dir, name)))
}

// files snapshots a folder (name -> content).
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		raw, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		out[e.Name()] = string(raw)
	}
	return out
}

// The UI panel on WASD only (Custom.4.2): the WASD translation genuinely
// conflicts. Changed on 17 December by maintainer requirement: the repair
// puts UI navigation on the arrow keys instead of moving the Galaxy Map
// translations there (this test previously expected the translations on the
// arrows). The arrows go into the empty secondary slots, so the WASD
// primaries, the camera keys and the controller slot all stay. A backup
// comes first; repeating changes nothing; restore returns the original
// bytes.
func TestTargetingRepairPutsUINavigationOnTheArrows(t *testing.T) {
	r := newTargetingRig(t, "custom", "Custom.4.2.binds")
	if k := r.target(); k.Ready || !strings.Contains(k.Note, "UI Panel Up: W (primary) is also Galaxy Map translate forward (CamTranslateForward)") {
		t.Fatalf("before repair: %+v", k)
	}
	before := r.read(r.custom, "Custom.4.2.binds")
	view, err := r.s.setupTargeting()
	if err != nil {
		t.Fatal(err)
	}
	if !view.Ready || !view.SetUp || view.Changes != 4 || !view.Restore || view.Migrate || !strings.HasPrefix(view.Message, "Set up. UI navigation (up, down, left, right) is on the arrow keys in Custom.") {
		t.Fatalf("%+v", view)
	}
	after := r.read(r.custom, "Custom.4.2.binds")
	b, a := controlsOf(t, before), controlsOf(t, after)
	for name, want := range map[string][2]string{
		"UI_Up":                {"Keyboard:Key_W", "Keyboard:Key_UpArrow"},
		"UI_Down":              {"Keyboard:Key_S", "Keyboard:Key_DownArrow"},
		"UI_Left":              {"Keyboard:Key_A", "Keyboard:Key_LeftArrow"},
		"UI_Right":             {"Keyboard:Key_D", "Keyboard:Key_RightArrow"},
		"UI_Select":            {"Keyboard:Key_Space", ""},
		"CamTranslateForward":  {"Keyboard:Key_W", ""},
		"CamTranslateBackward": {"Keyboard:Key_S", ""},
		"CamTranslateLeft":     {"Keyboard:Key_A", "GamePad:Pad_LThumbLeft"},
		"CamTranslateRight":    {"Keyboard:Key_D", ""},
	} {
		if p, s := slotKey(a[name]); p != want[0] || s != want[1] {
			t.Errorf("%s = %s / %s", name, p, s)
		}
	}
	if err := unchangedExcept(before, after, uiArrowElements()); err != nil {
		t.Fatal(err)
	}
	for name, control := range b {
		if uiArrowElements()[name] {
			continue
		}
		bp, bs := slotKey(control)
		ap, as := slotKey(a[name])
		if bp != ap || bs != as {
			t.Errorf("unrelated %s changed", name)
		}
	}
	want := gamecontrol.TargetKeys{Up: "Key_UpArrow", Down: "Key_DownArrow", Right: "Key_RightArrow", Select: "Key_Space", YawRight: "Key_E", Ready: true}
	if k := r.target(); k != want {
		t.Fatalf("target keys %+v", k)
	}
	backups, _ := filepath.Glob(filepath.Join(r.storage, targetingBackupFile+"*-Custom.4.2.binds"))
	if len(backups) != 1 || !bytes.Equal(r.read(filepath.Dir(backups[0]), filepath.Base(backups[0])), before) {
		t.Fatalf("backup %v", backups)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(r.custom, ".*eridion-new")); len(leftovers) != 0 {
		t.Fatalf("temporary files left: %v", leftovers)
	}
	// Repeating: compatible now, nothing written, the record kept.
	view, err = r.s.setupTargeting()
	if err != nil || view.Message != "Your bindings are already compatible. No changes are necessary." || !bytes.Equal(r.read(r.custom, "Custom.4.2.binds"), after) || !view.Restore || view.Changes != 4 {
		t.Fatalf("repeat: %+v %v", view, err)
	}
	view, err = r.s.restoreTargeting()
	if err != nil || view.SetUp || view.Ready || !bytes.Equal(r.read(r.custom, "Custom.4.2.binds"), before) {
		t.Fatalf("restore: %+v %v", view, err)
	}
	if view, _ = r.s.restoreTargeting(); view.Message != "Nothing to restore." {
		t.Fatalf("second restore: %q", view.Message)
	}
}

// 17 December: without an empty slot, the arrow replaces only a keyboard
// slot whose key another Galaxy Map control answers; a controller slot
// stays. With no slot that may change, the setup names the control and its
// slots and writes nothing.
func TestTargetingRepairKeepsControllerSlots(t *testing.T) {
	r := newTargetingRig(t, "custom", "Custom.4.2.binds")
	r.editFile(r.custom, "Custom.4.2.binds", func(raw []byte) []byte {
		return setControl(t, raw, "UI_Up", "Keyboard:Key_W", "GamePad:Pad_DPadUp")
	})
	if _, err := r.s.setupTargeting(); err != nil {
		t.Fatal(err)
	}
	c := controlsOf(t, r.read(r.custom, "Custom.4.2.binds"))
	if p, s := slotKey(c["UI_Up"]); p != "Keyboard:Key_UpArrow" || s != "GamePad:Pad_DPadUp" {
		t.Fatalf("UI_Up = %s / %s", p, s)
	}
	if p, _ := slotKey(c["CamTranslateForward"]); p != "Keyboard:Key_W" {
		t.Fatalf("camera changed: %s", p)
	}

	r = newTargetingRig(t, "custom", "Custom.4.2.binds")
	r.editFile(r.custom, "Custom.4.2.binds", func(raw []byte) []byte {
		return setControl(t, raw, "UI_Up", "GamePad:Pad_DPadUp", "Joystick:Joy_POV1Up")
	})
	before := files(t, r.custom)
	if _, err := r.s.setupTargeting(); err == nil || !strings.Contains(err.Error(), "UI Panel Up cannot take the up arrow key: both slots are in use (primary GamePad, secondary Joystick)") {
		t.Fatalf("%v", err)
	}
	if !reflect.DeepEqual(files(t, r.custom), before) {
		t.Fatal("written despite the conflict")
	}
}

// oldCameraSetup is what the 13 December setup wrote in Custom.4.2: the
// three conflicting translations on their arrows, and its record.
func oldCameraSetup(t *testing.T, r *targetingRig) []byte {
	t.Helper()
	original := r.read(r.custom, "Custom.4.2.binds")
	spans, err := scanSlots(original, translateElements())
	if err != nil {
		t.Fatal(err)
	}
	arrow := map[string]string{"CamTranslateForward": "Key_UpArrow", "CamTranslateBackward": "Key_DownArrow", "CamTranslateRight": "Key_RightArrow"}
	var edits []spanEdit
	var changes []slotChange
	for _, sp := range spans {
		if a := arrow[sp.element]; a != "" && sp.slot == "Primary" {
			edits = append(edits, spanEdit{sp.start, sp.end, slotText("Primary", "Keyboard", a)})
			changes = append(changes, slotChange{Element: sp.element, Slot: "Primary", BeforeRaw: string(original[sp.start:sp.end]), BeforeDevice: sp.device, BeforeKey: sp.key, AfterDevice: "Keyboard", AfterKey: a})
		}
	}
	written := applyEdits(original, edits)
	r.write(r.custom, "Custom.4.2.binds", written)
	r.s.targeting.loaded = false
	if err := r.s.targeting.save(targetingRecord{Presets: []targetingPreset{{Preset: "Custom", File: "Custom.4.2.binds", Written: digestHex(written), Changes: changes, At: "20261213T120000Z"}}}); err != nil {
		t.Fatal(err)
	}
	return original
}

// 17 December: a configuration an earlier ERIDION set up (translations on
// the arrows) is not touched merely because ERIDION was updated; it stays
// ready. The next explicit setup moves the translations back where they
// still hold what ERIDION wrote, puts UI navigation on the arrows, and
// keeps the player's original values in the record, so restore returns the
// file as it was before ERIDION ever changed it.
func TestTargetingSetupMigratesTheCameraRepair(t *testing.T) {
	r := newTargetingRig(t, "custom", "Custom.4.2.binds")
	original := oldCameraSetup(t, r)
	migrated := r.read(r.custom, "Custom.4.2.binds")
	if k := r.target(); !k.Ready {
		t.Fatalf("the earlier setup is still usable: %+v", k)
	}
	if view := r.s.targetingView(""); !view.Migrate || !view.SetUp {
		t.Fatalf("migration not offered: %+v", view)
	}
	if !bytes.Equal(r.read(r.custom, "Custom.4.2.binds"), migrated) {
		t.Fatal("the bindings were changed without a setup")
	}
	view, err := r.s.setupTargeting()
	if err != nil || !view.Ready || view.Migrate || !strings.Contains(view.Message, "back on your previous keys") {
		t.Fatalf("%+v %v", view, err)
	}
	c := controlsOf(t, r.read(r.custom, "Custom.4.2.binds"))
	for name, want := range map[string][2]string{
		"CamTranslateForward":  {"Keyboard:Key_W", ""},
		"CamTranslateBackward": {"Keyboard:Key_S", ""},
		"CamTranslateRight":    {"Keyboard:Key_D", ""},
		"UI_Up":                {"Keyboard:Key_W", "Keyboard:Key_UpArrow"},
		"UI_Right":             {"Keyboard:Key_D", "Keyboard:Key_RightArrow"},
	} {
		if p, s := slotKey(c[name]); p != want[0] || s != want[1] {
			t.Errorf("%s = %s / %s", name, p, s)
		}
	}
	for _, p := range r.s.targeting.load().Presets {
		for _, ch := range p.Changes {
			if translateElements()[ch.Element] {
				t.Fatalf("a restored camera change stayed in the record: %+v", ch)
			}
		}
	}
	// A second setup after the player took an arrow away again: the record
	// keeps the original (pre-ERIDION) value of that slot.
	r.editFile(r.custom, "Custom.4.2.binds", func(raw []byte) []byte { return setControl(t, raw, "UI_Up", "Keyboard:Key_W", "") })
	if _, err := r.s.setupTargeting(); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.restoreTargeting(); err != nil {
		t.Fatal(err)
	}
	if got := r.read(r.custom, "Custom.4.2.binds"); !bytes.Equal(got, original) {
		t.Fatal("restore did not return the bindings as they were before ERIDION")
	}
}

// 17 December: a translation the player changed after the earlier setup is
// never overwritten; it stays in the record and the setup says so.
func TestTargetingMigrationKeepsLaterPlayerChanges(t *testing.T) {
	r := newTargetingRig(t, "custom", "Custom.4.2.binds")
	oldCameraSetup(t, r)
	r.editFile(r.custom, "Custom.4.2.binds", func(raw []byte) []byte { return setControl(t, raw, "CamTranslateRight", "Keyboard:Key_J", "") })
	view, err := r.s.setupTargeting()
	if err != nil || !strings.Contains(view.Message, "CamTranslateRight Primary was changed since; it was kept.") {
		t.Fatalf("%+v %v", view, err)
	}
	c := controlsOf(t, r.read(r.custom, "Custom.4.2.binds"))
	if p, _ := slotKey(c["CamTranslateRight"]); p != "Keyboard:Key_J" {
		t.Fatalf("the player's change was overwritten: %s", p)
	}
	if p, _ := slotKey(c["CamTranslateForward"]); p != "Keyboard:Key_W" {
		t.Fatalf("not restored: %s", p)
	}
	kept := false
	for _, p := range r.s.targeting.load().Presets {
		for _, ch := range p.Changes {
			kept = kept || ch.Element == "CamTranslateRight"
		}
	}
	if !kept {
		t.Fatal("the unrestored camera change left the record")
	}
}

// 13 December (second round): compatible bindings are ready by themselves,
// without the setup, a record or any file change; the setup says no change
// is needed. This previously required the arrow keys and a setup record.
func TestCompatibleBindingsNeedNoSetup(t *testing.T) {
	arrows := func(raw []byte) []byte {
		raw = setControl(t, raw, "CamTranslateForward", "Keyboard:Key_UpArrow", "")
		raw = setControl(t, raw, "CamTranslateBackward", "Keyboard:Key_DownArrow", "")
		raw = setControl(t, raw, "CamTranslateLeft", "Keyboard:Key_LeftArrow", "GamePad:Pad_LThumbLeft")
		return setControl(t, raw, "CamTranslateRight", "Keyboard:Key_RightArrow", "")
	}
	for _, tc := range []struct {
		name  string
		start string
		edit  func([]byte) []byte
		want  gamecontrol.TargetKeys
	}{
		{"manually configured arrow translation", "custom", arrows,
			gamecontrol.TargetKeys{Up: "Key_W", Down: "Key_S", Right: "Key_D", Select: "Key_Space", YawRight: "Key_E", Ready: true}},
		{"entirely different keys", "custom", func(raw []byte) []byte {
			raw = setControl(t, raw, "UI_Up", "Keyboard:Key_I", "")
			raw = setControl(t, raw, "UI_Down", "Keyboard:Key_K", "")
			raw = setControl(t, raw, "UI_Right", "Keyboard:Key_L", "")
			raw = setControl(t, raw, "UI_Select", "Keyboard:Key_Enter", "")
			return setControl(t, raw, "CamYawRight", "Keyboard:Key_O", "")
		}, gamecontrol.TargetKeys{Up: "Key_I", Down: "Key_K", Right: "Key_L", Select: "Key_Enter", YawRight: "Key_O", Ready: true}},
		{"mixed primary and secondary", "custom", func(raw []byte) []byte {
			raw = arrows(raw)
			// The arrow primaries now move the map; the WASD secondaries do not.
			raw = setControl(t, raw, "UI_Up", "Keyboard:Key_UpArrow", "Keyboard:Key_W")
			raw = setControl(t, raw, "UI_Down", "Keyboard:Key_DownArrow", "Keyboard:Key_S")
			return setControl(t, raw, "UI_Right", "Keyboard:Key_RightArrow", "Keyboard:Key_D")
		}, gamecontrol.TargetKeys{Up: "Key_W", Down: "Key_S", Right: "Key_D", Select: "Key_Space", YawRight: "Key_E", Ready: true}},
		{"default preset", "builtin", nil,
			gamecontrol.TargetKeys{Up: "Key_UpArrow", Down: "Key_DownArrow", Right: "Key_RightArrow", Select: "Key_Space", YawRight: "Key_E", Ready: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newTargetingRig(t, tc.start, "Custom.4.2.binds")
			if tc.edit != nil {
				r.editFile(r.custom, "Custom.4.2.binds", tc.edit)
			}
			if k := r.target(); k != tc.want {
				t.Fatalf("%+v", k)
			}
			custom, builtIn := files(t, r.custom), files(t, r.builtIn)
			view, err := r.s.setupTargeting()
			if err != nil || !view.Ready || view.Message != "Your bindings are already compatible. No changes are necessary." || view.Restore {
				t.Fatalf("%+v %v", view, err)
			}
			if !reflect.DeepEqual(files(t, r.custom), custom) || !reflect.DeepEqual(files(t, r.builtIn), builtIn) {
				t.Fatal("a compatible configuration was modified")
			}
			if left := files(t, r.storage); len(left) != 0 {
				t.Fatalf("a record or backup was written: %v", left)
			}
		})
	}
}

// Genuine conflicts are named: the control, the key, its slot and what it
// collides with. Nothing is written.
func TestGenuineConflictsAreNamed(t *testing.T) {
	for _, tc := range []struct {
		name, note string
		edit       func([]byte) []byte
	}{
		{"yaw key shared with another camera control", "Galaxy Map camera yaw right: Q (primary) is also Galaxy Map camera yaw left", func(raw []byte) []byte {
			raw = setControl(t, raw, "CamTranslateForward", "Keyboard:Key_UpArrow", "")
			return setControl(t, raw, "CamYawRight", "Keyboard:Key_Q", "")
		}},
		{"select not bound", "UI Panel Select has no keyboard binding", func(raw []byte) []byte {
			return setControl(t, raw, "UI_Select", "GamePad:Pad_A", "")
		}},
		{"select on the map key", "The Galaxy Map key B is also UI Panel Select (UI_Select) in the Galaxy Map", func(raw []byte) []byte {
			return setControl(t, raw, "UI_Select", "Keyboard:Key_B", "")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newTargetingRig(t, "custom", "Custom.4.2.binds")
			r.editFile(r.custom, "Custom.4.2.binds", tc.edit)
			if k := r.target(); k.Ready || !strings.Contains(k.Note, tc.note) {
				t.Fatalf("%+v", k)
			}
			before := files(t, r.custom)
			if _, err := r.s.setupTargeting(); err == nil || !strings.Contains(err.Error(), tc.note[:20]) {
				t.Fatalf("setup: %v", err)
			}
			if !reflect.DeepEqual(files(t, r.custom), before) {
				t.Fatal("written despite the conflict")
			}
		})
	}
	// The repair would need an arrow another camera control uses.
	r := newTargetingRig(t, "custom", "Custom.4.2.binds")
	r.editFile(r.custom, "Custom.4.2.binds", func(raw []byte) []byte {
		return setControl(t, raw, "CamPitchUp", "Keyboard:Key_UpArrow", "")
	})
	before := files(t, r.custom)
	if _, err := r.s.setupTargeting(); err == nil || !strings.Contains(err.Error(), "the up arrow key is already Galaxy Map camera pitch up (CamPitchUp) in the Galaxy Map") {
		t.Fatalf("%v", err)
	}
	if !reflect.DeepEqual(files(t, r.custom), before) {
		t.Fatal("written despite the conflict")
	}
}

// Keyboard layouts: a Hungarian (QWERTZ) layout keeps W, A, S and D in
// place; only Y, Z and 0 move.
func TestTargetingKeyboardLayouts(t *testing.T) {
	r := newTargetingRig(t, "custom", "Custom.4.2.binds")
	r.editFile(r.custom, "Custom.4.2.binds", func(raw []byte) []byte {
		raw = bytes.Replace(raw, []byte("<KeyboardLayout>en-GB</KeyboardLayout>"), []byte("<KeyboardLayout>hu-HU</KeyboardLayout>"), 1)
		raw = setControl(t, raw, "CamTranslateForward", "Keyboard:Key_UpArrow", "")
		raw = setControl(t, raw, "CamTranslateBackward", "Keyboard:Key_DownArrow", "")
		return setControl(t, raw, "CamTranslateRight", "Keyboard:Key_RightArrow", "")
	})
	if k := r.target(); !k.Ready || k.Up != "Key_W" {
		t.Fatalf("hu-HU: %+v", k)
	}
	r.editFile(r.custom, "Custom.4.2.binds", func(raw []byte) []byte {
		return setControl(t, raw, "CamYawRight", "Keyboard:Key_Z", "")
	})
	if k := r.target(); k.Ready || !strings.Contains(k.Note, "Z (primary) is in another place on the hu-HU keyboard") {
		t.Fatalf("hu-HU Z: %+v", k)
	}
}

// stripUIArrows gives a preset WASD-only UI panel keys (the conflict).
func stripUIArrows(raw []byte) []byte {
	return regexp.MustCompile(`<Secondary Device="Keyboard" Key="Key_(Up|Down|Left|Right)Arrow" />`).ReplaceAll(raw, []byte(`<Secondary Device="{NoDevice}" Key="" />`))
}

// A conflicting built-in General preset is never written: a dedicated
// custom preset is derived from it and selected for the General line only.
// Restore puts the selection back and removes the unchanged copy.
func TestTargetingRepairDerivesFromABuiltInPreset(t *testing.T) {
	r := newTargetingRig(t, "builtin")
	r.editFile(r.builtIn, "KeyboardMouseOnly.binds", stripUIArrows)
	builtIn := r.read(r.builtIn, "KeyboardMouseOnly.binds")
	start := r.read(r.custom, "StartPreset.4.start")
	view, err := r.s.setupTargeting()
	if err != nil || !view.Ready || !view.Derived || view.Preset != derivedPresetName {
		t.Fatalf("%+v %v", view, err)
	}
	if !bytes.Equal(r.read(r.builtIn, "KeyboardMouseOnly.binds"), builtIn) {
		t.Fatal("the built-in preset was written")
	}
	derived := r.read(r.custom, "ERIDION.4.0.binds")
	if !bytes.Contains(derived, []byte(`<Root PresetName="ERIDION" MajorVersion="4" MinorVersion="0">`)) {
		t.Fatal("derived preset not named")
	}
	if got := string(r.read(r.custom, "StartPreset.4.start")); got != "ERIDION\r\nKeyboardMouseOnly\r\nKeyboardMouseOnly\r\nKeyboardMouseOnly\r\n" {
		t.Fatalf("selection %q", got)
	}
	if err := unchangedExcept(builtIn, derived, uiArrowElements()); err != nil {
		t.Fatal(err)
	}
	if view, err = r.s.restoreTargeting(); err != nil || view.SetUp {
		t.Fatalf("%+v %v", view, err)
	}
	if !bytes.Equal(r.read(r.custom, "StartPreset.4.start"), start) {
		t.Fatal("selection not restored")
	}
	if _, err := os.Stat(filepath.Join(r.custom, "ERIDION.4.0.binds")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("derived preset left behind")
	}
}

// 13 December (second round): restoring a derived preset never undoes the
// player's later changes in the effective configuration, and never deletes
// a preset another control context still uses.
func TestDerivedRestoreKeepsLaterChanges(t *testing.T) {
	t.Run("changed derived preset", func(t *testing.T) {
		r := newTargetingRig(t, "builtin")
		r.editFile(r.builtIn, "KeyboardMouseOnly.binds", stripUIArrows)
		if _, err := r.s.setupTargeting(); err != nil {
			t.Fatal(err)
		}
		// The player changes another binding in the game (it saves ERIDION).
		r.editFile(r.custom, "ERIDION.4.0.binds", func(raw []byte) []byte {
			return setControl(t, raw, "LandingGearToggle", "Keyboard:Key_G", "")
		})
		view, err := r.s.restoreTargeting()
		if err != nil || !strings.Contains(view.Message, "stays selected with your changes") {
			t.Fatalf("%+v %v", view, err)
		}
		if got := string(r.read(r.custom, "StartPreset.4.start")); !strings.HasPrefix(got, "ERIDION\r\n") {
			t.Fatalf("the changed preset was unselected: %q", got)
		}
		c := controlsOf(t, r.read(r.custom, "ERIDION.4.0.binds"))
		if p, _ := slotKey(c["LandingGearToggle"]); p != "Keyboard:Key_G" {
			t.Fatalf("the player's change was lost: %s", p)
		}
		// Changed on 17 December: ERIDION's change is now the UI arrow.
		if _, s := slotKey(c["UI_Up"]); s != "" {
			t.Fatalf("ERIDION's change was not reversed: %s", s)
		}
	})
	t.Run("derived preset used by another context", func(t *testing.T) {
		r := newTargetingRig(t, "builtin")
		r.editFile(r.builtIn, "KeyboardMouseOnly.binds", stripUIArrows)
		if _, err := r.s.setupTargeting(); err != nil {
			t.Fatal(err)
		}
		// The player also chose ERIDION for the ship.
		r.write(r.custom, "StartPreset.4.start", []byte("ERIDION\r\nERIDION\r\nKeyboardMouseOnly\r\nKeyboardMouseOnly\r\n"))
		view, err := r.s.restoreTargeting()
		if err != nil || !strings.Contains(view.Message, "still selected for other controls") {
			t.Fatalf("%+v %v", view, err)
		}
		if got := string(r.read(r.custom, "StartPreset.4.start")); got != "KeyboardMouseOnly\r\nERIDION\r\nKeyboardMouseOnly\r\nKeyboardMouseOnly\r\n" {
			t.Fatalf("selection %q", got)
		}
		if _, err := os.Stat(filepath.Join(r.custom, "ERIDION.4.0.binds")); err != nil {
			t.Fatal("a preset still in use was deleted")
		}
	})
}

// The General line decides the UI and Galaxy Map camera keys; the Ship
// line the Galaxy Map key.
func TestTargetingUsesTheGeneralAndShipPresets(t *testing.T) {
	r := newTargetingRig(t, "mixed", "ShipOnly.4.0.binds")
	if k := r.target(); !k.Ready || r.s.gameControls.Bindings().Map != "Key_F8" || k.Up != "Key_UpArrow" {
		t.Fatalf("default General with another Ship preset: %+v", k)
	}
	r.editFile(r.builtIn, "KeyboardMouseOnly.binds", stripUIArrows)
	if view, err := r.s.setupTargeting(); err != nil || !view.Ready || !view.Derived {
		t.Fatalf("%+v %v", view, err)
	}
	// Changed on 17 December: UI Panel Up is now the up arrow (was W).
	if b := r.s.gameControls.Bindings(); b.Map != "Key_F8" || b.Target.Up != "Key_UpArrow" || !b.Target.Ready {
		t.Fatalf("%+v", b)
	}
	if got := string(r.read(r.custom, "StartPreset.4.start")); got != "ERIDION\r\nShipOnly\r\nKeyboardMouseOnly\r\nKeyboardMouseOnly\r\n" {
		t.Fatalf("selection %q", got)
	}
}

func TestTargetingRepairNeedsTheGameClosed(t *testing.T) {
	for name, state := range map[string]struct {
		running bool
		err     error
	}{"running": {true, nil}, "unknown": {false, errors.New("access denied")}} {
		t.Run(name, func(t *testing.T) {
			r := newTargetingRig(t, "custom", "Custom.4.2.binds")
			r.running, r.runningErr = state.running, state.err
			before := r.read(r.custom, "Custom.4.2.binds")
			if _, err := r.s.setupTargeting(); err == nil {
				t.Fatal("wrote while the game could overwrite the files")
			}
			if !bytes.Equal(r.read(r.custom, "Custom.4.2.binds"), before) || r.target().Ready {
				t.Fatal("changed")
			}
		})
	}
	r := newTargetingRig(t, "custom", "Custom.4.2.binds")
	r.s.targeting.running = nil
	if _, err := r.s.setupTargeting(); err == nil {
		t.Fatal("wrote without knowing whether the game runs")
	}
}

// Restore reverses only ERIDION's changes: a slot the player changed
// afterwards, and every other later edit, are kept. (17 December: ERIDION's
// changes are the UI arrows; this previously edited a translation.)
func TestTargetingRestoreKeepsLaterEdits(t *testing.T) {
	r := newTargetingRig(t, "custom", "Custom.4.2.binds")
	if _, err := r.s.setupTargeting(); err != nil {
		t.Fatal(err)
	}
	raw := r.read(r.custom, "Custom.4.2.binds")
	raw = setControl(t, raw, "UI_Right", "Keyboard:Key_D", "Keyboard:Key_J")
	raw = bytes.Replace(raw, []byte(`<Primary Device="Keyboard" Key="Key_L" />`), []byte(`<Primary Device="Keyboard" Key="Key_K" />`), 1)
	r.write(r.custom, "Custom.4.2.binds", raw)
	view, err := r.s.restoreTargeting()
	if err != nil || !strings.Contains(view.Message, "UI_Right Secondary was changed since; it was kept.") {
		t.Fatalf("%+v %v", view, err)
	}
	c := controlsOf(t, r.read(r.custom, "Custom.4.2.binds"))
	for name, want := range map[string][2]string{"UI_Right": {"Keyboard:Key_D", "Keyboard:Key_J"}, "UI_Up": {"Keyboard:Key_W", ""}, "UI_Down": {"Keyboard:Key_S", ""}, "CamTranslateForward": {"Keyboard:Key_W", ""}, "LandingGearToggle": {"Keyboard:Key_K", ""}} {
		p, s := slotKey(c[name])
		if p != want[0] || (want[1] != "" && s != want[1]) {
			t.Errorf("%s = %s / %s, want %v", name, p, s, want)
		}
	}
}

// Readiness follows the game's files: a later conflict makes targeting
// unavailable, a compatible configuration (also another preset) ready.
func TestTargetingFollowsLaterBindingChanges(t *testing.T) {
	r := newTargetingRig(t, "custom", "Custom.4.2.binds")
	if _, err := r.s.setupTargeting(); err != nil {
		t.Fatal(err)
	}
	set := r.read(r.custom, "Custom.4.2.binds")
	r.write(r.custom, "Custom.4.2.binds", setControl(t, set, "UI_Up", "Keyboard:Key_W", ""))
	if k := r.target(); k.Ready || !strings.Contains(k.Note, "not compatible") {
		t.Fatalf("%+v", k)
	}
	r.write(r.custom, "Custom.4.2.binds", set)
	if !r.target().Ready {
		t.Fatal("compatible again but not ready")
	}
	// Another General preset, compatible as it is: ready without setup.
	r.write(r.custom, "StartPreset.4.start", []byte("KeyboardMouseOnly\r\nCustom\r\nCustom\r\nCustom\r\n"))
	if k := r.target(); !k.Ready {
		t.Fatalf("%+v", k)
	}
}

// A slot with a modifier spans to its end tag and is replaced whole.
func TestScanSlotsHandlesModifiers(t *testing.T) {
	raw := []byte("<Root>\r\n\t<CamTranslateLeft>\r\n\t\t<Primary Device=\"Keyboard\" Key=\"Key_A\">\r\n\t\t\t<Modifier Device=\"Keyboard\" Key=\"Key_LeftShift\" />\r\n\t\t</Primary>\r\n\t\t<Secondary Device=\"{NoDevice}\" Key=\"\" />\r\n\t</CamTranslateLeft>\r\n</Root>\r\n")
	spans, err := scanSlots(raw, map[string]bool{"CamTranslateLeft": true})
	if err != nil || len(spans) != 2 {
		t.Fatalf("%v %v", spans, err)
	}
	if got := string(raw[spans[0].start:spans[0].end]); !spans[0].modified || !strings.HasPrefix(got, "<Primary") || !strings.HasSuffix(got, "</Primary>") {
		t.Fatalf("%q", got)
	}
	if got := string(raw[spans[1].start:spans[1].end]); got != `<Secondary Device="{NoDevice}" Key="" />` {
		t.Fatalf("%q", got)
	}
}

// targetingFolders: a custom General and Ship preset (Custom, Galaxy Map
// on B) and the built-in preset, from tests/testdata/targeting.
func targetingFolders(t *testing.T) bindingSources {
	t.Helper()
	custom, builtIn := t.TempDir(), t.TempDir()
	for name, target := range map[string]string{"Custom.4.2.binds": custom, "KeyboardMouseOnly.binds": builtIn} {
		raw, err := os.ReadFile(filepath.Join("../../../tests/testdata/targeting", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(target, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile("../../../tests/testdata/targeting/StartPreset.4.start.custom")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(custom, "StartPreset.4.start"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return func() (*os.Root, *os.Root) {
		c, err := os.OpenRoot(custom)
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
