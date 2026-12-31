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
	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
	"github.com/Jakoczig/eridion/go/internal/gamestate"
)

// Auto-target (13 December; G4I final refinement item 6 first made it Auto
// copy, clipboard only). One host-owned switch for the active commander and
// itinerary, shared by every terminal, off by default, and available only
// after the launcher's Spansh auto-targeting setup. After a new, live
// FSDJump arrival at the next planned Spansh waypoint it waits for the
// itinerary to record the arrival, resolves the next unfinished waypoint,
// waits at least five seconds after the arrival, checks everything again
// and then starts the same typed route-targeting operation as Route to next
// stop (gamecontrol.StartAutomatic). One attempt per arrival and itinerary
// revision: an unsuitable game state skips it, never retried later.
//
// It never triggers on history, replay, startup reconstruction or a
// reconnection (only live transitions after the first), on an intermediate
// jump of a longer in-game route, on a completed itinerary or twice for one
// arrival; and it skips targeting when the game's verified route already
// ends at the next waypoint. Progress comes from the journal only. The
// player flies the ship, refuels, charges at neutron stars and jumps.
type autoCopy struct {
	mu      sync.Mutex
	enabled map[string]bool // commander + "/" + itinerary id
	done    map[string]bool // arrival + itinerary revision already handled
	last    string          // last outcome, for diagnostics only
	wait    time.Duration
	// cooldown: the least time between the arrival and targeting.
	cooldown time.Duration
	// gen changes whenever a route is imported, edited, replaced, removed
	// or deleted, or Auto-target is stopped; an arrival handled under an
	// older generation is abandoned, and so is its operation.
	gen uint64
	// beforeWrite runs just before the final check (tests: a removal or a
	// commander switch arriving at that moment).
	beforeWrite func()
	// ready says why Auto-target cannot be used ("" when it can); start
	// runs the targeting operation. Both default to the host's game
	// controls (tests observe them without native input).
	ready func() string
	start func(ctx context.Context, next string, authorized func() bool) error
}

func autoCopyKey(fid, route string) string { return fid + "/" + route }

func (s *Server) autoCopyState() *autoCopy {
	s.autoCopyOnce.Do(func() {
		s.autoCopyValue = &autoCopy{enabled: map[string]bool{}, done: map[string]bool{}, wait: 10 * time.Second, cooldown: AutoTargetCooldown}
	})
	return s.autoCopyValue
}

// autoCopyEnabled reports the switch for the active commander's itinerary.
func (s *Server) autoCopyEnabled(route string) bool {
	if s.game == nil || route == "" {
		return false
	}
	// Lock order: the game's state first, then Auto copy's. Nothing calls
	// into the game while holding a.mu (a commander switch takes a.mu from
	// inside the game's publication).
	fid := s.game.FieldCommander()
	a := s.autoCopyState()
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.enabled[autoCopyKey(fid, route)]
}

// AutoTargetCooldown is the least time between a waypoint arrival and its
// automatic targeting (maintainer, 13 December).
const AutoTargetCooldown = 5 * time.Second

// routeChanging abandons any pending targeting before a route changes, and
// stops an automatic operation already running.
func (s *Server) routeChanging() {
	a := s.autoCopyState()
	a.mu.Lock()
	a.gen++
	a.mu.Unlock()
	if s.gameControls != nil {
		s.gameControls.CancelAutomatic()
	}
}

// autoTargetUnavailable says why Auto-target cannot be switched on.
func (s *Server) autoTargetUnavailable() string {
	a := s.autoCopyState()
	if a.ready != nil {
		return a.ready()
	}
	if s.gameControls == nil {
		return "Automated targeting is unavailable on this PC"
	}
	v := s.gameControls.View()
	switch {
	case !v.Supported:
		return v.Reason
	case !v.Enabled:
		return "Allow deliberate game input in the launcher (General › Key Controls)"
	case !v.TargetingReady:
		return v.TargetingNote
	}
	return ""
}

