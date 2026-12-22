package update

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diskspace"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// Phases of the Updates section.
const (
	PhaseIdle        = "idle"
	PhaseChecking    = "checking"
	PhaseAvailable   = "available"
	PhaseDownloading = "downloading"
	PhaseReady       = "ready"
	PhaseInstalling  = "installing"
)

// State is what the launcher shows. It holds nothing about the player.
type State struct {
	Version string `json:"version"`
	// Installed is false for a portable copy, which can look for updates but
	// is replaced by the player.
	Installed bool `json:"installed"`
	// Configured is false in a build without an update source.
	Configured bool     `json:"configured"`
	Automatic  bool     `json:"automatic"`
	Phase      string   `json:"phase"`
	Checked    string   `json:"checked,omitempty"`
	Offer      *Offer   `json:"offer,omitempty"`
	Done       int64    `json:"done,omitempty"`
	Error      *Problem `json:"error,omitempty"`
	Result     *Result  `json:"result,omitempty"`
}

type Offer struct {
	Version  string   `json:"version"`
	Released string   `json:"released"`
	Size     int64    `json:"size"`
	Notes    []string `json:"notes"`
	// Postponed: the player said "Not now" to this version.
	Postponed bool `json:"postponed"`
	// Failed: this version did not start on this computer before.
	Failed bool `json:"failed"`
}

type Problem struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

// Options connects a Manager to the application.
type Options struct {
	Version string
	Profile string
	Args    []string
	Layout  *Layout // nil for a portable copy
	// Busy names what must finish before ERIDION may close ("" for nothing).
	Busy func() string
	// Quit closes the application as its Quit button does.
	Quit func()
	// Launch starts the launcher program that installs the update.
	Launch func(program string, args []string) error
	Client *http.Client
	Log    func(event, text string, attrs ...any)
	Now    func() time.Time

	source *Source // tests
	free   func(string) (int64, error)
}

// Manager looks for, downloads and hands over updates. One operation runs at
// a time. It never downloads or installs by itself.
type Manager struct {
	o      Options
	source *Source
	dir    string

	mu     sync.Mutex
	state  State
	best   *Release
	prefs  preferences
	cancel context.CancelFunc
	done   chan struct{} // the running operation
}

type preferences struct {
	Version   int    `json:"version"`
	Automatic bool   `json:"automatic"`
	Postponed string `json:"postponed,omitempty"`
}

const preferencesName = "updates.json"

func New(o Options) (*Manager, error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Busy == nil {
		o.Busy = func() string { return "" }
	}
	if o.Log == nil {
		o.Log = func(string, string, ...any) {}
	}
	if o.free == nil {
		o.free = diskspace.Free
	}
	m := &Manager{o: o, dir: filepath.Join(o.Profile, "updates"), prefs: preferences{Version: 1, Automatic: true}}
	metadata := filepath.Join(m.dir, "metadata")
	if o.Layout != nil {
		m.dir, metadata = o.Layout.Update(), o.Layout.Metadata()
	}
	m.source = o.source
	if m.source == nil {
		var err error
		if m.source, err = OpenSource(metadata, o.Client); err != nil {
			return nil, err
		}
	}
	if raw, err := privatefs.Read(o.Profile, preferencesName); err == nil {
		var p preferences
		if json.Unmarshal(raw, &p) == nil && p.Version == 1 {
			m.prefs = p
		}
	}
	m.state = State{Version: o.Version, Installed: o.Layout != nil, Configured: m.source != nil, Phase: PhaseIdle}
	return m, nil
}

func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.state
	s.Automatic = m.prefs.Automatic
	if m.o.Layout != nil {
		// The launcher program writes it once this version has proved to work,
		// which is after this program's own start.
		s.Result = m.o.Layout.LastResult()
	}
	if s.Offer != nil {
		o := *s.Offer
		o.Postponed = m.prefs.Postponed == o.Version
		s.Offer = &o
	}
	return s
}

func (m *Manager) savePreferences(change func(*preferences)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.prefs
	change(&next)
	raw, _ := json.Marshal(next)
	if err := privatefs.Write(m.o.Profile, preferencesName, raw); err != nil {
		return errors.New("The update setting could not be saved")
	}
	m.prefs = next
	return nil
}

func (m *Manager) SetAutomatic(on bool) error {
	return m.savePreferences(func(p *preferences) { p.Automatic = on })
}

// Postpone hides the notice for the offered version. It stays available.
func (m *Manager) Postpone() error {
	m.mu.Lock()
	offer := m.state.Offer
	m.mu.Unlock()
	if offer == nil {
		return errors.New("No update is offered")
	}
	return m.savePreferences(func(p *preferences) { p.Postponed = offer.Version })
}

func (m *Manager) DismissResult() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.o.Layout != nil {
		m.o.Layout.DismissResult()
	}
}

