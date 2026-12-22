package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
)

// The Windows program has no console (22 December, final polish): it is a
// GUI executable, so nothing it prints is seen when it is started from
// Explorer. What used to appear in the console goes to the diagnostic log,
// a start that fails says so in a message, and the command-line modes print
// where they are called from.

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
	showFailure(message)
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
