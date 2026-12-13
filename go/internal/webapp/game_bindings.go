package webapp

import (
	"bytes"
	"encoding/xml"
	"os"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
)

// Automatic key bindings (G4I, 11 December). ERIDION reads, never writes,
// the game's own binding files:
//
//   - Options\Bindings\StartPreset.4.start names the presets in use. Players
//     document four lines: general, ship, SRV and on foot. The older
//     StartPreset.start names one preset for everything.
//   - A preset "Custom" is stored as Custom.<major>.<minor>.binds, with the
//     same name and version as attributes inside the file. The game keeps
//     older versions beside the current one, so the highest version counts.
//   - Built-in presets are in the installation's ControlSchemes folder.
//
// Every key ERIDION sends is a ship control, so only the ship line matters.
// When the selected preset cannot be found or read, nothing is resolved:
// another preset is never used in its place.

// bindingSources opens the custom and built-in binding folders. Either may
// be nil. The caller closes them.
type bindingSources func() (custom, builtIn *os.Root)

func installedBindingSources() (custom, builtIn *os.Root) {
	if runtime.GOOS != "windows" || os.Getenv("ERIDION_VISUAL_G4A") == "1" {
		return nil, nil
	}
	return openCustomBindings(), legacyBuiltInBindings(legacyGameInstallations())
}

// gameActions lists the supported actions with their config field and the
// game's binding element.
var gameActions = []struct{ action, label, field, element string }{
	{gamecontrol.Lights, "Ship lights", "lightsKey", "ShipSpotLightToggle"},
	{gamecontrol.NightVision, "Night vision", "nightVisionKey", "NightVisionToggle"},
	{gamecontrol.Gear, "Landing gear", "gearKey", "LandingGearToggle"},
	{gamecontrol.CargoScoop, "Cargo scoop", "cargoScoopKey", "ToggleCargoScoop"},
	{gamecontrol.Hardpoints, "Hardpoints", "hardpointsKey", "DeployHardpointToggle"},
	{gamecontrol.Route, "Galaxy Map", "mapKey", "GalaxyMapOpen"},
}

func configKey(c *gamecontrol.Config, action string) *string {
	switch action {
	case gamecontrol.Lights:
		return &c.LightsKey
	case gamecontrol.NightVision:
		return &c.NightVisionKey
	case gamecontrol.Gear:
		return &c.GearKey
	case gamecontrol.CargoScoop:
		return &c.CargoScoopKey
	case gamecontrol.Hardpoints:
		return &c.HardpointsKey
	}
	return &c.MapKey
}

func boundKey(b *gamecontrol.Bindings, action string) *string {
	switch action {
	case gamecontrol.Lights:
		return &b.Lights
	case gamecontrol.NightVision:
		return &b.NightVision
	case gamecontrol.Gear:
		return &b.Gear
	case gamecontrol.CargoScoop:
		return &b.CargoScoop
	case gamecontrol.Hardpoints:
		return &b.Hardpoints
	}
	return &b.Map
}

// shipPreset is the preset the game uses for ship controls.
type shipPreset struct {
	Name     string // the game's name, e.g. "Custom"
	File     string // without ".binds"
	Note     string // why it could not be used, for the player
	absent   bool   // there are no binding folders to follow
	controls map[string]legacyControl
	layout   string
	// raw is the file as read; inCustom: it is in the player's folder (a
	// built-in preset is never written). 13 December, targeting setup.
	raw          []byte
	inCustom     bool
	major, minor int
}

var startPresetFile = regexp.MustCompile(`^StartPreset(?:\.([0-9]{1,3}))?\.start$`)

// selectedShipPreset reads the newest selection file.
func selectedShipPreset(custom *os.Root) string {
	best, version := "", -1
	for _, entry := range bindingEntries(custom, ".") {
		m := startPresetFile.FindStringSubmatch(entry.Name())
		if m == nil || !entry.Type().IsRegular() {
			continue
		}
		n, _ := strconv.Atoi(m[1]) // the unversioned file is 0
		if n > version {
			best, version = entry.Name(), n
		}
	}
	if best == "" {
		return ""
	}
	raw, err := readLegacyPreset(custom, best, 1024)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(strings.TrimPrefix(string(raw), "\ufeff")), "\r\n", "\n"), "\n")
	line := lines[0]
	if version > 0 && len(lines) >= 4 {
		line = lines[1]
	}
	if line = strings.TrimSpace(line); !validLegacyPreset(line) {
		return ""
	}
	return line
}

