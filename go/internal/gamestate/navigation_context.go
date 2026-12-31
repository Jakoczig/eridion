package gamestate

import (
	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/navcontext"
	"github.com/Jakoczig/eridion/go/internal/navstate"
	"github.com/Jakoczig/eridion/go/internal/perfstats"
	"strings"
	"time"
)

// contextPoints bounds one context: the current system, the longest route and
// the systems visited before it.
const contextPoints = navstate.MaxHops + 128

func (s *Service) NavigationContext() navcontext.View {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.navigationContextLocked(time.Now())
}
func (s *Service) navigationContextLocked(now time.Time) navcontext.View {
	v := s.navigationContext.View(s.displayFIDLocked(), now)
	if s.summary.Cached || !s.liveTailingLocked() {
		v.Fresh = false
		v.Mode = "idle"
	}
	// Current, destination and remaining legs come before the visited systems.
	history := v.Points
	v.Points = nil
	seen := map[string]bool{}
	add := func(p navcontext.Point) {
		if len(v.Points) < contextPoints && !seen[p.Address] {
			v.Points = append(v.Points, p)
			seen[p.Address] = true
		}
	}
	fid := s.displayFIDLocked()
	positions := s.views.navigation.VerifiedPositions(fid)
	hops := s.views.navigation.View(fid).Hops
	currentIndex := -1
	for i, h := range hops {
		if h.IsCurrent {
			currentIndex = i
			break
		}
	}
	if v.Current != nil {
		if v.Current.Coordinates == nil && currentIndex >= 0 && currentIndex < len(positions) {
			position := positions[currentIndex]
			if position.Address == v.Current.Address {
				v.Current.Coordinates = &position.Coordinates
				v.Current.CoordinatesSource = "verified_route"
			}
		}
		add(*v.Current)
	}
	if len(positions) > 0 {
		const historyLimit = 16
		last := positions[len(positions)-1]
		start := max(currentIndex-historyLimit, 0)
		end := min(start+navstate.MaxHops, len(positions))
		firstRemaining := max(currentIndex, 0)
		index := -1
		if currentIndex >= 0 {
			index = currentIndex - start
		}
		first := positions[firstRemaining].Coordinates
		r := &navcontext.GalaxyRoute{
			Destination:  navcontext.Point{Name: last.Name, Address: last.Address, Coordinates: &last.Coordinates, Source: "verified_route"},
			CurrentIndex: index,
			Bounds:       [2][3]float64{first, first},
			Positions:    make([][3]float64, 0, end-start),
			Truncated:    end < len(positions),
		}
		for i := start; i < end; i++ {
			r.Positions = append(r.Positions, positions[i].Coordinates)
		}
		for _, stop := range positions[firstRemaining:] {
			for axis, value := range stop.Coordinates {
				r.Bounds[0][axis] = min(r.Bounds[0][axis], value)
				r.Bounds[1][axis] = max(r.Bounds[1][axis], value)
			}
		}
		v.GalaxyRoute = r
	}
	start := 0
	for i, h := range hops {
		if h.IsCurrent {
			start = i
		}
		if h.IsNext {
			start = i
			break
		}
	}
	addPosition := func(i int) {
		p := positions[i]
		x := p.Coordinates
		add(navcontext.Point{Name: p.Name, Address: p.Address, Coordinates: &x, Source: "verified_route"})
	}
	if len(positions) > 0 {
		addPosition(len(positions) - 1)
	}
	for i := start; i < len(positions); i++ {
		addPosition(i)
	}
	for _, p := range history {
		add(p)
	}

	return v
}

// ExplorationRouteSnapshot keeps route and survey attribution on the same
// commander even if an account switch races a compatibility read.
func (s *Service) ExplorationRouteSnapshot() (navstate.NavigationView, navcontext.View, explorestate.ExplorationView, map[string][]explorestate.RouteSpecies) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fid := s.displayFIDLocked()
	navigation := s.navigationDomainLocked(fid)
	survey := s.explorationDomainLocked(fid)
	if s.cachedImportLocked() {
		projection := s.projectionLocked()
		navigation, survey = projection.Navigation, projection.Exploration
	}
	hops := make(map[string]string, len(navigation.Hops))
	for _, hop := range navigation.Hops {
		hops[hop.Address] = hop.Name
	}
	return navigation, s.navigationContextLocked(time.Now()), survey, s.views.exploration.RouteSpeciesByAddress(fid, hops)
}

func (s *Service) KnownSystem(name string) (navcontext.Point, explorestate.ExplorationView) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var p navcontext.Point
	for _, x := range s.navigationContext.View(s.displayFIDLocked(), time.Now()).Points {
		if strings.EqualFold(x.Name, name) {
			p = x
			break
		}
	}
	if p.Name == "" {
		for _, x := range s.views.navigation.VerifiedPositions(s.displayFIDLocked()) {
			if strings.EqualFold(x.Name, name) {
				coords := x.Coordinates
				p = navcontext.Point{Name: x.Name, Address: x.Address, Coordinates: &coords, Source: "verified_route"}
				break
			}
		}
	}
	if p.Name == "" {
		return p, explorestate.ExplorationView{}
	}
	return p, s.views.exploration.CachedSystem(s.displayFIDLocked(), p.Address)
}

// navContextSignal makes navigation-context delivery event-driven (G3L): it
// is advanced only when an input of NavigationContext changes (journal event,
// Status flight mode, NavRoute, source reset/restore, display commander or
// source state), checked at the single projection publication point. The
// only scheduled refresh left is the time-dependent mode window (Deadline).
type navContextSignal struct {
	gen     uint64 // bumped at every input mutation site
	key     navContextKey
	seq     uint64
	changed chan struct{}
}
type navContextKey struct {
	gen                    uint64
	fid, source            string
	importing, cached, set bool
}

// signalNavigationContextLocked is called from publishProjectionsLocked, the
// single publication point: live journal commits (publishLocked), replay
// commits (throttled) and every service tick (sidecars, source state) reach
// it, so an input change is signalled within one poll interval (review #6).
// A new mutation path must publish through it as well.
func (s *Service) signalNavigationContextLocked() {
	k := navContextKey{gen: s.navSignal.gen, fid: s.displayFIDLocked(), source: s.summary.SourceState, importing: s.summary.ImportInProgress, cached: s.summary.Cached, set: true}
	if k == s.navSignal.key {
		return
	}
	s.navSignal.key = k
	s.navSignal.seq++
	if s.navSignal.changed != nil {
		close(s.navSignal.changed)
		s.navSignal.changed = nil
	}
	perfstats.Add("context.signal", 1)
}

// NavigationContextSignal returns the current context sequence and a channel
// closed when it advances. It never builds the context.
func (s *Service) NavigationContextSignal() (uint64, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.navSignal.changed == nil {
		s.navSignal.changed = make(chan struct{})
	}
	return s.navSignal.seq, s.navSignal.changed
}

// NavigationContextSnapshot builds the context with the sequence it reflects
// and the instant it next changes by time alone (zero: never by time).
func (s *Service) NavigationContextSnapshot() (navcontext.View, uint64, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	v := s.navigationContextLocked(now)
	return v, s.navSignal.seq, s.navigationContext.Deadline(s.displayFIDLocked(), now)
}