func (s *Server) setAutoCopy(raw json.RawMessage) (any, error) {
	var r struct {
		ID      string `json:"id"`
		Enabled bool   `json:"enabled"`
	}
	if strictDecode(raw, &r) != nil || r.ID == "" || len(r.ID) > 64 {
		return nil, errors.New("Invalid Auto-target request")
	}
	if s.game == nil {
		return nil, errors.New("No active itinerary")
	}
	v, err := s.game.FieldProgress(false)
	if err != nil || !v.Enabled || v.Progress.Plan.ID != r.ID {
		return nil, errors.New("Auto-target applies to the active itinerary only")
	}
	if r.Enabled {
		if reason := s.autoTargetUnavailable(); reason != "" {
			if reason == gamecontrol.SetUpFirst || strings.Contains(reason, "Set up") {
				return nil, errors.New(gamecontrol.SetUpFirst)
			}
			return nil, errors.New(reason)
		}
	}
	fid := s.game.FieldCommander()
	a := s.autoCopyState()
	a.mu.Lock()
	// Only one itinerary per commander can be on: a new active route starts
	// off. Turning it off abandons a pending arrival.
	prefix := fid + "/"
	for key := range a.enabled {
		if strings.HasPrefix(key, prefix) {
			delete(a.enabled, key)
		}
	}
	if r.Enabled {
		a.enabled[autoCopyKey(fid, r.ID)] = true
	} else {
		a.gen++
	}
	a.mu.Unlock()
	if !r.Enabled && s.gameControls != nil {
		s.gameControls.CancelAutomatic()
	}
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

// sameSystem compares an itinerary waypoint with a system, by address
// when the waypoint has one, otherwise by name.
func sameSystem(w *fieldops.Waypoint, name, address string) bool {
	if w == nil {
		return false
	}
	if w.Address != "" {
		return w.Address == address
	}
	return name != "" && strings.EqualFold(w.Name, name)
}

func (s *Server) autoCopyArrival(ctx context.Context, arrival gamestate.LegacyTransition) {
	observed := time.Now()
	fid := s.game.FieldCommander()
	epoch := s.account.current()
	before, err := s.game.FieldProgress(false)
	if err != nil || !before.Enabled || before.Progress.Plan.ID == "" || !s.autoCopyEnabled(before.Progress.Plan.ID) {
		return
	}
	a := s.autoCopyState()
	a.mu.Lock()
	gen := a.gen
	a.mu.Unlock()
	go func() {
		// Wait for the itinerary to record the arrival: the next waypoint
		// is resolved from the journal, never from this automation.
		deadline := observed.Add(a.wait)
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
				a.note("cancelled: route replaced or Auto-target turned off")
				return
			}
			name, address := s.game.SystemIdentity()
			if address != arrival.SystemAddress {
				continue // the host has not reached the arrival yet
			}
			if sameSystem(current.Progress.Previous, name, address) {
				plan, resolved = current, true
				break
			}
			if sameSystem(current.Progress.Next, name, address) {
				continue // the itinerary has not recorded it yet
			}
			// Neither the waypoint just completed nor the next one: an
			// intermediate jump of a longer in-game route.
			a.note("skipped: intermediate jump, not a planned waypoint")
			return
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
		if s.gameRouteEndsAt(plan) {
			a.note("skipped: game route already targets the next stop")
			return
		}
		key := fid + "/" + plan.Progress.Plan.ID + "/" + strconv.FormatInt(plan.Progress.Plan.Revision, 10) + "/" + strconv.Itoa(plan.Progress.Plan.Next) + "/" + arrival.SystemAddress
		// At least the cooldown after the arrival, abandoned by any change.
		for time.Now().Before(observed.Add(a.cooldown)) {
			select {
			case <-ctx.Done():
				return
			case <-time.After(100 * time.Millisecond):
			}
			a.mu.Lock()
			changed := a.gen != gen
			a.mu.Unlock()
			if changed || !s.autoCopyEnabled(plan.Progress.Plan.ID) {
				a.note("cancelled: route removed, replaced or changed, or Auto-target turned off")
				return
			}
		}
		// The final check happens under the lock that removing, importing,
		// editing or replacing a route, turning Auto-target off and a
		// commander switch also take first. The game's state is read before
		// the lock (lock order); a change after that read bumps the
		// generation, which the running operation checks throughout.
		if a.beforeWrite != nil {
			a.beforeWrite()
		}
		current, err := s.game.FieldProgress(false)
		commander := s.game.FieldCommander()
		a.mu.Lock()
		outcome := func() string {
			if a.done[key] {
				return "skipped: this arrival was already handled"
			}
			if s.account.current() != epoch || commander != fid {
				return "cancelled: commander changed"
			}
			if err != nil || a.gen != gen || current.Progress.Plan.ID != plan.Progress.Plan.ID || current.Progress.Plan.Revision != plan.Progress.Plan.Revision ||
				!a.enabled[autoCopyKey(fid, current.Progress.Plan.ID)] || !strings.EqualFold(nextStop(current), next) {
				return "cancelled: route removed, replaced or changed, or Auto-target turned off"
			}
			a.done[key] = true
			if len(a.done) > 512 {
				a.done = map[string]bool{key: true}
			}
			return ""
		}()
		a.mu.Unlock()
		if outcome != "" {
			a.note(outcome)
			return
		}
		authorized := func() bool {
			a.mu.Lock()
			current := a.gen == gen && a.enabled[autoCopyKey(fid, plan.Progress.Plan.ID)]
			a.mu.Unlock()
			return current && s.account.current() == epoch && s.game.FieldCommander() == fid
		}
		start := a.start
		if start == nil {
			start = s.startAutoTarget
		}
		if err := start(ctx, next, authorized); err != nil {
			a.note("skipped: " + err.Error())
			return
		}
		a.note("started targeting the next waypoint")
	}()
}

