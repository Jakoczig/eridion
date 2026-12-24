package gamecontrol

import "sort"

// Keys uses the Set-1 physical positions named by Elite's keyboard bindings.
// Restrict input to letters, numbers, function and navigation keys. Chords, modifiers,
// system shortcuts, and arbitrary input sequences are outside both actions.
var keys = map[string]uint16{
	"Key_A": 0x1e, "Key_B": 0x30, "Key_C": 0x2e, "Key_D": 0x20, "Key_E": 0x12, "Key_F": 0x21, "Key_G": 0x22,
	"Key_H": 0x23, "Key_I": 0x17, "Key_J": 0x24, "Key_K": 0x25, "Key_L": 0x26, "Key_M": 0x32, "Key_N": 0x31,
	"Key_O": 0x18, "Key_P": 0x19, "Key_Q": 0x10, "Key_R": 0x13, "Key_S": 0x1f, "Key_T": 0x14, "Key_U": 0x16,
	"Key_V": 0x2f, "Key_W": 0x11, "Key_X": 0x2d, "Key_Y": 0x15, "Key_Z": 0x2c,
	"Key_1": 0x02, "Key_2": 0x03, "Key_3": 0x04, "Key_4": 0x05, "Key_5": 0x06,
	"Key_6": 0x07, "Key_7": 0x08, "Key_8": 0x09, "Key_9": 0x0a, "Key_0": 0x0b,
	"Key_F1": 0x3b, "Key_F2": 0x3c, "Key_F3": 0x3d, "Key_F4": 0x3e, "Key_F5": 0x3f, "Key_F6": 0x40,
	"Key_F7": 0x41, "Key_F8": 0x42, "Key_F9": 0x43, "Key_F10": 0x44, "Key_F11": 0x57, "Key_F12": 0x58,
	// G4I final refinement: the navigation cluster, used by Elite's default
	// bindings (cargo scoop on Home, for example). Arrows stay excluded (UI
	// navigation). Extended keys carry the 0xE0 prefix in the high byte; the
	// Windows driver sends the low byte with the extended-key flag.
	"Key_Insert": 0xe052, "Key_Delete": 0xe053, "Key_Home": 0xe047, "Key_End": 0xe04f,
	"Key_PageUp": 0xe049, "Key_PageDown": 0xe051,
}

// navigationKeys may be used only by the typed route-targeting operation,
// for the UI panel and Galaxy Map camera bindings it resolves from the
// game's General preset (13 December). Ship switches never use them. Names
// as the game writes them in .binds files (community sources: EDRefCard
// bindingsData.py, EDAPGui EDKeys.py/directinput.py; see
// docs/api-reference/game-bindings). Set-1 scan codes; the 0xE0 prefix marks
// extended keys.
var navigationKeys = map[string]uint16{
	"Key_UpArrow": 0xe048, "Key_DownArrow": 0xe050, "Key_LeftArrow": 0xe04b, "Key_RightArrow": 0xe04d,
	"Key_Space": 0x39, "Key_Enter": 0x1c, "Key_Numpad_Enter": 0xe01c, "Key_Backspace": 0x0e,
}

// The fixed key of the targeting sequence, sent as itself: a text editing
// key of the Galaxy Map search field, not a game binding. (Enter was one
// until 16 December.)
const scanDelete = 0xe053

// ExtendedKey reports whether a scan code needs the extended-key flag.
func ExtendedKey(scan uint16) bool { return scan>>8 == 0xe0 }

func ScanCode(key string) uint16 { return keys[key] }

// NavigationScanCode resolves a key for the route-targeting operation's UI
// and camera inputs: any ship key, or a navigation key.
func NavigationScanCode(key string) uint16 {
	if code := keys[key]; code != 0 {
		return code
	}
	return navigationKeys[key]
}

func Keys() []string {
	out := make([]string, 0, len(keys))
	for key := range keys {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}
