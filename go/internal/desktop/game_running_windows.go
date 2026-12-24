//go:build windows && amd64

package desktop

import (
	"errors"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// GameRunning reports whether an Elite Dangerous game process runs (13
// December). The Spansh auto-targeting setup never writes the game's
// binding files while the game can read and overwrite them. Any process of
// the game's executable name counts; an error is never "not running".
func GameRunning() (bool, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "EliteDangerous64.exe") {
			return true, nil
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return false, err
	}
	return false, nil
}
