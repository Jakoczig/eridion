package update_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/theupdateframework/go-tuf/v2/metadata"

	"github.com/Jakoczig/eridion/go/internal/releasetool"
	"github.com/Jakoczig/eridion/go/internal/update"
)

const revision = "0123456789abcdef0123456789abcdef01234567"

// program is the smallest file that is a 64-bit program of system.
func program(system, tag string) []byte {
	b := make([]byte, 512)
	if system == "windows" {
		copy(b, "MZ")
		binary.LittleEndian.PutUint32(b[0x3c:], 0x80)
		copy(b[0x80:], "PE\x00\x00")
		binary.LittleEndian.PutUint16(b[0x84:], 0x8664)
		return append(b, tag...)
	}
	copy(b, "\x7fELF\x02\x01\x01")
	binary.LittleEndian.PutUint16(b[16:], 3)  // shared object
	binary.LittleEndian.PutUint16(b[18:], 62) // x86-64
	binary.LittleEndian.PutUint32(b[20:], 1)
	binary.LittleEndian.PutUint16(b[52:], 64)
	return append(b, tag...)
}

// folder writes an application folder of a version.
func folder(t testing.TB, system, version string) string {
	t.Helper()
	dir := t.TempDir()
	for name, isProgram := range update.PackageFiles(system) {
		data := []byte(name + " of " + version)
		if isProgram {
			data = program(system, name+version)
		}
		if name == "BUILD-IDENTITY.json" {
			data, _ = json.Marshal(map[string]any{"product": "ERIDION", "version": version + "+0123456789ab", "revision": revision, "target": map[string]string{"os": system, "arch": "amd64"}})
		}
		write(t, filepath.Join(dir, filepath.FromSlash(name)), data)
	}
	return dir
}

func write(t testing.TB, path string, data []byte) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, data, 0o755)); err != nil {
		t.Fatal(err)
	}
}

func pack(t testing.TB, system, version string) releasetool.Package {
	t.Helper()
	var out bytes.Buffer
	m, err := update.Pack(folder(t, system, version), update.Manifest{Version: version, Revision: revision, OS: system, Arch: "amd64", DataFormat: 1}, &out)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "package.zip")
	write(t, file, out.Bytes())
	return releasetool.Package{Info: update.Describe(m, "2026-12-22", "", []string{"Synthetic release " + version}), File: file}
}

// origin is a synthetic repository behind an HTTP server that can fail.
type origin struct {
	t      testing.TB
	repo   releasetool.Repository
	keys   map[string]*releasetool.Key
	root   []byte
	server *httptest.Server
	mu     sync.Mutex
	change func(w http.ResponseWriter, r *http.Request) bool // true: answered
	seen   []string
}

