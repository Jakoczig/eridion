package webapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// Spansh auto-targeting setup (13 December). The maintainer found that the
// Galaxy Map's default WASD translation also answers the UI panel keys, so
// UI Panel Up moved the galaxy instead of selecting the search bar; moving
// the four translations to the arrow keys fixed it. "Set up Spansh
// auto-targeting" (launcher, General › Key Controls) is the owner's explicit
// authorization to make exactly that change in the game's binding files:
//
//   - The Galaxy Map and UI panel controls are General controls: line 1 of
//     StartPreset.4.start names their preset (line 2 the ship's, which has
//     the Galaxy Map key). The older StartPreset.start names one preset for
//     everything.
//   - Only the four translation controls change. A keyboard slot whose key
//     is also a UI panel key (or a key the sequence types) is the conflict:
//     it becomes the arrow, or is cleared when the arrow is already there.
//     Every other control, slot, device and byte stays as it was.
//   - A preset in the player's folder is edited in place. A built-in
//     preset is never written: a dedicated custom preset "ERIDION" derived
//     from it becomes the General preset, all of its other controls equal.
//   - The game reads and saves its binding files while it runs, so nothing
//     is written then. The original is backed up first; the new file is
//     written beside the old one, checked and renamed over it.
//   - Restore reverses only ERIDION's own slot changes, and only where the
//     slot still holds what ERIDION wrote.
//
// Element and key names: community sources (EDRefCard bindingsData.py,
// EDAPGui EDKeys.py), see docs/api-reference/game-bindings.

const (
	targetingRecordFile = "targeting-setup.json"
	derivedPresetName   = "ERIDION"
	targetingBackupFile = "targeting-backup-"
)

const (
	uiUp, uiDown, uiLeft, uiRight, uiSelect = "UI_Up", "UI_Down", "UI_Left", "UI_Right", "UI_Select"
	camYawRight                             = "CamYawRight"
)

// galaxyCamera are the controls that move the Galaxy Map's camera. A key
// bound to one of them moves the map while the sequence navigates panels.
var galaxyCamera = []string{
	"CamTranslateForward", "CamTranslateBackward", "CamTranslateLeft", "CamTranslateRight", "CamTranslateUp", "CamTranslateDown", "CamTranslateZHold",
	"CamYawLeft", "CamYawRight", "CamPitchUp", "CamPitchDown", "CamZoomIn", "CamZoomOut", "GalaxyMapHome",
}

// translateArrows is the maintainer's verified assignment.
var translateArrows = []struct{ element, arrow, label string }{
	{"CamTranslateLeft", "Key_LeftArrow", "Galaxy Map translate left"},
	{"CamTranslateRight", "Key_RightArrow", "Galaxy Map translate right"},
	{"CamTranslateForward", "Key_UpArrow", "Galaxy Map translate forward"},
	{"CamTranslateBackward", "Key_DownArrow", "Galaxy Map translate backward"},
}

// sequenceTyped are the keys the sequence types into the search field.
var sequenceTyped = []string{"Key_Delete", "Key_Enter", "Key_V", "Key_LeftControl", "Key_RightControl"}

// keyboardKeys lists a control's unmodified keyboard keys, primary first.
func keyboardKeys(c legacyControl) []string {
	var out []string
	for _, slot := range []*legacyBinding{c.Primary, c.Secondary, c.Binding} {
		if slot != nil && slot.Device == "Keyboard" && slot.RawModifier == nil && slot.Key != "" {
			out = append(out, slot.Key)
		}
	}
	return out
}

func humanKey(key string) string {
	name := strings.ReplaceAll(strings.TrimPrefix(key, "Key_"), "_", " ")
	if strings.HasSuffix(name, "Arrow") {
		name = strings.ToLower(strings.TrimSuffix(name, "Arrow")) + " arrow"
	}
	return name
}

