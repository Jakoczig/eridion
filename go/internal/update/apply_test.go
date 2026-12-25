package update_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"github.com/Jakoczig/eridion/go/internal/releasetool"
	"github.com/Jakoczig/eridion/go/internal/update"
)

type process struct {
	done chan struct{}
	code int
}

func (p process) Done() <-chan struct{} { return p.done }
func (p process) Code() int             { return p.code }

// bench runs the launcher program's work with a simulated application.
type bench struct {
	*computer
	runner *update.Runner
	// behave decides what a started version does: "works", "crashes",
	// "closes" (code 0 before it is ready) or "hangs".
	behave  map[string]string
	runs    []string // versions that were started
	data    update.DataState
	restore error
	put     int
}

func newBench(t *testing.T, from, to string) *bench {
	t.Helper()
	o := newOrigin(t)
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, to)}})
	b := &bench{computer: install(t, o, from), behave: map[string]string{}}
	write(t, filepath.Join(b.profile, "daedalus.sqlite"), []byte("history"))
	b.runner = &update.Runner{Layout: b.layout, Close: 300 * time.Millisecond, Trial: 400 * time.Millisecond, Log: func(event, text string) { t.Log(event, text) },
		CheckData:   func(string, string) update.DataState { return b.data },
		RestoreData: func(string, string, string) error { b.put++; return b.restore },
	}
	b.runner.SetSource(o.source(b.layout.Metadata()))
	b.runner.Start = func(program string, args, env []string) (update.Process, error) {
		m, err := update.VerifyFolder(filepath.Dir(program))
		if err != nil {
			t.Errorf("started a damaged version: %v", err)
			return nil, err
		}
		b.runs = append(b.runs, m.Version)
		p := process{done: make(chan struct{})}
		trial := ""
		for _, v := range env {
			trial = strings.TrimPrefix(v, update.ConfirmVariable+"=")
		}
		switch b.behave[m.Version] {
		case "crashes":
			p.code = 2
			close(p.done)
		case "closes":
			close(p.done)
		case "hangs":
		default:
			if err := b.layout.Confirm(trial); err != nil {
				t.Error(err)
			}
		}
		return p, nil
	}
	return b
}

// approve downloads the update and hands it over, as the player does.
func (b *bench) approve() {
	b.t.Helper()
	if s := b.check(); s.Phase != update.PhaseAvailable {
		b.t.Fatalf("%+v %+v", s, s.Error)
	}
	if s := b.download(); s.Phase != update.PhaseReady {
		b.t.Fatalf("%+v %+v", s, s.Error)
	}
	if err := b.m.Install(); err != nil {
		b.t.Fatal(err)
	}
	b.wait("handover", func(update.State) bool { return b.quits.Load() == 1 })
}

func (b *bench) version(dir string) string {
	m, err := update.VerifyFolder(dir)
	if err != nil {
		return "none"
	}
	return m.Version
}

func (b *bench) expect(app, previous, outcome string) {
	b.t.Helper()
	if v := b.version(b.layout.App()); v != app {
		b.t.Errorf("installed %s, want %s", v, app)
	}
	if v := b.version(b.layout.Previous()); v != previous {
		b.t.Errorf("previous %s, want %s", v, previous)
	}
	got := ""
	if r := b.layout.LastResult(); r != nil {
		got = r.Outcome
	}
	if got != outcome {
		b.t.Errorf("outcome %q, want %q", got, outcome)
	}
	if raw, _ := os.ReadFile(filepath.Join(b.profile, "daedalus.sqlite")); string(raw) != "history" {
		b.t.Error("player data changed")
	}
	if tx, err := b.layout.Transaction(); err != nil || tx.State != "" {
		b.t.Errorf("unfinished: %+v %v", tx, err)
	}
	if _, err := os.Stat(b.layout.Next()); !os.IsNotExist(err) {
		b.t.Error("the unpacked version was left behind")
	}
}

func (b *bench) run(apply bool) error {
	return b.runner.Run(context.Background(), []string{"--data-dir", b.profile}, apply)
}