func newOrigin(t testing.TB) *origin {
	t.Helper()
	o := &origin{t: t, repo: releasetool.Repository{Dir: t.TempDir()}, keys: map[string]*releasetool.Key{}}
	roles := map[string]releasetool.Role{}
	for _, name := range metadata.TOP_LEVEL_ROLE_NAMES {
		o.keys[name] = newKey(t)
		roles[name] = releasetool.Role{Keys: []ed25519.PublicKey{o.keys[name].Public()}, Threshold: 1}
	}
	o.sign(must(o.repo.NewRoot(roles)))
	o.root = must(os.ReadFile(filepath.Join(o.repo.Dir, "metadata/1.root.json")))
	files := http.FileServer(http.Dir(o.repo.Dir))
	o.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.mu.Lock()
		o.seen = append(o.seen, r.URL.Path)
		change := o.change
		o.mu.Unlock()
		if change == nil || !change(w, r) {
			files.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(o.server.Close)
	return o
}

func newKey(t testing.TB) *releasetool.Key {
	t.Helper()
	k, err := releasetool.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func (o *origin) check(err error) {
	o.t.Helper()
	if err != nil {
		o.t.Fatal(err)
	}
}

func (o *origin) sign(name string) {
	o.t.Helper()
	role := strings.TrimSuffix(name[strings.Index(name, ".")+1:], ".json")
	o.check(o.repo.Sign(name, o.keys[role]))
}

func (o *origin) refresh() {
	o.t.Helper()
	o.check(o.repo.Refresh(o.keys["snapshot"], o.keys["timestamp"]))
}

func (o *origin) publish(change releasetool.Change) {
	o.t.Helper()
	name, err := o.repo.NewTargets(change)
	o.check(err)
	o.sign(name)
	o.refresh()
}

func (o *origin) answer(change func(http.ResponseWriter, *http.Request) bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.change = change
}

func (o *origin) source(dir string) *update.Source {
	o.t.Helper()
	s, err := update.NewSource(o.root, o.server.URL+"/", dir, o.server.Client())
	o.check(err)
	return s
}

// computer is one installation with its manager.
type computer struct {
	t       testing.TB
	o       *origin
	layout  update.Layout
	profile string
	m       *update.Manager
	busy    string
	quits   atomic.Int32
	started []string
	free    int64
}

func install(t testing.TB, o *origin, version string) *computer {
	t.Helper()
	c := &computer{t: t, o: o, layout: update.Layout{Root: filepath.Join(t.TempDir(), "ERIDION")}, profile: filepath.Join(t.TempDir(), "eridion-go"), free: 1 << 40}
	if err := os.Mkdir(c.profile, 0o700); err != nil {
		t.Fatal(err)
	}
	r := &update.Runner{Layout: c.layout, Log: func(string, string) {}, Close: time.Second}
	payload := folder(t, runtime.GOOS, version)
	addManifest(t, payload, runtime.GOOS, version)
	if _, err := r.Install(context.Background(), payload, "", update.RefuseOlder); err != nil {
		t.Fatal(err)
	}
	c.open(version)
	return c
}

// addManifest makes a payload folder as installers carry it.
func addManifest(t testing.TB, dir, system, version string) {
	t.Helper()
	m, err := update.Pack(dir, update.Manifest{Version: version, Revision: revision, OS: system, Arch: "amd64", DataFormat: 1}, new(bytes.Buffer))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(m)
	write(t, filepath.Join(dir, "MANIFEST.json"), raw)
}

// open starts the version's manager, as a start of the application does.
func (c *computer) open(version string) {
	c.t.Helper()
	options := update.Options{Version: version + "+0123456789ab", Profile: c.profile, Layout: &c.layout, Args: []string{"--data-dir", c.profile},
		Busy: func() string { return c.busy }, Quit: func() { c.quits.Add(1) },
		Launch: func(program string, args []string) error {
			c.started = append(c.started, filepath.Base(program)+" "+strings.Join(args, " "))
			return nil
		}}
	options.SetSource(c.o.source(c.layout.Metadata()))
	options.SetFree(func(string) (int64, error) { return c.free, nil })
	m, err := update.New(options)
	if err != nil {
		c.t.Fatal(err)
	}
	c.m = m
	c.t.Cleanup(m.Close)
}

func (c *computer) wait(what string, ok func(update.State) bool) update.State {
	c.t.Helper()
	for until := time.Now().Add(20 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		s := c.m.State()
		if ok(s) {
			return s
		}
		if time.Now().After(until) {
			c.t.Fatalf("%s: %+v %+v", what, s, s.Error)
		}
	}
}

func settled(s update.State) bool {
	return s.Phase != update.PhaseChecking && s.Phase != update.PhaseDownloading
}

func (c *computer) check() update.State {
	c.t.Helper()
	if err := c.m.Check(); err != nil {
		c.t.Fatal(err)
	}
	return c.wait("check", settled)
}

func (c *computer) download() update.State {
	c.t.Helper()
	if err := c.m.Download(); err != nil {
		c.t.Fatal(err)
	}
	return c.wait("download", settled)
}

func code(s update.State) string {
	if s.Error == nil {
		return ""
	}
	return s.Error.Code
}

func other() string {
	if runtime.GOOS == "windows" {
		return "linux"
	}
	return "windows"
}

func TestDiscoveryDownloadAndHandover(t *testing.T) {
	o := newOrigin(t)
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "1.1.0-rc.1"), pack(t, other(), "1.3.0")}})
	c := install(t, o, "1.1.0-g4h")
	s := c.check()
	if s.Phase != update.PhaseAvailable || s.Offer.Version != "1.1.0-rc.1" || s.Offer.Size == 0 || len(s.Offer.Notes) != 1 || s.Checked == "" {
		t.Fatalf("%+v %+v", s, s.Error)
	}
	for _, path := range o.seen {
		if strings.Contains(path, "/targets/") {
			t.Fatal("a check downloaded a package")
		}
	}
	if err := c.m.Install(); err == nil {
		t.Fatal("installed before it was downloaded")
	}
	if s = c.download(); s.Phase != update.PhaseReady {
		t.Fatalf("%+v %+v", s, s.Error)
	}
	c.busy = "Synthetic work is running"
	if err := c.m.Install(); err == nil || err.Error() != c.busy || c.quits.Load() != 0 {
		t.Fatalf("installed over running work: %v", err)
	}
	c.busy = ""
	// A later start finds the package again, without another download.
	c.open("1.1.0-g4h")
	if s = c.check(); s.Phase != update.PhaseReady {
		t.Fatalf("%+v", s)
	}
	if err := c.m.Install(); err != nil {
		t.Fatal(err)
	}
	c.wait("hand over", func(update.State) bool { return c.quits.Load() == 1 })
	tx, err := c.layout.Transaction()
	if err != nil || tx.State != "approved" || tx.Version != "1.1.0-rc.1" || !slices.Equal(tx.Args, []string{"--data-dir", c.profile}) {
		t.Fatalf("%+v %v", tx, err)
	}
	if len(c.started) != 1 || c.started[0] != update.LauncherName(runtime.GOOS)+" --apply-update" {
		t.Fatal(c.started)
	}
	if kept, _ := filepath.Glob(filepath.Join(c.profile, "backups", "settings-before-*")); len(kept) != 1 {
		t.Fatal("the settings were not kept before the update")
	}
}

