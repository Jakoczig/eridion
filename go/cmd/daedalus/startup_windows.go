//go:build windows

package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// startDetached starts the launcher program, which outlives this one.
func startDetached(program string, args []string) error {
	cmd := exec.Command(program, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// registerVersion keeps the version in Windows' list of installed programs
// right after an update. Only the entry of this installation is touched.
func registerVersion(root, version string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall\ERIDION`, registry.QUERY_VALUE|registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer key.Close()
	if at, _, err := key.GetStringValue("InstallLocation"); err != nil || !strings.EqualFold(filepath.Clean(at), filepath.Clean(root)) {
		return err
	}
	if now, _, err := key.GetStringValue("DisplayVersion"); err == nil && now == version {
		return nil
	}
	return key.SetStringValue("DisplayVersion", version)
}