// resolveTargetKeys finds the keys of the targeting operation in the
// General preset, and whether those bindings are compatible with it.
// mapKey is the resolved Galaxy Map key (ship preset or launcher choice).
// Ready here means compatible; the launcher setup is checked separately.
func resolveTargetKeys(general shipPreset, mapKey string) gamecontrol.TargetKeys {
	var out gamecontrol.TargetKeys
	if general.controls == nil {
		out.Note = "The game's General key preset could not be read"
		if general.Note != "" {
			out.Note = general.Note
		}
		return out
	}
	english := general.layout == "" || strings.HasPrefix(strings.ToLower(general.layout), "en")
	camera := map[string]string{} // key -> camera control
	for _, element := range galaxyCamera {
		for _, key := range keyboardKeys(general.controls[element]) {
			if _, seen := camera[key]; !seen {
				camera[key] = element
			}
		}
	}
	for _, t := range translateArrows {
		if !slicesContains(keyboardKeys(general.controls[t.element]), t.arrow) {
			out.Note = strings.ToUpper(t.label[:1]) + t.label[1:] + " is not on the " + humanKey(t.arrow) + " key"
			return out
		}
	}
	usable := func(key string) bool {
		return gamecontrol.NavigationScanCode(key) != 0 && (english || !layoutMoves[key])
	}
	chosen := map[string]bool{}
	pick := func(element, label string, avoid map[string]string) (string, string) {
		keys := keyboardKeys(general.controls[element])
		if len(keys) == 0 {
			return "", label + " has no keyboard key"
		}
		for _, key := range keys {
			if usable(key) && avoid[key] == "" && key != mapKey && !chosen[key] {
				chosen[key] = true
				return key, ""
			}
		}
		return "", label + " has no keyboard key that the Galaxy Map camera or another sequence key does not also use"
	}
	var note string
	if out.Up, note = pick(uiUp, "UI Panel Up", camera); note != "" {
		out.Note = note
		return out
	}
	if out.Select, note = pick(uiSelect, "UI Panel Select", camera); note != "" {
		out.Note = note
		return out
	}
	if out.Right, note = pick(uiRight, "UI Panel Right", camera); note != "" {
		out.Note = note
		return out
	}
	if out.Down, note = pick(uiDown, "UI Panel Down", camera); note != "" {
		out.Note = note
		return out
	}
	// The yaw key may be a camera key only for itself.
	others := map[string]string{}
	for key, element := range camera {
		if element != camYawRight {
			others[key] = element
		}
	}
	for _, element := range galaxyCamera {
		if element == camYawRight {
			continue
		}
		for _, key := range keyboardKeys(general.controls[element]) {
			others[key] = element
		}
	}
	if out.YawRight, note = pick(camYawRight, "Galaxy Map camera yaw right", others); note != "" {
		out.Note = note
		return out
	}
	for _, key := range sequenceTyped {
		if element := camera[key]; element != "" {
			out.Note = humanKey(key) + " is bound to the Galaxy Map camera (" + element + ")"
			return out
		}
	}
	if gamecontrol.ScanCode(mapKey) == 0 {
		out.Note = "No usable Galaxy Map key"
		return out
	}
	if element := camera[mapKey]; element != "" {
		out.Note = "The Galaxy Map key is also bound to the Galaxy Map camera (" + element + ")"
		return out
	}
	out.Ready = true
	return out
}

func slicesContains(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

// slotSpan is one Primary or Secondary element of a control, with its
// exact byte range in the file.
type slotSpan struct {
	element, slot string
	start, end    int
	device, key   string
	modified      bool
}

// scanSlots finds the slots of the given top-level controls.
func scanSlots(raw []byte, elements map[string]bool) ([]slotSpan, error) {
	d := xml.NewDecoder(bytes.NewReader(raw))
	var out []slotSpan
	depth := 0
	control := ""
	for {
		start := int(d.InputOffset())
		token, err := d.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, errors.New("The preset is not valid XML")
		}
		switch t := token.(type) {
		case xml.StartElement:
			depth++
			if depth == 2 {
				control = t.Name.Local
			}
			if depth != 3 || !elements[control] || (t.Name.Local != "Primary" && t.Name.Local != "Secondary") {
				continue
			}
			span := slotSpan{element: control, slot: t.Name.Local, start: start}
			for _, a := range t.Attr {
				switch a.Name.Local {
				case "Device":
					span.device = a.Value
				case "Key":
					span.key = a.Value
				}
			}
			end := int(d.InputOffset())
			if end-start < 2 || string(raw[end-2:end]) != "/>" {
				// The slot has content (a modifier): it ends at its end tag.
				inner := 1
				for inner > 0 {
					tok, err := d.Token()
					if err != nil {
						return nil, errors.New("The preset is not valid XML")
					}
					switch x := tok.(type) {
					case xml.StartElement:
						inner++
						if x.Name.Local == "Modifier" {
							span.modified = true
						}
					case xml.EndElement:
						inner--
					}
				}
				depth--
				end = int(d.InputOffset())
			}
			if raw[start] != '<' {
				return nil, errors.New("The preset could not be located exactly")
			}
			span.end = end
			out = append(out, span)
		case xml.EndElement:
			depth--
		}
	}
}

