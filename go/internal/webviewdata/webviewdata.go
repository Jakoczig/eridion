// Package webviewdata keeps the native window's browser data (WebView2 on
// Windows) inside ERIDION's own profile folder (22 December, final polish).
//
// Until then two folders existed in %APPDATA%: eridion-go, everything
// ERIDION itself stores (settings, databases, credentials, paired displays,
// portraits, atlases, logs), and one named after the executable
// (eridion-canonical.exe), which WebView2 creates when an application names
// no data folder: cookies, local storage and browser caches. Only the second
// one moves; nothing in eridion-go is touched.
//
// The migration copies, verifies, and only then uses the copy:
//
//  1. The browser's settings and storage (not its caches, which it rebuilds)
//     are copied to a staging folder beside the target.
//  2. Every copied file is read back and compared with its source.
//  3. The staging folder is renamed to <profile>/webview2, in one step.
//  4. A window that has loaded with the copy confirms it (Confirm).
//  5. The old folder is removed at a later start, and only if nothing changed
//     in it since: an older ERIDION may still use it.
//
// An interruption at any point leaves the old folder complete; the next
// start begins again. A failed copy keeps using the old folder. Existing
// data in the target is never overwritten.
package webviewdata

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

const (
	Folder  = "webview2"
	staging = ".webview2-migrating"
	// Record remembers the migration.
	Record = "webview2-migration.json"
	// browser is the folder WebView2 creates in its data folder.
	browser = "EBWebView"
	// maxBytes bounds a copy; browser settings and storage are far smaller.
	maxBytes = 1 << 30
)

// States of the record.
const (
	Fresh     = "fresh"     // there was no old folder
	Copied    = "copied"    // copied and verified, not yet used by a window
	Confirmed = "confirmed" // a window has loaded with it
	Cleaned   = "cleaned"   // the old folder was removed
	Kept      = "kept"      // the old folder changed since; it stays
)

type record struct {
	Version int    `json:"version"`
	State   string `json:"state"`
	Source  string `json:"source,omitempty"`
	At      string `json:"at"`
	Files   int    `json:"files,omitempty"`
	Bytes   int64  `json:"bytes,omitempty"`
}

// Result says which folder the window uses, and what happened.
type Result struct {
	Dir   string
	State string
	Files int
	Bytes int64
	// Err: the migration failed; Dir is the old folder and the next start
	// tries again.
	Err error
}

// Legacy names the folders WebView2 used by default, for this executable's
// name first and then the distributed one.
func Legacy(appData, executable string) []string {
	var out []string
	if !filepath.IsAbs(appData) {
		return nil
	}
	for _, name := range []string{filepath.Base(executable), "eridion-canonical.exe"} {
		dir := filepath.Join(appData, name)
		if strings.HasSuffix(strings.ToLower(name), ".exe") && !slices.ContainsFunc(out, func(v string) bool { return strings.EqualFold(v, dir) }) {
			out = append(out, dir)
		}
	}
	return out
}

// Prepare returns the window's data folder in profile, migrating the first
// legacy folder that holds browser data. The caller holds the profile's
// exclusive lock. now is time.Now (tests set it).
func Prepare(profile string, legacy []string, now func() time.Time) Result {
	target := filepath.Join(profile, Folder)
	r, known := load(profile)
	if known && r.State == Confirmed && usable(target) {
		return cleanup(profile, target, r, now)
	}
	if usable(target) {
		// Already in place (or created by an earlier start): never replaced.
		if !known {
			r = record{Version: 1, State: Fresh, At: stamp(now)}
			_ = save(profile, r)
		}
		return Result{Dir: target, State: r.State, Files: r.Files, Bytes: r.Bytes}
	}
	source := ""
	for _, dir := range legacy {
		if isDir(filepath.Join(dir, browser)) {
			source = dir
			break
		}
	}
	// An interrupted copy is ERIDION's own and incomplete: start again.
	stage := filepath.Join(profile, staging)
	if err := os.RemoveAll(stage); err != nil {
		return failed(source, target, err)
	}
	if source == "" {
		if err := os.MkdirAll(target, 0o700); err != nil {
			return Result{Dir: target, State: Fresh, Err: err}
		}
		_ = save(profile, record{Version: 1, State: Fresh, At: stamp(now)})
		return Result{Dir: target, State: Fresh}
	}
	files, bytes, err := copyVerified(source, stage)
	if err != nil {
		_ = os.RemoveAll(stage)
		return failed(source, target, err)
	}
	// An empty target may exist; anything else was handled above.
	if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return failed(source, target, err)
	}
	if err := os.Rename(stage, target); err != nil {
		return failed(source, target, err)
	}
	r = record{Version: 1, State: Copied, Source: source, At: stamp(now), Files: files, Bytes: bytes}
	if err := save(profile, r); err != nil {
		// The copy is complete and in place; without the record the old
		// folder is simply never removed.
		return Result{Dir: target, State: Copied, Files: files, Bytes: bytes, Err: err}
	}
	return Result{Dir: target, State: Copied, Files: files, Bytes: bytes}
}

