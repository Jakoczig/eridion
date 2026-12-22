package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
)

// Only modes that print and end use the terminal they are started from.
func TestOnlyCommandLineModesUseTheTerminal(t *testing.T) {
	for args, want := range map[string]bool{
		"":                                      false,
		"--data-dir /x":                         false,
		"--data-dir=/x --journal-dir /y":        false,
		"-journal-dir /build-info":              false,
		"--build-info":                          true,
		"--smoke-test":                          true,
		"--journal-dir /y --desktop-smoke-test": true,
		"--unknown":                             true,
		"stray":                                 true,
	} {
		if got := printsAndExits(strings.Fields(args)); got != want {
			t.Errorf("%q: %v", args, got)
		}
	}
}

// A failure that no console shows is in the log, with its cause.
func TestStartupFailureIsLogged(t *testing.T) {
	assets := fstest.MapFS{"index.html": {Data: []byte("index")}}
	profile := t.TempDir()
	args := []string{"--data-dir", profile, "--journal-dir", t.TempDir()}
	fail := func(context.Context, string, func()) error { return errors.New("synthetic window failure") }
	if err := run(context.Background(), args, assets, fail, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "synthetic window failure") {
		t.Fatal(err)
	}
	log := func() string {
		raw, _ := os.ReadFile(filepath.Join(profile, "logs", diaglog.FileName))
		return string(raw)
	}
	if !strings.Contains(log(), `"event":"app.failed"`) || !strings.Contains(log(), "synthetic window failure") {
		t.Fatalf("log: %s", log())
	}
	// A second start of the same profile names the likely cause.
	inner := func(context.Context, string, func()) error {
		return run(context.Background(), args, assets, fail, &bytes.Buffer{})
	}
	if err := run(context.Background(), args, assets, inner, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "may already be running") || !strings.Contains(err.Error(), "profile is in use") {
		t.Fatal(err)
	}
}

// A crash's trace is kept in the log folder and named at the next start.
func TestCrashTraceIsKept(t *testing.T) {
	if dir := os.Getenv("ERIDION_TEST_CRASH"); dir != "" {
		keepCrashes(dir)
		panic("synthetic crash")
	}
	profile := t.TempDir()
	if err := diaglog.Init(profile, false); err != nil {
		t.Fatal(err)
	}
	defer diaglog.Close()
	cmd := exec.Command(os.Args[0], "-test.run=TestCrashTraceIsKept")
	cmd.Env = append(os.Environ(), "ERIDION_TEST_CRASH="+diaglog.Dir())
	if cmd.Run() == nil {
		t.Fatal("no crash")
	}
	release := keepCrashes(diaglog.Dir())
	raw, err := os.ReadFile(filepath.Join(diaglog.Dir(), crashKept))
	if err != nil || !strings.Contains(string(raw), "synthetic crash") {
		t.Fatalf("%v %s", err, raw)
	}
	last := diaglog.Recent(1)
	if len(last) != 1 || last[0].Event != "app.previous_crash" {
		t.Fatalf("%+v", last)
	}
	release()
	if _, err := os.Stat(filepath.Join(diaglog.Dir(), crashFile)); !os.IsNotExist(err) {
		t.Fatal("an ordinary end leaves a crash file")
	}
}
