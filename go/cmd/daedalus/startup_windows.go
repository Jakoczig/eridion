//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// useCallersConsole lets a command-line mode print in the terminal it was
// started from. Redirected output (a pipe or a file) is left as it is, and
// without a terminal nothing is opened.
func useCallersConsole() {
	usable := func(id uint32) bool {
		h, err := windows.GetStdHandle(id)
		if err != nil || h == 0 || h == windows.InvalidHandle {
			return false
		}
		kind, err := windows.GetFileType(h)
		return err == nil && kind != windows.FILE_TYPE_UNKNOWN
	}
	out, fail := usable(windows.STD_OUTPUT_HANDLE), usable(windows.STD_ERROR_HANDLE)
	if out && fail {
		return
	}
	const parentProcess = ^uintptr(0)
	if r, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole").Call(parentProcess); r == 0 {
		return
	}
	console, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return
	}
	if !out {
		os.Stdout = console
	}
	if !fail {
		os.Stderr = console
	}
}

func showFailure(message string) {
	text, err := windows.UTF16PtrFromString(message)
	if err != nil {
		return
	}
	title, _ := windows.UTF16PtrFromString("ERIDION")
	_, _ = windows.MessageBox(0, text, title, windows.MB_OK|windows.MB_ICONERROR|windows.MB_SETFOREGROUND)
}