func failed(source, target string, err error) Result {
	if source == "" {
		return Result{Dir: target, State: Fresh, Err: err}
	}
	return Result{Dir: source, State: "failed", Err: err}
}

// Confirm records that a window has loaded with the migrated data.
func Confirm(profile string, now func() time.Time) error {
	r, known := load(profile)
	if !known || r.State != Copied {
		return nil
	}
	r.State = Confirmed
	return save(profile, r)
}

// cleanup removes the old folder once the copy has been in use, unless
// something was written there after the copy.
func cleanup(profile, target string, r record, now func() time.Time) Result {
	out := Result{Dir: target, State: r.State, Files: r.Files, Bytes: r.Bytes}
	copied, err := time.Parse(time.RFC3339Nano, r.At)
	if err != nil || !removable(r.Source) {
		return out
	}
	if !isDir(r.Source) {
		r.State = Cleaned
	} else if changedSince(r.Source, copied) {
		r.State = Kept
	} else if err := os.RemoveAll(r.Source); err != nil {
		out.Err = err // in use or protected: tried again at the next start
		return out
	} else {
		r.State = Cleaned
	}
	out.State = r.State
	_ = save(profile, r)
	return out
}

// removable: only a folder named after an executable that holds nothing but
// the browser's own folder.
func removable(dir string) bool {
	if !filepath.IsAbs(dir) || !strings.HasSuffix(strings.ToLower(filepath.Base(dir)), ".exe") {
		return false
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.Name() != browser || !e.IsDir() || e.Type()&fs.ModeSymlink != 0 {
			return false
		}
	}
	return true
}

func changedSince(dir string, at time.Time) bool {
	changed := false
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !d.IsDir() && info.ModTime().After(at) {
			changed = true
			return fs.SkipAll
		}
		return nil
	})
	return changed || err != nil
}

// skipped: what the browser rebuilds by itself, and files that only mean
// something to the process that wrote them.
func skipped(rel string, dir bool) bool {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if dir {
		// Beside the profile (Default) are downloaded components, shader
		// caches and crash dumps.
		if len(parts) == 2 && parts[1] != "Default" {
			return true
		}
		switch parts[len(parts)-1] {
		case "Cache", "Code Cache", "GPUCache", "GrShaderCache", "ShaderCache", "DawnCache", "DawnGraphiteCache", "DawnWebGPUCache", "CacheStorage", "ScriptCache", "blob_storage", "Crashpad":
			return true
		}
		return false
	}
	name := parts[len(parts)-1]
	return name == "LOCK" || name == "lockfile" || strings.HasSuffix(name, ".tmp")
}

// copyVerified copies the browser data and compares every copy with its
// source. Links are never followed.
func copyVerified(source, stage string) (files int, total int64, err error) {
	sums := map[string][32]byte{}
	err = filepath.WalkDir(filepath.Join(source, browser), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if rel != browser && skipped(rel, d.IsDir()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(stage, rel), 0o700)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		n, sum, err := copyFile(path, filepath.Join(stage, rel), maxBytes-total)
		if err != nil {
			return err
		}
		files, total, sums[rel] = files+1, total+n, sum
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	for rel, sum := range sums {
		for _, root := range []string{stage, source} {
			got, err := sumFile(filepath.Join(root, rel))
			if err != nil {
				return 0, 0, err
			}
			if got != sum {
				return 0, 0, errors.New("browser data changed while it was copied")
			}
		}
	}
	return files, total, nil
}

func copyFile(from, to string, limit int64) (int64, [32]byte, error) {
	var sum [32]byte
	in, err := os.Open(from)
	if err != nil {
		return 0, sum, err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, sum, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(in, limit+1))
	if err == nil && n > limit {
		err = errors.New("browser data too large")
	}
	if err == nil {
		err = out.Sync()
	}
	if e := out.Close(); err == nil {
		err = e
	}
	copy(sum[:], h.Sum(nil))
	return n, sum, err
}

func sumFile(path string) ([32]byte, error) {
	var sum [32]byte
	f, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return sum, err
	}
	copy(sum[:], h.Sum(nil))
	return sum, nil
}

// usable: the folder exists and holds something.
func usable(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}

func isDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

func stamp(now func() time.Time) string { return now().UTC().Format(time.RFC3339Nano) }

func load(profile string) (record, bool) {
	raw, err := privatefs.Read(profile, Record)
	if err != nil {
		return record{}, false
	}
	var r record
	if json.Unmarshal(raw, &r) != nil || r.Version != 1 {
		return record{}, false
	}
	return r, true
}

func save(profile string, r record) error {
	raw, _ := json.Marshal(r)
	return privatefs.Write(profile, Record, raw)
}