type spanEdit struct {
	start, end int
	text       string
}

func applyEdits(raw []byte, edits []spanEdit) []byte {
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	out := append([]byte(nil), raw...)
	for _, e := range edits {
		out = append(out[:e.start], append([]byte(e.text), out[e.end:]...)...)
	}
	return out
}

func slotText(slot, device, key string) string {
	return "<" + slot + ` Device="` + device + `" Key="` + key + `" />`
}

// slotChange records one slot ERIDION changed, so restore can reverse it.
type slotChange struct {
	Element      string `json:"element"`
	Slot         string `json:"slot"`
	BeforeRaw    string `json:"beforeRaw"`
	BeforeDevice string `json:"beforeDevice"`
	BeforeKey    string `json:"beforeKey"`
	AfterDevice  string `json:"afterDevice"`
	AfterKey     string `json:"afterKey"`
}

// planTargeting computes the slot edits for the four translations. A
// conflict ERIDION must not resolve by itself is an error naming it.
func planTargeting(raw []byte, controls map[string]legacyControl) ([]spanEdit, []slotChange, error) {
	elements := map[string]bool{}
	for _, t := range translateArrows {
		elements[t.element] = true
	}
	spans, err := scanSlots(raw, elements)
	if err != nil {
		return nil, nil, err
	}
	// Keys that must not move the map: the UI panel keys and the keys the
	// sequence types.
	reserved := map[string]bool{}
	for _, element := range []string{uiUp, uiDown, uiLeft, uiRight, uiSelect} {
		for _, key := range keyboardKeys(controls[element]) {
			reserved[key] = true
		}
	}
	for _, key := range sequenceTyped {
		reserved[key] = true
	}
	// The arrows are the verified assignment, also where a UI panel control
	// has one as its second key (the game's defaults): never a conflict.
	arrows := map[string]string{}
	for _, t := range translateArrows {
		arrows[t.arrow] = t.element
		delete(reserved, t.arrow)
	}
	// An arrow already used by another Galaxy Map camera control would move
	// the map two ways: reported, never changed.
	for _, element := range galaxyCamera {
		if elements[element] {
			continue
		}
		for _, key := range keyboardKeys(controls[element]) {
			if owner := arrows[key]; owner != "" {
				return nil, nil, errors.New(humanKey(key) + " is already bound to " + element + " in the Galaxy Map. Change it in the game, then set up again.")
			}
		}
	}
	var edits []spanEdit
	var changes []slotChange
	for _, t := range translateArrows {
		var slots []slotSpan
		for _, s := range spans {
			if s.element == t.element {
				slots = append(slots, s)
			}
		}
		if len(slots) == 0 {
			return nil, nil, errors.New("The preset has no " + t.label + " control")
		}
		hasArrow := false
		for _, s := range slots {
			if s.device == "Keyboard" && s.key == t.arrow && !s.modified {
				hasArrow = true
			}
		}
		set := func(s slotSpan, device, key string) {
			edits = append(edits, spanEdit{s.start, s.end, slotText(s.slot, device, key)})
			changes = append(changes, slotChange{Element: t.element, Slot: s.slot, BeforeRaw: string(raw[s.start:s.end]), BeforeDevice: s.device, BeforeKey: s.key, AfterDevice: device, AfterKey: key})
		}
		// A key with a modifier (Shift+W) is another input than W: kept.
		conflicting := func(s slotSpan) bool { return s.device == "Keyboard" && !s.modified && reserved[s.key] }
		placed := hasArrow
		// The arrow replaces a conflicting keyboard key first, else fills an
		// empty slot. Controller and other keyboard slots are kept.
		for _, s := range slots {
			if !placed && conflicting(s) {
				set(s, "Keyboard", t.arrow)
				placed = true
			} else if conflicting(s) {
				set(s, "{NoDevice}", "")
			}
		}
		if !placed {
			for _, s := range slots {
				if s.device == "{NoDevice}" || s.device == "" {
					set(s, "Keyboard", t.arrow)
					placed = true
					break
				}
			}
		}
		if !placed {
			return nil, nil, errors.New(strings.ToUpper(t.label[:1]) + t.label[1:] + " has no free slot for the " + humanKey(t.arrow) + " key; both slots hold other bindings. Free one in the game, then set up again.")
		}
	}
	return edits, changes, nil
}

