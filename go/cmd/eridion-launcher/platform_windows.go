package main

import (
	"os/exec"
	"syscall"

	"github.com/Jakoczig/eridion/go/internal/update"
)

func hide(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

func started(*process, string) error { return nil }

// The Windows installer adds and removes shortcuts and the entry in the list
// of installed programs itself.
func integrate(update.Layout) error    { return nil }
func disintegrate(update.Layout) error { return nil }