func TestUpdateIsInstalledAndConfirmed(t *testing.T) {
	b := newBench(t, "1.0.0", "1.1.0")
	b.approve()
	if err := b.run(true); err != nil {
		t.Fatal(err)
	}
	b.expect("1.1.0", "1.0.0", update.OutcomeInstalled)
	if len(b.runs) != 1 || b.runs[0] != "1.1.0" {
		t.Fatal(b.runs)
	}
	if left, _ := filepath.Glob(filepath.Join(b.layout.Update(), "package-*")); len(left) != 0 {
		t.Fatal("the installed package was kept")
	}
	// The launcher program itself is brought up to the installed version.
	if err := b.layout.RefreshLauncher(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := must(os.ReadFile(filepath.Join(b.layout.App(), "launcher", update.LauncherName(runtime.GOOS))))
	if have := must(os.ReadFile(b.layout.Launcher())); string(have) != string(want) {
		t.Fatal("the launcher program was not refreshed")
	}
	// The next, ordinary start.
	if err := b.run(false); err != nil || len(b.runs) != 2 {
		t.Fatal(err, b.runs)
	}
	if s := b.m.State(); s.Result == nil || s.Result.Outcome != update.OutcomeInstalled || s.Result.From == "" {
		t.Fatalf("%+v", s.Result)
	}
	b.m.DismissResult()
	b.open("1.1.0")
	if b.m.State().Result != nil {
		t.Fatal("a dismissed message came back")
	}
	// The player goes back on their own request.
	if err := b.runner.RestorePrevious(context.Background(), b.profile, nil); err != nil {
		t.Fatal(err)
	}
	b.expect("1.0.0", "none", update.OutcomeRestored)
	if len(b.layout.Refused()) != 0 {
		t.Fatal("a version that worked was marked as failed")
	}
}

// The computer or the program can stop at any point of the installation.
// Afterwards one complete version starts, and the player's data is untouched.
func TestInterruptedAtEveryStep(t *testing.T) {
	for _, step := range []string{"unpack", "remove previous", "set aside", "put in place", "swapped", "start new", "confirmed"} {
		t.Run(step, func(t *testing.T) {
			b := newBench(t, "1.0.0", "1.1.0")
			b.approve()
			b.runner.SetStep(func(at string) {
				if at == step {
					panic("synthetic power failure")
				}
			})
			func() {
				defer func() {
					if recover() == nil {
						t.Fatal("not interrupted")
					}
				}()
				_ = b.run(true)
			}()
			b.runner.SetStep(nil)
			_ = os.WriteFile(filepath.Join(b.layout.Update(), "started"), []byte("an earlier trial"), 0o600)
			b.runs = nil
			if err := b.run(false); err != nil {
				t.Fatal(err)
			}
			if len(b.runs) != 1 {
				t.Fatal(b.runs)
			}
			switch step {
			case "swapped", "start new", "confirmed":
				b.expect("1.1.0", "1.0.0", update.OutcomeInstalled)
			default:
				b.expect("1.0.0", "none", update.OutcomeAbandoned)
			}
			// And the update can be tried again.
			if b.version(b.layout.App()) == "1.0.0" {
				b.quits.Store(0)
				b.open("1.0.0")
				if s := b.check(); s.Phase != update.PhaseReady {
					t.Fatalf("%+v %+v", s, s.Error)
				}
				if err := b.m.Install(); err != nil {
					t.Fatal(err)
				}
				b.wait("handover", func(update.State) bool { return b.quits.Load() == 1 })
				if err := b.run(true); err != nil {
					t.Fatal(err)
				}
				b.expect("1.1.0", "1.0.0", update.OutcomeInstalled)
			}
		})
	}
}

func TestInterruptedRollback(t *testing.T) {
	for _, step := range []string{"set failed aside", "restore previous", "restored"} {
		t.Run(step, func(t *testing.T) {
			b := newBench(t, "1.0.0", "1.1.0")
			b.behave["1.1.0"] = "crashes"
			b.approve()
			b.runner.SetStep(func(at string) {
				if at == step {
					panic("synthetic power failure")
				}
			})
			func() {
				defer func() { _ = recover() }()
				_ = b.run(true)
			}()
			b.runner.SetStep(nil)
			if err := b.run(false); err != nil {
				t.Fatal(err)
			}
			b.expect("1.0.0", "none", update.OutcomeRestored)
		})
	}
}

func TestFailedStartRestoresThePreviousVersion(t *testing.T) {
	b := newBench(t, "1.0.0", "1.1.0")
	b.behave["1.1.0"] = "crashes"
	b.approve()
	if err := b.run(true); err != nil {
		t.Fatal(err)
	}
	b.expect("1.0.0", "none", update.OutcomeRestored)
	if len(b.runs) != 2 || b.runs[1] != "1.0.0" {
		t.Fatal(b.runs)
	}
	// It is offered with a warning, never installed by itself.
	b.open("1.0.0")
	if s := b.check(); s.Phase != update.PhaseAvailable || !s.Offer.Failed || s.Result.Reason == "" {
		t.Fatalf("%+v %+v", s.Offer, s.Result)
	}
}

// A version that neither works nor ends is not killed; the second start that
// does not succeed restores the previous version.
func TestVersionThatNeverConfirms(t *testing.T) {
	for _, how := range []string{"hangs", "closes"} {
		t.Run(how, func(t *testing.T) {
			b := newBench(t, "1.0.0", "1.1.0")
			b.behave["1.1.0"] = how
			b.approve()
			if err := b.run(true); err != nil {
				t.Fatal(err)
			}
			if b.version(b.layout.App()) != "1.1.0" {
				t.Fatal("replaced while it may still be working")
			}
			for range 2 {
				if err := b.run(false); err != nil {
					t.Fatal(err)
				}
			}
			b.expect("1.0.0", "none", update.OutcomeRestored)
		})
	}
}

// The launcher program can be ended while the new version starts. That version
// keeps running and confirms; it is neither replaced nor undone afterwards.
func TestLauncherProgramEndedDuringTheTrial(t *testing.T) {
	interrupt := func(b *bench) {
		b.runner.SetStep(func(at string) {
			if at == "start new" {
				panic("ended")
			}
		})
		func() { defer func() { _ = recover() }(); _ = b.run(true) }()
		b.runner.SetStep(nil)
	}
	t.Run("confirmed meanwhile", func(t *testing.T) {
		b := newBench(t, "1.0.0", "1.1.0")
		b.approve()
		interrupt(b)
		tx := must(b.layout.Transaction())
		if err := b.layout.Confirm(tx.ID); err != nil {
			t.Fatal(err)
		}
		b.behave["1.1.0"] = "crashes" // must not matter any more
		if err := b.run(false); err != nil {
			t.Fatal(err)
		}
		b.expect("1.1.0", "1.0.0", update.OutcomeInstalled)
	})
	t.Run("still starting", func(t *testing.T) {
		b := newBench(t, "1.0.0", "1.1.0")
		b.approve()
		interrupt(b)
		tx := must(b.layout.Transaction())
		release := must(privatefs.Lock(b.profile)) // the version started before
		defer release()
		b.behave["1.1.0"] = "crashes" // "ERIDION may already be running"
		b.runner.Trial = 10 * time.Second
		timer := time.AfterFunc(500*time.Millisecond, func() { _ = b.layout.Confirm(tx.ID) })
		defer timer.Stop()
		if err := b.run(false); err != nil {
			t.Fatal(err)
		}
		b.expect("1.1.0", "1.0.0", update.OutcomeInstalled)
	})
}

func TestRollbackAndConvertedData(t *testing.T) {
	t.Run("restored", func(t *testing.T) {
		b := newBench(t, "1.0.0", "1.1.0")
		b.behave["1.1.0"], b.data = "crashes", update.DataNewer
		b.approve()
		if err := b.run(true); err != nil {
			t.Fatal(err)
		}
		b.expect("1.0.0", "none", update.OutcomeRestored)
		if b.put != 1 {
			t.Fatal("the earlier data was not restored for the previous version")
		}
	})
	t.Run("no copy", func(t *testing.T) {
		b := newBench(t, "1.0.0", "1.1.0")
		b.behave["1.1.0"], b.data, b.restore = "crashes", update.DataNewer, errors.New("no copy")
		b.approve()
		if err := b.run(true); err == nil || !strings.Contains(err.Error(), "is kept") {
			t.Fatal(err)
		}
		b.expect("1.1.0", "1.0.0", update.OutcomeKept)
	})
	t.Run("on request", func(t *testing.T) {
		b := newBench(t, "1.0.0", "1.1.0")
		b.approve()
		if err := b.run(true); err != nil {
			t.Fatal(err)
		}
		b.data = update.DataNewer
		if err := b.runner.RestorePrevious(context.Background(), b.profile, nil); err == nil || b.put != 0 {
			t.Fatal("went back over converted data", err)
		}
		if b.version(b.layout.App()) != "1.1.0" {
			t.Fatal("changed the installation")
		}
	})
}

// What the launcher program finds when it verifies again.
func TestLauncherProgramVerifiesAgain(t *testing.T) {
	for name, change := range map[string]func(*bench){
		"package changed": func(b *bench) {
			path := filepath.Join(b.layout.Update(), "package-1.1.0.zip")
			data := must(os.ReadFile(path))
			data[len(data)-9] ^= 1
			write(b.t, path, data)
		},
		"package missing": func(b *bench) { _ = os.Remove(filepath.Join(b.layout.Update(), "package-1.1.0.zip")) },
		"metadata changed": func(b *bench) {
			path := filepath.Join(b.layout.Metadata(), "targets.json")
			write(b.t, path, []byte(strings.Replace(string(must(os.ReadFile(path))), "Synthetic", "Changed", 1)))
		},
		"another origin": func(b *bench) { b.runner.SetSource(newOrigin(b.t).source(b.layout.Metadata())) },
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t, "1.0.0", "1.1.0")
			b.approve()
			change(b)
			if err := b.run(true); err != nil {
				t.Fatal(err)
			}
			b.expect("1.0.0", "none", update.OutcomeAbandoned)
			if len(b.runs) != 1 || b.runs[0] != "1.0.0" {
				t.Fatal(b.runs)
			}
		})
	}
}

