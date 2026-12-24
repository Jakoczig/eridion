package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// Process is a started application.
type Process interface {
	// Done is closed when it has ended; Code is then its exit code.
	Done() <-chan struct{}
	Code() int
}

// DataState: whether a version of the application can use the player's data.
type DataState int

const (
	DataUsable DataState = iota
	DataNewer            // written by a newer version; must be restored first
	DataUnknown
)

// Runner is the launcher program's work. Everything outside the
// installation folder is a hook, so that every interruption can be tested.
type Runner struct {
	Layout
	// Start runs the application with extra environment variables.
	Start func(program string, args, env []string) (Process, error)
	// CheckData asks program, a version of the application, about profile.
	CheckData func(program, profile string) DataState
	// RestoreData lets program put back what was kept before the update.
	// It keeps the newer data beside it.
	RestoreData func(program, profile string, since string) error
	Log         func(event, text string)

	Close time.Duration // how long the application may take to end
	Trial time.Duration // how long a new version may take to start
	// step is called before each change (tests interrupt there).
	step   func(string)
	source *Source // tests; otherwise this program's own trust root
}

func (r *Runner) at(name string) {
	if r.step != nil {
		r.step(name)
	}
}

// Run brings the installation into order and starts the application. With
// apply it first installs the update that the player approved.
func (r *Runner) Run(ctx context.Context, args []string, apply bool) error {
	release, err := r.waitLock(ctx)
	if err != nil {
		return err
	}
	defer release()
	t, err := r.transaction()
	if err != nil {
		// The record says what was being done; without it the folders do.
		r.Log("update.record", err.Error())
		t = Transaction{ID: "damaged", State: stateSwap}
	}
	switch t.State {
	case stateApproved:
		if !apply {
			r.abandon(t, "The installation did not begin.")
			break
		}
		if err := r.install(ctx, t); err != nil {
			r.Log("update.install", err.Error())
			r.abandon(t, reason(err))
			args = t.Args
			break
		}
		return r.trial(ctx, t.ID)
	case stateSwap:
		done, err := r.recoverSwap(t)
		if err != nil {
			return err
		}
		if done {
			return r.trial(ctx, t.ID)
		}
	case stateTrial:
		return r.trial(ctx, t.ID)
	case stateRollback:
		return r.rollback(ctx, t)
	}
	if err := r.repair(); err != nil {
		return err
	}
	_, err = r.Start(r.Program(), args, nil)
	return err
}

