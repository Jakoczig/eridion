//go:build windows && amd64

package desktop

import (
	"errors"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
	"golang.org/x/sys/windows"
)

var (
	gameUser32              = windows.NewLazySystemDLL("user32.dll")
	gameForegroundWindow    = gameUser32.NewProc("GetForegroundWindow")
	gameWindowThreadProcess = gameUser32.NewProc("GetWindowThreadProcessId")
	gameAsyncKeyState       = gameUser32.NewProc("GetAsyncKeyState")
	gameKeyboardLayout      = gameUser32.NewProc("GetKeyboardLayout")
	gameMapVirtualKey       = gameUser32.NewProc("MapVirtualKeyExW")
	gameSendInput           = gameUser32.NewProc("SendInput")
)

type eliteGameInput struct{ installations []string }

// GameInput recognizes only the known Elite Dangerous executable in a discovered
// installation. It never searches for a window by user-controlled title.
func GameInput(installations []string) gamecontrol.Input {
	var roots []string
	for _, root := range installations {
		if !filepath.IsAbs(root) || strings.HasPrefix(root, `\\`) {
			continue
		}
		for _, product := range []string{"elite-dangerous-odyssey-64", "elite-dangerous-64"} {
			// Resolve junctions in the same way as the process executable path.
			path, err := filepath.EvalSymlinks(filepath.Join(root, "Products", product, "EliteDangerous64.exe"))
			if err == nil {
				roots = append(roots, path)
			}
		}
	}
	if len(roots) == 0 {
		return nil
	}
	return &eliteGameInput{installations: roots}
}