var presetNameAttr = regexp.MustCompile(`PresetName="[^"]*"`)

// renamePreset gives a derived copy its own preset name (Root attribute).
func renamePreset(raw []byte, name string) ([]byte, error) {
	d := xml.NewDecoder(bytes.NewReader(raw))
	for {
		start := int(d.InputOffset())
		token, err := d.Token()
		if err != nil {
			return nil, errors.New("The preset is not valid XML")
		}
		if t, ok := token.(xml.StartElement); ok {
			if t.Name.Local != "Root" {
				return nil, errors.New("The preset is not a binding file")
			}
			end := int(d.InputOffset())
			tag := raw[start:end]
			if len(presetNameAttr.FindAll(tag, -1)) != 1 {
				return nil, errors.New("The preset has no name to derive from")
			}
			renamed := presetNameAttr.ReplaceAll(tag, []byte(`PresetName="`+name+`"`))
			return append(append(append([]byte(nil), raw[:start]...), renamed...), raw[end:]...), nil
		}
	}
}

// unchangedExcept checks that two presets differ only in the given
// controls (and, for a derived copy, the preset name).
func unchangedExcept(before, after []byte, elements map[string]bool) error {
	a, errA := parseLegacyBindings(before)
	b, errB := parseLegacyBindings(after)
	if errA != nil || errB != nil {
		return errors.New("The changed preset is not valid")
	}
	ca := a.(map[string]any)["bindings"].(map[string]legacyControl)
	cb := b.(map[string]any)["bindings"].(map[string]legacyControl)
	for name, control := range ca {
		if !elements[name] && !reflect.DeepEqual(control, cb[name]) {
			return errors.New("Another binding (" + name + ") would have changed; nothing was written")
		}
	}
	for name := range cb {
		if _, existed := ca[name]; !existed && !elements[name] {
			return errors.New("A new binding (" + name + ") would have appeared; nothing was written")
		}
	}
	var ha, hb presetHeader
	if xml.NewDecoder(bytes.NewReader(before)).Decode(&ha) != nil || xml.NewDecoder(bytes.NewReader(after)).Decode(&hb) != nil ||
		ha.Major != hb.Major || ha.Minor != hb.Minor || ha.Layout != hb.Layout {
		return errors.New("The preset version or layout would have changed; nothing was written")
	}
	return nil
}

// replaceGameFile writes raw beside name, reads it back and renames it over
// name in one step. The temporary name is neither a preset nor a selection
// file, so the game never reads it.
func replaceGameFile(root *os.Root, name string, raw []byte) error {
	temp := "." + name + ".eridion-new"
	f, err := root.OpenFile(temp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		var back []byte
		if back, err = root.ReadFile(temp); err == nil && !bytes.Equal(back, raw) {
			err = errors.New("The written file did not read back identically")
		}
	}
	if err != nil {
		_ = root.Remove(temp)
		return err
	}
	if err = root.Rename(temp, name); err != nil {
		_ = root.Remove(temp)
	}
	return err
}

