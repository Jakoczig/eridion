package gamestate

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"github.com/Jakoczig/eridion/go/internal/activitystate"
	"github.com/Jakoczig/eridion/go/internal/catalog"
	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/memento"
	"github.com/Jakoczig/eridion/go/internal/navcontext"
	"github.com/Jakoczig/eridion/go/internal/navstate"
	"github.com/Jakoczig/eridion/go/internal/paritystate"
	"github.com/Jakoczig/eridion/go/internal/perfstats"
	"github.com/Jakoczig/eridion/go/internal/shipstate"
	"os"
	"time"
)

// The catalogue digest changes whenever bundled catalogue data or review
// decisions change, so cached projections are rebuilt with the new module
// identities (Task 16; G3I review F6).
// bioIdentityFormat: exploration bodies carry stable genus IDs (Task 6).
const bioIdentityFormat = "bio-genus-ids-g3j-1"

// signalFormat: a complete signal list without biology is a known zero. The
// reducer's types did not change, so this rebuilds existing profiles once.
const signalFormat = "signals-known-zero-g4i-1"

var reducerFormat = shipstate.CacheFormat + paritystate.CacheFormat + activitystate.CacheFormat + navstate.CacheFormat + navcontext.CacheFormat + explorestate.CacheFormat + "catalog-" + catalog.DataDigest() + bioIdentityFormat + signalFormat

type cacheCommander struct{ System, SystemAddress, MarketID string }
type reducerCache struct {
	StartupVersion uint
	Startup        journal.Startup
	ActiveSource   string
	Format         string
	Summary        Summary
	Active         string
	Stopped        bool
	Order          []string
	Unknown        cacheCommander
	Commanders     map[string]cacheCommander
	Ship           *shipstate.Model
	Parity         *paritystate.Model
	Activity       *activitystate.Model
	Navigation     *navstate.Model
	Exploration    *explorestate.Model
	Context        *navcontext.Model
}

func cacheState(v commanderState) cacheCommander {
	return cacheCommander{v.system, v.systemAddress, v.marketID}
}
func uncached(v cacheCommander) commanderState {
	return commanderState{v.System, v.SystemAddress, v.MarketID}
}
func (s *Service) cacheLocked() ([]byte, error) {
	defer func(start time.Time) { perfstats.Observe("checkpoint.serialize", time.Since(start)) }(time.Now())
	c := reducerCache{ActiveSource: s.activeSource, Format: reducerFormat, Summary: s.summary, Active: s.active, Stopped: s.stopped, Order: s.order, Unknown: cacheState(s.unknown), Commanders: map[string]cacheCommander{}, Ship: s.views.ship, Parity: s.views.parity, Activity: s.views.activity, Navigation: s.views.navigation, Exploration: s.views.exploration, Context: s.navigationContext}
	for k, v := range s.commanders {
		c.Commanders[k] = cacheState(v)
	}
	c.StartupVersion = 1
	c.Startup = s.startup
	c.Summary.CachedAt = time.Now().UTC().Format(time.RFC3339Nano)
	return memento.Encode(c)
}

// errCacheFormat marks a cache written by a build with another reducer
// format. It is derived data: startup rebuilds it from retained history
// instead of entering database recovery (G3J).
var errCacheFormat = errors.New("Derived cache format changed; rebuilding from history")