type presetHeader struct {
	XMLName xml.Name `xml:"Root"`
	Name    string   `xml:"PresetName,attr"`
	Major   int      `xml:"MajorVersion,attr"`
	Minor   int      `xml:"MinorVersion,attr"`
	Layout  string   `xml:"KeyboardLayout"`
}

func readShipPreset(custom, builtIn *os.Root, explicit string) shipPreset {
	if explicit != "" {
		return findPreset(custom, builtIn, explicit, explicit)
	}
	name := selectedShipPreset(custom)
	if name == "" {
		return shipPreset{Note: "The game's selected preset was not found"}
	}
	return findPreset(custom, builtIn, name, "")
}

// readNamedPreset reads the preset the game selected by name (the General
// line of StartPreset, 13 December).
func readNamedPreset(custom, builtIn *os.Root, name string) shipPreset {
	if name == "" {
		return shipPreset{Note: "The game's selected preset was not found"}
	}
	return findPreset(custom, builtIn, name, "")
}

// findPreset: with explicit, the file name; otherwise the newest version
// of the named preset.
func findPreset(custom, builtIn *os.Root, name, explicit string) shipPreset {
	p := shipPreset{Name: name}
	type candidate struct {
		file         string
		raw          []byte
		header       presetHeader
		major, minor int
	}
	for i, root := range []*os.Root{custom, builtIn} {
		var found []candidate
		unreadable := false
		for _, entry := range bindingEntries(root, ".") {
			file, isPreset := strings.CutSuffix(entry.Name(), ".binds")
			if !isPreset || !entry.Type().IsRegular() || !validLegacyPreset(file) {
				continue
			}
			// An explicit choice names the file; the game's own selection
			// names the preset, stored under that name with a version.
			if explicit != "" && file != explicit || explicit == "" && file != p.Name && !strings.HasPrefix(file, p.Name+".") {
				continue
			}
			raw, err := readLegacyPreset(root, entry.Name(), 512<<10)
			c := candidate{file: file, raw: raw}
			if err != nil || xml.NewDecoder(bytes.NewReader(raw)).Decode(&c.header) != nil {
				unreadable = true
				continue
			}
			if explicit == "" && c.header.Name != "" && c.header.Name != p.Name {
				continue // "Custom.Old" is another preset, not a version
			}
			found = append(found, c)
		}
		if len(found) == 0 {
			if unreadable {
				p.Note = "The preset " + p.Name + " could not be read"
				return p
			}
			continue
		}
		sort.Slice(found, func(i, j int) bool {
			a, b := found[i].header, found[j].header
			if a.Major != b.Major {
				return a.Major > b.Major
			}
			if a.Minor != b.Minor {
				return a.Minor > b.Minor
			}
			return found[i].file < found[j].file
		})
		value, err := parseLegacyBindings(found[0].raw)
		if err != nil {
			p.Note = "The preset " + p.Name + " could not be read"
			return p
		}
		p.File, p.layout = found[0].file, strings.TrimSpace(found[0].header.Layout)
		p.controls, _ = value.(map[string]any)["bindings"].(map[string]legacyControl)
		p.raw, p.inCustom, p.major, p.minor = found[0].raw, i == 0, found[0].header.Major, found[0].header.Minor
		return p
	}
	p.Note = "The preset " + p.Name + " was not found"
	return p
}

// layoutMoves are the named keys that sit elsewhere on layouts other than
// English (QWERTZ swaps Y and Z, AZERTY moves A, Q, W, Z and M, Hungarian
// moves 0). The game names keys by their character, ERIDION sends physical
// positions, so these are not detected there rather than sent wrongly.
var layoutMoves = map[string]bool{"Key_A": true, "Key_M": true, "Key_Q": true, "Key_W": true, "Key_Y": true, "Key_Z": true, "Key_0": true}

