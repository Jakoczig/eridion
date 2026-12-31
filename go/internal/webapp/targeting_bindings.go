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
//   - 17 December (maintainer correction): only the four UI navigation
//     controls change, to the arrow keys (planTargeting); the Galaxy Map
//     translations stay the player's. An earlier setup that moved the
//     translations to the arrows is undone during the next explicit setup,
//     slot by slot, only where a slot still holds what ERIDION wrote.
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

// translateArrows: the camera translations an earlier setup (13 December)
// moved to the arrow keys; kept for their labels and for undoing that.
var translateArrows = []struct{ element, arrow, label string }{
	{"CamTranslateLeft", "Key_LeftArrow", "Galaxy Map translate left"},
	{"CamTranslateRight", "Key_RightArrow", "Galaxy Map translate right"},
	{"CamTranslateForward", "Key_UpArrow", "Galaxy Map translate forward"},
	{"CamTranslateBackward", "Key_DownArrow", "Galaxy Map translate backward"},
}

// sequenceTyped are the keys the sequence types into the search field
// (16 December: Enter is no longer one of them).
var sequenceTyped = []string{"Key_Delete", "Key_V", "Key_LeftControl", "Key_RightControl"}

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

// targetRoles are the inputs of the targeting sequence that come from the
// game's bindings, in the order the sequence uses them.
var targetRoles = []struct{ element, label string }{
	{uiUp, "UI Panel Up"}, {uiSelect, "UI Panel Select"}, {uiRight, "UI Panel Right"}, {uiDown, "UI Panel Down"}, {camYawRight, "Galaxy Map camera yaw right"},
}

// mapContext are the controls the game answers in the Galaxy Map: a key
// bound to two of them does both.
var mapContext = append([]string{uiUp, uiDown, uiLeft, uiRight, uiSelect, "UI_Back"}, galaxyCamera...)

// controlLabel names a control for the player.
func controlLabel(element string) string {
	for _, r := range targetRoles {
		if r.element == element {
			return r.label
		}
	}
	for _, t := range translateArrows {
		if t.element == element {
			return t.label
		}
	}
	cameraLabels := map[string]string{
		"CamTranslateUp": "Galaxy Map translate up", "CamTranslateDown": "Galaxy Map translate down", "CamTranslateZHold": "Galaxy Map translate hold",
		"CamYawLeft": "Galaxy Map camera yaw left", "CamPitchUp": "Galaxy Map camera pitch up", "CamPitchDown": "Galaxy Map camera pitch down",
		"CamZoomIn": "Galaxy Map zoom in", "CamZoomOut": "Galaxy Map zoom out", "GalaxyMapHome": "Galaxy Map home",
	}
	if label := cameraLabels[element]; label != "" {
		return label
	}
	switch element {
	case uiLeft:
		return "UI Panel Left"
	case "UI_Back":
		return "UI Panel Back"
	case "GalaxyMapOpen":
		return "Galaxy Map open"
	}
	return element
}

// keyboardSlots lists a control's unmodified keyboard keys with their slot.
func keyboardSlots(c legacyControl) [][2]string {
	var out [][2]string
	for _, slot := range []struct {
		name string
		b    *legacyBinding
	}{{"primary", c.Primary}, {"secondary", c.Secondary}, {"binding", c.Binding}} {
		if slot.b != nil && slot.b.Device == "Keyboard" && slot.b.RawModifier == nil && slot.b.Key != "" {
			out = append(out, [2]string{slot.b.Key, slot.name})
		}
	}
	return out
}