// begin starts one operation in the background. What it achieved is
// shown in the same moment as its end, so the next one can always follow.
func (m *Manager) begin(phase string, work func(context.Context) (achieved func(), err error)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.source == nil {
		return errors.New("Updates are not set up in this build")
	}
	if m.cancel != nil {
		return errors.New("An update operation is already running")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	m.cancel, m.done = cancel, done
	before := m.state.Phase
	m.state.Phase, m.state.Error, m.state.Done = phase, nil, 0
	go func() {
		defer close(done)
		achieved, err := work(ctx)
		cancel()
		m.mu.Lock()
		defer m.mu.Unlock()
		m.cancel = nil
		if achieved != nil {
			achieved()
		}
		if m.state.Phase == phase && (err != nil || phase != PhaseInstalling) {
			m.state.Phase = before
		}
		if err == nil {
			return
		}
		var coded *Error
		if !errors.As(err, &coded) {
			coded = &Error{Code: CodeInstall, Text: "The update did not succeed.", Err: err}
		}
		if coded.Code == CodeCancelled {
			return
		}
		m.state.Error = &Problem{coded.Code, coded.Text}
		detail := ""
		if coded.Err != nil {
			detail = coded.Err.Error()
		}
		m.o.Log("update.failed", coded.Text, "phase", phase, "code", coded.Code, "detail", detail)
	}()
	return nil
}

// Cancel ends a check or download. What was downloaded is kept to continue.
func (m *Manager) Cancel() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil && m.state.Phase != PhaseInstalling {
		m.cancel()
	}
}

// Close ends a running operation, as ERIDION closes.
func (m *Manager) Close() {
	m.mu.Lock()
	cancel, done := m.cancel, m.done
	installing := m.state.Phase == PhaseInstalling
	m.mu.Unlock()
	if cancel != nil && !installing {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}

func (m *Manager) stagedPath(r *Release) string {
	return filepath.Join(m.dir, "package-"+r.Version+".zip")
}

// Check looks for a newer release. It downloads nothing but the signed
// release information.
func (m *Manager) Check() error { return m.begin(PhaseChecking, m.check) }

func (m *Manager) check(ctx context.Context) (func(), error) {
	limited, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	u, err := m.source.refresh(limited, &fetch{client: m.source.client}, false)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fail(CodeCancelled, "Cancelled.", err)
		}
		return nil, err
	}
	all, ignored := releases(u, runtime.GOOS, runtime.GOARCH)
	if len(ignored) > 0 {
		m.o.Log("update.ignored", "Release descriptions that do not fit their file were ignored", "count", len(ignored))
	}
	best := newest(all, m.o.Version)
	phase := PhaseIdle
	var offer *Offer
	if best != nil {
		offer = &Offer{Version: best.Version, Released: best.Released, Size: best.Size, Notes: best.Notes}
		phase = PhaseAvailable
		if m.o.Layout != nil {
			_, offer.Failed = m.o.Layout.refused()[best.Version]
			if _, _, err := m.source.staged(ctx, m.stagedPath(best), best.Version); err == nil {
				phase = PhaseReady // downloaded earlier and still right
			}
		}
	}
	version := ""
	if best != nil {
		version = best.Version
	}
	m.o.Log("update.checked", "Checked for updates", "installed", m.o.Version, "offered", version)
	return func() {
		m.best, m.state.Offer, m.state.Phase = best, offer, phase
		m.state.Checked = m.o.Now().UTC().Format(time.RFC3339)
	}, nil
}

// CheckAtStart is the automatic check: once, only if the player left it on.
func (m *Manager) CheckAtStart() {
	m.mu.Lock()
	on := m.prefs.Automatic && m.source != nil
	m.mu.Unlock()
	if on {
		_ = m.Check()
	}
}

// Download fetches the offered package. Only the player starts it.
func (m *Manager) Download() error {
	m.mu.Lock()
	best, phase := m.best, m.state.Phase
	m.mu.Unlock()
	if m.o.Layout == nil {
		return errors.New("This is a portable copy: download the new version from the ERIDION website")
	}
	if best == nil || phase != PhaseAvailable {
		return errors.New("No update is waiting to be downloaded")
	}
	return m.begin(PhaseDownloading, func(ctx context.Context) (func(), error) { return m.download(ctx, best) })
}