func TestPreferences(t *testing.T) {
	o := newOrigin(t)
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.0")}})
	c := install(t, o, "1.0.0")
	if !c.m.State().Automatic {
		t.Fatal("automatic checks are not on by default")
	}
	if err := c.m.SetAutomatic(false); err != nil {
		t.Fatal(err)
	}
	c.open("1.0.0")
	o.seen = nil
	c.m.CheckAtStart()
	if c.m.State().Automatic || c.m.State().Phase != update.PhaseIdle || len(o.seen) != 0 {
		t.Fatal("checked although the player switched it off")
	}
	_ = c.m.SetAutomatic(true)
	c.m.CheckAtStart()
	if s := c.wait("automatic check", settled); s.Phase != update.PhaseAvailable || s.Offer.Postponed {
		t.Fatalf("%+v", s)
	}
	if err := c.m.Postpone(); err != nil {
		t.Fatal(err)
	}
	c.open("1.0.0")
	if s := c.check(); !s.Offer.Postponed || s.Phase != update.PhaseAvailable {
		t.Fatalf("a postponed version must stay available: %+v", s.Offer)
	}
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.1")}})
	if s := c.check(); s.Offer.Version != "2.0.1" || s.Offer.Postponed {
		t.Fatalf("a newer version is offered again: %+v", s.Offer)
	}
}

// What must never be offered.
func TestUnsuitableReleases(t *testing.T) {
	o := newOrigin(t)
	step := pack(t, runtime.GOOS, "3.0.0")
	step.Info.From = "2.0.0"
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "0.9.0"), pack(t, runtime.GOOS, "1.0.0"), pack(t, other(), "2.0.0"), step}})
	c := install(t, o, "1.0.0")
	if s := c.check(); s.Phase != update.PhaseIdle || s.Offer != nil || s.Error != nil {
		t.Fatalf("offered %+v %+v", s.Offer, s.Error)
	}
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.0")}})
	if s := c.check(); s.Offer == nil || s.Offer.Version != "2.0.0" {
		t.Fatalf("%+v", s)
	}
	o.publish(releasetool.Change{Remove: []string{"2.0.0"}})
	if s := c.download(); code(s) != update.CodeUntrusted {
		t.Fatalf("a withdrawn version was downloaded: %+v", s)
	}
	if s := c.check(); s.Offer != nil {
		t.Fatalf("a withdrawn version is still offered: %+v", s.Offer)
	}
}

