package gamestate

import (
	"context"
	"errors"
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/perfstats"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Jakoczig/eridion/go/internal/docking"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/navcontext"
	"github.com/Jakoczig/eridion/go/internal/sidecar"
)

// Summary is the entire public transport projection. Never add paths, identity,
// raw records, inventories or free-form diagnostic messages to this type.
type Summary struct {
	Stage            string `json:"stage,omitempty"`
	Cached           bool   `json:"cached,omitempty"`
	CachedAt         string `json:"cachedAt,omitempty"`
	SourceState      string `json:"sourceState"`
	CurrentSystem    string `json:"currentSystem"`
	LastEventType    string `json:"lastEventType"`
	LastEventAt      string `json:"lastEventAt"`
	ImportInProgress bool   `json:"importInProgress"`
	EventsRead       uint64 `json:"eventsRead"`
}
type Options struct {
	// DisplayAccount receives the commander every trusted display shows, whether
	// a single-account legacy grant is verified, and whether the account is
	// host-authorized (resolved default or launcher selection) rather than the
	// journal-active fallback used before a default is chosen.
	DisplayAccount func(fid string, verifiedSingle bool, authoritative bool)
	// ProviderAccount is told the commander whose provider namespace may now
	// run when single-commander adoption resolves the default; until then
	// the provider manager stays blocked. Called with the service lock held.
	ProviderAccount func(string)
	ProviderSidecar func(sidecar.Change)
	OnHistoryReady  func(*history.Store, history.ProviderSeed)
	StorageDir      string
	ProviderRestore func(string, string)
	ProviderEvent   func(journal.Event, journal.Phase)
	EnableParity    bool
	LegacyTrial     bool
	Directory       string
	Discovery       journal.DiscoveryOptions
	PollInterval    time.Duration
	watchJournal    bool
	ConfigError     string
}
type SourceDetails struct {
	ReaderBytes                uint64
	Directory, Override, Error string
	ReaderStarts               uint64
	ActiveReaders              int
	Sidecars                   map[string]string
}
type commanderState struct{ system, systemAddress, marketID string }
type selection struct {
	directory string
	reply     chan error
}
type maintenanceRequest struct {
	kind, source string
	reply        chan error
}
type Service struct {
	legacyTransition    LegacyTransition
	legacyTransitions   []LegacyTransition
	landingPad          docking.Model
	startup             journal.Startup
	needsStartupRebuild bool
	accounts            AccountSettings
	accountsError       string
	// frontierModules caches, per commander, the Frontier module IDs that
	// passed ship verification (Task 16), refreshed at most every 30 s.
	frontierModules map[string]frontierModuleCache
	// defaultInvalid explains why the stored default (or a migrated legacy
	// selection) is not used: it names no verified commander once history is
	// complete. The launcher asks once; providers stay blocked meanwhile.
	defaultInvalid   string
	legacyPairingFID string
	statisticsKey    string
	statisticsJSON   []byte
	bioStatus        []byte
	// bioObservation numbers each Status observation delivered by the
	// sidecar reader; bioStatusObservation is the number of bioStatus.
	bioObservation       uint64
	telemetry            statusTelemetry
	bioStatusObservation uint64
	// bioStatusUnreadable: the latest Status delivery could not be read (a
	// write in progress). bioStatus keeps the last valid snapshot for the
	// radar; sample location waits for the next valid read (G4I).
	bioStatusUnreadable bool
	bioSurface          surfaceState
	bioCache            bioInference
	maintenance         chan maintenanceRequest
	hasFreshLive        bool
	activeSource        string
	store               *history.Store
	databaseError       string
	lastPersistPublish  time.Time
	restored            bool
	cachedProjection    *Projections
	cachedProjectionFID string
	navigationContext   *navcontext.Model
	navSignal           navContextSignal
	reorderPending      bool // a chronological rebuild after a discovery backlog is pending
	mu                  perfstats.Mutex
	views               projectionState
	opts                Options
	summary             Summary
	details             SourceDetails
	commanders          map[string]commanderState
	order               []string
	unknown             commanderState
	active              string
	stopped             bool
	subscribers         map[chan Summary]struct{}
	selectSource        chan selection
	done                chan struct{}
	closed              bool
	running             atomic.Bool

	// bioWitness numbers committed live samples; bioPollRequest asks the
	// service loop for a Status poll that starts after such a commit.
	bioWitness     uint64
	bioPollRequest chan struct{}
	// bioSidecar is the current sidecar reader, used for the post-commit
	// Status read that locates samples without waiting for the next poll.
	bioSidecar *sidecar.Reader

	// Diagnostic log state (G4H): log transitions, not steady state.
	logState          diaglog.Changes
	lastLiveCommander string
}

