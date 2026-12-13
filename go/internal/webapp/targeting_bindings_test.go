package webapp

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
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

// A custom General preset is edited in place: only the four translation
// controls change, the WASD conflicts become the arrows, the controller
// slot and every other byte stay; a backup comes first.
func TestTargetingSetupEditsOnlyTheTranslation(t *testing.T) {
	r := newTargetingRig(t, "custom", "Custom.4.2.binds")
	if k := r.target(); k.Ready || !strings.Contains(k.Note, "is not on the") {
		t.Fatalf("ready before setup: %+v", k)
	}
	before := r.read(r.custom, "Custom.4.2.binds")
	view, err := r.s.setupTargeting()
	if err != nil {
		t.Fatal(err)
	}
	if !view.Ready || !view.SetUp || view.Changes != 4 || !view.Restore || !strings.HasPrefix(view.Message, "Set up.") {
		t.Fatalf("%+v", view)
	}
	after := r.read(r.custom, "Custom.4.2.binds")
	b, a := controlsOf(t, before), controlsOf(t, after)
	for name, want := range map[string][2]string{
		"CamTranslateForward":  {"Keyboard:Key_UpArrow", ""},
		"CamTranslateBackward": {"Keyboard:Key_DownArrow", ""},
		"CamTranslateLeft":     {"Keyboard:Key_LeftArrow", "GamePad:Pad_LThumbLeft"},
		"CamTranslateRight":    {"Keyboard:Key_RightArrow", ""},
	} {
		if p, s := slotKey(a[name]); p != want[0] || s != want[1] {
			t.Errorf("%s = %s / %s", name, p, s)
		}
	}
	for name, control := range b {
		if strings.HasPrefix(name, "CamTranslate") && name != "CamTranslateUp" && name != "CamTranslateDown" {
			continue
		}
		bp, bs := slotKey(control)
		ap, as := slotKey(a[name])
		if bp != ap || bs != as {
			t.Errorf("unrelated %s changed", name)
		}
	}
	// Byte for byte outside the four slots: same length change only there.
	if !bytes.HasPrefix(after, before[:bytes.Index(before, []byte("<CamTranslateForward>"))]) || !bytes.HasSuffix(after, before[bytes.Index(before, []byte("<CamTranslateUp>")):]) {
		t.Fatal("bytes outside the translation controls changed")
	}
	k := r.target()
	want := gamecontrol.TargetKeys{Up: "Key_W", Down: "Key_S", Right: "Key_D", Select: "Key_Space", YawRight: "Key_E", Ready: true}
	if k != want {
		t.Fatalf("target keys %+v", k)
	}
	backups, _ := filepath.Glob(filepath.Join(r.storage, targetingBackupFile+"*-Custom.4.2.binds"))
	if len(backups) != 1 || !bytes.Equal(r.read(filepath.Dir(backups[0]), filepath.Base(backups[0])), before) {
		t.Fatalf("backup %v", backups)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(r.custom, ".*eridion-new")); len(leftovers) != 0 {
		t.Fatalf("temporary files left: %v", leftovers)
	}

	// Idempotent: a second setup changes nothing.
	view, err = r.s.setupTargeting()
	if err != nil || !strings.Contains(view.Message, "already compatible") || !bytes.Equal(r.read(r.custom, "Custom.4.2.binds"), after) || !view.Restore || view.Changes != 4 {
		t.Fatalf("repeat: %+v %v", view, err)
	}

	// Repeats keep one record for the preset.
	if _, err = r.s.setupTargeting(); err != nil {
		t.Fatal(err)
	}
	r.s.targeting.mu.Lock()
	presets := len(r.s.targeting.load().Presets)
	r.s.targeting.mu.Unlock()
	if presets != 1 {
		t.Fatalf("%d records for one preset", presets)
	}

	// Restore returns the original file exactly.
	view, err = r.s.restoreTargeting()
	if err != nil || view.SetUp || view.Ready || !bytes.Equal(r.read(r.custom, "Custom.4.2.binds"), before) {
		t.Fatalf("restore: %+v %v", view, err)
	}
	if view, _ = r.s.restoreTargeting(); view.Message != "Nothing to restore." {
		t.Fatalf("second restore: %q", view.Message)
	}
}

