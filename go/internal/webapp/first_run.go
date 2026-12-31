package webapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Jakoczig/eridion/go/internal/atlas"
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/gameinstall"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"github.com/Jakoczig/eridion/go/internal/webviewdata"
)

// First launch (21 December physical test; 22 December approved design).
// The launcher shows the setup until setup.json records a completed one.
// The record holds no settings of its own: the journal folder, commander,
// each service's permissions, game input and map switches stay in their own
// files and are changed only by the owner's explicit choice on their page,
// through the same requests as Settings. An upgraded or partly reset profile
// therefore keeps every valid setting, and an interrupted setup resumes at
// the page it reached (setup-progress.json) with everything chosen so far.
//
// The host, not the page, decides what is true: whether an installation was
// verified, whether the journal folder holds real journals, whether the
// import has finished and which commander is verified. Completion is refused
// until all of it is resolved.
//
// Service defaults (22 December, final polish): a genuinely new profile is
// proposed every supported permission and category (getGoSetup's proposals).
// A proposal is only what the page shows preselected: nothing is stored or
// allowed until the owner continues from that service's page, and from then on
// (setGoSetupStep's decided) their own answer counts, also after an
// interruption. A profile with anything in it from before is never new.
const (
	setupFile         = "setup.json"
	setupProgressFile = "setup-progress.json"
)

// setupDiscoveryLimit bounds one discovery (removable or network libraries
// can hang); running out is a failure, not "not found".
const setupDiscoveryLimit = 30 * time.Second

type setupRecord struct {
	Version     int    `json:"version"`
	CompletedAt string `json:"completedAt"`
}

// setupStep names a page: one of these, or service:<id>.
var setupStep = regexp.MustCompile(`^(commander|portrait|services|service:[a-z-]{2,32}|routing|bindings|galaxy|finish)$`)

// setupProgress is an unfinished setup: the page it reached, whether the
// profile was new when it began, and the services each commander (by hash)
// has already answered.
type setupProgress struct {
	Version int                 `json:"version"`
	Step    string              `json:"step"`
	Fresh   bool                `json:"fresh,omitempty"`
	Decided map[string][]string `json:"decided,omitempty"`
}

// freshProfile: this folder has never been used. Only what a start writes
// before the setup is looked at may be there. It is asked before anything
// else opens the profile.
func freshProfile(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	for _, e := range entries {
		switch e.Name() {
		case "logs", "identity-v1.json", "profile.lock", localPortFile, webviewdata.Folder, webviewdata.Record:
		default:
			return false
		}
	}
	return true
}

// beginSetup records that this setup started on a new profile.
func (s *Server) beginSetup() {
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	if err := s.saveProgressLocked(setupProgress{Fresh: true}); err != nil {
		// Without the record the services simply start off.
		diaglog.Warn("setup", "The setup position could not be saved", "error", err.Error())
	}
}

func (s *Server) progressLocked() setupProgress {
	raw, err := privatefs.Read(s.profile, setupProgressFile)
	var p setupProgress
	if err != nil || json.Unmarshal(raw, &p) != nil || p.Version != 1 {
		return setupProgress{}
	}
	if !setupStep.MatchString(p.Step) {
		p.Step = ""
	}
	return p
}

func (s *Server) saveProgressLocked(p setupProgress) error {
	p.Version = 1
	raw, _ := json.Marshal(p)
	return privatefs.Write(s.profile, setupProgressFile, raw)
}

// setupCommander identifies the commander whose permissions are being set.
func (s *Server) setupCommander() string {
	if s.game == nil || s.accountChoiceRequired() {
		return ""
	}
	return s.game.FieldCommander()
}

// setupProposals names the services whose page proposes everything it
// supports: on a new profile, available, and not answered for this commander.
func (s *Server) setupProposals(p setupProgress) []string {
	out := []string{}
	fid := s.setupCommander()
	if !p.Fresh || fid == "" || s.providers == nil {
		return out
	}
	for _, v := range s.providers.Status() {
		if v.Capability.Gate == "" && !slices.Contains(p.Decided[setupHash(fid)], v.Capability.ID) {
			out = append(out, v.Capability.ID)
		}
	}
	return out
}

