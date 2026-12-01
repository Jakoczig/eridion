//go:build !windows || !amd64

package desktop

import "github.com/Jakoczig/eridion/go/internal/gamecontrol"

// Linux/Wayland and unverified architectures retain the manual workflow.
func GameInput([]string) gamecontrol.Input { return nil }
