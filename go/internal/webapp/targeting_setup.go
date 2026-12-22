package webapp

import (
	"bytes"
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// refreshGameBindingsNow reads the binding files now (after a write).
func (s *Server) refreshGameBindingsNow() gamecontrol.Bindings {
	config := s.gameControls.Settings().Config
	keys, notes, _ := s.bindings.resolve(config, true)
	s.gameControls.SetBindings(keys, notes)
	return keys
}

func translateElements() map[string]bool {
	out := map[string]bool{}
	for _, t := range translateArrows {
		out[t.element] = true
	}
	return out
}

// targetingView describes the setup for the launcher.
func (s *Server) targetingView(message string) TargetingSetupView {
	v := TargetingSetupView{Message: message}
	t := s.targeting
	if t == nil || s.bindings == nil || s.gameControls == nil {
		v.Note = "Spansh auto-targeting needs Elite Dangerous on Windows"
		return v
	}
	custom, builtIn := s.bindings.sources()
	for _, root := range []*os.Root{custom, builtIn} {
		if root != nil {
			defer root.Close()
		}
	}
	v.Supported = custom != nil && t.running != nil
	if !v.Supported {
		v.Note = "The game's binding folder was not found on this PC"
		return v
	}
	v.Preset = generalPresetName(custom)
	keys := s.refreshGameBindingsNow().Target
	v.Ready, v.Note = keys.Ready, keys.Note
	t.mu.Lock()
	camera := translateElements()
	for _, p := range t.load().Presets {
		if p.Preset == v.Preset {
			v.SetUp, v.Derived = true, p.DerivedFrom != ""
			for _, c := range p.Changes {
				v.Migrate = v.Migrate || camera[c.Element]
			}
		}
		v.Changes += len(p.Changes)
		if p.File != "" {
			v.Restore = true
		}
	}
	t.mu.Unlock()
	if !s.gameControls.Settings().Config.Enabled && v.Ready {
		v.Note = "Allow deliberate game input on this PC to use it"
	}
	return v
}

// setupTargeting is the owner's "Set up Spansh auto-targeting".
// expect, when set, is the digest of the preview the owner confirmed: other
// changes than those shown are never written.
func (s *Server) setupTargeting(expect ...string) (TargetingSetupView, error) {
	t := s.targeting
	if t == nil || s.bindings == nil || s.gameControls == nil {
		return s.targetingView(""), errors.New("Spansh auto-targeting needs Elite Dangerous on Windows")
	}
	t.op.Lock()
	defer t.op.Unlock()
	if err := t.gameClosed(); err != nil {
		return s.targetingView(""), err
	}
	message, err := s.setupTargetingLocked(strings.Join(expect, ""))
	if err != nil {
		diaglog.Info("targeting.setup", "Spansh auto-targeting setup refused", "reason", err.Error())
		return s.targetingView(""), err
	}
	keys := s.refreshGameBindingsNow().Target
	if !keys.Ready {
		return s.targetingView(""), errors.New("The bindings were written, but ERIDION could not confirm them: " + keys.Note)
	}
	return s.targetingView(message), nil
}

// targetingPlan is everything one setup would write, computed without
// writing (22 December: the preview shows it and the setup applies it).
type targetingPlan struct {
	compatible         bool // nothing to change
	general            shipPreset
	generalName        string
	name               string // the preset file to write
	derived, presetNow string
	newRaw             []byte
	startFile          string
	startBefore        []byte
	startAfter         []byte
	changes            []slotChange
	legacy             []slotChange
	reversed           map[string]bool
	kept               []string
}

// digest identifies exactly these writes.
func (p *targetingPlan) digest() string {
	return digestHex(bytes.Join([][]byte{[]byte(p.name), p.general.raw, p.newRaw, p.startAfter}, []byte{0}))
}

// errBindingsUnread: the game's bindings could not be read at all, so
// nothing is known about conflicts.
type errBindingsUnread struct{ error }

func (s *Server) planTargetingSetup(custom, builtIn *os.Root) (*targetingPlan, error) {
	t := s.targeting
	startFile, lines, gi, _ := selectedPresets(custom)
	if gi < 0 || !validLegacyPreset(strings.TrimSpace(lines[gi])) {
		return nil, errBindingsUnread{errors.New("The game's selected key presets were not found. Start the game once, then set up again")}
	}
	generalName := strings.TrimSpace(lines[gi])
	g := readNamedPreset(custom, builtIn, generalName)
	if g.controls == nil || g.raw == nil {
		return nil, errBindingsUnread{errors.New(g.Note)}
	}
	mapKey := s.gameControls.Bindings().Map
	// 17 December: camera translations an earlier setup moved to the arrows
	// in this preset file (the record says which, and what they were).
	legacy := t.cameraChanges(g.File + ".binds")
	// 13 December (second round): compatible bindings need nothing; the
	// files are not touched and no record is written. An earlier camera
	// repair is undone only here, when the owner asks for the setup.
	current := resolveTargetKeys(g, mapKey)
	if current.Ready && len(legacy) == 0 {
		return &targetingPlan{compatible: true, general: g, generalName: generalName}, nil
	}
	base, reversed, kept, err := reverseChanges(g.raw, legacy)
	if err != nil {
		return nil, err
	}
	baseValue, err := parseLegacyBindings(base)
	if err != nil {
		return nil, errors.New("The preset is not valid; nothing was written")
	}
	baseControls, _ := baseValue.(map[string]any)["bindings"].(map[string]legacyControl)
	hypothetical := g
	hypothetical.controls = baseControls
	if would := arrowsWouldFix(hypothetical, mapKey); !would.Ready {
		return nil, errors.New("Your bindings are not compatible, and the arrow keys for UI navigation would not fix it: " + would.Note + ". Change it in the game, then check again")
	}
	edits, changes, err := planTargeting(base, baseControls, mapKey)
	if err != nil {
		return nil, err
	}
	if len(edits) == 0 && len(reversed) == 0 {
		return nil, errors.New("Your bindings are not compatible, and the arrow keys for UI navigation would not fix it: " + current.Note + ". Change it in the game, then check again")
	}
	elements := uiArrowElements()
	for element := range translateElements() {
		elements[element] = true
	}
	newRaw := applyEdits(base, edits)
	name, derived, presetNow := g.File+".binds", "", generalName
	if !g.inCustom {
		// A built-in preset is never written: a dedicated custom preset.
		if newRaw, err = renamePreset(newRaw, derivedPresetName); err != nil {
			return nil, err
		}
		name = derivedPresetName + "." + strconv.Itoa(g.major) + "." + strconv.Itoa(g.minor) + ".binds"
		derived, presetNow = g.Name, derivedPresetName
		for _, root := range []*os.Root{custom, builtIn} {
			for _, entry := range bindingEntries(root, ".") {
				if n := entry.Name(); n == name || strings.HasPrefix(n, derivedPresetName+".") && strings.HasSuffix(n, ".binds") {
					return nil, errors.New("A preset named " + derivedPresetName + " already exists in the game's folders; ERIDION does not overwrite it. Restore or remove it first")
				}
			}
		}
	} else {
		for _, entry := range bindingEntries(builtIn, ".") {
			if entry.Name() == name {
				return nil, errors.New("The preset file has the name of a built-in preset; ERIDION does not write it")
			}
		}
	}
	if err = unchangedExcept(g.raw, newRaw, elements); err != nil {
		return nil, err
	}
	after := g
	value, err := parseLegacyBindings(newRaw)
	if err != nil {
		return nil, errors.New("The changed preset is not valid; nothing was written")
	}
	after.controls, _ = value.(map[string]any)["bindings"].(map[string]legacyControl)
	if keys := resolveTargetKeys(after, mapKey); !keys.Ready {
		return nil, errors.New("The arrow keys for UI navigation would not be enough: " + keys.Note + ". Nothing was written")
	}
	var startBefore, startAfter []byte
	if derived != "" {
		if startBefore, err = readLegacyPreset(custom, startFile, 1024); err != nil {
			return nil, errors.New("The game's preset selection could not be read")
		}
		eol := "\n"
		if bytes.Contains(startBefore, []byte("\r\n")) {
			eol = "\r\n"
		}
		changed := append([]string(nil), lines...)
		changed[gi] = derivedPresetName
		startAfter = []byte(strings.Join(changed, eol) + eol)
		if bytes.HasPrefix(startBefore, []byte("\ufeff")) {
			startAfter = append([]byte("\ufeff"), startAfter...)
		}
	}
	return &targetingPlan{general: g, generalName: generalName, name: name, derived: derived, presetNow: presetNow, newRaw: newRaw, startFile: startFile, startBefore: startBefore, startAfter: startAfter, changes: changes, legacy: legacy, reversed: reversed, kept: kept}, nil
}

// TargetingPreview is the exact change a setup would make now.
type TargetingPreview struct {
	// State: compatible, changes, conflict (Note names it), unread (the
	// bindings could not be read) or unavailable (not on this platform).
	State  string `json:"state"`
	Note   string `json:"note,omitempty"`
	Preset string `json:"preset,omitempty"`
	// Copy names the custom preset created from a built-in one.
	Copy    string                   `json:"copy,omitempty"`
	Changes []TargetingPreviewChange `json:"changes"`
	// Digest is passed back when the owner applies exactly this preview.
	Digest string `json:"digest,omitempty"`
	// Running: the game runs, so nothing can be written until it is closed.
	Running bool `json:"running"`
}

type TargetingPreviewChange struct {
	Control string `json:"control"`
	Slot    string `json:"slot"`
	Before  string `json:"before"` // "" for an empty slot
	After   string `json:"after"`
}

// previewTargeting plans the setup and writes nothing.
func (s *Server) previewTargeting() TargetingPreview {
	v := TargetingPreview{State: "unavailable", Changes: []TargetingPreviewChange{}}
	t := s.targeting
	if t == nil || s.bindings == nil || s.gameControls == nil || t.running == nil {
		v.Note = "Spansh auto-targeting needs Elite Dangerous on Windows"
		return v
	}
	t.op.Lock()
	defer t.op.Unlock()
	custom, builtIn := s.bindings.sources()
	if builtIn != nil {
		defer builtIn.Close()
	}
	if custom == nil {
		v.State, v.Note = "unread", "The game's binding folder was not found on this PC"
		return v
	}
	defer custom.Close()
	s.refreshGameBindingsNow()
	plan, err := s.planTargetingSetup(custom, builtIn)
	if err != nil {
		v.State, v.Note = "conflict", err.Error()
		var unread errBindingsUnread
		if errors.As(err, &unread) {
			v.State = "unread"
		}
		return v
	}
	v.Preset = plan.generalName
	if plan.compatible {
		v.State = "compatible"
		return v
	}
	v.State, v.Digest = "changes", plan.digest()
	if plan.derived != "" {
		v.Copy = plan.presetNow
	}
	for _, c := range plan.legacy {
		if plan.reversed[c.Element+"/"+c.Slot] {
			v.Changes = append(v.Changes, TargetingPreviewChange{controlLabel(c.Element), c.Slot, slotLabel(c.AfterDevice, c.AfterKey), slotLabel(c.BeforeDevice, c.BeforeKey)})
		}
	}
	for _, c := range plan.changes {
		v.Changes = append(v.Changes, TargetingPreviewChange{controlLabel(c.Element), c.Slot, slotLabel(c.BeforeDevice, c.BeforeKey), slotLabel(c.AfterDevice, c.AfterKey)})
	}
	v.Running = t.gameClosed() != nil
	return v
}

// slotLabel names one binding; "" is an empty slot.
func slotLabel(device, key string) string {
	switch {
	case key == "" || device == "{NoDevice}" || device == "":
		return ""
	case device == "Keyboard":
		return humanKey(key)
	}
	return key + " (" + device + ")"
}

func (s *Server) setupTargetingLocked(expect string) (string, error) {
	t := s.targeting
	custom, builtIn := s.bindings.sources()
	if builtIn != nil {
		defer builtIn.Close()
	}
	if custom == nil {
		return "", errors.New("The game's binding folder was not found on this PC")
	}
	defer custom.Close()
	plan, err := s.planTargetingSetup(custom, builtIn)
	if err != nil {
		return "", err
	}
	if plan.compatible {
		diaglog.Info("targeting.setup", "Spansh auto-targeting: bindings already compatible")
		return "Your bindings are already compatible. No changes are necessary.", nil
	}
	if expect != "" && plan.digest() != expect {
		return "", errors.New("Your bindings changed since the preview. Check them again; nothing was written")
	}
	stamp := t.now().UTC().Format("20060102T150405Z")
	g, generalName, name, derived, presetNow := plan.general, plan.generalName, plan.name, plan.derived, plan.presetNow
	newRaw, startFile, startBefore, startAfter := plan.newRaw, plan.startFile, plan.startBefore, plan.startAfter
	changes, reversed, kept := plan.changes, plan.reversed, plan.kept
	// Recoverable backups first, in ERIDION's private folder.
	if g.inCustom {
		if err = privatefs.Write(t.dir, targetingBackupFile+stamp+"-"+name, g.raw); err != nil {
			return "", errors.New("The backup could not be written; nothing was changed")
		}
	}
	if derived != "" {
		if err = privatefs.Write(t.dir, targetingBackupFile+stamp+"-"+startFile, startBefore); err != nil {
			return "", errors.New("The backup could not be written; nothing was changed")
		}
	}
	if err = replaceGameFile(custom, name, newRaw); err != nil {
		return "", errors.New("The preset could not be written; the game's files are unchanged")
	}
	if derived != "" {
		if err = replaceGameFile(custom, startFile, startAfter); err != nil {
			_ = custom.Remove(name)
			return "", errors.New("The preset selection could not be written; the game's files are unchanged")
		}
	}
	if err = t.upsert(targetingPreset{Preset: presetNow, File: name, DerivedFrom: derived, StartFile: startFileIf(derived, startFile), StartBefore: string(startBefore), Written: digestHex(newRaw), Changes: changes, At: stamp}, reversed); err != nil {
		return "", errors.New("The bindings were changed, but the setup record could not be saved")
	}
	diaglog.Info("targeting.setup", "Spansh auto-targeting set up", "derivedPreset", derived != "", "slots", len(changes), "cameraRestored", len(reversed), "cameraKept", len(kept))
	message := "Set up. UI navigation (up, down, left, right) is on the arrow keys in " + generalName + "."
	if derived != "" {
		message = "Set up. The game's General controls now use the preset " + derivedPresetName + ", a copy of " + derived + " with UI navigation on the arrow keys."
	}
	if len(reversed) > 0 {
		message += " The Galaxy Map translation keys an earlier ERIDION setup had moved are back on your previous keys."
	}
	if len(kept) > 0 {
		message += " " + strings.Join(kept, " ")
	}
	return message + " The game loads it when it starts.", nil
}

// cameraChanges lists the Galaxy Map translation slots an earlier setup
// changed in this preset file.
func (t *targetingSetup) cameraChanges(file string) []slotChange {
	t.mu.Lock()
	defer t.mu.Unlock()
	camera := translateElements()
	var out []slotChange
	for _, p := range t.load().Presets {
		if p.File != file {
			continue
		}
		for _, c := range p.Changes {
			if camera[c.Element] {
				out = append(out, c)
			}
		}
	}
	return out
}

func startFileIf(derived, file string) string {
	if derived == "" {
		return ""
	}
	return file
}

// upsert stores a preset's setup. A slot ERIDION changed before keeps its
// original value, so restore always returns to the player's own binding;
// changes undone in this setup (dropped, "element/slot") leave the record.
func (t *targetingSetup) upsert(p targetingPreset, dropped map[string]bool) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	r := t.load()
	if p.File == "" {
		// Already compatible: an existing record for this preset (with
		// what restore needs) stays as it is.
		for _, old := range r.Presets {
			if old.Preset == p.Preset {
				return nil
			}
		}
	}
	var kept []targetingPreset
	for _, old := range r.Presets {
		if old.Preset != p.Preset {
			kept = append(kept, old)
			continue
		}
		if old.File != "" && old.File == p.File {
			if p.DerivedFrom == "" {
				p.DerivedFrom, p.StartFile, p.StartBefore = old.DerivedFrom, old.StartFile, old.StartBefore
			}
			for _, c := range old.Changes {
				if dropped[c.Element+"/"+c.Slot] {
					continue
				}
				replaced := false
				for i := range p.Changes {
					if p.Changes[i].Element == c.Element && p.Changes[i].Slot == c.Slot {
						p.Changes[i].BeforeRaw, p.Changes[i].BeforeDevice, p.Changes[i].BeforeKey = c.BeforeRaw, c.BeforeDevice, c.BeforeKey
						replaced = true
					}
				}
				if !replaced {
					p.Changes = append(p.Changes, c)
				}
			}
		} else if old.File != "" {
			kept = append(kept, old)
		}
	}
	return t.save(targetingRecord{Presets: append(kept, p)})
}

