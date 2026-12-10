package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/gamestate"
)

// G4I final refinement, item 6: Auto copy (first named
// Auto plan; it copies a name and plots nothing). One host-owned switch for the
// active commander and itinerary, shared by every terminal and off by
// default. After a new, live FSDJump arrival it waits for the itinerary to
// resolve the next planned stop and, once per arrival and itinerary
// revision, puts that stop on the gaming PC's clipboard, so the player can
// paste it into the in-game Galaxy Map search.
//
// It sends no game input. The Galaxy Map search field cannot be focused or
// verified through keyboard bindings and Status alone, so an automated
// search and plot is not reliable; opening the map after every jump would
// be a partial automation, which Auto copy must not be. It never advances
// or completes stops: progress comes from the journal only.
type autoCopy struct {
	mu      sync.Mutex
	enabled map[string]bool // commander + "/" + itinerary id
	done    map[string]bool // arrival + itinerary revision already handled
	last    string          // last outcome, for diagnostics only
	wait    time.Duration
}

func autoCopyKey(fid, route string) string { return fid + "/" + route }

func (s *Server) autoCopyState() *autoCopy {
	s.autoCopyOnce.Do(func() {
		s.autoCopyValue = &autoCopy{enabled: map[string]bool{}, done: map[string]bool{}, wait: 10 * time.Second}
	})
	return s.autoCopyValue
}

// autoCopyEnabled reports the switch for the active commander's itinerary.
func (s *Server) autoCopyEnabled(route string) bool {
	if s.game == nil || route == "" {
		return false
	}
	a := s.autoCopyState()
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.enabled[autoCopyKey(s.game.FieldCommander(), route)]
}

func (s *Server) setAutoCopy(raw json.RawMessage) (any, error) {
	var r struct {
		ID      string `json:"id"`
		Enabled bool   `json:"enabled"`
	}
	if strictDecode(raw, &r) != nil || r.ID == "" || len(r.ID) > 64 {
		return nil, errors.New("Invalid Auto copy request")
	}
	if s.game == nil {
		return nil, errors.New("No active itinerary")
	}
	v, err := s.game.FieldProgress(false)
	if err != nil || !v.Enabled || v.Progress.Plan.ID != r.ID {
		return nil, errors.New("Auto copy applies to the active itinerary only")
	}
	a := s.autoCopyState()
	a.mu.Lock()
	// Only one itinerary per commander can be on: a new active route starts
	// off.
	prefix := s.game.FieldCommander() + "/"
	for key := range a.enabled {
		if strings.HasPrefix(key, prefix) {
			delete(a.enabled, key)
		}
	}
	if r.Enabled {
		a.enabled[autoCopyKey(s.game.FieldCommander(), r.ID)] = true
	}
	a.mu.Unlock()
	return s.fieldView(true), nil
}

// startAutoCopy follows the live journal transitions (never replay, never
// a reconnect's history) and handles each new FSDJump once.
func (s *Server) startAutoCopy(ctx context.Context) {
	if s.game == nil {
		return
	}
	changes, unsubscribe := s.game.SubscribeProjections(ctx)
	go func() {
		defer unsubscribe()
		var cursor uint64
		first := true
		for p := range changes {
			for _, t := range p.LegacyTransitions {
				if t.Sequence <= cursor {
					continue
				}
				cursor = t.Sequence
				if !first && t.Event == "FSDJump" {
					s.autoCopyArrival(ctx, t)
				}
			}
			if p.LegacyTransition.Sequence > cursor {
				cursor = p.LegacyTransition.Sequence
			}
			first = false
		}
	}()
}

func (s *Server) autoCopyArrival(ctx context.Context, arrival gamestate.LegacyTransition) {
	fid := s.game.FieldCommander()
	epoch := s.account.current()
	before, err := s.game.FieldProgress(false)
	if err != nil || !before.Enabled || before.Progress.Plan.ID == "" || !s.autoCopyEnabled(before.Progress.Plan.ID) {
		return
	}
	a := s.autoCopyState()
	go func() {
		// Wait for the itinerary to record the arrival: the next planned stop
		// is resolved from the journal, never from this automation. When the
		// wait expires first, nothing is copied: the last snapshot may still
		// name the system just reached, or a stop of an earlier position.
		deadline := time.Now().Add(a.wait)
		var plan gamestate.FieldRouteState
		resolved := false
		for time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return
			case <-time.After(150 * time.Millisecond):
			}
			if s.account.current() != epoch || s.game.FieldCommander() != fid {
				a.note("cancelled: commander changed")
				return
			}
			current, err := s.game.FieldProgress(false)
			if err != nil || current.Progress.Plan.ID != before.Progress.Plan.ID || !s.autoCopyEnabled(current.Progress.Plan.ID) {
				a.note("cancelled: route replaced or Auto copy turned off")
				return
			}
			plan = current
			// Resolved: the host is in the arrival system and the itinerary
			// no longer names it as the next stop.
			name, address := s.game.SystemIdentity()
			if address == arrival.SystemAddress && !strings.EqualFold(nextStop(current), name) {
				resolved = true
				break
			}
		}
		if !resolved {
			a.note("aborted: the itinerary did not confirm the arrival in time")
			return
		}
		next := nextStop(plan)
		if next == "" {
			a.note("skipped: itinerary complete or no next stop")
			return
		}
		if strings.EqualFold(next, plan.Current) {
			a.note("skipped: already at the next stop")
			return
		}
		// The game's plotted route already leads there: nothing to prepare.
		if nav := s.game.Navigation(); strings.EqualFold(nav.DestinationSystem, next) {
			a.note("skipped: game route already targets the next stop")
			return
		}
		key := fid + "/" + plan.Progress.Plan.ID + "/" + strconv.FormatInt(plan.Progress.Plan.Revision, 10) + "/" + strconv.Itoa(plan.Progress.Plan.Next) + "/" + arrival.SystemAddress
		a.mu.Lock()
		if a.done[key] {
			a.mu.Unlock()
			return
		}
		a.done[key] = true
		if len(a.done) > 512 {
			a.done = map[string]bool{key: true}
		}
		a.mu.Unlock()
		if s.copyWaypoint == nil || !validCopyName(next) {
			a.note("skipped: clipboard unavailable")
			return
		}
		if err := s.copyWaypoint(next); err != nil {
			a.note("failed: clipboard refused")
			return
		}
		a.note("prepared the next stop on the clipboard")
	}()
}

func (a *autoCopy) note(outcome string) {
	a.mu.Lock()
	a.last = outcome
	a.mu.Unlock()
	diaglog.Debug("autocopy", "Auto copy outcome", "outcome", outcome)
}

// nextStop is the itinerary's next planned stop as the pages show it.
func nextStop(v gamestate.FieldRouteState) string {
	if v.Progress.NextStop != nil && v.Progress.NextStop.System != "" {
		return v.Progress.NextStop.System
	}
	if v.Progress.Next != nil {
		return v.Progress.Next.Name
	}
	return ""
}