func (m *Manager) download(ctx context.Context, best *Release) (func(), error) {
	if err := privatefs.Prepare(m.dir); err != nil {
		return nil, storage(err)
	}
	// The partial and the complete package, the unpacked version, and some
	// room for everything else on the volume. The launcher program needs no
	// more than this.
	need := 2*best.Size + best.Unpacked + 256<<20
	if free, err := m.o.free(m.dir); err == nil && free < need {
		return nil, fail(CodeStorage, "There is not enough free disk space for the update.", nil)
	}
	f := &fetch{client: m.source.client, partials: m.dir, progress: func(done, _ int64) {
		m.mu.Lock()
		m.state.Done = done
		m.mu.Unlock()
	}}
	u, err := m.source.refresh(ctx, f, false)
	if err != nil {
		return nil, err
	}
	all, _ := releases(u, runtime.GOOS, runtime.GOARCH)
	var release *Release
	for i := range all {
		if all[i].Version == best.Version {
			release = &all[i]
		}
	}
	if release == nil {
		return nil, fail(CodeUntrusted, "This version is no longer offered. Check for updates again.", nil)
	}
	path := m.stagedPath(release)
	temp := path + ".new"
	defer os.Remove(temp)
	_, data, err := u.DownloadTargetContext(ctx, release.target, temp, "")
	if err != nil {
		return nil, classify(ctx, err)
	}
	if _, err = readPackage(data, release.ReleaseInfo, nil); err != nil {
		return nil, fail(CodeUntrusted, "The update package is not what it was announced as and was not kept.", err)
	}
	if err = os.Rename(temp, path); err != nil {
		return nil, storage(err)
	}
	if _, _, err = m.source.staged(ctx, path, release.Version); err != nil {
		return nil, err
	}
	m.o.Log("update.downloaded", "Update downloaded and verified", "version", release.Version, "bytes", release.Size)
	return func() { m.best, m.state.Phase = release, PhaseReady }, nil
}

// Install hands the downloaded update to the launcher program and closes
// ERIDION. Only the player starts it.
func (m *Manager) Install() error {
	m.mu.Lock()
	best, phase := m.best, m.state.Phase
	m.mu.Unlock()
	if best == nil || phase != PhaseReady || m.o.Layout == nil {
		return errors.New("No downloaded update is waiting to be installed")
	}
	if busy := m.o.Busy(); busy != "" {
		return errors.New(busy)
	}
	return m.begin(PhaseInstalling, func(ctx context.Context) (func(), error) { return m.install(ctx, best) })
}

func (m *Manager) install(ctx context.Context, best *Release) (func(), error) {
	l := *m.o.Layout
	// The newest information, if it can be had; the accepted one otherwise.
	// Both must be valid now, and the launcher program checks again.
	online, cancel := context.WithTimeout(ctx, 20*time.Second)
	_, err := m.source.refresh(online, &fetch{client: m.source.client}, false)
	cancel()
	var coded *Error
	if errors.As(err, &coded) && coded.Code != CodeOffline && coded.Code != CodeCancelled && coded.Code != CodeRepository {
		return nil, err
	}
	if _, _, err = m.source.staged(ctx, m.stagedPath(best), best.Version); err != nil {
		return func() { m.state.Phase = PhaseAvailable }, err
	}
	if free, err := m.o.free(l.Root); err == nil && free < best.Unpacked+128<<20 {
		return nil, fail(CodeStorage, "There is not enough free disk space for the update.", nil)
	}
	args, err := LaunchArgs(m.o.Args)
	if err != nil {
		return nil, fail(CodeInstall, "ERIDION was started with options that an update cannot keep.", err)
	}
	release, err := l.Lock()
	if err != nil {
		return nil, err
	}
	started := m.o.Now().UTC()
	if err = KeepSettings(m.o.Profile, started); err != nil {
		release()
		return nil, storage(err)
	}
	var id [8]byte
	_, _ = rand.Read(id[:])
	err = l.save(Transaction{ID: hex.EncodeToString(id[:]), State: stateApproved, Version: best.Version, From: m.o.Version, Package: filepath.Base(m.stagedPath(best)), Profile: m.o.Profile, Args: args, Started: started.Format(time.RFC3339)})
	release()
	if err != nil {
		return nil, storage(err)
	}
	m.o.Log("update.approved", "Installing an update", "version", best.Version)
	if err = m.o.Launch(l.Launcher(), []string{"--apply-update"}); err != nil {
		_ = l.clear()
		return nil, fail(CodeInstall, "The installation could not be started.", err)
	}
	m.o.Quit()
	return nil, nil
}

// RefreshLauncher replaces the launcher program by the one of this version,
// once it has ended. Its file is replaced in one step.
func (l Layout) RefreshLauncher(ctx context.Context) error {
	fresh := filepath.Join(l.App(), launcherFolder, LauncherName(runtime.GOOS))
	want, err := fileSum(fresh)
	if err != nil {
		return err
	}
	for {
		if have, err := fileSum(l.Launcher()); err == nil && have == want {
			return nil
		}
		release, err := l.Lock()
		if err == nil {
			err = replaceFile(fresh, l.Launcher())
			release()
			if err == nil {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return errors.Join(ctx.Err(), err)
		case <-time.After(2 * time.Second):
		}
	}
}
