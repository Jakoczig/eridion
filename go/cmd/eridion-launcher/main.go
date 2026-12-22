// The launcher program of an installed ERIDION. It starts the application
// and, while the application does not run, installs an approved update,
// finishes an interrupted one, or restores the previous version when a new
// one does not start (internal/update). The installers use it as well.
//
// It is small, needs no web view, and is itself replaced only as a whole
// file by a version that has proved to work.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/buildinfo"
	"github.com/Jakoczig/eridion/go/internal/notice"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"github.com/Jakoczig/eridion/go/internal/update"
)

// Exit codes the installers act on.
const (
	exitFailed  = 1
	exitUsage   = 2
	exitRunning = 3 // ERIDION runs, or another installation does
	exitOlder   = 4 // a newer version is installed
	exitNumber  = 6 // a development build with an inherited number is installed
)

type options struct {
	apply, restore, inUse, install, remove, verify, version bool
	older, development, integrate                           bool
	from, root, dataDir, journalDir                         string
}

func parse(args []string) (options, error) {
	var o options
	f := flag.NewFlagSet("eridion", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.BoolVar(&o.apply, "apply-update", false, "install the update approved in ERIDION")
	f.BoolVar(&o.restore, "restore-previous", false, "go back to the version before the last update")
	f.BoolVar(&o.inUse, "in-use", false, "report whether ERIDION is running")
	f.StringVar(&o.from, "install-from", "", "install the application folder at this path")
	f.BoolVar(&o.remove, "uninstall", false, "remove the application; settings and data stay")
	f.BoolVar(&o.verify, "verify", false, "check the installed files")
	f.BoolVar(&o.version, "build-info", false, "print the build identity")
	f.BoolVar(&o.older, "allow-older", false, "with --install-from: replace a newer version")
	f.BoolVar(&o.development, "replace-development", false, "with --install-from: replace a 2.2.0 development build")
	f.BoolVar(&o.integrate, "integrate", false, "with --install-from: add the menu entry (Linux)")
	f.StringVar(&o.root, "to", "", "the installation folder")
	f.StringVar(&o.dataDir, "data-dir", "", "")
	f.StringVar(&o.journalDir, "journal-dir", "", "")
	if f.Parse(args) != nil || f.NArg() != 0 {
		return o, errors.New("usage: eridion [--data-dir folder] [--journal-dir folder] [--restore-previous | --verify | --uninstall | --build-info]")
	}
	o.install = o.from != ""
	modes := 0
	for _, on := range []bool{o.apply, o.restore, o.inUse, o.install, o.remove, o.verify, o.version} {
		if on {
			modes++
		}
	}
	if modes > 1 || (o.older || o.development || o.integrate) && !o.install {
		return o, errors.New("these options cannot be combined")
	}
	return o, nil
}

// printed modes answer on the output; the others show a message.
func (o options) printed() bool {
	return o.inUse || o.install || o.remove || o.verify || o.version
}

func main() {
	o, err := parse(os.Args[1:])
	if err != nil || o.printed() {
		notice.UseCallersConsole()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exitUsage)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err = run(ctx, o, os.Stdout); err == nil {
		return
	}
	code := exitFailed
	var coded *update.Error
	if errors.As(err, &coded) {
		switch coded.Code {
		case update.CodeBusy:
			code = exitRunning
		case update.CodeOlder:
			code = exitOlder
		case update.CodeRenumbered:
			code = exitNumber
		}
	}
	if o.printed() {
		fmt.Fprintln(os.Stdout, err) // the installers show this line
	} else {
		notice.Error(err.Error())
	}
	os.Exit(code)
}

func layout(o options) (update.Layout, error) {
	if o.root != "" {
		root, err := filepath.Abs(o.root)
		return update.Layout{Root: root}, err
	}
	program, err := os.Executable()
	if err == nil {
		program, err = filepath.EvalSymlinks(program)
	}
	return update.Layout{Root: filepath.Dir(program)}, err
}

// profile is the folder with the player's data ("" when there is none yet).
// It is only looked for, never created.
func profile(o options) (string, error) {
	if o.dataDir != "" {
		return filepath.Abs(o.dataDir)
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return "", nil
	}
	for _, name := range []string{"eridion-go", "daedalus-go"} {
		if _, err := os.Stat(filepath.Join(config, name)); err == nil {
			return privatefs.IdentityProfile(config)
		}
	}
	return "", nil
}

func run(ctx context.Context, o options, out io.Writer) error {
	if o.version {
		_, err := out.Write(buildinfo.JSON())
		return err
	}
	l, err := layout(o)
	if err != nil {
		return err
	}
	data, err := profile(o)
	if err != nil {
		return err
	}
	r := &update.Runner{Layout: l, Start: start, CheckData: checkData, RestoreData: restoreData, Log: logTo(l), Close: 90 * time.Second, Trial: 3 * time.Minute}
	args := []string{}
	for _, v := range []struct{ name, value string }{{"--data-dir", o.dataDir}, {"--journal-dir", o.journalDir}} {
		if v.value != "" {
			path, err := filepath.Abs(v.value)
			if err != nil {
				return err
			}
			args = append(args, v.name, path)
		}
	}
	from := ""
	if o.install {
		if from, err = filepath.Abs(o.from); err != nil {
			return err
		}
	}
	// A program's current folder cannot be renamed on Windows, and this one is
	// started from the folder it is about to exchange.
	leaveFolder()
	switch {
	case o.inUse:
		if data != "" {
			release, err := privatefs.Lock(data)
			if err != nil {
				return &update.Error{Code: update.CodeBusy, Text: "ERIDION is running."}
			}
			release()
		}
		return nil
	case o.install:
		r.Close = 3 * time.Second
		older := update.RefuseOlder
		if o.development {
			older = update.ReplaceDevelopment
		}
		if o.older {
			older = update.ReplaceAny
		}
		m, err := r.Install(ctx, from, data, older)
		if err != nil {
			return err
		}
		if o.integrate {
			if err = integrate(l); err != nil {
				return err
			}
		}
		fmt.Fprintf(out, "ERIDION %s is installed in %s\n", m.Version, l.Root)
		return nil
	case o.remove:
		r.Close = 3 * time.Second
		if !l.Valid() {
			return errors.New("ERIDION is not installed here")
		}
		if err = r.Remove(ctx, data); err != nil {
			return err
		}
		if err = disintegrate(l); err != nil {
			return err
		}
		fmt.Fprintln(out, "ERIDION was removed. Your settings and data were kept.")
		if data != "" {
			fmt.Fprintln(out, "They are in "+data)
		}
		return nil
	case o.verify:
		m, err := update.VerifyFolder(l.App())
		if err != nil {
			return fmt.Errorf("the installed files are damaged: %w", err)
		}
		fmt.Fprintf(out, "ERIDION %s: all files are as released\n", m.Version)
		return nil
	}
	if !l.Valid() {
		return errors.New("This program belongs to an installed ERIDION. Install ERIDION, or start the portable version.")
	}
	if o.restore {
		return r.RestorePrevious(ctx, data, args)
	}
	return r.Run(ctx, args, o.apply)
}

type process struct {
	done chan struct{}
	code int
}

func (p *process) Done() <-chan struct{} { return p.done }
func (p *process) Code() int             { return p.code }

func start(program string, args, env []string) (update.Process, error) {
	cmd := exec.Command(program, args...)
	cmd.Env = append(withoutTrial(os.Environ()), env...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &process{done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		p.code = cmd.ProcessState.ExitCode()
		close(p.done)
	}()
	return p, started(p, program)
}

func leaveFolder() {
	if home, err := os.UserHomeDir(); err == nil {
		_ = os.Chdir(home)
	}
}

func withoutTrial(env []string) []string {
	out := env[:0:0]
	for _, v := range env {
		if !strings.HasPrefix(v, update.ConfirmVariable+"=") {
			out = append(out, v)
		}
	}
	return out
}

// checkData asks a version of the application, which knows what it can read.
func checkData(program, profile string) update.DataState {
	cmd := exec.Command(program, "--check-data", "--data-dir", profile)
	hide(cmd)
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return update.DataUsable
	case errors.As(err, &exit) && exit.ExitCode() == 3:
		return update.DataNewer
	}
	return update.DataUnknown
}

func restoreData(program, profile, since string) error {
	cmd := exec.Command(program, "--restore-data", since, "--data-dir", profile)
	hide(cmd)
	if text, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(text)))
	}
	return nil
}

const maxLog = 256 << 10

// logTo writes what the launcher program did to a small log of its own.
func logTo(l update.Layout) func(string, string) {
	return func(event, text string) {
		path := filepath.Join(l.Update(), "launcher.log")
		if info, err := os.Stat(path); err == nil && info.Size() > maxLog {
			_ = os.Rename(path, path+".1")
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return
		}
		defer f.Close()
		fmt.Fprintf(f, "%s %s %s %s\n", time.Now().UTC().Format(time.RFC3339), runtime.GOOS, event, text)
	}
}
