package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/update"
)

func hide(*exec.Cmd) {}

// started notices a program that the system could not even load, which ends
// at once with this code when a library is missing.
func started(p *process, program string) error {
	select {
	case <-p.done:
		if p.code == 127 {
			return missingLibraries(program)
		}
	case <-time.After(1500 * time.Millisecond):
	}
	return nil
}

func missingLibraries(program string) error {
	text, _ := exec.Command("ldd", program).CombinedOutput()
	var names []string
	for _, line := range strings.Split(string(text), "\n") {
		if name, _, found := strings.Cut(strings.TrimSpace(line), " => not found"); found {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return errors.New("ERIDION could not be loaded by this system.")
	}
	return fmt.Errorf("ERIDION needs GTK 4 and WebKitGTK 6.0 from your distribution. Missing: %s", strings.Join(names, ", "))
}

func dataHome() (string, error) {
	if dir := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".local", "share"), err
}

func places() (entry, command string, err error) {
	data, err := dataHome()
	if err != nil {
		return "", "", err
	}
	home, err := os.UserHomeDir()
	return filepath.Join(data, "applications", "eridion.desktop"), filepath.Join(home, ".local", "bin", "eridion"), err
}

// quoteExec quotes a path for the Exec key of a desktop entry.
func quoteExec(path string) string {
	// The key is a string value first, so each backslash is written twice.
	escaped := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`).Replace(path)
	return `"` + escaped + `"`
}

func desktopEntry(l update.Layout) string {
	return `[Desktop Entry]
Type=Application
Name=ERIDION
GenericName=Elite Dangerous companion terminal
Comment=Native companion terminal for Elite Dangerous
Exec=` + quoteExec(l.Launcher()) + `
Icon=` + strings.ReplaceAll(filepath.Join(l.App(), "eridion.png"), `\`, `\\`) + `
Terminal=false
Categories=Game;Utility;
StartupNotify=true
X-ERIDION-Installation=` + strings.ReplaceAll(l.Root, `\`, `\\`) + `
`
}

// integrate adds the menu entry and the "eridion" command, for this user
// only. A command of that name that is not ours is left alone.
func integrate(l update.Layout) error {
	entry, command, err := places()
	if err != nil {
		return err
	}
	if strings.ContainsAny(l.Root, "\n\r") {
		return errors.New("The installation folder has an unusable name")
	}
	if err = os.MkdirAll(filepath.Dir(entry), 0o755); err != nil {
		return err
	}
	if err = os.WriteFile(entry, []byte(desktopEntry(l)), 0o644); err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(command), 0o755); err != nil {
		return err
	}
	if target, err := os.Readlink(command); err == nil && filepath.Base(target) == filepath.Base(l.Launcher()) {
		_ = os.Remove(command)
	}
	if _, err = os.Lstat(command); os.IsNotExist(err) {
		return os.Symlink(l.Launcher(), command)
	}
	fmt.Println("The command " + command + " belongs to something else and was left alone.")
	return nil
}

func disintegrate(l update.Layout) error {
	entry, command, err := places()
	if err != nil {
		return err
	}
	if raw, err := os.ReadFile(entry); err == nil && string(raw) == desktopEntry(l) {
		_ = os.Remove(entry)
	}
	if target, err := os.Readlink(command); err == nil && target == l.Launcher() {
		_ = os.Remove(command)
	}
	return nil
}
