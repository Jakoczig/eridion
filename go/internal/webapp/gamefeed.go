package webapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
	"github.com/Jakoczig/eridion/go/internal/gameinstall"
	"github.com/Jakoczig/eridion/go/internal/gamestate"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/netcost"
	"github.com/Jakoczig/eridion/go/internal/providers"
	"github.com/Jakoczig/eridion/go/internal/sidecar"
)

type Options struct {
	LegacyTrial       bool
	LANRemote         bool
	FixtureWholeRoute bool
	// FixtureCommander (synthetic fixtures only): a replayed fixture journal
	// has no live LoadGame, so the host activates the witnessed commander's
	// provider permissions itself, as opening provider settings would.
	FixtureCommander bool
	// AutoInstallMaps (desktop build only): the Galaxy Map installs its map
	// data itself (galaxy_map.go).
	AutoInstallMaps bool
	// NetworkCost reports the connection's cost (netcost.Current in the
	// desktop build); nil leaves it unknown. DiscoverGame replaces the
	// installation search and ChooseFolder is the native folder dialog ("" on
	// cancel); both serve the first launch (22 December).
	NetworkCost func() netcost.State
	// Updates (desktop build and fixtures): the application's updater.
	// OpenReleasePage opens the website's download page for portable copies.
	Updates             Updates
	OpenReleasePage     func() error
	NetworkCostInterval time.Duration
	DiscoverGame        func(context.Context, gameinstall.Result) gameinstall.Result
	ChooseFolder        func(title string) (string, error)
	ProviderOptions     providers.Options
	OpenAuthorization   func(string) error
	DesktopAction       func(string) error
	CopyWaypoint        func(string) error
	SaveFieldCSV        func(string, string) error
	ChooseAvatar        func() ([]byte, error)
	DesktopCloseMode    func(string)
	DesktopWindows      func() map[string]bool
	GameInput           func([]string) gamecontrol.Input
	// GameRunning reports whether Elite Dangerous runs (13 December: the
	// auto-targeting setup never writes binding files while it does).
	GameRunning func() (bool, error)
	// GameBindings replaces the game's binding folders in tests.
	GameBindings func() (custom, builtIn *os.Root)
	// CommunityClient is injectable for offline tests; no endpoint is browser-configurable.
	CommunityClient *http.Client
	CommunityNow    func() time.Time
	// CommunityAstronomySpacing overrides the route astronomy request
	// spacing for fixtures and tests only; zero keeps the default.
	CommunityAstronomySpacing time.Duration
	// ServiceCheckQuiet and ServiceCheckPoll shorten when deferred startup
	// checks may run (tests only; zero keeps 30 s and 2 s).
	ServiceCheckQuiet, ServiceCheckPoll time.Duration
	StorageDir                          string
	EnableJournal                       bool
	EnableNavigation                    bool
	EnableExploration                   bool
	EnableDashboard                     bool
	EnableParity                        bool
	NavigationSmoke                     bool
	JournalDir                          string
	Discovery                           journal.DiscoveryOptions
	PollInterval                        time.Duration

	// Diagnostics (G4H): native save, clipboard and log-folder actions.
	SaveDiagnostics func(string, string) error
	CopyDiagnostics func(string) error
	OpenLogFolder   func() error
}