// restoreTargeting is the owner's "Restore my bindings": it reverses
// ERIDION's slot changes where the slot still holds what ERIDION wrote,
// puts a derived preset's selection back and removes the derived preset
// only when it is unchanged.
func (s *Server) restoreTargeting() (TargetingSetupView, error) {
	t := s.targeting
	if t == nil || s.bindings == nil || s.gameControls == nil {
		return s.targetingView(""), errors.New("Spansh auto-targeting needs Elite Dangerous on Windows")
	}
	t.op.Lock()
	defer t.op.Unlock()
	if err := t.gameClosed(); err != nil {
		return s.targetingView(""), err
	}
	message, err := s.restoreTargetingLocked()
	s.refreshGameBindingsNow()
	if err != nil {
		return s.targetingView(""), err
	}
	return s.targetingView(message), nil
}

func (s *Server) restoreTargetingLocked() (string, error) {
	t := s.targeting
	t.mu.Lock()
	record := t.load()
	t.mu.Unlock()
	if len(record.Presets) == 0 {
		return "Nothing to restore.", nil
	}
	custom, builtIn := s.bindings.sources()
	if builtIn != nil {
		builtIn.Close() // restore never reads a built-in preset
	}
	if custom == nil {
		return "", errors.New("The game's binding folder was not found on this PC")
	}
	defer custom.Close()
	stamp := t.now().UTC().Format("20060102T150405Z")
	var notes []string
	restored := 0
	for _, p := range record.Presets {
		if p.File == "" {
			continue // nothing was written for this preset
		}
		if p.DerivedFrom != "" {
			// 13 December (second round): a derived preset the player changed
			// since (the game saved it) keeps those changes in effect: only
			// ERIDION's own slots are reversed inside it and it stays
			// selected. An unchanged copy is unselected and removed, unless
			// another control context still uses it.
			current, readErr := custom.ReadFile(p.File)
			if readErr == nil && digestHex(current) != p.Written {
				p.Preset = derivedPresetName
				notes = append(notes, "You changed the "+derivedPresetName+" preset after the setup; it stays selected with your changes, and only ERIDION's changes in it were reversed.")
			} else {
				startFile, lines, gi, _ := selectedPresets(custom)
				if gi >= 0 && strings.TrimSpace(lines[gi]) == derivedPresetName {
					raw, err := readLegacyPreset(custom, startFile, 1024)
					if err != nil {
						return "", errors.New("The game's preset selection could not be read; nothing was changed")
					}
					eol := "\n"
					if bytes.Contains(raw, []byte("\r\n")) {
						eol = "\r\n"
					}
					changed := append([]string(nil), lines...)
					changed[gi] = p.DerivedFrom
					next := []byte(strings.Join(changed, eol) + eol)
					if bytes.HasPrefix(raw, []byte("\ufeff")) {
						next = append([]byte("\ufeff"), next...)
					}
					if err := privatefs.Write(t.dir, targetingBackupFile+stamp+"-"+startFile, raw); err != nil {
						return "", errors.New("The backup could not be written; nothing was changed")
					}
					if err := replaceGameFile(custom, startFile, next); err != nil {
						return "", errors.New("The preset selection could not be written")
					}
					restored++
					lines = changed
				} else {
					notes = append(notes, "The game's General preset was changed since; the selection was kept.")
				}
				stillUsed := false
				for _, line := range lines {
					if strings.TrimSpace(line) == derivedPresetName {
						stillUsed = true
					}
				}
				switch {
				case readErr != nil:
				case stillUsed:
					notes = append(notes, "The "+derivedPresetName+" preset is still selected for other controls; it was kept.")
				default:
					if err := custom.Remove(p.File); err != nil {
						notes = append(notes, "The "+derivedPresetName+" preset could not be removed.")
					}
				}
				continue
			}
		}
		g := findPreset(custom, nil, p.Preset, "")
		if g.raw == nil {
			notes = append(notes, "The preset "+p.Preset+" is no longer there; nothing to restore in it.")
			continue
		}
		elements := map[string]bool{}
		for _, c := range p.Changes {
			elements[c.Element] = true
		}
		spans, err := scanSlots(g.raw, elements)
		if err != nil {
			return "", err
		}
		var edits []spanEdit
		for _, c := range p.Changes {
			for _, span := range spans {
				if span.element != c.Element || span.slot != c.Slot {
					continue
				}
				if span.device == c.AfterDevice && span.key == c.AfterKey && !span.modified {
					edits = append(edits, spanEdit{span.start, span.end, c.BeforeRaw})
				} else {
					notes = append(notes, c.Element+" "+c.Slot+" was changed since; it was kept.")
				}
			}
		}
		if len(edits) == 0 {
			continue
		}
		raw := applyEdits(g.raw, edits)
		if err = unchangedExcept(g.raw, raw, elements); err != nil {
			return "", err
		}
		name := g.File + ".binds"
		if err = privatefs.Write(t.dir, targetingBackupFile+stamp+"-"+name, g.raw); err != nil {
			return "", errors.New("The backup could not be written; nothing was changed")
		}
		if err = replaceGameFile(custom, name, raw); err != nil {
			return "", errors.New("The preset could not be written")
		}
		restored++
	}
	t.mu.Lock()
	err := t.save(targetingRecord{})
	t.mu.Unlock()
	if err != nil {
		return "", errors.New("The bindings were restored, but the setup record could not be cleared")
	}
	diaglog.Info("targeting.setup", "Spansh auto-targeting bindings restored", "files", restored, "kept", len(notes))
	message := "Restored your bindings. Auto-targeting needs the setup again."
	if restored == 0 {
		message = "Nothing needed restoring. Auto-targeting needs the setup again."
	}
	if len(notes) > 0 {
		message += " " + strings.Join(notes, " ")
	}
	return message, nil
}
