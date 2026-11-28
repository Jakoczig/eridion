package webapp

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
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

func legacyKeybinds(name string, raw json.RawMessage) (any, error) {
	empty := map[string]any{"files": []any{}}
	if runtime.GOOS != "windows" || os.Getenv("ERIDION_VISUAL_G4A") == "1" {
		return empty, nil
	}
	local := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(local) {
		return empty, nil
	}
	root, err := os.OpenRoot(filepath.Join(local, "Frontier Developments", "Elite Dangerous", "Options", "Bindings"))
	if err != nil {
		return empty, nil
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return empty, nil
	}
	defer dir.Close()
	entries, _ := dir.ReadDir(128)
	if name == "getKeybinds" {
		var args struct{ Preset string }
		if strictDecode(raw, &args) != nil || !validLegacyPreset(args.Preset) {
			return nil, errors.New("Invalid preset name")
		}
		for _, entry := range entries {
			if entry.Type().IsRegular() && entry.Name() == args.Preset+".binds" {
				content, err := readLegacyPreset(root, entry.Name(), 512<<10)
				if err != nil {
					return nil, errors.New("Binding preset unavailable")
				}
				return parseLegacyBindings(content)
			}
		}
		return nil, errors.New("Binding preset unavailable")
	}
	rawPreset, _ := readLegacyPreset(root, "StartPreset.start", 1024)
	active := strings.TrimSpace(strings.SplitN(string(rawPreset), "\n", 2)[0])
	files := []map[string]any{}
	activeFile := ""
	var newest int64
	for _, entry := range entries {
		n := strings.TrimSuffix(entry.Name(), ".binds")
		if n == entry.Name() || !entry.Type().IsRegular() || !validLegacyPreset(n) {
			continue
		}
		files = append(files, map[string]any{"name": n, "filename": entry.Name()})
		if active != "" && (n == active || strings.HasPrefix(n, active+".")) {
			if info, err := entry.Info(); err == nil && (activeFile == "" || info.ModTime().UnixNano() > newest || (info.ModTime().UnixNano() == newest && n < activeFile)) {
				activeFile, newest = n, info.ModTime().UnixNano()
			}
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i]["name"].(string) < files[j]["name"].(string) })
	for _, f := range files {
		f["active"] = f["name"] == activeFile
	}
	return map[string]any{"activePreset": active, "files": files}, nil
}