func setupHash(fid string) string {
	sum := sha256.Sum256([]byte(fid))
	return hex.EncodeToString(sum[:8])
}

// setupDiscovery is the installation and journal check of the first launch.
type setupDiscovery struct {
	mu      sync.Mutex
	run     uint64 // the newest run; an older one never reports
	started bool
	game    gameinstall.Result
	journal string // checking, verified, not_found or failed
}

// profileSettingFiles are the settings an earlier version or a partial
// reset can leave behind.
var profileSettingFiles = []string{"journal.json", "accounts-v1.json", "providers.json", "companion.json", "community.json", "lan-remote.json"}

func (s *Server) setupRecordLocked() (setupRecord, string) {
	const damaged = "The setup record could not be read. Your existing settings are kept."
	raw, err := privatefs.Read(s.profile, setupFile)
	if errors.Is(err, fs.ErrNotExist) {
		return setupRecord{}, ""
	}
	var r setupRecord
	if err != nil || json.Unmarshal(raw, &r) != nil || r.Version != 1 {
		return setupRecord{}, damaged
	}
	return r, ""
}

func (s *Server) setupCompleted() bool {
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	r, _ := s.setupRecordLocked()
	return r.Version == 1
}

// setupStatus describes the setup without starting anything.
func (s *Server) setupStatus() map[string]any {
	s.setupMu.Lock()
	record, notice := s.setupRecordLocked()
	existing := []string{}
	for _, name := range profileSettingFiles {
		if _, err := privatefs.Read(s.profile, name); !errors.Is(err, fs.ErrNotExist) {
			existing = append(existing, name)
		}
	}
	progress := s.progressLocked()
	s.setupMu.Unlock()
	profile := "new"
	if len(existing) > 0 {
		profile = "existing"
	}
	out := map[string]any{"completed": record.Version == 1, "existingSettings": existing, "profile": profile, "step": progress.Step, "platform": runtime.GOOS, "checks": s.setupChecks()}
	if record.Version == 1 {
		out["completedAt"] = record.CompletedAt
	} else {
		out["proposals"] = s.setupProposals(progress)
	}
	if s.companion != nil {
		s.companion.mu.Lock()
		if v := s.companion.config.GalaxyMap; v != nil {
			out["galaxyMap"] = *v // the answer given so far
		}
		s.companion.mu.Unlock()
	}
	if notice != "" {
		out["notice"] = notice
	}
	return out
}

// setupChecks reports the discovery as it stands now.
func (s *Server) setupChecks() map[string]any {
	d := &s.discovery
	d.mu.Lock()
	game, journalState, started := d.game, d.journal, d.started
	d.mu.Unlock()
	if !started {
		game.State, journalState = gameinstall.Checking, string(gameinstall.Checking)
	}
	commanders := "none"
	if s.game != nil {
		sum := s.game.Snapshot()
		switch {
		case sum.SourceState == "db_error" || sum.Stage == "DB_ERROR":
			commanders = "failed"
		case sum.ImportInProgress:
			commanders = "reading"
		case len(s.game.AccountCards()) > 0:
			commanders = "found"
		}
	}
	return map[string]any{"game": string(game.State), "gameSource": game.Source, "journal": journalState, "commanders": commanders}
}

