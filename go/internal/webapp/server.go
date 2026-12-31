package webapp

import (
	"context"
	"errors"
	"github.com/Jakoczig/eridion/go/internal/atlas"
	"github.com/Jakoczig/eridion/go/internal/community"
	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
	"github.com/Jakoczig/eridion/go/internal/gameinstall"
	"github.com/Jakoczig/eridion/go/internal/gamestate"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/netcost"
	"github.com/Jakoczig/eridion/go/internal/providers"
	"io/fs"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

type Server struct {
	// autoCopy is the host-owned Auto copy switch (G4I final refinement).
	autoCopyOnce  sync.Once
	autoCopyValue *autoCopy

	legacyTrial      bool
	atlas            *atlas.Manager
	spatial          *atlas.SpatialManager
	demand           demandRegistry
	payloads         encodedPayloads
	navContext       navContextMemo
	accountMu        sync.Mutex
	accountConfirmed atomic.Bool
	copyWaypoint     func(string) error
	gameControls     *gamecontrol.Service
	bindings         *gameBindings
	// targeting: the Spansh auto-targeting setup (13 December).
	targeting         *targetingSetup
	routeHide         hiddenRoutes
	saveFieldCSV      func(string, string) error
	diagnostics       diagnosticsHooks
	diagMu            sync.Mutex
	communityTest     *community.ConnectionTest
	diagJobs          map[string]*diagJob
	diagOrder         []string
	diagWorkers       map[string]bool
	diagSleep         func(context.Context, time.Duration) error
	round             serviceRound    // startup service checks (service_round.go)
	tested            map[string]bool // services with a test result from this process (diagMu)
	chooseAvatar      func() ([]byte, error)
	providers         *providers.Manager
	openAuthorization func(string) error
	companion         *companionState
	launcherReady     chan struct{}
	historyReady      chan struct{} // the player's database is open
	historyOnce       sync.Once
	updates           Updates
	openReleasePage   func() error
	launcherOnce      sync.Once
	setupMu           sync.Mutex
	discovery         setupDiscovery
	// First-launch hooks: the installation search, the journal discovery
	// options, the native folder dialog, and the native game input for an
	// installation located later.
	discoverGame   func(context.Context, gameinstall.Result) gameinstall.Result
	journalOptions journal.DiscoveryOptions
	chooseFolder   func(string) (string, error)
	gameInput      func([]string) gamecontrol.Input
	// readNetCost asks the system whether the connection is metered (nil:
	// not known, as in tests and fixtures).
	readNetCost               func() netcost.State
	netCostInterval           time.Duration
	netCost                   atomic.Value // netcost.State
	community                 *community.Manager
	edsmDB                    atomic.Pointer[history.Store] // set once the EDSM permission merge is recorded
	fixtureCommander          bool
	autoInstallMaps           bool
	routeEnrichment           *routeEnrichment
	http                      *http.Server
	listener                  net.Listener
	url                       string
	done                      chan struct{}
	once                      sync.Once
	closeErr                  error
	sessions                  *sessionStore
	socketMu                  sync.Mutex
	sockets                   map[*websocket.Conn]string // connection scope
	account                   accountEpochState
	closing                   bool
	clientReady               chan struct{}
	readyOnce                 sync.Once
	remote                    *remoteManager
	pingInterval, pongTimeout time.Duration
	g2b                       bool
	g2c                       bool
	g2d                       bool
	g2e                       bool
	game                      *gamestate.Service
	gameCancel                context.CancelFunc
	gameContext               context.Context
	// telemetry is the live Ship Status telemetry (17 December).
	telemetry *shipTelemetryWatch
	// fuel is the host's insufficient-fuel warning (16 December).
	fuel                *fuelWatch
	gameDone            chan struct{}
	gameConfigMu        sync.Mutex
	profile             string
	journalReady        chan struct{}
	journalReadyOnce    sync.Once
	navigationReady     chan struct{}
	navigationReadyOnce sync.Once
	navigationSmoke     bool
}

func StartLocal(ctx context.Context, assets fs.FS) (*Server, error) {
	return startLocal(ctx, assets, "")
}
func StartLocalWithStorage(ctx context.Context, assets fs.FS, dir string) (*Server, error) {
	return startLocal(ctx, assets, dir)
}
func startLocal(ctx context.Context, assets fs.FS, dir string) (*Server, error) {
	return StartLocalWithOptions(ctx, assets, Options{StorageDir: dir})
}
func StartLocalWithOptions(ctx context.Context, assets fs.FS, opts Options) (*Server, error) {
	dir := opts.StorageDir
	if opts.EnableJournal && dir == "" {
		return nil, errors.New("journal ingestion requires an exclusively locked private profile")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if assets == nil {
		return nil, errors.New("frontend assets missing")
	}
	if _, err := fs.Stat(assets, "index.html"); err != nil {
		return nil, errors.New("frontend assets missing")
	}
	fresh := dir != "" && freshProfile(dir)
	listener, keepAddress, err := listenLocal(dir)
	if err != nil {
		return nil, errors.New("cannot start local service")
	}
	server := &Server{legacyTrial: opts.LegacyTrial, url: "http://" + listener.Addr().String(), done: make(chan struct{}), clientReady: make(chan struct{}), pingInterval: 20 * time.Second, pongTimeout: 10 * time.Second}
	server.journalReady = make(chan struct{})
	server.launcherReady = make(chan struct{})
	server.historyReady = make(chan struct{})
	server.updates, server.openReleasePage = opts.Updates, opts.OpenReleasePage
	server.navigationReady = make(chan struct{})
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	server.sessions = newSessionStore(port, time.Now)
	server.fuel = newFuelWatch()
	server.telemetry = newShipTelemetryWatch()
	server.sockets = make(map[*websocket.Conn]string)
	server.account.init()
	server.listener = listener
	server.http = &http.Server{Handler: server.handler(NewStaticHandler(assets)), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	if dir != "" {
		manager, err := newRemote(server, assets, dir, opts.LANRemote)
		if err != nil {
			listener.Close()
			return nil, err
		}
		keepAddress() // the profile is locked for this process from here on
		server.remote = manager
		if opts.EnableParity {
			server.atlas = atlas.New(ctx, dir)
			server.spatial = atlas.NewSpatial(ctx, dir)
			opts.ProviderOptions.RequireHistory = opts.EnableJournal
			server.providers = providers.New(ctx, dir, opts.ProviderOptions)
			if opts.CommunityClient == nil {
				opts.CommunityClient = server.providers.PublicReadClient()
			}
			server.community = community.NewWithClock(dir, opts.CommunityClient, opts.CommunityNow)
			if opts.CommunityAstronomySpacing > 0 {
				server.community.SetAstronomySpacing(opts.CommunityAstronomySpacing)
			}
			if opts.EnableJournal {
				server.community.RequireHistory()
			}
			server.wireEDSMConsent()
			server.openAuthorization = opts.OpenAuthorization
			server.fixtureCommander = opts.FixtureCommander
			server.autoInstallMaps = opts.AutoInstallMaps
			server.readNetCost, server.netCostInterval = opts.NetworkCost, opts.NetworkCostInterval
		}
		server.round.quiet, server.round.poll = opts.ServiceCheckQuiet, opts.ServiceCheckPoll
		server.initServiceRound()
		server.startGame(ctx, opts)
		if fresh && server.profile != "" {
			server.beginSetup()
		}
		if server.updates != nil {
			go server.followUpdates(server.gameContext)
		}
		if server.g2e {
			server.initCompanion(opts)
			server.initGameControls(opts)
			if server.atlas != nil || server.spatial != nil {
				go server.watchGalaxyMap(ctx)
			}
			if server.community != nil && (opts.LANRemote || opts.FixtureWholeRoute) {
				if opts.LANRemote && server.providers != nil {
					server.community.SetPreferredAstronomy(server.providers.ReadSpanshAstronomy)
				}
				server.startRouteEnrichment(server.gameContext)
			}
			if server.game != nil {
				server.startAutoCopy(server.gameContext)
				go server.watchFuel(server.gameContext)
				if server.providers != nil {
					go server.watchCommunityGoals(server.gameContext)
				}
			}
		}
		// Normal mode with no display: prepare no view-only projections.
		server.recomputeDemand()
		manager.mu.Lock()
		if manager.state.Enabled {
			var err error
			if manager.lan {
				err = manager.restartLANLocked()
			} else {
				err = manager.enableLocked("", manager.state.Address, manager.state.Port)
			}
			if err != nil {
				if manager.lan {
					manager.notice = "The remote display server did not start. Check the network adapter and port, then enable it again."
					if manager.bindError != "" {
						manager.notice = "The remote display server did not start: " + manager.bindError
					}
				} else {
					manager.notice = "Remote startup failed. Check the host address, port and certificate storage, then enable again."
				}
				if !manager.fault {
					manager.state.Enabled = false
					manager.state.Active = false
					if err = manager.saveLocked(); err != nil {
						manager.failLocked()
					}
				}
			}
		}
		manager.mu.Unlock()
	}
	go func() { _ = server.http.Serve(listener) }()
	go func() {
		select {
		case <-ctx.Done():
			closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = server.Close(closeCtx)
		case <-server.done:
		}
	}()
	return server, nil
}

func (s *Server) URL() string           { return s.url }
func (s *Server) Done() <-chan struct{} { return s.done }

// ClientReady is signaled only after an authenticated loading-status RPC.
func (s *Server) ClientReady() <-chan struct{}           { return s.clientReady }
func (s *Server) JournalClientReady() <-chan struct{}    { return s.journalReady }
func (s *Server) NavigationClientReady() <-chan struct{} { return s.navigationReady }
func (s *Server) Close(ctx context.Context) error {
	s.once.Do(func() {
		if s.gameControls != nil {
			s.gameControls.Cancel()
		}
		if s.atlas != nil {
			s.atlas.Close()
		}
		if s.spatial != nil {
			s.spatial.Close()
		}
		if s.providers != nil {
			s.providers.Close()
		}
		if s.community != nil {
			s.community.Close()
		}
		s.gameConfigMu.Lock()
		s.sessions.clear()
		var remoteErr error
		gameStopped := true
		if s.gameCancel != nil {
			s.gameCancel()
			select {
			case <-s.gameDone:
			case <-ctx.Done():
				gameStopped = false
				s.closeErr = ctx.Err()
			}
		}
		if s.remote != nil {
			if gameStopped {
				remoteErr = s.remote.close()
			} else {
				// Stop admission immediately, but retain the profile lock until the
				// old source reader exits, even after a shutdown deadline.
				s.remote.mu.Lock()
				s.remote.stopLocked()
				s.remote.mu.Unlock()
				go func() { <-s.gameDone; _ = s.remote.close() }()
			}
		}
		// Let admitted slow handlers finish, recheck their now-invalid session,
		// and return before Shutdown waits for active HTTP requests.
		s.gameConfigMu.Unlock()
		s.socketMu.Lock()
		s.closing = true
		connections := make([]*websocket.Conn, 0, len(s.sockets))
		for conn := range s.sockets {
			connections = append(connections, conn)
		}
		s.socketMu.Unlock()
		for _, conn := range connections {
			_ = conn.CloseNow()
		}
		shutdownErr := s.http.Shutdown(ctx)
		if shutdownErr != nil {
			_ = s.http.Close()
		}
		// Shutdown does not know a listener that Serve has not taken yet. The
		// next start needs this port, so it is free when Close returns.
		_ = s.listener.Close()
		s.closeErr = errors.Join(s.closeErr, shutdownErr, remoteErr)
		close(s.done)
	})
	return s.closeErr
}
