package webviewdata

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func read(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		rel, _ := filepath.Rel(root, path)
		out[filepath.ToSlash(rel)] = string(raw)
		return err
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return out
}

var kept = map[string]string{
	"EBWebView/Local State":                                "key",
	"EBWebView/Default/Preferences":                        "{}",
	"EBWebView/Default/Local Storage/leveldb/000003.log":   "theme",
	"EBWebView/Default/Network/Cookies":                    "cookies",
	"EBWebView/Default/Service Worker/Database/000003.log": "worker",
}

func legacyFixture(t *testing.T) (profile, legacy string) {
	t.Helper()
	appData := t.TempDir()
	profile, legacy = filepath.Join(appData, "eridion-go"), filepath.Join(appData, "eridion-canonical.exe")
	if err := privatefs.Prepare(profile); err != nil {
		t.Fatal(err)
	}
	write(t, profile, map[string]string{"providers.json": "consent", "daedalus.sqlite": "history", "galaxy-atlas-v2/state.json": "atlas", "avatar-1.png": "portrait", "lan-remote.json": "displays"})
	write(t, legacy, kept)
	write(t, legacy, map[string]string{
		"EBWebView/Default/Cache/Cache_Data/data_0":                 "cache",
		"EBWebView/Default/Code Cache/js/index":                     "cache",
		"EBWebView/Default/Local Storage/leveldb/LOCK":              "",
		"EBWebView/Default/Service Worker/CacheStorage/x/index.txt": "cache",
		"EBWebView/GrShaderCache/data_0":                            "cache",
		"EBWebView/WidevineCdm/manifest.json":                       "component",
	})
	return profile, legacy
}

func clock(at time.Time) func() time.Time { return func() time.Time { return at } }

// The whole life of a migration over four starts: copied, confirmed by a
// window, the old folder removed, and nothing more to do.
func TestMigrationCopiesConfirmsAndThenCleansUp(t *testing.T) {
	profile, legacy := legacyFixture(t)
	before, own := read(t, legacy), read(t, profile)
	at := time.Now().Add(time.Minute)
	r := Prepare(profile, []string{legacy}, clock(at))
	target := filepath.Join(profile, Folder)
	if r.Err != nil || r.Dir != target || r.State != Copied || r.Files != len(kept) {
		t.Fatalf("%+v", r)
	}
	if got := read(t, target); !maps.Equal(got, kept) {
		t.Fatalf("migrated: %v", slices.Sorted(maps.Keys(got)))
	}
	if !maps.Equal(before, read(t, legacy)) {
		t.Fatal("the old folder changed")
	}
	now := read(t, profile)
	for name, content := range own {
		if now[name] != content {
			t.Fatalf("%s changed", name)
		}
	}
	// A second start before any window loaded: nothing is removed.
	if r = Prepare(profile, []string{legacy}, clock(at)); r.State != Copied || r.Dir != target || len(read(t, legacy)) != len(before) {
		t.Fatalf("unconfirmed: %+v", r)
	}
	if err := Confirm(profile, clock(at)); err != nil {
		t.Fatal(err)
	}
	write(t, target, map[string]string{"EBWebView/Default/Local Storage/leveldb/000003.log": "newer theme"})
	if r = Prepare(profile, []string{legacy}, clock(at)); r.State != Cleaned || r.Err != nil {
		t.Fatalf("clean-up: %+v", r)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatal("the old folder is still there")
	}
	if r = Prepare(profile, []string{legacy}, clock(at)); r.State != Cleaned || r.Dir != target || read(t, target)["EBWebView/Default/Local Storage/leveldb/000003.log"] != "newer theme" {
		t.Fatalf("later starts: %+v", r)
	}
}

// Interrupted at each point: the old folder stays complete and the next
// start finishes the migration.
func TestInterruptedMigrationStartsAgain(t *testing.T) {
	t.Run("while copying", func(t *testing.T) {
		profile, legacy := legacyFixture(t)
		write(t, filepath.Join(profile, staging), map[string]string{"EBWebView/Default/Preferences": "half", "EBWebView/Default/unknown": "x"})
		r := Prepare(profile, []string{legacy}, time.Now)
		if r.State != Copied || !maps.Equal(read(t, r.Dir), kept) {
			t.Fatalf("%+v", r)
		}
		if _, err := os.Stat(filepath.Join(profile, staging)); !os.IsNotExist(err) {
			t.Fatal("staging left behind")
		}
	})
	t.Run("after the rename, before the record", func(t *testing.T) {
		profile, legacy := legacyFixture(t)
		if r := Prepare(profile, []string{legacy}, time.Now); r.State != Copied {
			t.Fatalf("%+v", r)
		}
		if err := privatefs.Remove(profile, Record); err != nil {
			t.Fatal(err)
		}
		r := Prepare(profile, []string{legacy}, time.Now)
		_ = Confirm(profile, time.Now)
		if again := Prepare(profile, []string{legacy}, time.Now); r.State != Fresh || !maps.Equal(read(t, again.Dir), kept) {
			t.Fatalf("%+v %+v", r, again)
		}
		if len(read(t, legacy)) == 0 {
			t.Fatal("an unrecorded migration removed the old folder")
		}
	})
}