func (s *Service) restoreCacheLocked(raw []byte) error {
	var c reducerCache
	if len(raw) > 32<<20 {
		return errors.New("Cache budget exceeded")
	}
	// Read only the format first (gob skips the other fields), so a cache
	// whose reducer types changed is still recognised as an older format.
	var header struct{ Format string }
	if err := gob.NewDecoder(bytes.NewReader(raw)).Decode(&header); err != nil {
		return err
	}
	if header.Format != reducerFormat {
		return errCacheFormat
	}
	if err := memento.Decode(raw, &c); err != nil {
		return err
	}
	if c.Format != reducerFormat {
		return errCacheFormat
	}
	if c.Ship == nil || c.Parity == nil || c.Activity == nil || c.Navigation == nil || c.Exploration == nil || c.Context == nil || len(c.Commanders) > 64 {
		return errors.New("Derived cache needs an explicit rebuild")
	}
	if c.StartupVersion > 1 {
		return errors.New("Unsupported startup cache version")
	}
	s.needsStartupRebuild = c.StartupVersion == 0
	s.startup = c.Startup
	s.activeSource = c.ActiveSource
	s.summary = c.Summary
	s.active = c.Active
	s.stopped = c.Stopped
	s.order = c.Order
	s.unknown = uncached(c.Unknown)
	s.commanders = map[string]commanderState{}
	for k, v := range c.Commanders {
		s.commanders[k] = uncached(v)
	}
	s.views.ship = c.Ship
	s.views.parity = c.Parity
	s.views.activity = c.Activity
	c.Navigation.RestoreLinks()
	s.views.navigation = c.Navigation
	c.Exploration.RestoreLinks()
	s.views.exploration = c.Exploration
	s.navigationContext = c.Context
	s.navSignal.gen++
	s.views.dirty = true
	return nil
}
func (s *Service) Resume(src journal.Source) (journal.Checkpoint, error) { return s.store.Resume(src) }
func (s *Service) RejectSource(src journal.Source) error                 { return s.store.Quarantine(src.ID) }
func (s *Service) CommitRecords(records []journal.Record, cp journal.Checkpoint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	beforePad := s.landingPad
	before, err := s.cacheLocked()
	if err != nil {
		return err
	}
	live := false
	applyRecords := records
	if s.activeSource != "" && s.activeSource != cp.Source.ID {
		applyRecords = nil
		for i, r := range records {
			if r.Event.Type == "LoadGame" && !r.Event.Timestamp.IsZero() {
				last, _ := time.Parse(time.RFC3339Nano, s.summary.LastEventAt)
				if !r.Event.Timestamp.Before(last) {
					header := i
					for j := i - 1; j >= 0; j-- {
						if records[j].Event.Type == "Fileheader" {
							header = j
							break
						}
					}
					applyRecords = records[header:]
					break
				}
			}
		}
	}
	s.summary.EventsRead += uint64(len(records) - len(applyRecords))
	// A new file's prelude may end before LoadGame in another transaction.
	// Retain only bounded provisional evidence even when this file is not yet
	// allowed to replace the active projection. No counters/providers are run.
	for _, r := range records[:len(records)-len(applyRecords)] {
		s.startup.Observe(r.Event)
	}
	if len(applyRecords) > 0 {
		s.activeSource = cp.Source.ID
	}
	for _, r := range applyRecords {
		s.applyEventLocked(r.Event, r.Phase)
		if r.Phase == journal.Live {
			live = true
			s.summary.Cached = false
			s.hasFreshLive = true
		}
	}
	if !s.hasFreshLive {
		s.summary.Cached = true
	}
	s.summary.CachedAt = time.Now().UTC().Format(time.RFC3339Nano)
	after, err := s.cacheLocked()
	if err == nil {
		commitStart := time.Now()
		err = s.store.Commit(context.Background(), cp, records, after)
		perfstats.Observe("checkpoint.commit", time.Since(commitStart))
	}
	if err != nil {
		_ = s.restoreCacheLocked(before)
		s.landingPad = beforePad
		return err
	}
	if s.opts.ProviderEvent != nil {
		// Outbound providers see Live only for records appended to an
		// established source (final verification B4). Gameplay above keeps
		// the reader's phase; restored or newly discovered contents reach
		// the providers as Replay and never publish automatically.
		for _, r := range applyRecords {
			s.opts.ProviderEvent(r.Event, publicationPhase(r))
		}
	}
	if live || time.Since(s.lastPersistPublish) > 100*time.Millisecond {
		if live {
			// Every live ScanOrganic after the batch's last context boundary
			// is witnessed in journal order, so samples committed together
			// each keep their own exact-record correlation.
			first := len(applyRecords)
			for first > 0 && !bioContextBoundary(applyRecords[first-1].Event.Type) {
				first--
			}
			for _, r := range applyRecords[first:] {
				if r.Phase == journal.Live && r.Event.Type == "ScanOrganic" {
					s.witnessBioSampleLocked(r.Event)
				}
			}
			s.resolveBioCommittedLocked()
		}
		// A boundary invalidated the observations delivered before it. A
		// Status the game wrote after the boundary (strictly later game time)
		// is re-evaluated now that the whole batch is applied.
		if s.bioSurface.recapture {
			s.bioSurface.recapture = false
			s.captureBioLocked()
		}
		s.lastPersistPublish = time.Now()
		s.publishLocked()
	}
	return nil
}
func (s *Service) History() (*history.Store, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store, s.databaseError
}

func (s *Service) ResolveCopy(src journal.Source, head, anchor []byte, current *os.File) (journal.Checkpoint, bool, error) {
	return s.store.ResolveCopy(src, head, anchor, current)
}

func publicationPhase(r journal.Record) journal.Phase {
	if r.Phase == journal.Live && r.Publishable {
		return journal.Live
	}
	return journal.Replay
}