// startDiscovery checks the installation and the journal folder in the
// background; a newer run replaces an older one.
func (s *Server) startDiscovery() {
	d := &s.discovery
	d.mu.Lock()
	d.run++
	run := d.run
	d.started = true
	d.game, d.journal = gameinstall.Result{State: gameinstall.Checking}, string(gameinstall.Checking)
	d.mu.Unlock()
	parent := s.gameContext
	if parent == nil {
		parent = context.Background()
	}
	discover, options := s.discoverGame, s.journalOptions
	go func() {
		ctx, cancel := context.WithTimeout(parent, setupDiscoveryLimit)
		defer cancel()
		found := make(chan gameinstall.Result, 1)
		go func() { found <- discover(ctx, gameinstall.Load(s.profile)) }()
		var game gameinstall.Result
		select {
		case game = <-found:
		case <-ctx.Done():
			game = gameinstall.Result{State: gameinstall.Failed}
		}
		if parent.Err() != nil {
			return
		}
		if game.State == gameinstall.Verified {
			s.useInstallation(game)
		}
		if !s.reportDiscovery(run, func() { d.game = game }) {
			return
		}
		state := make(chan string, 1)
		go func() { state <- s.findJournals(ctx, options) }()
		result := string(gameinstall.Failed)
		select {
		case result = <-state:
		case <-ctx.Done():
		}
		if s.reportDiscovery(run, func() { d.journal = result }) {
			diaglog.Info("setup.discovery", "First-launch checks finished", "game", string(game.State), "source", game.Source, "journal", result)
		}
	}()
}

func (s *Server) reportDiscovery(run uint64, report func()) bool {
	s.discovery.mu.Lock()
	defer s.discovery.mu.Unlock()
	if s.discovery.run != run {
		return false
	}
	report()
	return true
}

// findJournals checks the folder in use, else the automatic discovery.
func (s *Server) findJournals(ctx context.Context, options journal.DiscoveryOptions) string {
	options.Override = ""
	if s.game != nil {
		options.Override = s.game.Details().Override
	}
	result, err := journal.Discover(ctx, options)
	if err != nil && options.Override != "" && ctx.Err() == nil {
		// A chosen folder that is gone: the player can choose again.
		return string(gameinstall.NotFound)
	}
	if err != nil {
		return string(gameinstall.Failed)
	}
	if !result.Found {
		return string(gameinstall.NotFound)
	}
	if err := journal.VerifyDir(result.Directory); errors.Is(err, journal.ErrNoJournals) {
		return string(gameinstall.NotFound)
	} else if err != nil {
		return string(gameinstall.Failed)
	}
	return string(gameinstall.Verified)
}

// useInstallation keeps a verified folder and lets game input and key
// presets use it at once.
func (s *Server) useInstallation(r gameinstall.Result) {
	if known := gameinstall.Load(s.profile); known.Dir != r.Dir || known.Source != r.Source {
		if err := gameinstall.Save(s.profile, r); err != nil {
			diaglog.Warn("setup.discovery", "The installation folder could not be kept", "error", err.Error())
		}
	}
	if s.gameControls != nil && s.gameInput != nil {
		s.gameControls.SetInput(s.gameInput(s.gameInstallations()))
	}
}

// gameInstallations: the kept folder first, then the usual ones.
func (s *Server) gameInstallations() []string {
	list := legacyGameInstallations()
	if known := gameinstall.Load(s.profile); known.Dir != "" {
		list = append([]string{known.Dir}, list...)
	}
	return list
}