func NewService(opts Options) (*Service, error) {
	if opts.PollInterval <= 0 {
		opts.PollInterval = 500 * time.Millisecond
		opts.watchJournal = true
	}
	initialStage := ""
	if opts.StorageDir != "" {
		initialStage = "RESTORING_CACHE"
	}
	accounts, accountsError := loadAccountsForService(opts.StorageDir)
	svc := &Service{accounts: accounts, accountsError: accountsError, maintenance: make(chan maintenanceRequest), navigationContext: navcontext.New(), views: newProjectionState(), opts: opts, summary: Summary{Stage: initialStage, SourceState: "waiting", ImportInProgress: true}, details: SourceDetails{Override: opts.Directory, Sidecars: map[string]string{}}, commanders: map[string]commanderState{}, subscribers: map[chan Summary]struct{}{}, selectSource: make(chan selection), done: make(chan struct{}), bioPollRequest: make(chan struct{}, 1)}
	svc.mu.Named("game.mu")
	return svc, nil
}

// beforeStartupRebuild is a test hook run between restoring a legacy cache
// and rebuilding its startup projections; nil in production.
var beforeStartupRebuild func(*Service)

func (s *Service) Snapshot() Summary {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.selectedSummaryLocked()
}
func (s *Service) Details() SourceDetails {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.details
	d.Sidecars = map[string]string{}
	for k, v := range s.details.Sidecars {
		d.Sidecars[k] = v
	}
	return d
}

// liveTailingLocked reports a live journal source: no historical import and a
// live tail, including one holding an unterminated line ("partial") or that
// saw a malformed line earlier ("parse_warning"). Those states describe the
// reader, not stale gameplay; requiring exactly "live" blanked the radar on
// every split journal write and disabled it for the rest of a session after
// one malformed line (G4I).
func (s *Service) liveTailingLocked() bool {
	if s.summary.ImportInProgress {
		return false
	}
	switch s.summary.SourceState {
	case "live", "partial", "parse_warning":
		return true
	}
	return false
}

