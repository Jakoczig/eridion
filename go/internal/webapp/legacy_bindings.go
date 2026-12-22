package webapp

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

type legacyBinding struct {
	Device      string         `xml:"Device,attr" json:"device"`
	Key         string         `xml:"Key,attr" json:"key"`
	Display     string         `xml:"-" json:"display"`
	RawModifier *legacyBinding `xml:"Modifier" json:"-"`
}

type legacyControl struct {
	XMLName   xml.Name       `json:"-"`
	Primary   *legacyBinding `xml:"Primary" json:"primary"`
	Secondary *legacyBinding `xml:"Secondary" json:"secondary"`
	Binding   *legacyBinding `xml:"Binding" json:"binding"`
	Modifier  *legacyBinding `xml:"-" json:"modifier"`
}

func parseLegacyBindings(raw []byte) (any, error) {
	var result struct {
		XMLName xml.Name        `xml:"Root"`
		Preset  string          `xml:"PresetName,attr"`
		Rows    []legacyControl `xml:",any"`
	}
	if err := xml.NewDecoder(bytes.NewReader(raw)).Decode(&result); err != nil {
		return nil, errors.New("Invalid control preset")
	}
	bindings := map[string]legacyControl{}
	for _, r := range result.Rows {
		if r.Primary != nil {
			r.Modifier = r.Primary.RawModifier
		}
		for _, slot := range []**legacyBinding{&r.Primary, &r.Secondary, &r.Binding, &r.Modifier} {
			b := *slot
			if b == nil || b.Device == "{NoDevice}" || b.Device == "" || b.Key == "" || len(b.Device) > 128 || len(b.Key) > 128 {
				*slot = nil
				continue
			}
			b.Display = strings.TrimPrefix(strings.TrimPrefix(b.Key, "Key_"), "Joy_")
		}
		if r.Primary != nil || r.Secondary != nil || r.Binding != nil {
			bindings[r.XMLName.Local] = r
		}
	}
	return map[string]any{"presetName": result.Preset, "bindings": bindings}, nil
}

func validLegacyPreset(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= 100 && !strings.ContainsAny(name, "/\\:\x00")
}

func readLegacyPreset(root *os.Root, name string, limit int64) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, e := f.Stat(); e != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("Invalid preset file")
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(raw)) > limit {
		return nil, errors.New("Preset exceeds limit")
	}
	return raw, err
}

var legacyHardwarePreset = regexp.MustCompile(`^(Saitek|ThrustMaster|TFlight|T16000M|Logitech|BlackWidow|PS3Controller|AdvancedPS3|DualShock|Oculus)`)

func bindingEntries(root *os.Root, name string) []os.DirEntry {
	if root == nil {
		return nil
	}
	dir, err := root.Open(name)
	if err != nil {
		return nil
	}
	defer dir.Close()
	entries, _ := dir.ReadDir(128)
	return entries
}

func legacyBuiltInBindings(installations []string) *os.Root {
	for _, path := range installations {
		if !filepath.IsAbs(path) {
			continue
		}
		root, err := os.OpenRoot(path)
		if err != nil {
			continue
		}
		products := bindingEntries(root, "Products")
		sort.Slice(products, func(i, j int) bool { return products[i].Name() > products[j].Name() })
		for _, product := range products {
			if !product.IsDir() {
				continue
			}
			schemes, err := root.OpenRoot(filepath.Join("Products", product.Name(), "ControlSchemes"))
			if err != nil {
				continue
			}
			for _, entry := range bindingEntries(schemes, ".") {
				if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".binds") {
					root.Close()
					return schemes
				}
			}
			schemes.Close()
		}
		root.Close()
	}
	return nil
}

// openCustomBindings opens the folder where the game keeps the player's own
// presets and its selection of the active one.
func openCustomBindings() *os.Root {
	local := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(local) {
		return nil
	}
	custom, _ := os.OpenRoot(filepath.Join(local, "Frontier Developments", "Elite Dangerous", "Options", "Bindings"))
	return custom
}

func legacyKeybinds(name string, raw json.RawMessage) (any, error) {
	if runtime.GOOS != "windows" || os.Getenv("ERIDION_VISUAL_G4A") == "1" {
		return map[string]any{"files": []any{}}, nil
	}
	custom := openCustomBindings()
	if custom != nil {
		defer custom.Close()
	}
	builtIn := legacyBuiltInBindings(legacyGameInstallations())
	if builtIn != nil {
		defer builtIn.Close()
	}
	return projectLegacyBindings(name, raw, custom, builtIn)
}

func projectLegacyBindings(name string, raw json.RawMessage, custom, builtIn *os.Root) (any, error) {
	sources := []*os.Root{custom, builtIn}
	if name == "getKeybinds" {
		var args struct{ Preset string }
		if strictDecode(raw, &args) != nil || !validLegacyPreset(args.Preset) {
			return nil, errors.New("Invalid preset name")
		}
		for _, root := range sources {
			for _, entry := range bindingEntries(root, ".") {
				if entry.Type().IsRegular() && entry.Name() == args.Preset+".binds" {
					content, err := readLegacyPreset(root, entry.Name(), 512<<10)
					if err != nil {
						return nil, errors.New("Binding preset unavailable")
					}
					return parseLegacyBindings(content)
				}
			}
		}
		return nil, errors.New("Binding preset unavailable")
	}
	active := selectedShipPreset(custom)
	files := []map[string]any{}
	activeFile := ""
	var newest int64
	seen := map[string]bool{}
	for i, root := range sources {
		for _, entry := range bindingEntries(root, ".") {
			n := strings.TrimSuffix(entry.Name(), ".binds")
			defaultPreset := i == 1
			if n == entry.Name() || !entry.Type().IsRegular() || !validLegacyPreset(n) || seen[n] ||
				(defaultPreset && legacyHardwarePreset.MatchString(n) && n != active) {
				continue
			}
			seen[n] = true
			file := map[string]any{"name": n, "filename": entry.Name()}
			if defaultPreset {
				file["isDefault"] = true
			}
			files = append(files, file)
			if active != "" && (n == active || strings.HasPrefix(n, active+".")) {
				if info, err := entry.Info(); err == nil && (n == active || (activeFile != active && (activeFile == "" || info.ModTime().UnixNano() > newest || (info.ModTime().UnixNano() == newest && n < activeFile)))) {
					activeFile, newest = n, info.ModTime().UnixNano()
				}
			}
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i]["name"].(string) < files[j]["name"].(string) })
	for _, f := range files {
		f["active"] = f["name"] == activeFile
	}
	return map[string]any{"activePreset": active, "files": files}, nil
}
