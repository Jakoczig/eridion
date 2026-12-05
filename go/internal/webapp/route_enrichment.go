package webapp

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/navcontext"
	"github.com/Jakoczig/eridion/go/internal/navstate"
)

type routeEnrichment struct {
	mu       sync.Mutex
	progress map[string]string
	points   []navcontext.Point
	change   chan struct{}
}

type routeEnrichmentView struct {
	Total           int  `json:"total"`
	Available       int  `json:"available"`
	Partial         int  `json:"partial"`
	Queued          int  `json:"queued"`
	NotRecorded     int  `json:"notRecorded"`
	Unavailable     int  `json:"unavailable"`
	Offline         int  `json:"offline"`
	Failed          int  `json:"failed"`
	Loading         int  `json:"loading"`
	RateLimited     int  `json:"rateLimited"`
	ConsentRequired int  `json:"consentRequired"`
	Terminal        int  `json:"terminal"`
	Enabled         bool `json:"enabled"`
}

// enrichmentPoints lists every route stop once, in lookup priority order:
// the current system, the upcoming jumps in route order, then the stops
// already passed (G4I: every waypoint is looked up automatically).
func enrichmentPoints(route navstate.NavigationView, current *navcontext.Point) []navcontext.Point {
	if current == nil {
		return nil
	}
	points := []navcontext.Point{}
	seen := map[string]bool{}
	add := func(point navcontext.Point) {
		if point.Address != "" && point.Name != "" && !seen[point.Address] {
			seen[point.Address] = true
			points = append(points, point)
		}
	}
	add(*current)
	if route.RouteState != "verified" && route.RouteState != "verified_last_known" {
		return points
	}
	index := slices.IndexFunc(route.Hops, func(hop navstate.Hop) bool { return hop.Address == current.Address })
	appendHop := func(hop navstate.Hop) {
		add(navcontext.Point{Name: hop.Name, Address: hop.Address, Source: "verified_route"})
	}
	for i := index + 1; i < len(route.Hops); i++ {
		appendHop(route.Hops[i])
	}
	for i := 0; i < index; i++ {
		appendHop(route.Hops[i])
	}
	return points
}

func (r *routeEnrichment) changed() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.change
}

// snapshot reports each stop's status. active is the address of the lookup
// in progress, shown as loading.
func (r *routeEnrichment) snapshot(enabled bool, active string) (routeEnrichmentView, map[string]string, <-chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	view := routeEnrichmentView{Total: len(r.points), Enabled: enabled}
	states := make(map[string]string, len(r.points))
	for _, p := range r.points {
		status := r.progress[p.Address]
		switch {
		case !enabled:
			status = "consent_required"
		case status == "" || status == "not_cached" || status == "disabled":
			status = "queued"
		}
		if enabled && active != "" && p.Address == active && (status == "queued" || status == "stale" || status == "stale_partial") {
			status = "loading"
		}
		states[p.Address] = status
		switch status {
		case "cached", "stale":
			view.Available++
		case "partial", "stale_partial":
			view.Partial++
		case "not_recorded":
			view.NotRecorded++
		case "unavailable":
			view.Unavailable++
		case "offline":
			view.Offline++
			view.Unavailable++
		case "failed":
			view.Failed++
			view.Unavailable++
		case "loading":
			view.Loading++
		case "rate_limited":
			view.RateLimited++
		case "queued":
			view.Queued++
		case "consent_required":
			view.ConsentRequired++
		}
	}
	view.Terminal = view.Available + view.Partial + view.NotRecorded + view.Unavailable + view.ConsentRequired
	return view, states, r.change
}

// notify tells displays to re-read statuses derived at read time (loading).
func (r *routeEnrichment) notify() {
	r.mu.Lock()
	defer r.mu.Unlock()
	close(r.change)
	r.change = make(chan struct{})
}

func (r *routeEnrichment) status(address, status string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.progress[address] != status {
		r.progress[address] = status
		close(r.change)
		r.change = make(chan struct{})
	}
}

// startRouteEnrichment runs one bounded scheduler for every route stop. Each
// lookup goes through the community manager's single lookup slot and the
// providers' own astronomy request spacing and rate-limit backoff.
func (s *Server) startRouteEnrichment(ctx context.Context) {
	r := &routeEnrichment{progress: make(map[string]string), change: make(chan struct{})}
	s.routeEnrichment = r
	go s.runRouteEnrichment(ctx, r)
}

type routeWork struct {
	context.Context
	stop context.CancelFunc
}

func newRouteWork(parent context.Context) routeWork {
	ctx, stop := context.WithCancel(parent)
	return routeWork{Context: ctx, stop: stop}
}

// routeMembership identifies a route by its set of stops, independent of
// order: progress along the same route reorders the stops (the current
// system moves forward) without replacing the route.
func routeMembership(points []navcontext.Point) string {
	keys := make([]string, len(points))
	for i, p := range points {
		keys[i] = p.Address + "\x00" + p.Name
	}
	slices.Sort(keys)
	return strings.Join(keys, "\x01")
}