// Signed metadata that is wrong, old or incomplete.
func TestMetadataAttacks(t *testing.T) {
	file := func(o *origin, name string) string { return filepath.Join(o.repo.Dir, "metadata", name) }
	for name, attack := range map[string]struct {
		do   func(*testing.T, *origin)
		want string
	}{
		"changed targets": {func(t *testing.T, o *origin) {
			raw := must(os.ReadFile(file(o, "1.targets.json")))
			write(t, file(o, "1.targets.json"), bytes.Replace(raw, []byte("2.0.0"), []byte("9.0.0"), 1))
		}, update.CodeUntrusted},
		"signed by a stranger": {func(t *testing.T, o *origin) {
			o.keys["targets"] = newKey(t)
			o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "9.0.0")}})
		}, update.CodeUntrusted},
		"timestamp key used for targets": {func(t *testing.T, o *origin) {
			o.keys["targets"] = o.keys["timestamp"]
			o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "9.0.0")}})
		}, update.CodeUntrusted},
		"expired timestamp": {func(t *testing.T, o *origin) {
			o.repo.Now = func() time.Time { return time.Now().Add(-15 * 24 * time.Hour) }
			o.refresh()
		}, update.CodeStale},
		"expired targets": {func(t *testing.T, o *origin) {
			now := o.repo
			o.repo.Now = func() time.Time { return time.Now().Add(-181 * 24 * time.Hour) }
			name := must(o.repo.NewTargets(releasetool.Change{}))
			o.sign(name)
			o.repo = now
			o.refresh()
		}, update.CodeStale},
		"not metadata": {func(t *testing.T, o *origin) {
			write(t, file(o, "timestamp.json"), []byte("<html>captive portal</html>"))
		}, update.CodeUntrusted},
		"endless metadata": {func(t *testing.T, o *origin) {
			write(t, file(o, "timestamp.json"), bytes.Repeat([]byte(" "), 1<<20))
		}, update.CodeUntrusted},
		"server error": {func(t *testing.T, o *origin) {
			o.answer(func(w http.ResponseWriter, r *http.Request) bool { http.Error(w, "", 503); return true })
		}, update.CodeRepository},
		"redirect to another host": {func(t *testing.T, o *origin) {
			o.answer(func(w http.ResponseWriter, r *http.Request) bool {
				http.Redirect(w, r, "https://example.invalid"+r.URL.Path, 302)
				return true
			})
		}, update.CodeOffline},
		"offline": {func(t *testing.T, o *origin) { o.server.Close() }, update.CodeOffline},
	} {
		t.Run(name, func(t *testing.T) {
			o := newOrigin(t)
			o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.0")}})
			c := install(t, o, "1.0.0")
			attack.do(t, o)
			if s := c.check(); code(s) != attack.want || s.Offer != nil || s.Phase != update.PhaseIdle {
				t.Fatalf("%+v %+v", s, s.Error)
			}
		})
	}
}

// Metadata accepted once is never replaced by older metadata, also after a
// restart; replaying yesterday's repository hides nothing.
func TestReplayedMetadataIsRefused(t *testing.T) {
	o := newOrigin(t)
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.0")}})
	old := t.TempDir()
	o.check(os.CopyFS(old, os.DirFS(o.repo.Dir)))
	c := install(t, o, "1.0.0")
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.1")}})
	if s := c.check(); s.Offer.Version != "2.0.1" {
		t.Fatalf("%+v", s)
	}
	replay := http.FileServer(http.Dir(old))
	o.answer(func(w http.ResponseWriter, r *http.Request) bool { replay.ServeHTTP(w, r); return true })
	c.open("1.0.0")
	if s := c.check(); code(s) != update.CodeUntrusted || s.Offer != nil {
		t.Fatalf("replayed: %+v %+v", s, s.Error)
	}
	// Deleting the accepted copies only forgets; a tampered copy is ignored.
	o.answer(nil)
	write(t, filepath.Join(c.layout.Metadata(), "timestamp.json"), []byte("{}"))
	write(t, filepath.Join(c.layout.Metadata(), "2.root.json"), []byte("{}"))
	if s := c.check(); s.Offer == nil || s.Offer.Version != "2.0.1" {
		t.Fatalf("%+v %+v", s, s.Error)
	}
}