// layoutMovedKey: a key the game names by its character that sits elsewhere
// on this keyboard layout, so ERIDION's physical key would be another
// character [ERIDION decision, 13 December]. QWERTZ layouts swap Y and Z
// (Hungarian also moves 0); AZERTY moves A, Q, W, Z and M. Other known
// QWERTY layouts move none of them; an unknown layout keeps the earlier
// conservative set. The ship switches keep their accepted rule.
func layoutMovedKey(layout, key string) bool {
	tag := strings.ToLower(strings.TrimSpace(layout))
	lang, _, _ := strings.Cut(tag, "-")
	switch {
	case tag == "" || lang == "en" || tag == "fr-ca":
		return false
	case lang == "hu":
		return key == "Key_Y" || key == "Key_Z" || key == "Key_0"
	case lang == "de" || lang == "cs" || lang == "sk" || lang == "sl" || lang == "hr" || lang == "bs" || lang == "sr" || lang == "lb" || lang == "rm" || tag == "fr-ch" || tag == "it-ch":
		return key == "Key_Y" || key == "Key_Z"
	case lang == "fr" || tag == "nl-be":
		return layoutMoves[key]
	case lang == "es" || lang == "it" || lang == "pt" || lang == "nl" || lang == "sv" || lang == "da" || lang == "nb" || lang == "nn" || lang == "no" || lang == "fi" || lang == "pl" || lang == "is" || lang == "et" || lang == "lv" || lang == "lt" || lang == "ro" || lang == "ga":
		return false
	}
	return layoutMoves[key]
}

// resolveTargetKeys decides whether the active bindings can run the
// targeting sequence (13 December, second round). Every keyboard key bound
// to a control the sequence uses is a candidate, primary or secondary; a
// key can be used only when nothing else the game answers in the Galaxy
// Map (UI panel and Galaxy Map camera controls, the map key) uses it.
// Combinations are tried before the bindings are declared incompatible;
// the arrow keys are not required. When none works, Note names each
// rejected key and what it collides with.
func resolveTargetKeys(general shipPreset, mapKey string) gamecontrol.TargetKeys {
	var out gamecontrol.TargetKeys
	if general.controls == nil {
		out.Note = "The game's General key preset could not be read"
		if general.Note != "" {
			out.Note = general.Note
		}
		return out
	}
	// Which controls each key triggers in the Galaxy Map.
	uses := map[string][]string{}
	add := func(key, element string) {
		if !slicesContains(uses[key], element) {
			uses[key] = append(uses[key], element)
		}
	}
	for _, element := range mapContext {
		for _, k := range keyboardSlots(general.controls[element]) {
			add(k[0], element)
		}
	}
	if mapKey != "" {
		add(mapKey, "GalaxyMapOpen")
	}
	if gamecontrol.ScanCode(mapKey) == 0 {
		out.Note = "No usable Galaxy Map key"
		return out
	}
	if others := without(uses[mapKey], "GalaxyMapOpen"); len(others) > 0 {
		out.Note = "The Galaxy Map key " + humanKey(mapKey) + " is also " + labels(others) + " in the Galaxy Map"
		return out
	}
	type candidate struct{ key, slot string }
	candidates := make([][]candidate, len(targetRoles))
	var reasons []string
	for i, role := range targetRoles {
		slots := keyboardSlots(general.controls[role.element])
		var rejected []string
		for _, k := range slots {
			key, slot := k[0], k[1]
			switch others := without(uses[key], role.element); {
			case gamecontrol.NavigationScanCode(key) == 0:
				rejected = append(rejected, humanKey(key)+" ("+slot+") is not a key ERIDION can send")
			case layoutMovedKey(general.layout, key):
				rejected = append(rejected, humanKey(key)+" ("+slot+") is in another place on the "+general.layout+" keyboard")
			case len(others) > 0:
				rejected = append(rejected, humanKey(key)+" ("+slot+") is also "+labels(others))
			default:
				candidates[i] = append(candidates[i], candidate{key, slot})
			}
		}
		if len(candidates[i]) == 0 {
			if len(slots) == 0 {
				reasons = append(reasons, role.label+" has no keyboard binding")
			} else {
				reasons = append(reasons, role.label+": "+strings.Join(rejected, "; "))
			}
		}
	}
	if len(reasons) > 0 {
		out.Note = strings.Join(reasons, ". ")
		return out
	}
	// Distinct keys for the five inputs (a key bound to two of them would be
	// one key for two steps).
	chosen := make([]string, len(targetRoles))
	used := map[string]bool{}
	var search func(int) bool
	search = func(i int) bool {
		if i == len(targetRoles) {
			return true
		}
		for _, c := range candidates[i] {
			if used[c.key] {
				continue
			}
			used[c.key], chosen[i] = true, c.key
			if search(i + 1) {
				return true
			}
			used[c.key] = false
		}
		return false
	}
	if !search(0) {
		out.Note = "UI Panel Up, Select, Right, Down and the camera yaw right need five different keys"
		return out
	}
	out.Up, out.Select, out.Right, out.Down, out.YawRight = chosen[0], chosen[1], chosen[2], chosen[3], chosen[4]
	out.Ready = true
	return out
}

