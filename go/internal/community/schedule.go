package community

import (
	"context"
	"errors"
	"time"
)

const maxPendingLookups = 32

type Ticket struct {
	Done      <-chan struct{}
	Immediate bool
	Admitted  bool
}

type subscriber struct {
	display string
	ctx     context.Context
	valid   func() bool
}

func (s subscriber) current() bool {
	return s.ctx.Err() == nil && (s.valid == nil || s.valid())
}

type lookup struct {
	name, address string
	resolve       bool
	astronomy     bool
	coordinates   *[3]float64
	done          chan struct{}
	subscribers   []subscriber
}

func (l *lookup) matches(name, address string, resolve bool) bool {
	return key(l.name, l.address) == key(name, address) && (!resolve || l.resolve)
}

// Schedule uses one slot per display for waiting work. A newer selection
// replaces that display's waiting slot without moving it ahead of others.
// An explicit search can resolve a name alone. Journal-backed calls supply
// the witnessed address so a differing provider identity is rejected.
func (m *Manager) Schedule(ctx context.Context, display, name, address string, resolve bool, valid func() bool) Ticket {
	return m.schedule(ctx, display, name, address, resolve, false, nil, valid)
}

func (m *Manager) ScheduleAstronomy(ctx context.Context, display, name, address string, coords *[3]float64, valid func() bool) Ticket {
	return m.schedule(ctx, display, name, address, false, true, coords, valid)
}

func (m *Manager) schedule(ctx context.Context, display, name, address string, resolve, astronomy bool, coords *[3]float64, valid func() bool) Ticket {
	sub := subscriber{display, ctx, valid}
	finished := make(chan struct{})
	close(finished)
	if !sub.current() || name == "" || clean(name) != name || exactID(address) != address || address == "0" || (address == "" && !resolve) {
		return Ticket{Done: finished}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	view := m.viewLocked(name, address)
	if address == "" {
		view = m.namedLocked(name)
	}
	if !view.Enabled || (view.Status == "cached" && (!resolve || view.Coordinates != nil)) {
		return Ticket{Done: finished}
	}
	// A requester can replace its queued selection without affecting anyone
	// who independently requested the same system.
	position := len(m.pending)
findSlot:
	for i, job := range m.pending {
		for j, other := range job.subscribers {
			if other.display != display {
				continue
			}
			if job.matches(name, address, resolve) {
				job.subscribers[j] = sub
				return Ticket{Done: job.done, Admitted: true}
			}
			job.subscribers = append(job.subscribers[:j], job.subscribers[j+1:]...)
			if len(job.subscribers) == 0 {
				close(job.done)
				m.pending = append(m.pending[:i], m.pending[i+1:]...)
				position = i
			}
			break findSlot
		}
	}
	join := func(job *lookup, immediate bool) Ticket {
		for i, other := range job.subscribers {
			if other.display == display {
				job.subscribers[i] = sub
				return Ticket{Done: job.done, Immediate: immediate, Admitted: true}
			}
		}
		if len(job.subscribers) >= maxPendingLookups {
			return Ticket{Done: finished}
		}
		job.subscribers = append(job.subscribers, sub)
		return Ticket{Done: job.done, Immediate: immediate, Admitted: true}
	}
	if active := m.activeLookup; active != nil && active.matches(name, address, resolve) {
		return join(active, true)
	}
	// A newer selection also withdraws this display from a different active
	// lookup. Other displays interested in the old result retain their work.
	if active := m.activeLookup; active != nil {
		for i, other := range active.subscribers {
			if other.display == display {
				active.subscribers = append(active.subscribers[:i], active.subscribers[i+1:]...)
				break
			}
		}
	}
	for _, job := range m.pending {
		if job.matches(name, address, resolve) {
			return join(job, false)
		}
	}
	if len(m.pending) >= maxPendingLookups {
		return Ticket{Done: finished}
	}
	job := &lookup{name: name, address: address, resolve: resolve, astronomy: astronomy, coordinates: coords, done: make(chan struct{}), subscribers: []subscriber{sub}}
	if m.activeLookup == nil && len(m.pending) == 0 && !m.busy && !m.now().Before(m.next) {
		m.startLookupLocked(job)
		return Ticket{Done: job.done, Immediate: true, Admitted: true}
	}
	m.pending = append(m.pending, nil)
	copy(m.pending[position+1:], m.pending[position:])
	m.pending[position] = job
	m.wakeLookupsLocked()
	return Ticket{Done: job.done, Admitted: true}
}

func (m *Manager) wakeLookupsLocked() {
	if !m.enabled || m.activeLookup != nil || m.busy || len(m.pending) == 0 || m.lookupTimer != nil {
		return
	}
	generation := m.generation
	m.lookupTimer = time.AfterFunc(m.next.Sub(m.now()), func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if generation != m.generation {
			return
		}
		m.lookupTimer = nil
		if !m.enabled || m.activeLookup != nil || m.busy || len(m.pending) == 0 {
			return
		}
		job := m.pending[0]
		m.pending = m.pending[1:]
		m.startLookupLocked(job)
	})
}

type lookupGuardKey struct{}

// LookupIdle reports that no system lookup is running or waiting and none
// started within quiet. Low-priority work (deferred startup checks) waits
// for it, so it never takes a request slot a gameplay lookup is waiting
// for.
func (m *Manager) LookupIdle(quiet time.Duration) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.activeLookup == nil && len(m.pending) == 0 && !m.busy && m.lookupTimer == nil && !time.Now().Before(m.lastLookup.Add(quiet))
}

func (m *Manager) startLookupLocked(job *lookup) {
	m.activeLookup = job
	m.lastLookup = time.Now()
	generation := m.generation
	guard := func() bool {
		m.mu.Lock()
		subscribers := append([]subscriber(nil), job.subscribers...)
		enabled := m.enabled && generation == m.generation
		m.mu.Unlock()
		for _, sub := range subscribers {
			if enabled && sub.current() {
				return true
			}
		}
		return false
	}
	go func() {
		if guard() {
			ctx := context.WithValue(context.Background(), lookupGuardKey{}, guard)
			if job.astronomy {
				ctx = context.WithValue(ctx, astronomyOnlyKey{}, astronomyQuery{coordinates: job.coordinates})
			}
			ctx, cancel := context.WithCancel(ctx)
			defer cancel()
			go func() {
				timer := time.NewTicker(200 * time.Millisecond)
				defer timer.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-timer.C:
						if !guard() {
							cancel()
							return
						}
					}
				}
			}()
			m.refresh(ctx, job.name, job.address, job.resolve, job.address)
			cancel()
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		m.activeLookup = nil
		close(job.done)
		m.wakeLookupsLocked()
	}()
}

func (m *Manager) clearLookupsLocked() {
	if m.lookupTimer != nil {
		m.lookupTimer.Stop()
		m.lookupTimer = nil
	}
	for _, job := range m.pending {
		close(job.done)
	}
	m.pending = nil
}

func checkLookup(ctx context.Context) error {
	if guard, _ := ctx.Value(lookupGuardKey{}).(func() bool); guard != nil && !guard() {
		return errors.New("obsolete lookup")
	}
	return ctx.Err()
}

type astronomyOnlyKey struct{}
type astronomyQuery struct{ coordinates *[3]float64 }