func TestInstallationWaitsForTheApplication(t *testing.T) {
	b := newBench(t, "1.0.0", "1.1.0")
	b.approve()
	release := must(privatefs.Lock(b.profile))
	if err := b.run(true); err != nil {
		t.Fatal(err)
	}
	release()
	b.expect("1.0.0", "none", update.OutcomeAbandoned)
	if r := b.layout.LastResult(); !strings.Contains(r.Reason, "did not close") {
		t.Fatal(r)
	}
}

func TestOneInstallationAtATime(t *testing.T) {
	b := newBench(t, "1.0.0", "1.1.0")
	b.approve()
	release := must(b.layout.Lock())
	defer release()
	var coded *update.Error
	if err := b.run(true); !errors.As(err, &coded) || coded.Code != update.CodeBusy || len(b.runs) != 0 {
		t.Fatal(err, b.runs)
	}
	if err := b.m.Install(); err == nil {
		b.wait("busy", func(s update.State) bool { return s.Error != nil && s.Error.Code == update.CodeBusy })
	}
}

func TestDamagedRecordAndMissingFolder(t *testing.T) {
	b := newBench(t, "1.0.0", "1.1.0")
	write(t, filepath.Join(b.layout.Update(), "transaction.json"), []byte("{ half"))
	if err := b.run(false); err != nil || b.runs[0] != "1.0.0" {
		t.Fatal(err, b.runs)
	}
	b.expect("1.0.0", "none", update.OutcomeAbandoned)
	if err := os.Rename(b.layout.App(), b.layout.Previous()); err != nil {
		t.Fatal(err)
	}
	if err := b.run(false); err != nil || len(b.runs) != 2 {
		t.Fatal(err, b.runs)
	}
	if err := os.RemoveAll(b.layout.App()); err != nil {
		t.Fatal(err)
	}
	if err := b.run(false); err == nil || !strings.Contains(err.Error(), "your data is kept") {
		t.Fatal(err)
	}
}