// The repository moved to another address (24 December): what an installation
// accepted at the former one still counts at the new one. It finds newer
// versions there, refuses older information, and follows no redirect between
// the two.
func TestRepositoryMovesToAnotherAddress(t *testing.T) {
	o := newOrigin(t)
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.0")}})
	old := t.TempDir()
	o.check(os.CopyFS(old, os.DirFS(o.repo.Dir)))
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.1")}})
	dir := t.TempDir()
	o.check(o.source(dir).Check())

	at := func(h http.Handler) error {
		moved := httptest.NewTLSServer(h)
		defer moved.Close()
		s, err := update.NewSource(o.root, moved.URL+"/", dir, moved.Client())
		o.check(err)
		return s.Check()
	}
	if err := at(http.FileServer(http.Dir(o.repo.Dir))); err != nil {
		t.Fatal("the same repository at a new address:", err)
	}
	if at(http.FileServer(http.Dir(old))) == nil {
		t.Fatal("older information was accepted at the new address")
	}
	if at(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, o.server.URL+r.URL.Path, http.StatusMovedPermanently)
	})) == nil {
		t.Fatal("a redirect to another host was followed")
	}
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.2")}})
	if err := at(http.FileServer(http.Dir(o.repo.Dir))); err != nil {
		t.Fatal("a newer list at the new address:", err)
	}
}

// A description belongs to its own file: a valid package cannot be offered
// as another version, revision or platform.
func TestDescriptionsBelongToTheirFile(t *testing.T) {
	real := pack(t, runtime.GOOS, "2.0.0")
	data := must(os.ReadFile(real.File))
	for name, change := range map[string]func(*update.ReleaseInfo){
		"version":  func(i *update.ReleaseInfo) { i.Version = "3.0.0" },
		"revision": func(i *update.ReleaseInfo) { i.Revision = strings.Repeat("f", 40) },
		"platform": func(i *update.ReleaseInfo) { i.OS = other() },
		"format":   func(i *update.ReleaseInfo) { i.DataFormat = 2 },
		"size":     func(i *update.ReleaseInfo) { i.Unpacked++ },
	} {
		info := real.Info
		change(&info)
		if update.CheckPackage(data, info) == nil {
			t.Errorf("%s: a mixed release was accepted", name)
		}
		o := newOrigin(t)
		if _, err := o.repo.NewTargets(releasetool.Change{Add: []releasetool.Package{{Info: info, File: real.File}}}); err == nil {
			t.Errorf("%s: the release tool published a mixed release", name)
		}
	}
	if err := update.CheckPackage(data, real.Info); err != nil {
		t.Fatal(err)
	}
	// Signed under another name: ignored.
	o := newOrigin(t)
	o.publish(releasetool.Change{Add: []releasetool.Package{real}})
	path := filepath.Join(o.repo.Dir, "metadata/1.targets.json")
	targets := must(metadata.Targets().FromFile(path))
	moved := targets.Signed.Targets[real.Info.TargetPath()]
	delete(targets.Signed.Targets, real.Info.TargetPath())
	targets.Signed.Targets["releases/9.9.9/other.update.zip"] = moved
	targets.ClearSignatures()
	write(t, path, must(targets.ToBytes(true)))
	o.sign("1.targets.json")
	o.refresh()
	if s := install(t, o, "1.0.0").check(); s.Offer != nil || s.Error != nil {
		t.Fatalf("%+v %+v", s.Offer, s.Error)
	}
}

func TestRootRotationAndRevocation(t *testing.T) {
	o := newOrigin(t)
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.0")}})
	c := install(t, o, "1.0.0")
	c.check()
	stolen := o.keys["targets"]
	before := o.keys["root"]
	roles := map[string]releasetool.Role{}
	for _, name := range metadata.TOP_LEVEL_ROLE_NAMES {
		if name == "root" || name == "targets" {
			o.keys[name] = newKey(t)
		}
		roles[name] = releasetool.Role{Keys: []ed25519.PublicKey{o.keys[name].Public()}, Threshold: 1}
	}
	name := must(o.repo.NewRoot(roles))
	o.sign(name)
	// Without the old root's signature it is not a successor.
	if s := c.check(); code(s) != update.CodeUntrusted {
		t.Fatalf("a root without the old signature was accepted: %+v", s)
	}
	o.check(o.repo.Sign(name, before))
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.1")}})
	if s := c.check(); s.Offer == nil || s.Offer.Version != "2.0.1" {
		t.Fatalf("after the rotation: %+v %+v", s, s.Error)
	}
	// The next start continues from the new root.
	c.open("1.0.0")
	if s := c.check(); s.Offer == nil || s.Offer.Version != "2.0.1" {
		t.Fatalf("%+v %+v", s, s.Error)
	}
	// The revoked key signs nothing any more.
	o.keys["targets"] = stolen
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "6.6.6")}})
	if s := c.check(); code(s) != update.CodeUntrusted {
		t.Fatalf("a revoked key was accepted: %+v", s)
	}
}

