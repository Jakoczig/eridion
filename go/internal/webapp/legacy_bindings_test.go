package webapp

import "testing"

func TestLegacyBindingsKeepsNamedControlsAndModifier(t *testing.T) {
	result, err := parseLegacyBindings([]byte(`<Root PresetName="Fixture">
<Fire><Primary Device="Keyboard" Key="Key_Space"><Modifier Device="Keyboard" Key="Key_LeftShift"/></Primary><Secondary Device="{NoDevice}" Key=""/></Fire>
<Steer><Binding Device="Stick" Key="Joy_XAxis"/></Steer></Root>`))
	if err != nil {
		t.Fatal(err)
	}
	data := result.(map[string]any)
	bindings := data["bindings"].(map[string]legacyControl)
	if data["presetName"] != "Fixture" || bindings["Fire"].Primary.Display != "Space" ||
		bindings["Fire"].Modifier.Key != "Key_LeftShift" || bindings["Fire"].Secondary != nil || bindings["Steer"].Binding.Key != "Joy_XAxis" {
		t.Fatalf("unexpected control data: %+v", data)
	}
	for _, preset := range []string{"", "..", "child/subdir", "C:device"} {
		if validLegacyPreset(preset) {
			t.Errorf("invalid preset accepted: %q", preset)
		}
	}
}