func (s *Service) publishLocked() {
	if state := s.summary.Stage + "/" + s.summary.SourceState + "/" + strconv.FormatBool(s.summary.ImportInProgress); s.logState.Changed("summary", state) {
		diaglog.Info("journal.state", "Journal service state changed", "stage", s.summary.Stage, "source", s.summary.SourceState, "importing", s.summary.ImportInProgress, "eventsRead", s.summary.EventsRead, "cached", s.summary.Cached)
	}
	if s.opts.DisplayAccount != nil {
		fid := s.displayFIDLocked()
		s.opts.DisplayAccount(fid, !s.accounts.Multiple && s.legacyPairingFID != "" && s.legacyPairingFID == fid && len(s.commanders) == 1, fid != "" && fid == s.hostAccountLocked())
	}
	s.publishProjectionsLocked()
	for ch := range s.subscribers {
		select {
		case ch <- s.selectedSummaryLocked():
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- s.selectedSummaryLocked():
			default:
			}
		}
	}
}
func (s *Service) Subscribe(ctx context.Context) (<-chan Summary, func()) {
	ch := make(chan Summary, 1)
	s.mu.Lock()
	if s.closed || len(s.subscribers) >= 128 {
		s.mu.Unlock()
		close(ch)
		return ch, func() {}
	}
	s.subscribers[ch] = struct{}{}
	ch <- s.selectedSummaryLocked()
	s.mu.Unlock()
	var once sync.Once
	finished := make(chan struct{})
	stop := func() {
		once.Do(func() {
			s.mu.Lock()
			if _, ok := s.subscribers[ch]; ok {
				delete(s.subscribers, ch)
				close(ch)
			}
			s.mu.Unlock()
			close(finished)
		})
	}
	go func() {
		select {
		case <-ctx.Done():
			stop()
		case <-finished:
		case <-s.done:
			stop()
		}
	}()
	return ch, stop
}
func (s *Service) SetDirectory(ctx context.Context, dir string) error {
	if dir != "" {
		if err := journal.ValidateDir(dir); err != nil {
			return err
		}
	}
	cmd := selection{directory: dir, reply: make(chan error, 1)}
	select {
	case s.selectSource <- cmd:
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return errors.New("journal service stopped")
	}
	select {
	case err := <-cmd.reply:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return errors.New("journal service stopped")
	}
}
func (s *Service) Run(ctx context.Context) error {
	if !s.running.CompareAndSwap(false, true) {
		return errors.New("journal service already running")
	}
	defer func() {
		s.mu.Lock()
		s.closed = true
		s.closeProjectionsLocked()
		s.summary.SourceState = "stopped"
		for ch := range s.subscribers {
			delete(s.subscribers, ch)
			close(ch)
		}
		s.mu.Unlock()
		close(s.done)
	}()
	var reader *journal.Reader
	var snapshots *sidecar.Reader
	var stop context.CancelFunc
	var finished chan struct{}
	stopReader := func() {
		if stop != nil {
			stop()
			<-finished
			stop = nil
		}
		s.mu.Lock()
		s.details.ActiveReaders = 0
		s.mu.Unlock()
	}
	defer func() {
		if s.store != nil {
			_ = s.store.Close()
		}
	}()
	defer stopReader()

	if s.opts.StorageDir != "" {
		db, err := history.Open(s.opts.StorageDir)
		if err == nil {
			s.mu.Lock()
			s.store = db
			// Decide legacy trust only from the complete pre-import database, never
			// the first commander encountered while replaying A/B journal files.
			if people, e := db.Commanders(); e == nil && len(people) == 1 {
				s.legacyPairingFID = people[0].FID
			}
			s.summary.Stage = "RESTORING_CACHE"
			s.mu.Unlock()
			raw, e := db.Cache()
			if e == nil && len(raw) > 0 {
				s.mu.Lock()
				e = s.restoreCacheLocked(raw)
				if errors.Is(e, errCacheFormat) {
					// Older build: rebuild every derived view from the
					// retained journal history (original files not needed).
					e = nil
					s.needsStartupRebuild = true
					s.summary.ImportInProgress = true
					s.summary.SourceState = "replaying"
				} else if e == nil {
					s.restored = true
					// No default adoption here: the cache has not yet seen the
					// journals written while ERIDION was closed. Adoption and
					// default validation run when the catch-up import completes.
					s.summary.Cached = true
					s.summary.Stage = "CATCHING_UP"
					savedSummary := s.summary
					s.summary.ImportInProgress = false
					s.summary.SourceState = "live"
					v := s.projectionLocked()
					s.summary = savedSummary
					v.Source = savedSummary
					s.holdProjectionLocked(v)
					if s.needsStartupRebuild {
						// A legacy cache lacks startup projections: report the
						// rebuild as an import before releasing the lock so no
						// observer sees a "complete" summary with empty views.
						s.summary.ImportInProgress = true
						s.summary.SourceState = "replaying"
					}
				}
				s.mu.Unlock()
			}
			if e == nil && s.needsStartupRebuild {
				if beforeStartupRebuild != nil {
					beforeStartupRebuild(s)
				}
				e = s.rebuildDerived(ctx)
			}
			err = e
		}
		if err != nil {

			s.mu.Lock()
			s.databaseError = "Database could not be verified. Original files retained; use Data/History recovery."
			s.details.Error = s.databaseError
			s.summary.Stage = "DB_ERROR"
			s.summary.SourceState = "db_error"
			s.summary.ImportInProgress = false
			s.publishLocked()
			s.mu.Unlock()
			for err != nil {
				select {
				case request := <-s.maintenance:
					if s.store == nil {
						request.reply <- errors.New("A verified database is required; restore a backup and restart")
						continue
					}
					err = s.rebuildDerived(ctx)
					request.reply <- err
				case <-ctx.Done():
					return nil
				case request := <-s.selectSource:
					request.reply <- errors.New("database recovery required")
				}
			}
		}
		if s.opts.OnHistoryReady != nil {
			seed, e := db.ProviderSeed(s.activeSource)
			if e == nil {
				s.opts.OnHistoryReady(db, seed)
			}
		}
	}

	opts := s.opts
	directory := ""
	found := false
	statusWake := make(chan struct{}, 1)
	configure := func(reset bool) {
		discovery := opts.Discovery
		discovery.Override = opts.Directory
		result, err := journal.Discover(ctx, discovery)
		if opts.ConfigError != "" {
			result = journal.DiscoveryResult{}
			err = errors.New(opts.ConfigError)
		}
		found = result.Found
		if result.Directory != directory || reset {
			stopReader()
			diaglog.Info("journal.directory", "Journal directory selected", "found", result.Found, "path", diaglog.Path(result.Directory), "reset", reset)
			directory = result.Directory
			reader = nil
			snapshots = nil
			s.mu.Lock()
			s.bioSidecar = nil
			if s.store == nil {
				s.resetProjectionsLocked()
				s.commanders = map[string]commanderState{}
				s.order = nil
				s.unknown = commanderState{}
				s.active = ""
				s.stopped = false
				s.summary = Summary{SourceState: "waiting", ImportInProgress: directory != ""}
			} else {
				s.summary.ImportInProgress = directory != ""
				s.summary.Cached = s.restored
				if s.restored {
					s.summary.Stage = "CATCHING_UP"
				} else {
					s.summary.Stage = "INITIAL_IMPORT"
				}
			}
			s.clearBioSurfaceLocked(true)
			s.details.Directory = directory
			s.details.Override = opts.Directory
			s.details.Sidecars = map[string]string{}
			s.publishLocked()
			s.mu.Unlock()
			if directory != "" && opts.ConfigError == "" {
				var durable journal.Durable
				if s.store != nil {
					durable = s
				}
				// Task 9: when a large backlog committed history behind the
				// active journal, rebuild derived state chronologically from
				// durable history (the existing maintenance path stops and
				// restarts the reader). Asynchronous: the reader calls this.
				reordered := func() {
					if s.store == nil {
						return
					}
					// Marked synchronously, before the reader reports an empty
					// backlog, so the out-of-order state is never presented
					// as a finished import while the rebuild is pending.
					s.mu.Lock()
					s.reorderPending = true
					s.mu.Unlock()
					go func() {
						_ = s.RebuildDerived(ctx, "")
						s.mu.Lock()
						s.reorderPending = false
						s.mu.Unlock()
					}()
				}
				reader, _ = journal.NewReader(directory, journal.ReaderOptions{PollInterval: opts.PollInterval, NotifyChanges: opts.watchJournal, StatusChanged: func() {
					select {
					case statusWake <- struct{}{}:
					default:
					}
				}, Durable: durable, HistoryReordered: reordered})
				snapshots, _ = sidecar.NewReader(directory, sidecar.Options{StationData: s.store != nil})
				s.mu.Lock()
				s.bioSidecar = snapshots
				s.mu.Unlock()
				if reader != nil {
					readerCtx, cancel := context.WithCancel(ctx)
					stop = cancel
					finished = make(chan struct{})
					activeReader := reader
					completed := finished
					s.mu.Lock()
					s.details.ReaderStarts++
					s.details.ActiveReaders = 1
					s.mu.Unlock()
					go func() {
						defer close(completed)
						if err := activeReader.Run(readerCtx, s.apply); err != nil {
							s.mu.Lock()
							s.databaseError = "Source/database commit failed; committed history retained. Review Data/History."
							s.summary.Stage = "DB_ERROR"
							s.summary.Cached = true
							s.publishLocked()
							s.mu.Unlock()
						}
					}()
				}
			}
		}
		s.mu.Lock()
		s.details.Error = ""
		if err != nil {
			_, statErr := os.Stat(result.Directory)
			if opts.ConfigError != "" || !os.IsNotExist(statErr) {
				s.details.Error = err.Error()
				s.summary.SourceState = "source_error"
				s.summary.ImportInProgress = false
			}
		}
		s.publishLocked()
		s.mu.Unlock()
	}
	pollSnapshots := func(statusOnly bool) {
		if snapshots != nil && found {
			// Samples committed before this point can be located by what
			// this poll reads; later ones wait for the next poll.
			s.mu.Lock()
			started := s.bioWitness
			s.mu.Unlock()
			var changes []sidecar.Change
			if statusOnly {
				changes, _ = snapshots.PollStatus(ctx)
			} else {
				changes, _ = snapshots.Poll(ctx)
			}
			s.mu.Lock()
			persist := len(changes) > 0
			if len(changes) == 1 && changes[0].Kind == "Status" &&
				sameGameplayStatus(s.bioStatus, changes[0]) {
				persist = false
			}
			var beforeSidecars []byte
			var cacheErr error
			if s.store != nil && persist && s.databaseError == "" {
				beforeSidecars, cacheErr = s.cacheLocked()
			}
			if cacheErr == nil && s.databaseError == "" {
				for _, change := range changes {
					s.details.Sidecars[change.Kind] = change.State
					s.sidecarProjectionLocked(change)
				}
				if s.store != nil && persist && ctx.Err() == nil {
					var raw []byte
					raw, cacheErr = s.cacheLocked()
					if cacheErr == nil {
						cacheErr = s.store.SaveCache(ctx, raw)
					}
					if cacheErr != nil {
						_ = s.restoreCacheLocked(beforeSidecars)
						s.databaseError = "Sidecar cache could not be committed; previous verified cache retained. Review Data/History."
						s.summary.Stage = "DB_ERROR"
					}
				}
				if cacheErr == nil && s.opts.ProviderSidecar != nil {
					for _, change := range changes {
						s.opts.ProviderSidecar(change)
					}
				}
			}
			s.resolveBioPendingLocked(started)
			if statusOnly {
				s.publishProjectionsLocked()
			}
			s.mu.Unlock()
		}
	}
	configure(true)
	ticker := time.NewTicker(opts.PollInterval)
	defer ticker.Stop()
	statusTimer := time.NewTimer(time.Hour)
	statusTimer.Stop()
	defer statusTimer.Stop()
	var statusReady <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return nil
		case request := <-s.maintenance:
			if s.store == nil {
				request.reply <- errors.New("Database unavailable")
				continue
			}
			stopReader()
			var err error
			if request.kind == "reimport" {
				err = s.store.ReimportSource(request.source)
			}
			if err == nil {
				err = s.rebuildDerived(ctx)
			}
			if err == nil {
				configure(true)
			}
			request.reply <- err
		case cmd := <-s.selectSource:
			opts.Directory = cmd.directory
			opts.ConfigError = ""
			configure(true)
			cmd.reply <- nil
		case <-s.bioPollRequest:
			if statusReady == nil {
				statusTimer.Reset(15 * time.Millisecond)
				statusReady = statusTimer.C
			}
		case <-statusWake:
			if statusReady == nil {
				statusTimer.Reset(15 * time.Millisecond)
				statusReady = statusTimer.C
			}
		case <-statusReady:
			statusReady = nil
			pollSnapshots(true)
		case <-ticker.C:
			if opts.ConfigError == "" && (!found || reader == nil || reader.Stats().SourceState == "waiting") {
				configure(false)
			}
			pollSnapshots(false)
			s.mu.Lock()
			before := s.summary
			if reader != nil {
				stats := reader.Stats()
				s.details.ReaderBytes = stats.BytesRead
				s.summary.SourceState = stats.SourceState
				// A draining discovery backlog is still an import (review #1):
				// older batches are applied after the newest journals, so the
				// derived state is not chronological until the backlog drains
				// and the single rebuild runs. Ingestion and durable commits
				// continue; displays show catching-up instead of a live state
				// built from older journals.
				s.summary.ImportInProgress = stats.ImportInProgress || stats.Backlog > 0 || s.reorderPending
				if stats.SourceState == "live" || stats.SourceState == "replaying" {
					if stats.Pending {
						s.summary.SourceState = "partial"
					} else if stats.MalformedLines > 0 {
						s.summary.SourceState = "parse_warning"
					} else if s.stopped {
						s.summary.SourceState = "waiting_game"
					}
				}
				if s.databaseError != "" {
					s.summary.Stage = "DB_ERROR"
					s.details.Error = s.databaseError
				} else {
					s.details.Error = stats.LastError
				}
			} else {
				s.summary.ImportInProgress = false
			}
			backlog := reader != nil && reader.Stats().Backlog > 0
			if !s.summary.ImportInProgress && !backlog {
				// History is complete: check the stored default against the
				// verified commanders, then adopt one only if exactly one
				// verified commander exists, never by import order.
				s.validateDefaultLocked()
				s.adoptDefaultLocked()
			}
			if s.store != nil && s.databaseError == "" {
				if s.summary.ImportInProgress || backlog {
					if s.restored {
						s.summary.Stage = "CATCHING_UP"
					} else {
						s.summary.Stage = "INITIAL_IMPORT"
					}
				} else if s.summary.SourceState == "source_error" || s.summary.SourceState == "permission_error" {
					s.summary.Stage = "SOURCE_UNAVAILABLE"
				} else if s.summary.Cached || s.stopped || reader == nil || reader.Stats().SourceState == "waiting" {
					s.summary.Stage = "WAITING_FOR_GAME"
				} else {
					s.summary.Stage = "LIVE"
				}
				if !s.summary.ImportInProgress {
					s.cachedProjection = nil
				}
			}
			if s.summary.SourceState == "live" && !s.summary.ImportInProgress && (before.SourceState != "live" || before.ImportInProgress) {
				// Becoming live: evaluate the last Status snapshot, which may
				// have been read during import (AUD-05, unchanged Status).
				s.captureBioLocked()
			}
			s.publishProjectionsLocked()
			if s.summary != before {
				s.publishLocked()
			}
			s.mu.Unlock()
		}
	}
}
func safeText(text string) bool {
	if text == "" || utf8.RuneCountInString(text) > 128 {
		return false
	}
	for _, r := range text {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func (s *Service) apply(event journal.Event, phase journal.Phase) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.applyEventLocked(event, phase)
	if s.opts.ProviderEvent != nil {
		// Without the durable history pipeline there is no publication
		// evidence (final verification B4): providers only observe.
		s.opts.ProviderEvent(event, journal.Replay)
	}
	if phase == journal.Live {
		s.publishLocked()
	}
	return nil
}
func (s *Service) applyEventLocked(event journal.Event, phase journal.Phase) {
	if bioContextBoundary(event.Type) {
		s.bioBoundaryLocked(event)
		if phase == journal.Live {
			// Historical replay is not logged record by record.
			diaglog.Debug("bioscan.context", "BioScan context boundary", "event", event.Type, "generation", s.bioSurface.generation)
		}
	}
	s.summary.EventsRead++
	switch event.Type {
	case "Fileheader":
		s.active = ""
		s.unknown = commanderState{}
		s.stopped = false
	case "LoadGame":
		s.active = ""
		s.unknown = commanderState{}
		s.stopped = false
		if safeText(event.FID) {
			if phase == journal.Live {
				diaglog.Info("commander.session", "Live game session started", "commander", diaglog.Commander(event.FID), "previous", diaglog.Commander(s.lastLiveCommander))
				s.lastLiveCommander = event.FID
			}
			s.active = event.FID
			if _, ok := s.commanders[s.active]; !ok {
				if len(s.order) >= 64 {
					delete(s.commanders, s.order[0])
					s.order = s.order[1:]
				}
				s.order = append(s.order, s.active)
				s.commanders[s.active] = commanderState{}
				if phase == journal.Live && !s.summary.ImportInProgress {
					s.adoptDefaultLocked() // first verified live identity
				}
			}
		}
	case "Location", "FSDJump", "CarrierJump":
		name := strings.TrimSpace(event.SystemName)
		if safeText(name) {
			state := commanderState{system: name, systemAddress: event.SystemAddress, marketID: event.MarketID}
			if s.active == "" {
				s.unknown = state
			} else {
				s.commanders[s.active] = state
			}
			s.stopped = false
		}
	case "Shutdown":
		s.stopped = true
	}
	s.applyProjectionsLocked(event, phase)
	s.captureLegacyTransitionLocked(event, phase)
	s.observeLandingPadLocked(event, phase)
	state := s.unknown
	if s.active != "" {
		state = s.commanders[s.active]
	}
	s.summary.CurrentSystem = state.system
	switch event.Type {
	case "Fileheader", "LoadGame", "Location", "FSDJump", "CarrierJump", "StartJump", "Shutdown":
		s.summary.LastEventType = event.Type
		s.summary.LastEventAt = ""
		if !event.Timestamp.IsZero() {
			s.summary.LastEventAt = event.Timestamp.UTC().Format(time.RFC3339Nano)
		}
	}
}

// SystemIdentity is used only by the fixed-host opt-in community lookup.
// It never exposes commander identity and is unavailable during replay/gaps.
func (s *Service) SystemIdentity() (string, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.liveTailingLocked() || s.active == "" || s.displayFIDLocked() != s.active {
		return "", ""
	}
	c := s.commanders[s.active]
	v := s.views.exploration.View(s.active, c.systemAddress)
	if v.SystemName != c.system || (v.SurveyState == "unverified" || v.SurveyState == "in_transit_last_known") {
		return "", ""
	}
	return c.system, c.systemAddress
}