func isPackage(r *http.Request) bool { return strings.HasSuffix(r.URL.Path, ".update.zip") }

func TestDownloadInterruptedAndResumed(t *testing.T) {
	o := newOrigin(t)
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.0")}})
	c := install(t, o, "1.0.0")
	c.check()
	var ranges []string
	o.answer(func(w http.ResponseWriter, r *http.Request) bool {
		if !isPackage(r) {
			return false
		}
		ranges = append(ranges, r.Header.Get("Range"))
		if len(ranges) > 1 {
			return false
		}
		file := must(filepath.Glob(filepath.Join(o.repo.Dir, "targets/releases/2.0.0/*")))[0]
		data := must(os.ReadFile(file))
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data[:len(data)/2])
		return true // the connection ends half way
	})
	if s := c.download(); code(s) != update.CodeOffline || s.Phase != update.PhaseAvailable {
		t.Fatalf("%+v %+v", s, s.Error)
	}
	if s := c.download(); s.Phase != update.PhaseReady || s.Error != nil {
		t.Fatalf("%+v %+v", s, s.Error)
	}
	if len(ranges) != 2 || !strings.HasPrefix(ranges[1], "bytes=") || ranges[1] == "bytes=0-" {
		t.Fatalf("not continued: %v", ranges)
	}
}

func TestDownloadFailures(t *testing.T) {
	for name, test := range map[string]struct {
		do   func(*computer, *origin)
		want string
	}{
		"tampered": {func(c *computer, o *origin) {
			file := must(filepath.Glob(filepath.Join(o.repo.Dir, "targets/releases/2.0.0/*")))[0]
			data := must(os.ReadFile(file))
			data[len(data)/2] ^= 1
			write(c.t, file, data)
		}, update.CodeUntrusted},
		"longer than signed": {func(c *computer, o *origin) {
			file := must(filepath.Glob(filepath.Join(o.repo.Dir, "targets/releases/2.0.0/*")))[0]
			write(c.t, file, append(must(os.ReadFile(file)), "more"...))
		}, update.CodeUntrusted},
		"full disk": {func(c *computer, o *origin) { c.free = 1 << 20 }, update.CodeStorage},
		"stalled": {func(c *computer, o *origin) {
			c.t.Cleanup(update.SetStall(50 * time.Millisecond))
			o.answer(func(w http.ResponseWriter, r *http.Request) bool {
				if isPackage(r) {
					w.(http.Flusher).Flush()
					<-r.Context().Done()
					return true
				}
				return false
			})
		}, update.CodeOffline},
	} {
		t.Run(name, func(t *testing.T) {
			o := newOrigin(t)
			o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.0")}})
			c := install(t, o, "1.0.0")
			c.check()
			test.do(c, o)
			if s := c.download(); code(s) != test.want || s.Phase != update.PhaseAvailable {
				t.Fatalf("%+v %+v", s, s.Error)
			}
			if left, _ := filepath.Glob(filepath.Join(c.layout.Update(), "package-*")); len(left) != 0 {
				t.Fatalf("kept %v", left)
			}
			if err := c.m.Install(); err == nil {
				t.Fatal("offered to install it")
			}
		})
	}
}

func TestCancelledDownload(t *testing.T) {
	o := newOrigin(t)
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.0")}})
	c := install(t, o, "1.0.0")
	c.check()
	arrived := make(chan struct{})
	o.answer(func(w http.ResponseWriter, r *http.Request) bool {
		if isPackage(r) {
			close(arrived)
			<-r.Context().Done()
			return true
		}
		return false
	})
	if err := c.m.Download(); err != nil {
		t.Fatal(err)
	}
	<-arrived
	if err := c.m.Check(); err == nil {
		t.Fatal("two operations at once")
	}
	c.m.Cancel()
	if s := c.wait("cancelled", settled); s.Error != nil || s.Phase != update.PhaseAvailable {
		t.Fatalf("%+v %+v", s, s.Error)
	}
}

