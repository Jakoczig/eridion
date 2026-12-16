package webapp

import (
	"strings"
	"testing"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
)

// G4I item 10: a binding that exists only on a controller is reported
// honestly; ERIDION sends keyboard keys only and installs no virtual driver.
func TestControllerOnlyBindingIsExplainedNotSent(t *testing.T) {
	controller := legacyControl{Primary: &legacyBinding{Device: "054C05C4", Key: "Joy_3"}, Secondary: &legacyBinding{Device: "{NoDevice}"}}
	if key := presetGameKey(controller); key != "" {
		t.Fatalf("controller binding resolved to key %q", key)
	}
	if note := presetBindingNote(controller); !strings.Contains(note, "Bound only to 054C05C4") {
		t.Fatalf("note %q", note)
	}
	modified := legacyControl{Primary: &legacyBinding{Device: "Keyboard", Key: "Key_L", RawModifier: &legacyBinding{Device: "Keyboard", Key: "Key_LeftShift"}}}
	if note := presetBindingNote(modified); !strings.Contains(note, "modifier") {
		t.Fatalf("modifier note %q", note)
	}
	if note := presetBindingNote(legacyControl{Primary: &legacyBinding{Device: "Keyboard", Key: "Key_K"}}); note != "" {
		t.Fatalf("usable binding explained: %q", note)
	}
	// Explicit keys that collide with landing gear stay unresolved.
	keys := resolvedGameBindings(gamecontrol.Config{GearKey: "Key_L", MapKey: "Key_M", LightsKey: "Key_L", NightVisionKey: "Key_N"})
	if keys.Lights != "" || keys.NightVision != "Key_N" || keys.Gear != "Key_L" {
		t.Fatalf("collision handling %+v", keys)
	}
}