// The installers: new, again, over another version, and removal.
func TestInstallers(t *testing.T) {
	payload := func(version string) string {
		dir := folder(t, runtime.GOOS, version)
		addManifest(t, dir, runtime.GOOS, version)
		return dir
	}
	ctx := context.Background()
	b := newBench(t, "1.0.0", "1.1.0")
	write(t, filepath.Join(b.layout.Root, "uninstall.exe"), []byte("other"))
	if _, err := b.runner.Install(ctx, payload("1.2.0"), b.profile, update.RefuseOlder); err != nil {
		t.Fatal(err)
	}
	b.expect("1.2.0", "1.0.0", "")
	// The same version again repairs it.
	write(t, b.layout.Program(), []byte("damaged"))
	if _, err := b.runner.Install(ctx, payload("1.2.0"), b.profile, update.RefuseOlder); err != nil {
		t.Fatal(err)
	}
	b.expect("1.2.0", "1.0.0", "")
	var coded *update.Error
	if _, err := b.runner.Install(ctx, payload("1.1.0"), b.profile, update.RefuseOlder); !errors.As(err, &coded) || coded.Code != update.CodeOlder {
		t.Fatal("an older version replaced a newer one", err)
	}
	if _, err := b.runner.Install(ctx, payload("1.1.0"), b.profile, update.ReplaceAny); err != nil {
		t.Fatal(err)
	}
	b.expect("1.1.0", "1.2.0", "")
	// Running, damaged, another system, somebody else's folder.
	release := must(privatefs.Lock(b.profile))
	if _, err := b.runner.Install(ctx, payload("1.3.0"), b.profile, update.RefuseOlder); !errors.As(err, &coded) || coded.Code != update.CodeBusy {
		t.Fatal(err)
	}
	release()
	damaged := payload("1.3.0")
	write(t, filepath.Join(damaged, "README.txt"), []byte("changed"))
	if _, err := b.runner.Install(ctx, damaged, b.profile, update.RefuseOlder); err == nil {
		t.Fatal("installed a damaged payload")
	}
	foreign := folder(t, other(), "1.3.0")
	addManifest(t, foreign, other(), "1.3.0")
	if _, err := b.runner.Install(ctx, foreign, b.profile, update.RefuseOlder); err == nil {
		t.Fatal("installed another system's version")
	}
	b.expect("1.1.0", "1.2.0", "")
	elsewhere := *b.runner
	elsewhere.Layout = update.Layout{Root: t.TempDir()}
	write(t, filepath.Join(elsewhere.Root, "homework.txt"), []byte("mine"))
	if _, err := elsewhere.Install(ctx, payload("1.3.0"), b.profile, update.RefuseOlder); err == nil {
		t.Fatal("installed into a folder with other files")
	}
	if elsewhere.Remove(ctx, "") == nil {
		t.Fatal("removed a folder that is not an installation")
	}
	// Removal leaves the player's data and other files.
	if err := b.runner.Remove(ctx, b.profile); err != nil {
		t.Fatal(err)
	}
	left := must(os.ReadDir(b.layout.Root))
	if len(left) != 1 || left[0].Name() != "uninstall.exe" {
		t.Fatal(left)
	}
	if raw := must(os.ReadFile(filepath.Join(b.profile, "daedalus.sqlite"))); string(raw) != "history" {
		t.Fatal("player data changed")
	}
}