// A package changed on the disk after the download is not handed over.
func TestStagedPackageIsVerifiedAgain(t *testing.T) {
	o := newOrigin(t)
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.0")}})
	c := install(t, o, "1.0.0")
	c.check()
	c.download()
	path := filepath.Join(c.layout.Update(), "package-2.0.0.zip")
	data := must(os.ReadFile(path))
	data[len(data)/2] ^= 1
	write(t, path, data)
	if err := c.m.Install(); err != nil {
		t.Fatal(err)
	}
	s := c.wait("refused", func(s update.State) bool { return s.Phase != update.PhaseInstalling })
	if code(s) != update.CodeUntrusted || c.quits.Load() != 0 || len(c.started) != 0 {
		t.Fatalf("%+v %+v", s, s.Error)
	}
	if tx, _ := c.layout.Transaction(); tx.State != "" {
		t.Fatal("left a transaction")
	}
}

func TestPortableCopyOnlyLooks(t *testing.T) {
	o := newOrigin(t)
	o.publish(releasetool.Change{Add: []releasetool.Package{pack(t, runtime.GOOS, "2.0.0")}})
	profile := t.TempDir()
	options := update.Options{Version: "1.0.0", Profile: profile}
	options.SetSource(o.source(filepath.Join(profile, "updates", "metadata")))
	c := &computer{t: t, o: o, m: must(update.New(options))}
	if s := c.check(); s.Installed || s.Offer == nil {
		t.Fatalf("%+v", s)
	}
	if c.m.Download() == nil || c.m.Install() == nil {
		t.Fatal("a portable copy replaced itself")
	}
	if _, ok := update.Detect(filepath.Join(t.TempDir(), "eridion.exe")); ok {
		t.Fatal("a portable copy was taken for an installation")
	}
}

// A production build without a trust root has no update source at all.
func TestWithoutTrustRootNothingIsContacted(t *testing.T) {
	m := must(update.New(update.Options{Version: "1.0.0", Profile: t.TempDir(), Client: update.Client(refuse{t})}))
	m.CheckAtStart()
	if s := m.State(); s.Configured || s.Phase != update.PhaseIdle || m.Check() == nil {
		t.Fatalf("%+v", s)
	}
}

type refuse struct{ t testing.TB }

func (r refuse) RoundTrip(*http.Request) (*http.Response, error) {
	r.t.Error("contacted the network")
	return nil, errors.New("refused")
}

// Only HTTPS; plain HTTP is for a test build's local repository.
func TestRepositoryAddress(t *testing.T) {
	o := newOrigin(t)
	for _, address := range []string{"http://eridion.example/updates/", "http://127.0.0.1:1/", "ftp://x/", "https://user@x/", "https://x/updates", "https://x/?a=b", ""} {
		if _, err := update.NewSource(o.root, address, t.TempDir(), nil); err == nil {
			t.Errorf("%q was accepted", address)
		}
	}
}

