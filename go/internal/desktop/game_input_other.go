//go:build !windows || !amd64

package desktop

import (
	"errors"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
)

var errUnsupportedPlatform = errors.New("The game binding setup is available on Windows only")

// Linux/Wayland and unverified architectures retain the manual workflow.
func GameInput([]string) gamecontrol.Input { return nil }

// GameRunning cannot be determined here; the binding setup is Windows-only.
func GameRunning() (bool, error) { return false, errUnsupportedPlatform }
