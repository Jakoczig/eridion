package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/notice"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"github.com/Jakoczig/eridion/go/internal/update"
)

// The Windows program has no console (22 December, final polish): it is a
// GUI executable, so nothing it prints is seen when it is started from
// Explorer. What used to appear in the console goes to the diagnostic log,
// a start that fails says so in a message, and the command-line modes print
// where they are called from.

// exitCode ends a command-line mode with a code of its own.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit code %d", int(e)) }

// Answers of --check-data, which the launcher program asks an earlier
// version before it puts that version back.
const (
	dataUsable  exitCode = 0
	dataNewer   exitCode = 3
	dataUnknown exitCode = 4
)

// checkData reports whether this version can use the profile; it changes
// nothing.
func checkData(profile string, out io.Writer) error {
	settings, err := update.SettingsUsable(profile)
	database := false
	if err == nil {
		database, err = history.Usable(profile)
	}
	switch {
	case err != nil:
		fmt.Fprintln(out, "unknown:", err)
		return dataUnknown
	case !settings || !database:
		fmt.Fprintln(out, "newer")
		return dataNewer
	}
	fmt.Fprintln(out, "usable")
	return nil
}

// restoreData puts back what a newer version kept before it converted the
// profile. The newer data stays in the profile's backups.
func restoreData(ctx context.Context, profile, since string) error {
	began, err := time.Parse(time.RFC3339, since)
	if err != nil {
		return errors.New("--restore-data needs the time the update began")
	}
	release, err := privatefs.Lock(profile)
	if err != nil {
		return err
	}
	defer release()
	if usable, err := history.Usable(profile); err != nil {
		return err
	} else if !usable {
		if err = history.StageEarlier(ctx, profile, began); err != nil {
			return err
		}
	}
	return update.RestoreSettings(profile, began, time.Now())
}

// printsAndExits: a command-line mode, whose answer is its output. Only
// these use the terminal they were started from; the application itself
// must not end with it.
func printsAndExits(args []string) bool {
	for i := 0; i < len(args); i++ {
		name, _, joined := strings.Cut(strings.TrimLeft(args[i], "-"), "=")
		if name != "data-dir" && name != "journal-dir" {
			return true
		}
		if !joined {
			i++ // its value
		}
	}
	return false
}

// reportFailure tells the person who started the program why it ended: on
// the error output when there is one, else in a message of its own.
func reportFailure(err error, args []string) {
	if _, printed := fmt.Fprintln(os.Stderr, err); printed == nil || printsAndExits(args) {
		return
	}
	message := "ERIDION could not start.\n\n" + diaglog.RedactText(err.Error())
	if dir := diaglog.Dir(); dir != "" {
		message += "\n\nThe diagnostic log is in\n" + dir
	}
	notice.Error(message)
}

const (
	crashFile = "crash.log"
	crashKept = "crash-previous.log"
)

// keepCrashes writes the trace of a crash, which goes to the error output,
// to the log folder as well, until the returned function is called. The
// trace of an earlier run is kept once and named in the log.
func keepCrashes(dir string) (release func()) {
	release = func() {}
	if dir == "" {
		return
	}
	path := filepath.Join(dir, crashFile)
	if info, err := os.Stat(path); err == nil && info.Size() > 0 && os.Rename(path, filepath.Join(dir, crashKept)) == nil {
		diaglog.Warn("app.previous_crash", "The previous run ended unexpectedly; its trace is kept beside this log", "file", crashKept, "at", info.ModTime().UTC().Format(time.RFC3339))
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		err = debug.SetCrashOutput(f, debug.CrashOptions{})
		f.Close() // the runtime keeps its own handle
	}
	if err != nil {
		diaglog.Warn("app.crash_log", "Crash traces cannot be kept", "error", err.Error())
		return
	}
	return func() {
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		if info, err := os.Stat(path); err == nil && info.Size() == 0 {
			_ = os.Remove(path)
		}
	}
}