// A built-in General preset is never written: a dedicated custom preset is
// derived from it and selected for the General line only.
func TestTargetingSetupDerivesFromABuiltInPreset(t *testing.T) {
	r := newTargetingRig(t, "builtin")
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
	if err := unchangedExcept(builtIn, derived, translateElements()); err != nil {
		t.Fatal(err)
	}
	// Restore: the selection goes back and the unchanged copy is removed.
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

// The General line decides the UI and Galaxy Map camera keys; the Ship
// line the Galaxy Map key.
func TestTargetingUsesTheGeneralAndShipPresets(t *testing.T) {
	r := newTargetingRig(t, "mixed", "ShipOnly.4.0.binds")
	if view, err := r.s.setupTargeting(); err != nil || !view.Ready || !view.Derived {
		t.Fatalf("%+v %v", view, err)
	}
	b := r.s.gameControls.Bindings()
	if b.Map != "Key_F8" || b.Target.Up != "Key_W" || !b.Target.Ready {
		t.Fatalf("%+v", b)
	}
	if got := string(r.read(r.custom, "StartPreset.4.start")); got != "ERIDION\r\nShipOnly\r\nKeyboardMouseOnly\r\nKeyboardMouseOnly\r\n" {
		t.Fatalf("selection %q", got)
	}
}

func TestTargetingSetupNeedsTheGameClosed(t *testing.T) {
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

// Conflicts ERIDION must not resolve itself are reported; nothing is
// written.
func TestTargetingSetupReportsConflicts(t *testing.T) {
	for name, edit := range map[string]func([]byte) []byte{
		"arrow used by another camera control": func(raw []byte) []byte {
			return bytes.Replace(raw, []byte(`<CamPitchUp>
		<Primary Device="Keyboard" Key="Key_T" />`), []byte(`<CamPitchUp>
		<Primary Device="Keyboard" Key="Key_UpArrow" />`), 1)
		},
		"no free slot": func(raw []byte) []byte {
			return bytes.Replace(raw, []byte(`<CamTranslateRight>
		<Primary Device="Keyboard" Key="Key_D" />
		<Secondary Device="{NoDevice}" Key="" />`), []byte(`<CamTranslateRight>
		<Primary Device="GamePad" Key="Pad_LThumbRight" />
		<Secondary Device="044F0402" Key="Joy_3" />`), 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newTargetingRig(t, "custom", "Custom.4.2.binds")
			raw := bytes.ReplaceAll(r.read(r.custom, "Custom.4.2.binds"), []byte("\r\n"), []byte("\n"))
			changed := edit(raw)
			if bytes.Equal(changed, raw) {
				t.Fatal("fixture edit did not apply")
			}
			r.write(r.custom, "Custom.4.2.binds", changed)
			if _, err := r.s.setupTargeting(); err == nil {
				t.Fatal("proceeded silently")
			}
			if !bytes.Equal(r.read(r.custom, "Custom.4.2.binds"), changed) {
				t.Fatal("wrote despite the conflict")
			}
		})
	}
}

// Restore reverses only ERIDION's changes: a slot the player changed
// afterwards, and every other later edit, are kept.
func TestTargetingRestoreKeepsLaterEdits(t *testing.T) {
	r := newTargetingRig(t, "custom", "Custom.4.2.binds")
	if _, err := r.s.setupTargeting(); err != nil {
		t.Fatal(err)
	}
	raw := r.read(r.custom, "Custom.4.2.binds")
	raw = bytes.Replace(raw, []byte(`<Primary Device="Keyboard" Key="Key_LeftArrow" />`), []byte(`<Primary Device="Keyboard" Key="Key_J" />`), 1)
	raw = bytes.Replace(raw, []byte(`<Primary Device="Keyboard" Key="Key_L" />`), []byte(`<Primary Device="Keyboard" Key="Key_K" />`), 1)
	r.write(r.custom, "Custom.4.2.binds", raw)
	view, err := r.s.restoreTargeting()
	if err != nil || !strings.Contains(view.Message, "CamTranslateLeft Primary was changed since; it was kept.") {
		t.Fatalf("%+v %v", view, err)
	}
	c := controlsOf(t, r.read(r.custom, "Custom.4.2.binds"))
	for name, want := range map[string]string{"CamTranslateLeft": "Keyboard:Key_J", "CamTranslateForward": "Keyboard:Key_W", "CamTranslateBackward": "Keyboard:Key_S", "CamTranslateRight": "Keyboard:Key_D", "LandingGearToggle": "Keyboard:Key_K"} {
		if p, _ := slotKey(c[name]); p != want {
			t.Errorf("%s = %s, want %s", name, p, want)
		}
	}
}

// After setup, a changed or another preset makes targeting unavailable
// until compatibility is restored.
func TestTargetingFollowsLaterBindingChanges(t *testing.T) {
	r := newTargetingRig(t, "custom", "Custom.4.2.binds")
	if _, err := r.s.setupTargeting(); err != nil {
		t.Fatal(err)
	}
	set := r.read(r.custom, "Custom.4.2.binds")
	reverted := bytes.Replace(set, []byte("<CamTranslateForward>\r\n\t\t<Primary Device=\"Keyboard\" Key=\"Key_UpArrow\" />"), []byte("<CamTranslateForward>\r\n\t\t<Primary Device=\"Keyboard\" Key=\"Key_W\" />"), 1)
	if bytes.Equal(reverted, set) {
		t.Fatal("fixture edit did not apply")
	}
	r.write(r.custom, "Custom.4.2.binds", reverted)
	if k := r.target(); k.Ready || !strings.Contains(k.Note, "changed since the setup") {
		t.Fatalf("%+v", k)
	}
	r.write(r.custom, "Custom.4.2.binds", set)
	if !r.target().Ready {
		t.Fatal("compatible again but not ready")
	}
	// Another General preset (never set up): unavailable.
	r.write(r.custom, "StartPreset.4.start", []byte("KeyboardMouseOnly\r\nCustom\r\nCustom\r\nCustom\r\n"))
	if k := r.target(); k.Ready || !strings.Contains(k.Note, "Set up Spansh auto-targeting") {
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