func TestSettingsAreKeptAndRestored(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "eridion-go")
	put := func(name, value string) {
		t.Helper()
		if err := privatefs.Write(profile, name, []byte(value)); err != nil {
			t.Fatal(err)
		}
	}
	get := func(name string) string { raw, _ := privatefs.Read(profile, name); return string(raw) }
	put("companion.json", "old")
	put("lan-remote.json", "pairing 1")
	put("local-port.json", "address 1")
	put("provider-vault.bin", "vault 1")
	if err := update.RecordFormat(profile); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	if err := update.KeepSettings(profile, began); err != nil {
		t.Fatal(err)
	}
	// The same format: nothing is put back.
	put("companion.json", "newer")
	if err := update.RestoreSettings(profile, began, time.Now()); err != nil || get("companion.json") != "newer" {
		t.Fatal(err, get("companion.json"))
	}
	// A newer version changed the format, added a file, and pairings went on.
	put("data-format.json", `{"version":99}`)
	put("added.json", "x")
	put("lan-remote.json", "pairing 2")
	put("local-port.json", "address 2")
	put("provider-vault.bin", "vault 2")
	if usable, err := update.SettingsUsable(profile); usable || err != nil {
		t.Fatal("a newer format counts as usable", err)
	}
	if err := update.RestoreSettings(profile, began.Add(time.Hour), time.Now()); err == nil {
		t.Fatal("restored settings from before another update")
	}
	if err := update.RestoreSettings(profile, began, time.Now()); err != nil {
		t.Fatal(err)
	}
	if get("companion.json") != "old" || get("added.json") != "" || get("lan-remote.json") != "pairing 2" || get("local-port.json") != "address 2" || get("provider-vault.bin") != "vault 2" {
		t.Fatal(get("companion.json"), get("added.json"), get("lan-remote.json"), get("provider-vault.bin"))
	}
	if usable, _ := update.SettingsUsable(profile); !usable {
		t.Fatal("not usable after the restore")
	}
	if kept, _ := filepath.Glob(filepath.Join(profile, "backups", "settings-after-*", "companion.json")); len(kept) != 1 {
		t.Fatal("the newer settings were discarded")
	}
	for i := range 6 {
		if err := update.KeepSettings(profile, began.Add(time.Duration(i+2)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if kept, _ := filepath.Glob(filepath.Join(profile, "backups", "settings-before-*")); len(kept) != 3 {
		t.Fatal(kept)
	}
}