func (s *Server) startGame(ctx context.Context, opts Options) {
	if !opts.EnableJournal {
		return
	}
	directory := opts.JournalDir
	configError := ""
	if directory == "" {
		var err error
		directory, err = journal.LoadOverride(opts.StorageDir)
		if err != nil {
			configError = err.Error()
		}
	}
	s.g2b = opts.EnableNavigation
	s.g2c = opts.EnableExploration && s.g2b
	s.g2d = opts.EnableDashboard && s.g2c
	s.g2e = opts.EnableParity && s.g2d
	s.navigationSmoke = opts.NavigationSmoke && s.g2b
	persistentDir := ""
	if s.g2e {
		persistentDir = opts.StorageDir
	}
	// Pin the provider namespace to the configured commander before any
	// journal event can activate another account. Without a resolved
	// commander (first run with several identities, or a damaged preference)
	// PinAccount("") leaves the provider manager explicitly blocked until the
	// launcher choice or single-commander adoption pins one.
	accounts, _ := gamestate.LoadAccountSettings(opts.StorageDir)
	if s.providers != nil {
		if accounts.Multiple {
			s.providers.PinAccount(accounts.Selected)
		} else {
			s.providers.PinAccount(accounts.Default)
		}
	}
	s.game, _ = gamestate.NewService(gamestate.Options{ProviderAccount: func(fid string) {
		if s.providers != nil {
			s.providers.PinAccount(fid)
		}
	}, DisplayAccount: func(fid string, verifiedSingle, authoritative bool) {
		// A changed commander invalidates every gameplay connection and every
		// request issued under the previous commander.
		s.accountSwitched(fid)
		if s.remote == nil || s.remote.lan {
			return
		}
		if authoritative {
			s.remote.hostSelectAccount(fid, verifiedSingle)
		} else {
			s.remote.selectAccount(fid, verifiedSingle)
		}
	}, StorageDir: persistentDir, OnHistoryReady: func(db *history.Store, seed history.ProviderSeed) {
		s.historyOnce.Do(func() { close(s.historyReady) })
		s.restoreProviderHistory(db, seed)

		if s.community != nil {
			_ = s.community.AttachHistory(db)
		}
		s.mergeEDSMConsent(s.gameContext, db)
		// Consent is known now: the process's one startup check round.
		s.startServiceRound()
	}, ProviderSidecar: func(c sidecar.Change) {
		if s.providers != nil {
			s.providers.ObserveSidecar(c)
		}
	}, ProviderEvent: func(e journal.Event, p journal.Phase) {
		if p == journal.Live {
			liveEvents.observe(e.Type)
		}
		if s.providers != nil {
			s.providers.Observe(e, p)
		}
	}, EnableParity: s.g2e, LegacyTrial: s.legacyTrial, Directory: directory, Discovery: opts.Discovery, ConfigError: configError, PollInterval: opts.PollInterval})
	gameCtx, cancel := context.WithCancel(ctx)
	s.gameCancel = cancel
	s.gameContext = gameCtx
	s.gameDone = make(chan struct{})
	s.profile = opts.StorageDir
	s.journalOptions, s.chooseFolder, s.discoverGame = opts.Discovery, opts.ChooseFolder, opts.DiscoverGame
	if s.discoverGame == nil {
		s.discoverGame = gameinstall.Discover
	}
	go func() { defer close(s.gameDone); _ = s.game.Run(gameCtx) }()
}
func (s *Server) prototype() map[string]any {
	stage := "G1A"
	if s.remote != nil {
		stage = "G1B"
	}
	if s.game != nil {
		stage = "G2A"
		if s.g2b {
			stage = "G2B"
			if s.g2c {
				stage = "G2C"
				if s.g2d {
					stage = "G2D"
					if s.g2e {
						stage = "G2E"
					}
				}
			}
		}
	}
	marker := map[string]any{"stage": stage, "offline": s.game == nil}
	if s.navigationSmoke {
		marker["navigationSmoke"] = true
	}
	return marker
}
func (s *Server) ownerJournal(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || !s.sameOrigin(r) || !s.sessions.valid(s.sessions.token(r)) || !launcherHTTP(r.Header.Get("X-Eridion-Scope")) {
		http.Error(w, "Forbidden", 403)
		return
	}
	if s.game == nil {
		http.Error(w, "Journal ingestion disabled", 404)
		return
	}
	var request struct {
		Action    string `json:"action"`
		Directory string `json:"directory"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "Invalid request", 400)
		return
	}
	// Decode an untrusted/slow body before acquiring the configuration lock.
	s.gameConfigMu.Lock()
	defer s.gameConfigMu.Unlock()
	if !s.sessions.valid(s.sessions.token(r)) {
		http.Error(w, "Session closed", 403)
		return
	}
	switch request.Action {
	case "status":
	case "selectDir", "clearOverride":
		dir := request.Directory
		if request.Action == "clearOverride" {
			dir = ""
		}
		if dir != "" {
			if err := journal.ValidateDir(dir); err != nil {
				http.Error(w, "Choose an existing readable absolute journal directory", 400)
				return
			}
			// 22 December: a chosen folder must hold the game's journals.
			if err := journal.VerifyDir(dir); err != nil {
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": journalFolderMessage(err)})
				return
			}
		}
		if err := journal.SaveOverride(s.profile, dir); err != nil {
			http.Error(w, "Journal preference storage unavailable; existing source retained", 503)
			return
		}
		if err := s.game.SetDirectory(r.Context(), dir); err != nil {
			http.Error(w, "Journal selection saved but service unavailable; restart the local app", 503)
			return
		}
	default:
		http.Error(w, "Unknown journal action", 400)
		return
	}
	writeJSON(w, s.game.Details())
}

// Restoring provider history cannot select a viewer account. Only the journal
// service's selected projection owns display scope, including cached startup.
func (s *Server) restoreProviderHistory(db *history.Store, seed history.ProviderSeed) {
	s.accountMu.Lock()
	defer s.accountMu.Unlock()
	if s.providers != nil {
		_ = s.providers.AttachHistory(db, seed)
	}
}