func (s *Server) setupRPC(name string, message json.RawMessage) (any, error) {
	if s.profile == "" {
		return nil, errors.New("Setup is unavailable without a private profile")
	}
	empty := func() error {
		var q struct{}
		if len(message) != 0 && strictDecode(message, &q) != nil {
			return errors.New("Invalid setup request")
		}
		return nil
	}
	switch name {
	case "getGoSetup":
		if !s.setupCompleted() {
			s.discovery.mu.Lock()
			started := s.discovery.started
			s.discovery.mu.Unlock()
			if !started {
				s.startDiscovery()
			}
		}
		return s.setupStatus(), nil
	case "checkGoSetup":
		if err := empty(); err != nil {
			return nil, err
		}
		s.startDiscovery()
		return s.setupStatus(), nil
	case "chooseGoGameFolder":
		if err := empty(); err != nil {
			return nil, err
		}
		if s.chooseFolder == nil {
			return nil, errors.New("Choose the folder in the native launcher")
		}
		chosen, err := s.chooseFolder("Locate the Elite Dangerous installation folder")
		if err != nil {
			return nil, err
		}
		if chosen == "" {
			return s.setupStatus(), nil // cancelled: nothing changes
		}
		dir, err := gameinstall.Verify(chosen)
		if err != nil {
			return nil, err
		}
		r := gameinstall.Result{State: gameinstall.Verified, Dir: dir, Source: "manual"}
		s.useInstallation(r)
		s.startDiscovery()
		return s.setupStatus(), nil
	case "chooseGoJournalFolder":
		if err := empty(); err != nil {
			return nil, err
		}
		if s.chooseFolder == nil {
			return nil, errors.New("Choose the folder in the native launcher, or enter its path")
		}
		chosen, err := s.chooseFolder("Choose the Elite Dangerous journal folder")
		if err != nil {
			return nil, err
		}
		if chosen == "" {
			return map[string]any{"directory": ""}, nil
		}
		// Shown for confirmation; Continue saves it through the journal
		// settings, which verify it again.
		if err := journal.VerifyDir(chosen); err != nil {
			return map[string]any{"directory": chosen, "error": journalFolderMessage(err)}, nil
		}
		return map[string]any{"directory": chosen, "valid": true}, nil
	case "setGoSetupStep":
		var q struct {
			Step    string `json:"step"`
			Decided bool   `json:"decided"` // the owner answered this service's page
		}
		if strictDecode(message, &q) != nil || !setupStep.MatchString(q.Step) {
			return nil, errors.New("Invalid setup step")
		}
		service, isService := strings.CutPrefix(q.Step, "service:")
		if q.Decided && !isService {
			return nil, errors.New("Invalid setup step")
		}
		fid := s.setupCommander()
		if q.Decided && fid == "" {
			return nil, errors.New("Choose your commander first")
		}
		s.setupMu.Lock()
		defer s.setupMu.Unlock()
		if r, _ := s.setupRecordLocked(); r.Version == 1 {
			return map[string]bool{"saved": false}, nil
		}
		p := s.progressLocked()
		p.Step = q.Step
		if id := setupHash(fid); q.Decided && !slices.Contains(p.Decided[id], service) {
			if p.Decided == nil {
				p.Decided = map[string][]string{}
			}
			p.Decided[id] = append(p.Decided[id], service)
		}
		if err := s.saveProgressLocked(p); err != nil {
			return nil, errors.New("The setup position could not be saved")
		}
		return map[string]bool{"saved": true}, nil
	case "reportGoLauncherDisplay":
		// What the native window shows the page with, for the diagnostic log:
		// without this a still emblem cannot be told from a broken one.
		var q struct {
			ReducedMotion bool    `json:"reducedMotion"`
			Width         int     `json:"width"`
			Height        int     `json:"height"`
			Scale         float64 `json:"scale"`
			WaitedMS      int64   `json:"waitedMs"`
		}
		if strictDecode(message, &q) != nil {
			return nil, errors.New("Invalid display report")
		}
		animation := "played"
		if q.ReducedMotion {
			animation = "complete at once: the system asks for reduced motion"
		}
		diaglog.Info("launcher.display", "Welcome page visible", "animation", animation, "reducedMotion", q.ReducedMotion, "width", q.Width, "height", q.Height, "scale", q.Scale, "waitedMs", q.WaitedMS)
		return map[string]bool{"recorded": true}, nil
	case "setGoSetupGalaxy":
		var q struct {
			Enabled *bool `json:"enabled"`
		}
		if strictDecode(message, &q) != nil || q.Enabled == nil {
			return nil, errors.New("Choose whether to enable the Galaxy Map")
		}
		if err := s.setSetupGalaxy(*q.Enabled); err != nil {
			return nil, err
		}
		return map[string]bool{"enabled": *q.Enabled}, nil
	}
	return s.completeSetup(empty)
}

func journalFolderMessage(err error) string {
	if errors.Is(err, journal.ErrNoJournals) {
		return "This folder has no Elite Dangerous journal files."
	}
	return "This folder could not be read."
}