func without(list []string, value string) []string {
	var out []string
	for _, v := range list {
		if v != value {
			out = append(out, v)
		}
	}
	return out
}

func labels(elements []string) string {
	out := make([]string, len(elements))
	for i, e := range elements {
		out[i] = controlLabel(e) + " (" + e + ")"
	}
	return strings.Join(out, " and ")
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

// uiArrows is the maintainer's preferred repair (17 December): the UI
// navigation controls on the arrow keys. It replaced moving the four Galaxy
// Map translations to the arrows, so the player's camera keys stay theirs.
var uiArrows = []struct{ element, arrow string }{
	{uiUp, "Key_UpArrow"}, {uiDown, "Key_DownArrow"}, {uiLeft, "Key_LeftArrow"}, {uiRight, "Key_RightArrow"},
}

func uiArrowElements() map[string]bool {
	out := map[string]bool{}
	for _, a := range uiArrows {
		out[a.element] = true
	}
	return out
}

// planTargeting computes the repair: each UI navigation control gets its
// arrow key. A control that already has it is left alone. Otherwise the
// arrow goes into an empty slot, so its other keyboard, controller or
// joystick binding stays; only when no slot is empty does it replace a
// keyboard slot whose key another Galaxy Map control also answers (the
// conflict the repair exists for). An arrow another Galaxy Map control
// already uses, or a control with no slot that may change, is reported,
// naming it; nothing else is modified.
func planTargeting(raw []byte, controls map[string]legacyControl, mapKey string) ([]spanEdit, []slotChange, error) {
	spans, err := scanSlots(raw, uiArrowElements())
	if err != nil {
		return nil, nil, err
	}
	uses := map[string][]string{} // key -> the Galaxy Map controls it triggers
	for _, element := range mapContext {
		for _, k := range keyboardSlots(controls[element]) {
			if !slicesContains(uses[k[0]], element) {
				uses[k[0]] = append(uses[k[0]], element)
			}
		}
	}
	if mapKey != "" {
		uses[mapKey] = append(uses[mapKey], "GalaxyMapOpen")
	}
	var edits []spanEdit
	var changes []slotChange
	for _, ua := range uiArrows {
		var slots []slotSpan
		has := false
		for _, sp := range spans {
			if sp.element != ua.element {
				continue
			}
			slots = append(slots, sp)
			if sp.device == "Keyboard" && sp.key == ua.arrow && !sp.modified {
				has = true
			}
		}
		if has {
			continue
		}
		if others := without(uses[ua.arrow], ua.element); len(others) > 0 {
			return nil, nil, errors.New(controlLabel(ua.element) + ": the " + humanKey(ua.arrow) + " key is already " + labels(others) + " in the Galaxy Map. Change one of them in the game, then set up again.")
		}
		var target *slotSpan
		for i := range slots {
			if (slots[i].device == "{NoDevice}" || slots[i].device == "") && !slots[i].modified {
				target = &slots[i]
				break
			}
		}
		if target == nil {
			for i := range slots {
				if slots[i].device == "Keyboard" && !slots[i].modified && len(without(uses[slots[i].key], ua.element)) > 0 {
					target = &slots[i]
					break
				}
			}
		}
		if target == nil {
			var held []string
			for _, sp := range slots {
				name := sp.device
				if sp.device == "Keyboard" {
					name = humanKey(sp.key)
				}
				held = append(held, strings.ToLower(sp.slot)+" "+name)
			}
			detail := "it has no binding slots in this preset"
			if len(held) > 0 {
				detail = "both slots are in use (" + strings.Join(held, ", ") + ")"
			}
			return nil, nil, errors.New(controlLabel(ua.element) + " cannot take the " + humanKey(ua.arrow) + " key: " + detail + ". Add the arrow key in the game, then check again.")
		}
		edits = append(edits, spanEdit{target.start, target.end, slotText(target.slot, "Keyboard", ua.arrow)})
		changes = append(changes, slotChange{Element: ua.element, Slot: target.slot, BeforeRaw: string(raw[target.start:target.end]), BeforeDevice: target.device, BeforeKey: target.key, AfterDevice: "Keyboard", AfterKey: ua.arrow})
		uses[ua.arrow] = append(uses[ua.arrow], ua.element)
	}
	return edits, changes, nil
}

// arrowsWouldFix resolves the bindings as if UI navigation were on the
// arrow keys and nothing else in the Galaxy Map used them. When even that
// is not ready, the problem lies elsewhere (Select, yaw, the map key) and
// the repair cannot help; its note names the actual conflict.
func arrowsWouldFix(g shipPreset, mapKey string) gamecontrol.TargetKeys {
	arrow := map[string]bool{}
	for _, ua := range uiArrows {
		arrow[ua.arrow] = true
	}
	hypothetical := map[string]legacyControl{}
	for name, c := range g.controls {
		for _, slot := range []**legacyBinding{&c.Primary, &c.Secondary, &c.Binding} {
			if *slot != nil && (*slot).Device == "Keyboard" && arrow[(*slot).Key] {
				*slot = nil
			}
		}
		hypothetical[name] = c
	}
	for _, ua := range uiArrows {
		hypothetical[ua.element] = legacyControl{Primary: &legacyBinding{Device: "Keyboard", Key: ua.arrow}}
	}
	g.controls = hypothetical
	return resolveTargetKeys(g, mapKey)
}

// reverseChanges puts back the slots ERIDION changed, where they still
// hold exactly what ERIDION wrote. It returns the new preset, the changes
// reversed ("element/slot") and notes for slots the player changed since.
func reverseChanges(raw []byte, changes []slotChange) ([]byte, map[string]bool, []string, error) {
	reversed := map[string]bool{}
	if len(changes) == 0 {
		return raw, reversed, nil, nil
	}
	elements := map[string]bool{}
	for _, c := range changes {
		elements[c.Element] = true
	}
	spans, err := scanSlots(raw, elements)
	if err != nil {
		return nil, nil, nil, err
	}
	var edits []spanEdit
	var notes []string
	for _, c := range changes {
		for _, span := range spans {
			if span.element != c.Element || span.slot != c.Slot {
				continue
			}
			if span.device == c.AfterDevice && span.key == c.AfterKey && !span.modified {
				edits = append(edits, spanEdit{span.start, span.end, c.BeforeRaw})
				reversed[c.Element+"/"+c.Slot] = true
			} else {
				notes = append(notes, c.Element+" "+c.Slot+" was changed since; it was kept.")
			}
		}
	}
	return applyEdits(raw, edits), reversed, notes, nil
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
	// Migrate: an earlier setup moved the Galaxy Map translation to the
	// arrow keys; the next explicit setup puts it back and uses the arrows
	// for UI navigation instead (17 December).
	Migrate bool   `json:"migrate,omitempty"`
	Message string `json:"message,omitempty"`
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