// Hostile archives, each with a manifest that fits as well as it can.
func TestHostilePackages(t *testing.T) {
	good := pack(t, runtime.GOOS, "2.0.0")
	raw := must(os.ReadFile(good.File))
	reader := must(zip.NewReader(bytes.NewReader(raw), int64(len(raw))))
	type entry struct {
		name string
		mode fs.FileMode
		data []byte
	}
	var entries []entry
	for _, f := range reader.File {
		r := must(f.Open())
		var b bytes.Buffer
		_, _ = b.ReadFrom(r)
		entries = append(entries, entry{f.Name, f.Mode(), b.Bytes()})
	}
	build := func(list []entry) []byte {
		var out bytes.Buffer
		z := zip.NewWriter(&out)
		for _, e := range list {
			h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
			h.SetMode(e.mode)
			w := must(z.CreateHeader(h))
			_, _ = w.Write(e.data)
		}
		_ = z.Close()
		return out.Bytes()
	}
	if err := update.CheckPackage(build(entries), good.Info); err != nil {
		t.Fatal(err)
	}
	add := func(e entry) []entry { return append(slices.Clone(entries), e) }
	swap := func(i int, change func(*entry)) []entry {
		list := slices.Clone(entries)
		change(&list[i])
		return list
	}
	for name, list := range map[string][]entry{
		"parent folder":      add(entry{"../evil", 0o644, []byte("x")}),
		"absolute path":      add(entry{"/etc/evil", 0o644, []byte("x")}),
		"backslash":          add(entry{`..\evil`, 0o644, []byte("x")}),
		"drive":              add(entry{"C:evil", 0o644, []byte("x")}),
		"unexpected program": add(entry{"helper.exe", 0o755, program("windows", "x")}),
		"same name twice":    add(entries[len(entries)-1]),
		"other letter case":  add(entry{strings.ToUpper(entries[1].name), 0o644, []byte("x")}),
		"symbolic link":      swap(2, func(e *entry) { e.mode = fs.ModeSymlink | 0o777 }),
		"changed content":    swap(2, func(e *entry) { e.data = append(slices.Clone(e.data), 'x') }),
		"missing file":       entries[:len(entries)-1],
		"manifest not first": append(slices.Clone(entries[1:]), entries[0]),
		"manifest twice":     add(entries[0]),
		"unknown field":      swap(0, func(e *entry) { e.data = bytes.Replace(e.data, []byte(`"schema"`), []byte(`"run":"x","schema"`), 1) }),
		"nothing":            nil,
	} {
		if err := update.CheckPackage(build(list), good.Info); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if update.CheckPackage([]byte("not a zip file"), good.Info) == nil {
		t.Error("accepted no archive")
	}
	// A script, or a program of another system, in the place of a file.
	for name, change := range map[string]struct {
		file string
		data []byte
	}{
		"script as text":      {"README.txt", []byte("#!/bin/sh\n")},
		"program as text":     {"LICENSE.txt", program("linux", "")},
		"other system":        {update.AppName(runtime.GOOS), program(other(), "")},
		"text as program":     {update.AppName(runtime.GOOS), []byte("text")},
		"identity of another": {"BUILD-IDENTITY.json", []byte(`{"product":"ERIDION","version":"9.0.0","revision":"` + revision + `"}`)},
	} {
		dir := folder(t, runtime.GOOS, "2.0.0")
		write(t, filepath.Join(dir, change.file), change.data)
		if _, err := update.Pack(dir, update.Manifest{Version: "2.0.0", Revision: revision, OS: runtime.GOOS, Arch: "amd64", DataFormat: 1}, new(bytes.Buffer)); err == nil {
			t.Errorf("%s: packed", name)
		}
	}
}

func TestVersions(t *testing.T) {
	for _, v := range []struct {
		candidate, current string
		newer              bool
	}{
		{"2.2.0-rc.1", "2.2.0-g4h+36c798b5ae19", true},
		{"2.2.0-rc.2", "2.2.0-rc.1+aaaaaaaaaaaa", true},
		{"2.2.0", "2.2.0-rc.9", true},
		{"2.2.0-rc.1", "2.2.0-rc.1+aaaaaaaaaaaa", false},
		{"2.1.9", "2.2.0", false},
		{"2.10.0", "2.9.0", true},
		// ERIDION's own numbers, and the updater's rule for the inherited ones:
		// nothing is offered across the change (renumber.go).
		{"1.0.0", "1.0.0-rc.1+aaaaaaaaaaaa", true},
		{"1.0.0-rc.1", "1.0.0-g5b+aaaaaaaaaaaa", true},
		{"1.0.0", "2.2.0-rc.1+aaaaaaaaaaaa", false},
		{"nonsense", "1.0.0", false},
	} {
		if update.Newer(v.candidate, v.current) != v.newer {
			t.Error(v)
		}
	}
}

func TestDeterministicPackage(t *testing.T) {
	dir := folder(t, "windows", "2.0.0")
	m := update.Manifest{Version: "2.0.0", Revision: revision, OS: "windows", Arch: "amd64", DataFormat: 1}
	var a, b bytes.Buffer
	if _, err := update.Pack(dir, m, &a); err != nil {
		t.Fatal(err)
	}
	if _, err := update.Pack(dir, m, &b); err != nil || !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatal("two packages of the same folder differ", err)
	}
}
