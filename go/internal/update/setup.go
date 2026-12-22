package update

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

// Install puts the application folder payload into the installation. The
// installers of both platforms use it, for a new installation, a repair and
// an upgrade, so that they are as safe to interrupt as an update.
func (r *Runner) Install(ctx context.Context, payload, profile string, older Older) (Manifest, error) {
	m, err := VerifyFolder(payload)
	if err != nil {
		return m, fail(CodeUntrusted, "The installer is damaged. Download it again.", err)
	}
	if m.OS != runtime.GOOS || m.Arch != runtime.GOARCH {
		return m, fail(CodeInstall, "This installer is for another system.", nil)
	}
	if err = os.MkdirAll(r.Root, 0o755); err != nil {
		return m, storage(err)
	}
	if !r.Valid() {
		// Only an empty folder becomes an installation: nothing of somebody
		// else's is ever mixed with it or removed with it.
		entries, err := os.ReadDir(r.Root)
		if err != nil {
			return m, storage(err)
		}
		if len(entries) > 0 {
			return m, fail(CodeInstall, "The installation folder is not empty. Choose another folder.", nil)
		}
		if err = r.Mark(); err != nil {
			return m, storage(err)
		}
	}
	release, err := r.waitLock(ctx)
	if err != nil {
		return m, err
	}
	defer release()
	if profile != "" && exists(profile) {
		idle, err := r.waitIdle(ctx, profile)
		if err != nil {
			return m, fail(CodeBusy, "ERIDION is running. Close it, also in the notification area, and try again.", err)
		}
		defer idle()
	}
	if current, err := ReadManifest(r.App()); err == nil && Newer(current.Version, m.Version) {
		switch development := inherited(r.App(), current, m.Version); {
		case development && older == RefuseOlder:
			return m, fail(CodeRenumbered, "The development build "+current.Version+" is installed. ERIDION's own version numbers begin with 1.0.0, so "+m.Version+" follows it.", nil)
		case !development && older != ReplaceAny:
			return m, fail(CodeOlder, "A newer version ("+current.Version+") is installed.", nil)
		}
		r.Log("update.replaced", current.Version+" is replaced by "+m.Version+", as the player asked")
	}
	r.at("copy")
	if err = discard(r.next()); err == nil {
		err = copyFolder(payload, r.next())
	}
	if err != nil {
		_ = discard(r.next())
		return m, storage(err)
	}
	if _, err = VerifyFolder(r.next()); err != nil {
		return m, fail(CodeInstall, "The files could not be copied correctly.", err)
	}
	if err = r.exchange(Transaction{ID: "setup", Version: m.Version, Profile: profile}); err != nil {
		_ = discard(r.next())
		_ = r.clear()
		return m, err
	}
	launcher := filepath.Join(r.App(), launcherFolder, LauncherName(runtime.GOOS))
	if err = replaceFile(launcher, r.Launcher()); err != nil {
		return m, fail(CodeInstall, "The launcher could not be installed.", err)
	}
	_ = discard(r.failed())
	return m, r.clear()
}

// CodeOlder: the installer holds an older version than the installed one.
const CodeOlder = "older"

// Remove deletes the installation, by the names it uses. Whatever else is in
// the folder stays. Player data is elsewhere and is not touched.
func (r *Runner) Remove(ctx context.Context, profile string) error {
	if !r.Valid() {
		return fail(CodeInstall, "ERIDION is not installed here.", nil)
	}
	release, err := r.waitLock(ctx)
	if err != nil {
		return err
	}
	if profile != "" && exists(profile) {
		idle, err := r.waitIdle(ctx, profile)
		if err != nil {
			release()
			return fail(CodeBusy, "ERIDION is running. Close it, also in the notification area, and try again.", err)
		}
		defer idle()
	}
	for _, dir := range []string{r.App(), r.Previous(), r.next(), r.failed()} {
		err = errors.Join(err, discard(dir))
	}
	release()
	err = errors.Join(err, discard(r.Update()), os.Remove(r.Launcher()), os.Remove(filepath.Join(r.Root, installMark)))
	if err != nil {
		return fail(CodeInstall, "Some files are in use and could not be removed.", err)
	}
	_ = os.Remove(r.Root) // only if nothing else is in it
	return nil
}

func copyFolder(from, to string) error {
	m, err := ReadManifest(from)
	if err != nil {
		return err
	}
	if err = os.Mkdir(to, 0o755); err != nil {
		return err
	}
	for _, f := range append([]ManifestFile{{Path: manifestName}}, m.Files...) {
		target := filepath.Join(to, filepath.FromSlash(f.Path))
		if err = os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if f.Executable {
			mode = 0o755
		}
		if err = copyFile(filepath.Join(from, filepath.FromSlash(f.Path)), target, mode); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(from, to string, mode os.FileMode) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Sync(), out.Close())
}

// replaceFile replaces to by a copy of from in one step.
func replaceFile(from, to string) error {
	temp := to + ".new"
	_ = os.Remove(temp)
	err := copyFile(from, temp, 0o755)
	if err == nil {
		err = move(temp, to)
	}
	if err != nil {
		_ = os.Remove(temp)
	}
	return err
}