func (input *eliteGameInput) Foreground() gamecontrol.Window {
	hwnd, _, _ := gameForegroundWindow.Call()
	if hwnd == 0 {
		return gamecontrol.Window{}
	}
	var pid uint32
	gameWindowThreadProcess.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return gamecontrol.Window{}
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return gamecontrol.Window{}
	}
	defer windows.CloseHandle(handle)
	var path [4096]uint16
	size := uint32(len(path))
	if err = windows.QueryFullProcessImageName(handle, 0, &path[0], &size); err != nil {
		return gamecontrol.Window{}
	}
	actual := windows.UTF16ToString(path[:size])
	for _, candidate := range input.installations {
		if strings.EqualFold(strings.TrimPrefix(actual, `\\?\`), strings.TrimPrefix(candidate, `\\?\`)) {
			return gamecontrol.Window{Handle: hwnd, Process: uintptr(pid)}
		}
	}
	return gamecontrol.Window{}
}

// Windows x64 INPUT is 40 bytes. The explicit padding accounts for the
// union's alignment and the larger MOUSEINPUT arm, which is never populated.
// The two size assertions protect the Win32 ABI at compile time.
var _ [40 - unsafe.Sizeof(scanInput{})]struct{}
var _ [unsafe.Sizeof(scanInput{}) - 40]struct{}

type scanInput struct {
	kind     uint32
	padding  uint32
	vk, scan uint16
	flags    uint32
	tick     uint32
	pad      uint32
	extra    uintptr
	tail     uint64
}

func keyHeld(vk uintptr) bool {
	v, _, _ := gameAsyncKeyState.Call(vk)
	return v&0x8000 != 0
}

const (
	inputKeyboard = 1
	extendedKey   = 0x0001
	keyUp         = 0x0002
	useScanCode   = 0x0008
)

// keyEvents checks the target and builds one key's down and up events.
func (input *eliteGameInput) keyEvents(target gamecontrol.Window, scan uint16) ([2]scanInput, error) {
	thread, _, _ := gameWindowThreadProcess.Call(target.Handle, 0)
	layout, _, _ := gameKeyboardLayout.Call(thread)
	vk, _, _ := gameMapVirtualKey.Call(uintptr(scan), 3, layout)
	if vk == 0 || keyHeld(vk) || keyHeld(0x10) || keyHeld(0x11) || keyHeld(0x12) || keyHeld(0x5B) || keyHeld(0x5C) {
		return [2]scanInput{}, errors.New("A conflicting physical key is held")
	}
	if target.Handle == 0 || input.Foreground() != target {
		return [2]scanInput{}, errors.New("The known game window is no longer foreground")
	}
	// Extended keys (navigation cluster, arrows) send their low byte with
	// KEYEVENTF_EXTENDEDKEY; MapVirtualKeyEx above accepts the 0xE0 prefix.
	flags := uint32(useScanCode)
	code := scan
	if gamecontrol.ExtendedKey(scan) {
		flags |= extendedKey
		code = scan & 0xff
	}
	return [2]scanInput{
		{kind: inputKeyboard, scan: code, flags: flags},
		{kind: inputKeyboard, scan: code, flags: flags | keyUp},
	}, nil
}

func (input *eliteGameInput) Tap(target gamecontrol.Window, scan uint16) error {
	events, err := input.keyEvents(target, scan)
	if err != nil {
		return err
	}
	count, _, _ := gameSendInput.Call(2, uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(events[0]))
	if count == 1 {
		// Only this operation's key-down was inserted. Attempt its matching
		// release even if foreground has since changed. Never release a modifier.
		gameSendInput.Call(1, uintptr(unsafe.Pointer(&events[1])), unsafe.Sizeof(events[1]))
	}
	if count != 2 {
		return errors.New("Windows did not insert the key pair")
	}
	return nil
}

// Hold presses the key, keeps it down for hold (bounded to 250 ms) and
// always releases it, even if the game window loses focus meanwhile: a
// release without a press is harmless, a stuck key is not.
func (input *eliteGameInput) Hold(target gamecontrol.Window, scan uint16, hold time.Duration) error {
	events, err := input.keyEvents(target, scan)
	if err != nil {
		return err
	}
	return pressHeld(1, hold, func(_ int, up bool) bool { return sendOne(events[0], up) }, time.Sleep)
}

func sendOne(event scanInput, up bool) bool {
	if up {
		event.flags |= keyUp
	}
	count, _, _ := gameSendInput.Call(1, uintptr(unsafe.Pointer(&event)), unsafe.Sizeof(event))
	return count == 1
}

// Paste sends Ctrl+V to the verified foreground game window (13 December,
// the route-targeting operation's search field). The keys come from the
// game window's keyboard layout, so the paste is Ctrl and the layout's V
// wherever V sits. It refuses while the player holds a modifier or V, and
// releases exactly the keys it pressed, V before Ctrl, also on failure.
func (input *eliteGameInput) Paste(target gamecontrol.Window, hold time.Duration) error {
	if target.Handle == 0 || input.Foreground() != target {
		return errors.New("The known game window is no longer foreground")
	}
	thread, _, _ := gameWindowThreadProcess.Call(target.Handle, 0)
	layout, _, _ := gameKeyboardLayout.Call(thread)
	const vkLeftControl, vkV, vkToScan = 0xa2, 0x56, 0
	ctrl, _, _ := gameMapVirtualKey.Call(vkLeftControl, vkToScan, layout)
	v, _, _ := gameMapVirtualKey.Call(vkV, vkToScan, layout)
	if ctrl == 0 || v == 0 || ctrl > 0xff || v > 0xff {
		return errors.New("The keyboard layout has no Ctrl+V")
	}
	if keyHeld(vkV) || keyHeld(0x10) || keyHeld(0x11) || keyHeld(0x12) || keyHeld(0x5B) || keyHeld(0x5C) {
		return errors.New("A conflicting physical key is held")
	}
	events := [2]scanInput{
		{kind: inputKeyboard, scan: uint16(ctrl), flags: useScanCode},
		{kind: inputKeyboard, scan: uint16(v), flags: useScanCode},
	}
	return pressHeld(2, hold, func(i int, up bool) bool { return sendOne(events[i], up) }, time.Sleep)
}