// setSetupGalaxy applies the Galaxy Map page. Enabling turns on both
// atlases, their startup checks and the metered pause; the downloads then
// follow the connection (galaxy_map.go). Declining stops both download paths
// and deletes nothing. The full offline atlas is never started here.
func (s *Server) setSetupGalaxy(enabled bool) error {
	if s.companion == nil {
		return errors.New("Galaxy Map settings are unavailable")
	}
	if enabled {
		if s.atlas != nil {
			if err := s.atlas.Configure(atlas.Preferences{Automatic: true, Details: true, Metered: true}); err != nil {
				return errors.New("The Galaxy Map settings could not be saved")
			}
		}
		if s.spatial != nil {
			p := s.spatial.Status().SpatialPreferences
			p.Automatic, p.Metered, p.Offline = true, true, false
			if err := s.spatial.Configure(p); err != nil {
				return errors.New("The Galaxy Map settings could not be saved")
			}
		}
	}
	s.companion.mu.Lock()
	c := s.companion.config
	s.companion.mu.Unlock()
	c.GalaxyMap, c.LocalAtlas = &enabled, &enabled
	raw, _ := json.Marshal(c)
	if err := s.saveDisplayConfig(raw); err != nil {
		return errors.New("The Galaxy Map settings could not be saved")
	}
	return nil
}

// setupUnresolved names what still prevents completion ("" when nothing).
func (s *Server) setupUnresolved() string {
	checks := s.setupChecks()
	switch {
	case checks["game"] == string(gameinstall.Checking) || checks["journal"] == string(gameinstall.Checking) || checks["commanders"] == "reading":
		return "ERIDION is still checking the game and its journals"
	case checks["game"] != string(gameinstall.Verified):
		return "Elite Dangerous has not been located"
	case checks["journal"] != string(gameinstall.Verified):
		return "The journal folder has not been found"
	case checks["commanders"] != "found" || s.accountChoiceRequired() || s.game.FieldCommander() == "":
		return "Choose your commander first"
	}
	if s.companion != nil {
		s.companion.mu.Lock()
		chosen := s.companion.config.GalaxyMap != nil
		s.companion.mu.Unlock()
		if !chosen {
			return "Choose whether to enable the Galaxy Map"
		}
	}
	return ""
}

func (s *Server) completeSetup(empty func() error) (any, error) {
	if err := empty(); err != nil {
		return nil, err
	}
	if reason := s.setupUnresolved(); reason != "" {
		return nil, errors.New(reason)
	}
	raw, _ := json.Marshal(setupRecord{Version: 1, CompletedAt: time.Now().UTC().Format(time.RFC3339)})
	s.setupMu.Lock()
	err := privatefs.Write(s.profile, setupFile, raw)
	if err == nil {
		// Setting up again later starts from the settings, not proposals.
		_ = s.saveProgressLocked(setupProgress{})
	}
	s.setupMu.Unlock()
	if err != nil {
		diaglog.Warn("setup", "Setup record could not be saved", "error", err.Error())
		return nil, errors.New("The setup could not be saved. Your settings are kept; try again.")
	}
	// The services the owner allowed are checked now; services left off
	// send nothing.
	tested := []string{}
	if s.providers != nil {
		for _, d := range s.providers.Diagnostics() {
			if (d.ReadConsent || d.UploadConsent) && !d.Paused && d.Gate == "" {
				tested = append(tested, d.ID)
			}
		}
	}
	if len(tested) > 0 {
		s.enqueueTests(tested)
	}
	diaglog.Info("setup", "First-run setup completed", "servicesChecked", len(tested))
	out := s.setupStatus()
	out["tested"] = tested
	return out, nil
}

// RecordFixtureSetup marks a synthetic test host's profile as set up, so
// suites that drive the launcher start where a returning player does. Only
// the visual and performance fixture hosts call it; the first-run screen has
// its own tests. An existing record is kept.
func RecordFixtureSetup(profile string) error {
	if err := privatefs.Prepare(profile); err != nil {
		return err
	}
	if _, err := privatefs.Read(profile, setupFile); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	raw, _ := json.Marshal(setupRecord{Version: 1, CompletedAt: "2026-01-01T00:00:00Z"})
	return privatefs.Write(profile, setupFile, raw)
}