func digestHex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// targetingPreset records one General preset ERIDION set up.
type targetingPreset struct {
	Preset string `json:"preset"` // the General preset name the game uses
	// File: the custom preset file ERIDION changed or created ("" when the
	// bindings were already compatible).
	File        string       `json:"file,omitempty"`
	DerivedFrom string       `json:"derivedFrom,omitempty"`
	StartFile   string       `json:"startFile,omitempty"`
	StartBefore string       `json:"startBefore,omitempty"`
	Written     string       `json:"written,omitempty"` // SHA-256 of the file as written
	Changes     []slotChange `json:"changes"`
	At          string       `json:"at"`
}

type targetingRecord struct {
	Version int               `json:"version"`
	Presets []targetingPreset `json:"presets"`
}

// targetingSetup owns the launcher operations and their record.
type targetingSetup struct {
	// op serializes setup and restore; mu guards the record only, briefly,
	// because the bindings cache asks setUp under its own lock.
	op      sync.Mutex
	mu      sync.Mutex
	dir     string
	running func() (bool, error)
	now     func() time.Time
	record  targetingRecord
	loaded  bool
}

func (t *targetingSetup) load() targetingRecord {
	if !t.loaded {
		t.loaded = true
		if raw, err := privatefs.Read(t.dir, targetingRecordFile); err == nil {
			var r targetingRecord
			if json.Unmarshal(raw, &r) == nil && r.Version == 1 {
				t.record = r
			}
		}
	}
	return t.record
}

func (t *targetingSetup) save(r targetingRecord) error {
	r.Version = 1
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if len(r.Presets) == 0 {
		if err = privatefs.Write(t.dir, targetingRecordFile, []byte(`{"version":1,"presets":[]}`)); err != nil {
			return err
		}
	} else if err = privatefs.Write(t.dir, targetingRecordFile, raw); err != nil {
		return err
	}
	t.record, t.loaded = r, true
	return nil
}

// setUp reports whether the owner set up this General preset.
func (t *targetingSetup) setUp(preset string) bool {
	if t == nil || preset == "" {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range t.load().Presets {
		if p.Preset == preset {
			return true
		}
	}
	return false
}

func (t *targetingSetup) gameClosed() error {
	if t.running == nil {
		return errors.New("ERIDION cannot confirm that Elite Dangerous is closed on this PC, so it does not change the game's bindings")
	}
	running, err := t.running()
	if err != nil {
		return errors.New("ERIDION could not check whether Elite Dangerous is running, so it changed nothing")
	}
	if running {
		return errors.New("Close Elite Dangerous first. The game reads and saves its bindings while it runs; it loads the new ones when it starts")
	}
	return nil
}

// TargetingSetupView is the launcher's view of the setup.
type TargetingSetupView struct {
	Supported bool   `json:"supported"`
	Ready     bool   `json:"ready"`
	SetUp     bool   `json:"setUp"`
	Note      string `json:"note,omitempty"`
	Preset    string `json:"preset,omitempty"`
	Derived   bool   `json:"derived,omitempty"`
	Changes   int    `json:"changes"`
	Restore   bool   `json:"restore"`
	Message   string `json:"message,omitempty"`
}

// selectedPresets reads the game's selection: the General and Ship preset
// names, the selection file and its lines.
func selectedPresets(custom *os.Root) (file string, lines []string, general, ship int) {
	version := -1
	for _, entry := range bindingEntries(custom, ".") {
		m := startPresetFile.FindStringSubmatch(entry.Name())
		if m == nil || !entry.Type().IsRegular() {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		if n > version {
			file, version = entry.Name(), n
		}
	}
	if file == "" {
		return "", nil, -1, -1
	}
	raw, err := readLegacyPreset(custom, file, 1024)
	if err != nil {
		return "", nil, -1, -1
	}
	lines = strings.Split(strings.ReplaceAll(strings.TrimPrefix(string(raw), "\ufeff"), "\r\n", "\n"), "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return "", nil, -1, -1
	}
	if version > 0 && len(lines) >= 4 {
		return file, lines, 0, 1
	}
	return file, lines, 0, 0
}

func generalPresetName(custom *os.Root) string {
	_, lines, general, _ := selectedPresets(custom)
	if general < 0 {
		return ""
	}
	if name := strings.TrimSpace(lines[general]); validLegacyPreset(name) {
		return name
	}
	return ""
}
