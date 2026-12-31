//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// startDetached starts the launcher program, which outlives this one.
func startDetached(program string, args []string) error {
	cmd := exec.Command(program, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func registerVersion(string, string) error { return nil }