func (s *Server) runRouteEnrichment(ctx context.Context, r *routeEnrichment) {
	var commander, membership string
	var work routeWork
	var generation, advances uint64
	var lastScheduled string
	defer func() {
		if work.stop != nil {
			work.stop()
		}
	}()
	for ctx.Err() == nil {
		_, navChanged := s.game.NavigationContextSignal()
		_, enabled := s.community.Revision()
		fid := s.game.FieldCommander()
		nav := s.game.NavigationContext()
		var points []navcontext.Point
		if fid != "" && nav.Fresh {
			points = enrichmentPoints(s.game.Navigation(), nav.Current)
		}
		systems := make(map[string]string, len(points))
		for _, p := range points {
			systems[p.Address] = p.Name
		}
		// One batched status read per wake, outside every lock.
		statuses := s.community.AstronomyStatuses(ctx, systems)
		members := routeMembership(points)
		r.mu.Lock()
		switch {
		case fid != commander || members != membership || work.Context == nil:
			// A genuine replacement (new commander or different stops):
			// superseded lookups are cancelled and progress is rebuilt.
			if work.stop != nil {
				work.stop()
			}
			work = newRouteWork(ctx)
			addresses := make([]string, len(points))
			for i, p := range points {
				addresses[i] = p.Address
			}
			s.community.ProtectRoute(addresses)
			s.community.SetRouteSystems(systems)
			counts := map[string]int{}
			r.points = points
			r.progress = make(map[string]string, len(points))
			for _, p := range points {
				status := statuses[p.Address]
				if status == "not_cached" {
					status = "queued"
				}
				counts[status]++
				r.progress[p.Address] = status
			}
			if len(points) > 0 || commander != "" {
				generation++
				diaglog.Info("route.enrichment", "Route stops replaced; every stop is checked automatically", "generation", generation, "stops", len(points), "advancesOnPreviousRoute", advances, "commander", diaglog.Commander(fid), "cached", counts["cached"]+counts["stale"], "partial", counts["partial"]+counts["stale_partial"], "unrecorded", counts["not_recorded"], "queued", counts["queued"])
			}
			advances, lastScheduled = 0, ""
			close(r.change)
			r.change = make(chan struct{})
			commander, membership = fid, members
		case !slices.EqualFunc(points, r.points, func(a, b navcontext.Point) bool { return a.Address == b.Address && a.Name == b.Name }):
			// Progress along the same route (G4I P0-02): only the priority
			// order changes. Completed results and the lookup in flight stay.
			r.points = points
			advances++
			diaglog.Debug("route.enrichment", "Route advanced; lookup order updated", "generation", generation, "advances", advances, "stops", len(points))
			close(r.change)
			r.change = make(chan struct{})
		}
		r.mu.Unlock()
		var pending <-chan struct{}
		if enabled {
			// A lookup already running for a stop on this route keeps its
			// place: scheduling another stop for this requester would
			// withdraw it and cancel the request in flight (G4I P0-02).
			ordered := points
			if active := s.community.ActiveAstronomy(); active != "" {
				if i := slices.IndexFunc(points, func(p navcontext.Point) bool { return p.Address == active }); i > 0 {
					ordered = append([]navcontext.Point{points[i]}, append(slices.Clone(points[:i]), points[i+1:]...)...)
				}
			}
			for _, p := range ordered {
				r.mu.Lock()
				last := r.progress[p.Address]
				r.mu.Unlock()
				status := statuses[p.Address]
				// Terminal or waiting-for-retry states: the lookup is retried
				// automatically when its backoff or freshness expires.
				if status == "cached" || status == "partial" || status == "not_recorded" || status == "rate_limited" || status == "unavailable" || status == "offline" || status == "failed" {
					r.status(p.Address, status)
					continue
				}
				if last == "rate_limited" || last == "unavailable" || last == "not_recorded" || last == "offline" || last == "failed" {
					r.status(p.Address, "queued")
				}
				if status != "stale" && status != "stale_partial" {
					r.status(p.Address, "queued")
				}
				addr, name := p.Address, p.Name
				active := work.Context
				ticket := s.community.ScheduleAstronomy(active, "host-route", name, addr, p.Coordinates, func() bool {
					return s.game.FieldCommander() == fid && active.Err() == nil
				})
				if ticket.Admitted {
					pending = ticket.Done
					if ticket.Immediate {
						r.notify()
					}
				}
				if addr != lastScheduled {
					// Logged once per target, not on every wake.
					lastScheduled = addr
					diaglog.Debug("route.enrichment", "Automatic lookup scheduled", "system", name, "address", addr, "admitted", ticket.Admitted, "immediate", ticket.Immediate, "previous", last)
				}
				break
			}
		}
		// Consent changes and retry expiry are independent of any open display.
		timer := time.NewTimer(5 * time.Second)
		select {
		case <-ctx.Done():
		case <-navChanged:
		case <-pending:
		case <-timer.C:
		}
		timer.Stop()
	}
}
