package webapp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyBuiltInBindingsAndCustomOverride(t *testing.T) {
	install, custom := t.TempDir(), t.TempDir()
	defaults := filepath.Join(install, "Products", "elite-dangerous-odyssey-64", "ControlSchemes")
	if err := os.MkdirAll(defaults, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(dir, name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(defaults, "Keyboard.binds", `<Root PresetName="Keyboard"><Boost><Primary Device="Keyboard" Key="Key_B"/></Boost></Root>`)
	write(defaults, "DualShock.binds", `<Root PresetName="Hardware"/>`)
	write(defaults, "Custom.binds", `<Root PresetName="Factory"/>`)
	write(custom, "Custom.binds", `<Root PresetName="Custom"/>`)
	write(custom, "StartPreset.start", "Keyboard\nCustom\n")
	c, err := os.OpenRoot(custom)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	b := legacyBuiltInBindings([]string{install})
	if b == nil {
		t.Fatal("installation not discovered")
	}
	defer b.Close()
	v, err := projectLegacyBindings("getKeybindFiles", nil, c, b)
	if err != nil {
		t.Fatal(err)
	}
	files := v.(map[string]any)["files"].([]map[string]any)
	if len(files) != 2 || files[0]["name"] != "Custom" || files[1]["name"] != "Keyboard" || files[1]["isDefault"] != true || files[1]["active"] != true {
		t.Fatalf("files: %+v", files)
	}
	for _, preset := range []string{"Custom", "Keyboard"} {
		raw, _ := json.Marshal(map[string]string{"preset": preset})
		v, err := projectLegacyBindings("getKeybinds", raw, c, b)
		if err != nil || v.(map[string]any)["presetName"] != preset {
			t.Fatalf("preset: %+v %v", v, err)
		}
	}
	if _, err := projectLegacyBindings("getKeybinds", json.RawMessage(`{"preset":"../other"}`), c, b); err == nil {
		t.Fatal("invalid preset accepted")
	}
}