func (r *Runner) waitLock(ctx context.Context) (func(), error) {
	for until := time.Now().Add(r.Close); ; {
		release, err := r.Lock()
		if err == nil || time.Now().After(until) || ctx.Err() != nil {
			return release, err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func reason(err error) string {
	var coded *Error
	if errors.As(err, &coded) {
		return coded.Text
	}
	return "The update could not be installed."
}

// abandon ends an update that changed nothing.
func (r *Runner) abandon(t Transaction, why string) {
	_ = discard(r.next())
	r.report(t, OutcomeAbandoned, why)
	if err := r.clear(); err != nil {
		r.Log("update.record", err.Error())
	}
}

// install verifies the package from this program's own trust root, unpacks
// it beside the application and exchanges the two folders.
func (r *Runner) install(ctx context.Context, t Transaction) error {
	idle, err := r.waitIdle(ctx, t.Profile)
	if err != nil {
		return err
	}
	defer idle()
	source := r.source
	if source == nil {
		source, err = OpenSource(r.Metadata(), nil)
	}
	if err != nil || source == nil {
		return fail(CodeUntrusted, "This installation has no update source.", err)
	}
	release, data, err := source.staged(ctx, filepath.Join(r.Update(), t.Package), t.Version)
	if err != nil {
		return err
	}
	current, err := ReadManifest(r.App())
	if err != nil {
		return fail(CodeInstall, "The installed version could not be read. Install ERIDION again.", err)
	}
	if !Newer(release.Version, current.Version) {
		return fail(CodeUntrusted, "The update is not newer than the installed version.", nil)
	}
	r.at("unpack")
	if err = discard(r.next()); err != nil {
		return storage(err)
	}
	if _, err = unpack(data, release.ReleaseInfo, r.next()); err != nil {
		if isStorage(err) {
			return storage(err)
		}
		return fail(CodeUntrusted, "The update package is damaged and was not installed.", err)
	}
	if err = r.exchange(t); err != nil {
		return err
	}
	t.State, t.Attempts = stateTrial, 0
	if err = r.save(t); err != nil {
		r.Log("update.record", err.Error()) // the folders tell the rest
	}
	return nil
}

// exchange puts the unpacked version in place of the application and keeps
// the application as the previous version, if it is intact. On an error the
// application is what it was.
func (r *Runner) exchange(t Transaction) error {
	t.State = stateSwap
	if err := r.save(t); err != nil {
		return storage(err)
	}
	if exists(r.App()) {
		aside := r.Previous()
		if _, err := VerifyFolder(r.App()); err != nil {
			r.Log("update.current", err.Error())
			aside = r.failed() // damaged: worth nothing as a previous version
		}
		r.at("remove previous")
		if err := discard(aside); err != nil {
			return fail(CodeInstall, "The installation folder is in use. Nothing was changed.", err)
		}
		r.at("set aside")
		if err := move(r.App(), aside); err != nil {
			return fail(CodeInstall, "ERIDION's folder is in use. Nothing was changed.", err)
		}
		r.at("put in place")
		if err := move(r.next(), r.App()); err != nil {
			if back := move(aside, r.App()); back != nil {
				r.Log("update.restore", back.Error())
			}
			return fail(CodeInstall, "The new version could not be put in place. The installed version was kept.", err)
		}
	} else if err := move(r.next(), r.App()); err != nil {
		return fail(CodeInstall, "ERIDION could not be put in place.", err)
	}
	r.at("swapped")
	return nil
}

func isStorage(err error) bool {
	var p *os.PathError
	return errors.As(err, &p) || diskFull(err)
}

// waitIdle waits until the application has ended, and keeps it from
// starting while the folders are exchanged.
func (r *Runner) waitIdle(ctx context.Context, profile string) (func(), error) {
	if !filepath.IsAbs(profile) {
		return nil, fail(CodeInstall, "The update request is invalid.", nil)
	}
	for until := time.Now().Add(r.Close); ; {
		release, err := privatefs.Lock(profile)
		if err == nil {
			return release, nil
		}
		if time.Now().After(until) || ctx.Err() != nil {
			return nil, fail(CodeBusy, "ERIDION did not close in time, so the update was not installed.", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// recoverSwap finishes or undoes an interrupted exchange. It reports whether
// the new version is in place.
func (r *Runner) recoverSwap(t Transaction) (bool, error) {
	app, next := exists(r.App()), exists(r.next())
	switch {
	case app && !next && t.Version != "" && r.isVersion(r.App(), t.Version):
		t.State, t.Attempts = stateTrial, 0
		return true, r.save(t)
	case !app:
		// The version that was being replaced, or whichever is intact.
		if err := r.repair(); err != nil {
			return false, err
		}
	}
	r.abandon(t, "The installation was interrupted. The installed version was kept.")
	return false, nil
}

func (r *Runner) isVersion(dir, version string) bool {
	m, err := VerifyFolder(dir)
	return err == nil && m.Version == version
}

// repair handles folders without a record, whatever happened to it.
func (r *Runner) repair() error {
	if exists(r.App()) {
		return nil
	}
	for _, dir := range []string{r.Previous(), r.next(), r.failed()} {
		if _, err := VerifyFolder(dir); err == nil {
			r.Log("update.repair", "The application folder was restored from "+filepath.Base(dir))
			return move(dir, r.App())
		}
	}
	return fail(CodeInstall, "ERIDION's application folder is missing. Install ERIDION again; your data is kept.", nil)
}

const maxAttempts = 2

// trial starts the new version and waits until it confirms that it works.
// A version that ends without doing so is replaced by the previous one.
func (r *Runner) trial(ctx context.Context, id string) error {
	t, err := r.transaction()
	if err != nil || t.State != stateTrial {
		t = Transaction{ID: id, State: stateTrial}
	}
	if r.confirmed(t) {
		// It worked, and only this program was ended before it could note so.
		if err := r.accept(t); err != nil {
			return err
		}
		_, err := r.Start(r.Program(), t.Args, nil)
		return err
	}
	if t.Attempts >= maxAttempts {
		return r.undo(ctx, t, "The new version did not start.")
	}
	t.Attempts++
	if err := r.save(t); err != nil {
		r.Log("update.record", err.Error())
	}
	r.at("start new")
	process, err := r.Start(r.Program(), t.Args, []string{ConfirmVariable + "=" + t.ID})
	if err != nil {
		r.Log("update.trial", err.Error())
		return r.undo(ctx, t, "The new version could not be started.")
	}
	timeout := time.NewTimer(r.Trial)
	defer timeout.Stop()
	poll := time.NewTicker(200 * time.Millisecond)
	defer poll.Stop()
	ended := process.Done()
	for {
		if r.confirmed(t) {
			r.at("confirmed")
			return r.accept(t)
		}
		select {
		case <-ended:
			if r.confirmed(t) {
				continue
			}
			if process.Code() == 0 {
				return nil // closed by the player: tried again next time
			}
			if t.Profile != "" && r.inUse(t.Profile) {
				// It ended because it already runs, started earlier; that one
				// has to confirm.
				ended = nil
				continue
			}
			return r.undo(ctx, t, "The new version ended while starting.")
		case <-timeout.C:
			// It still runs: ending it could interrupt its work. The next
			// start decides.
			r.Log("update.trial", "The new version has not confirmed its start yet")
			return nil
		case <-poll.C:
		case <-ctx.Done():
			return nil
		}
	}
}

func (r *Runner) confirmed(t Transaction) bool {
	raw, err := os.ReadFile(r.file(healthyName))
	return err == nil && string(raw) == t.ID
}

// accept completes an update.
func (r *Runner) accept(t Transaction) error {
	r.report(t, OutcomeInstalled, "")
	if t.Package != "" {
		_ = os.Remove(r.file(t.Package))
	}
	err := r.clear()
	_ = os.Remove(r.file(healthyName))
	return err
}

func (r *Runner) inUse(profile string) bool {
	release, err := privatefs.Lock(profile)
	if err != nil {
		return true
	}
	release()
	return false
}

// undo goes back to the previous version, if that version can use the data.
func (r *Runner) undo(ctx context.Context, t Transaction, why string) error {
	t.Reason = why
	previous := filepath.Join(r.Previous(), AppName(runtime.GOOS))
	if _, err := VerifyFolder(r.Previous()); err != nil {
		r.report(t, OutcomeKept, why+" The previous version is not available.")
		_ = r.clear()
		return fail(CodeInstall, why+" The previous version is not available. Install ERIDION again; your data is kept.", err)
	}
	if t.Profile != "" {
		idle, err := r.waitIdle(ctx, t.Profile)
		if err != nil {
			return err
		}
		idle()
		if r.CheckData(previous, t.Profile) != DataUsable {
			if why == requested {
				// Going back later would lose what was recorded since.
				return fail(CodeInstall, "Your data was converted by the installed version, so the previous version cannot use it. Nothing was changed.", nil)
			}
			if err := r.RestoreData(previous, t.Profile, t.Started); err != nil {
				r.Log("update.data", err.Error())
				r.report(t, OutcomeKept, why+" Your data was already converted and no copy of the earlier format was found, so the previous version was not restored.")
				_ = r.clear()
				return fail(CodeInstall, why+" Your data was already converted for it and is kept. Install the newest version of ERIDION.", err)
			}
		}
	}
	t.State = stateRollback
	if err := r.save(t); err != nil {
		return storage(err)
	}
	return r.rollback(ctx, t)
}

// rollback exchanges the folders back; it can be repeated from any point.
func (r *Runner) rollback(_ context.Context, t Transaction) error {
	if exists(r.Previous()) {
		if exists(r.App()) {
			r.at("set failed aside")
			if err := errors.Join(discard(r.failed()), move(r.App(), r.failed())); err != nil {
				return fail(CodeInstall, "The previous version could not be restored because ERIDION's folder is in use. Restart the computer and start ERIDION again.", err)
			}
		}
		r.at("restore previous")
		if err := move(r.Previous(), r.App()); err != nil {
			return fail(CodeInstall, "The previous version could not be restored. Restart the computer and start ERIDION again.", err)
		}
	}
	r.at("restored")
	if err := r.repair(); err != nil {
		return err
	}
	if t.Reason != requested {
		r.refuse(t.Version)
	}
	r.report(t, OutcomeRestored, t.Reason)
	if t.Package != "" {
		_ = os.Remove(r.file(t.Package))
	}
	if err := r.clear(); err != nil {
		r.Log("update.record", err.Error())
	}
	_ = discard(r.failed())
	_, err := r.Start(r.Program(), t.Args, nil)
	return err
}

const requested = "You restored the previous version."

// RestorePrevious goes back to the version before the last update on the
// player's request, with the same checks as after a failed start.
func (r *Runner) RestorePrevious(ctx context.Context, profile string, args []string) error {
	release, err := r.waitLock(ctx)
	if err != nil {
		return err
	}
	defer release()
	if t, err := r.transaction(); err != nil || t.State != "" {
		return fail(CodeBusy, "An update is not finished. Start ERIDION once, then try again.", err)
	}
	was, err := ReadManifest(r.Previous())
	if err != nil {
		return fail(CodeInstall, "There is no previous version to restore.", err)
	}
	now, _ := ReadManifest(r.App())
	return r.undo(ctx, Transaction{ID: "restore", Version: now.Version, From: was.Version, Profile: profile, Args: args, Started: ""}, requested)
}
