package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// Layout is an installation folder:
//
//	ERIDION.exe      the launcher program: starts, updates and recovers
//	app\             the application, always at this path
//	app.previous\    the version before the last update
//	update\          downloads, accepted metadata and the transaction
//	install.json     marks the folder as an installation
//
// Player data is never in here; it stays in ERIDION's profile.
type Layout struct{ Root string }

const (
	installMark     = "install.json"
	installSchema   = "eridion-install/1"
	transactionName = "transaction.json"
	resultName      = "result.json"
	refusedName     = "failed-versions.json"
	healthyName     = "started"
)

func (l Layout) App() string      { return filepath.Join(l.Root, "app") }
func (l Layout) Previous() string { return filepath.Join(l.Root, "app.previous") }
func (l Layout) next() string     { return filepath.Join(l.Root, "app.new") }
func (l Layout) failed() string   { return filepath.Join(l.Root, "app.failed") }
func (l Layout) Update() string   { return filepath.Join(l.Root, "update") }
func (l Layout) Metadata() string { return filepath.Join(l.Update(), "metadata") }
func (l Layout) Launcher() string { return filepath.Join(l.Root, LauncherName(runtime.GOOS)) }
func (l Layout) Program() string  { return filepath.Join(l.App(), AppName(runtime.GOOS)) }

// Detect reports the installation that program belongs to. A portable copy
// belongs to none.
func Detect(program string) (Layout, bool) {
	resolved, err := filepath.EvalSymlinks(program)
	if err != nil {
		return Layout{}, false
	}
	app := filepath.Dir(resolved)
	l := Layout{Root: filepath.Dir(app)}
	return l, filepath.Base(app) == "app" && filepath.Base(resolved) == AppName(runtime.GOOS) && l.Valid()
}

// Valid: the folder carries the mark of an installation.
func (l Layout) Valid() bool {
	raw, err := os.ReadFile(filepath.Join(l.Root, installMark))
	var mark struct{ Schema string }
	return err == nil && json.Unmarshal(raw, &mark) == nil && mark.Schema == installSchema
}

// Mark makes the folder an installation.
func (l Layout) Mark() error {
	raw, _ := json.Marshal(map[string]string{"schema": installSchema})
	return writeFile(filepath.Join(l.Root, installMark), append(raw, '\n'))
}

// Lock lets one program at a time change the installation.
func (l Layout) Lock() (func(), error) {
	release, err := privatefs.Lock(l.Update())
	if err != nil {
		return nil, fail(CodeBusy, "Another ERIDION installation or update is running.", err)
	}
	return release, nil
}

// States of a transaction. Its file is written before the step it names.
const (
	stateApproved = "approved" // the player asked for it; nothing has changed
	stateSwap     = "swap"     // the folders are being exchanged
	stateTrial    = "trial"    // the new version must prove that it starts
	stateRollback = "rollback" // the previous version is being restored
)

type Transaction struct {
	Schema   string   `json:"schema"`
	ID       string   `json:"id"`
	State    string   `json:"state"`
	Version  string   `json:"version"`
	From     string   `json:"from"`
	Package  string   `json:"package"`
	Profile  string   `json:"profile"`
	Args     []string `json:"args"`
	Attempts int      `json:"attempts"`
	Started  string   `json:"started"`
	Reason   string   `json:"reason,omitempty"`
}

const transactionSchema = "eridion-update-transaction/1"

func (l Layout) file(name string) string { return filepath.Join(l.Update(), name) }

func (l Layout) transaction() (Transaction, error) {
	var t Transaction
	raw, err := os.ReadFile(l.file(transactionName))
	if missing(err) {
		return t, nil
	}
	if err != nil {
		return t, err
	}
	if strict(raw, &t) != nil || t.Schema != transactionSchema || t.ID == "" || t.Package != "" && filepath.Base(t.Package) != t.Package {
		return Transaction{}, errDamaged
	}
	return t, nil
}

var errDamaged = errors.New("the update record is damaged")

func (l Layout) save(t Transaction) error {
	t.Schema = transactionSchema
	raw, _ := json.MarshalIndent(t, "", "  ")
	return writeFile(l.file(transactionName), raw)
}

func (l Layout) clear() error {
	err := os.Remove(l.file(transactionName))
	if missing(err) {
		return nil
	}
	return err
}

// Outcomes of the last update, shown once in the launcher.
const (
	OutcomeInstalled = "installed"
	OutcomeAbandoned = "abandoned"   // nothing was changed
	OutcomeRestored  = "rolled_back" // the previous version runs again
	OutcomeKept      = "kept"        // the new version stays: going back would lose data
)

type Result struct {
	Outcome string `json:"outcome"`
	Version string `json:"version"`
	From    string `json:"from"`
	Reason  string `json:"reason,omitempty"`
	At      string `json:"at"`
}

func (l Layout) report(t Transaction, outcome, reason string) {
	raw, _ := json.Marshal(Result{Outcome: outcome, Version: t.Version, From: t.From, Reason: reason, At: time.Now().UTC().Format(time.RFC3339)})
	_ = writeFile(l.file(resultName), raw)
}

// LastResult returns the outcome of the last update, if it was not
// dismissed yet.
func (l Layout) LastResult() *Result {
	raw, err := os.ReadFile(l.file(resultName))
	var r Result
	if err != nil || json.Unmarshal(raw, &r) != nil || r.Outcome == "" {
		return nil
	}
	return &r
}

func (l Layout) DismissResult() { _ = os.Remove(l.file(resultName)) }

// refused lists versions that did not start on this computer.
func (l Layout) refused() map[string]string {
	raw, err := os.ReadFile(l.file(refusedName))
	out := map[string]string{}
	if err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func (l Layout) refuse(version string) {
	all := l.refused()
	all[version] = time.Now().UTC().Format(time.RFC3339)
	raw, _ := json.Marshal(all)
	_ = writeFile(l.file(refusedName), raw)
}

// Confirm is called by the application once it really works: its service
// runs and its window has loaded. Only then is an update complete.
func (l Layout) Confirm(trial string) error {
	if trial == "" {
		return nil
	}
	return writeFile(l.file(healthyName), []byte(trial))
}

// ConfirmVariable names the trial in the environment of the application.
const ConfirmVariable = "ERIDION_UPDATE_TRIAL"

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

// move renames a folder. Windows refuses while a program in it is still
// ending or a virus scanner reads it, so it is tried for a while.
func move(from, to string) error {
	var err error
	for i := 0; i < 40; i++ {
		if err = os.Rename(from, to); err == nil || missing(err) || runtime.GOOS != "windows" {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if err == nil {
		syncFolder(filepath.Dir(to))
	}
	return err
}

func discard(path string) error {
	var err error
	for i := 0; i < 20; i++ {
		if err = os.RemoveAll(path); err == nil || runtime.GOOS != "windows" {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	return err
}

// LaunchArgs keeps the options an update may pass on to the next start.
func LaunchArgs(args []string) ([]string, error) {
	out := []string{}
	for i := 0; i < len(args); i++ {
		name, value, joined := strings.Cut(strings.TrimLeft(args[i], "-"), "=")
		if name != "data-dir" && name != "journal-dir" {
			return nil, fmt.Errorf("unsupported option %q", args[i])
		}
		if !joined {
			if i++; i >= len(args) {
				return nil, errors.New("option without a value")
			}
			value = args[i]
		}
		out = append(out, "--"+name, value)
	}
	return out, nil
}

// Pending: an update is not finished. The application then lets the launcher
// program start it, which finishes or undoes the update first.
func (l Layout) Pending() bool {
	t, err := l.transaction()
	return err != nil || t.State != ""
}