// A copy that cannot be completed keeps the old folder in use; the next
// start tries again.
func TestFailedMigrationKeepsTheOldFolder(t *testing.T) {
	profile, legacy := legacyFixture(t)
	blocked := filepath.Join(legacy, "EBWebView", "Default", "Preferences")
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a file this user cannot read")
	}
	if err := os.Chmod(blocked, 0); err != nil {
		t.Fatal(err)
	}
	r := Prepare(profile, []string{legacy}, time.Now)
	if r.Err == nil || r.Dir != legacy || r.State != "failed" {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(filepath.Join(profile, Folder)); !os.IsNotExist(err) {
		t.Fatal("an incomplete copy is in use")
	}
	if err := os.Chmod(blocked, 0o600); err != nil {
		t.Fatal(err)
	}
	if r = Prepare(profile, []string{legacy}, time.Now); r.State != Copied || !maps.Equal(read(t, r.Dir), kept) {
		t.Fatalf("retry: %+v", r)
	}
}

// Existing data in the new place wins; the old folder is left alone.
func TestExistingDataIsNeverOverwritten(t *testing.T) {
	profile, legacy := legacyFixture(t)
	write(t, filepath.Join(profile, Folder), map[string]string{"EBWebView/Local State": "mine"})
	for range 2 {
		if r := Prepare(profile, []string{legacy}, time.Now); r.Dir != filepath.Join(profile, Folder) || r.State != Fresh {
			t.Fatalf("%+v", r)
		}
		_ = Confirm(profile, time.Now)
	}
	if read(t, filepath.Join(profile, Folder))["EBWebView/Local State"] != "mine" || len(read(t, legacy)) == 0 {
		t.Fatal("overwritten or removed")
	}
}

// An older ERIDION used its folder after the copy: it stays.
func TestAChangedOldFolderStays(t *testing.T) {
	profile, legacy := legacyFixture(t)
	if r := Prepare(profile, []string{legacy}, clock(time.Now().Add(-time.Hour))); r.State != Copied {
		t.Fatalf("%+v", r)
	}
	_ = Confirm(profile, time.Now)
	if r := Prepare(profile, []string{legacy}, time.Now); r.State != Kept || len(read(t, legacy)) == 0 {
		t.Fatalf("%+v", r)
	}
	if r := Prepare(profile, []string{legacy}, time.Now); r.State != Kept || len(read(t, legacy)) == 0 {
		t.Fatalf("later: %+v", r)
	}
	// Anything that is not only browser data is never removed either.
	profile, legacy = legacyFixture(t)
	write(t, legacy, map[string]string{"notes.txt": "mine"})
	Prepare(profile, []string{legacy}, clock(time.Now().Add(time.Hour)))
	_ = Confirm(profile, time.Now)
	Prepare(profile, []string{legacy}, time.Now)
	if read(t, legacy)["notes.txt"] != "mine" {
		t.Fatal("a foreign file was removed")
	}
}

func TestNewAndIsolatedProfiles(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "isolated")
	if err := privatefs.Prepare(profile); err != nil {
		t.Fatal(err)
	}
	r := Prepare(profile, nil, time.Now)
	if r.Err != nil || r.State != Fresh || r.Dir != filepath.Join(profile, Folder) {
		t.Fatalf("%+v", r)
	}
	if info, err := os.Stat(r.Dir); err != nil || !info.IsDir() {
		t.Fatal(err)
	}
}

func TestLegacyFolders(t *testing.T) {
	root := t.TempDir()
	if got := Legacy(root, filepath.Join("x", "Eridion-Canonical.EXE")); len(got) != 1 || !strings.EqualFold(filepath.Base(got[0]), "eridion-canonical.exe") {
		t.Fatal(got)
	}
	if got := Legacy(root, "renamed.exe"); len(got) != 2 || filepath.Base(got[0]) != "renamed.exe" {
		t.Fatal(got)
	}
	if Legacy("", "x.exe") != nil || len(Legacy(root, "eridion")) != 1 {
		t.Fatal("unexpected folders")
	}
}