// gameRouteEndsAt: the game's verified route already ends at the next
// waypoint, by SystemAddress when both are known, else by name.
func (s *Server) gameRouteEndsAt(plan gamestate.FieldRouteState) bool {
	next := plan.Progress.Next
	if snapshot := s.game.GameActionSnapshot(); next != nil && next.Address != "" && snapshot.PlotDestination != "" {
		return snapshot.PlotDestination == next.Address
	}
	return strings.EqualFold(s.game.Navigation().DestinationSystem, nextStop(plan))
}

// startAutoTarget runs the host's typed route-targeting operation.
func (s *Server) startAutoTarget(ctx context.Context, _ string, authorized func() bool) error {
	if s.gameControls == nil {
		return errors.New("Automated targeting is unavailable on this PC")
	}
	verifyBinding := func() bool {
		if s.bindings == nil {
			return true
		}
		current, _, preset := s.bindings.resolve(s.gameControls.Settings().Config, true)
		return preset.absent || current == s.gameControls.Bindings()
	}
	_, err := s.gameControls.StartAutomatic(ctx, authorized, verifyBinding)
	return err
}

// stopAutoCopy turns Auto-target off for a commander's itinerary (all of
// the commander's when route is ""), abandoning a pending arrival and
// stopping an automatic operation.
func (s *Server) stopAutoCopy(fid, route string) {
	a := s.autoCopyState()
	a.mu.Lock()
	a.gen++
	for key := range a.enabled {
		if route == "" && strings.HasPrefix(key, fid+"/") || key == autoCopyKey(fid, route) {
			delete(a.enabled, key)
		}
	}
	a.mu.Unlock()
	if s.gameControls != nil {
		s.gameControls.CancelAutomatic()
	}
}

func (a *autoCopy) note(outcome string) {
	a.mu.Lock()
	a.last = outcome
	a.mu.Unlock()
	diaglog.Debug("autotarget", "Auto-target outcome", "outcome", outcome)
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
