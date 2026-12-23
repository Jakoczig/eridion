//go:build !windows

package notice

import (
	"fmt"
	"os"
	"os/exec"
)

func show(message string) {
	fmt.Fprintln(os.Stderr, message)
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return
	}
	for _, command := range [][]string{
		{"zenity", "--error", "--no-markup", "--title=ERIDION", "--text=" + message},
		{"kdialog", "--title", "ERIDION", "--error", message},
		{"notify-send", "--app-name=ERIDION", "ERIDION", message},
	} {
		if path, err := exec.LookPath(command[0]); err == nil && exec.Command(path, command[1:]...).Run() == nil {
			return
		}
	}
}

// UseCallersConsole is for Windows; elsewhere output simply appears.
func UseCallersConsole() {}