// resolveGameKeys combines manual keys with the preset and explains every
// action that has no usable key.
func resolveGameKeys(config gamecontrol.Config, preset shipPreset) (gamecontrol.Bindings, map[string]string) {
	var keys gamecontrol.Bindings
	notes := map[string]string{}
	english := preset.layout == "" || strings.HasPrefix(strings.ToLower(preset.layout), "en")
	for _, a := range gameActions {
		target := boundKey(&keys, a.action)
		if manual := *configKey(&config, a.action); manual != "" {
			*target = manual
			continue
		}
		if preset.controls == nil {
			// The launcher names the preset itself (PresetNote); these
			// reasons also reach displays and the diagnostic log.
			notes[a.action] = "The game's key preset could not be read. Choose a key in Key Controls."
			continue
		}
		control := preset.controls[a.element]
		key := presetGameKey(control)
		if key != "" && !english && layoutMoves[key] {
			notes[a.action] = strings.TrimPrefix(key, "Key_") + " is in another place on your " + preset.layout + " keyboard. Choose a key in Key Controls."
			continue
		}
		if *target = key; key == "" {
			notes[a.action] = presetBindingNote(control)
		}
	}
	// A key shared by two actions would run both in the game. Landing gear
	// and the Galaxy Map keep theirs over the other actions; actions of equal
	// standing both lose it.
	priority := func(action string) bool { return action == gamecontrol.Gear || action == gamecontrol.Route }
	resolved := keys
	for _, a := range gameActions {
		for _, b := range gameActions {
			key := *boundKey(&resolved, a.action)
			if a.action == b.action || key == "" || key != *boundKey(&resolved, b.action) || priority(a.action) && !priority(b.action) {
				continue
			}
			*boundKey(&keys, a.action) = ""
			notes[a.action] = strings.TrimPrefix(key, "Key_") + " is also used for " + strings.ToLower(b.label) + ". Choose another key in Key Controls."
		}
	}
	return keys, notes
}

// gameBindings caches the resolved keys and notices changed files. Reading
// folder metadata every five seconds at most is enough: the binding is read
// again in full immediately before any key is sent.
type gameBindings struct {
	mu        sync.Mutex
	sources   bindingSources
	checked   time.Time
	signature string
	preset    shipPreset
	// general: the General preset (UI panel and Galaxy Map camera); the
	// targeting setup decides whether the owner set it up.
	general   shipPreset
	targeting *targetingSetup
}

const bindingCheckEvery = 5 * time.Second

func bindingSignature(roots ...*os.Root) string {
	var b strings.Builder
	for _, root := range roots {
		for _, entry := range bindingEntries(root, ".") {
			if !strings.HasSuffix(entry.Name(), ".binds") && !startPresetFile.MatchString(entry.Name()) {
				continue
			}
			if info, err := entry.Info(); err == nil {
				b.WriteString(entry.Name() + "|" + strconv.FormatInt(info.Size(), 10) + "|" + strconv.FormatInt(info.ModTime().UnixNano(), 10) + ";")
			}
		}
		b.WriteString("/")
	}
	return b.String()
}

// resolve returns the keys for config. With fresh, the files are read now.
func (g *gameBindings) resolve(config gamecontrol.Config, fresh bool) (gamecontrol.Bindings, map[string]string, shipPreset) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if now := time.Now(); fresh || now.Sub(g.checked) >= bindingCheckEvery {
		g.checked = now
		custom, builtIn := g.sources()
		if signature := config.Preset + "\x00" + bindingSignature(custom, builtIn); fresh || signature != g.signature {
			g.signature, g.preset = signature, readShipPreset(custom, builtIn, config.Preset)
			g.preset.absent = custom == nil && builtIn == nil
			g.general = readNamedPreset(custom, builtIn, generalPresetName(custom))
		}
		for _, root := range []*os.Root{custom, builtIn} {
			if root != nil {
				root.Close()
			}
		}
	}
	keys, notes := resolveGameKeys(config, g.preset)
	keys.Target = g.targetKeysLocked(keys.Map)
	return keys, notes, g.preset
}

// targetKeysLocked: the targeting keys, Ready only when the owner set up
// the General preset the game uses now and its bindings are compatible.
func (g *gameBindings) targetKeysLocked(mapKey string) gamecontrol.TargetKeys {
	if g.targeting == nil {
		return gamecontrol.TargetKeys{} // no setup on this host
	}
	keys := resolveTargetKeys(g.general, mapKey)
	setUp := g.targeting.setUp(g.general.Name)
	switch {
	case !setUp && keys.Ready:
		keys.Ready, keys.Note = false, "Set up Spansh auto-targeting in the launcher (General › Key Controls)"
	case !setUp:
		keys.Note = "Set up Spansh auto-targeting in the launcher (General › Key Controls). " + keys.Note
	case !keys.Ready:
		keys.Note = "Your game bindings changed since the setup: " + keys.Note + ". Set it up again in the launcher"
	}
	return keys
}
