package webapp

import (
	"sync"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

// Startup service checks (12 December, final round). Once per process, when
// the history (and with it every consent) is available, ERIDION checks the
// services the owner enabled for reading through the launcher's existing
// test queue: one real read each, ERIDION's request spacing and the
// providers' Retry-After respected, nothing uploaded, no request to a
// disabled or non-consenting service, upload-only services not tested.
// Test all joins this round (a queued test is never queued twice).
//
// The launcher opens at once and shows "Checking services". Gameplay
// terminals (the dashboard and paired displays) wait until every check has
// an answer or is waiting for a request slot, at most serviceGateLimit after
// the service started; checks still waiting continue afterwards (Deferred).
// Opening or refreshing a terminal starts nothing.

const serviceGateLimit = 15 * time.Second

type serviceRound struct {
	once     sync.Once
	gateOnce sync.Once
	mu       sync.Mutex
	gate     chan struct{}
	process  time.Time // service start
	started  time.Time // round start ("" until history is ready)
	finished time.Time // every check answered or waiting for a slot
	gateAt   time.Time
	ids      []string
	limit    time.Duration
}

// ServiceRoundView is the launcher's live service status.
type ServiceRoundView struct {
	State    string             `json:"state"` // waiting, checking, done
	Started  string             `json:"started,omitempty"`
	Finished string             `json:"finished,omitempty"`
	Gate     string             `json:"gate,omitempty"`
	Services []ServiceRoundItem `json:"services"`
}

// ServiceRoundItem: State is checking, online, unavailable, rate_limited,
// authentication_required, disabled or deferred.
type ServiceRoundItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
}

func (s *Server) initServiceRound() {
	s.round.gate = make(chan struct{})
	s.round.process = time.Now()
	if s.round.limit == 0 {
		s.round.limit = serviceGateLimit
	}
	if s.providers == nil && s.community == nil {
		s.openServiceGate("no external services")
		return
	}
	limit, gate := s.round.limit, s.round.gate
	go func() {
		t := time.NewTimer(limit)
		defer t.Stop()
		select {
		case <-t.C:
			s.openServiceGate("time limit")
		case <-gate:
		}
	}()
}

func (s *Server) serviceGate() <-chan struct{} {
	if s.round.gate == nil {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return s.round.gate
}

func (s *Server) serviceGateOpen() bool {
	select {
	case <-s.serviceGate():
		return true
	default:
		return false
	}
}

func (s *Server) openServiceGate(reason string) {
	s.round.gateOnce.Do(func() {
		s.round.mu.Lock()
		s.round.gateAt = time.Now()
		waited := s.round.gateAt.Sub(s.round.process)
		s.round.mu.Unlock()
		diaglog.Info("services.startup", "Gameplay terminals may open", "reason", reason, "afterStart", waited.Round(time.Millisecond))
		close(s.round.gate)
	})
}

// roundIDs: the services the owner enabled for reading. A check never takes
// a request slot gameplay needs: while EDSM system information is on, its
// one-request-per-minute EDSM budget belongs to system lookups, so it and
// the services sharing that budget (EDSM account, EDSM public reference)
// stay Deferred until their first lookup or Test all.
func (s *Server) roundIDs() []string {
	ids := []string{}
	communityOn := false
	if s.community != nil {
		_, communityOn = s.community.Revision()
	}
	if s.providers != nil {
		for _, d := range s.providers.Diagnostics() {
			if d.ReadConsent && !d.Paused && d.Gate == "" && len(d.Read) > 0 && !(communityOn && providers.ReadBudget(d.ID) == "edsm") {
				ids = append(ids, d.ID)
			}
		}
	}
	return ids
}

// startServiceRound runs the process's one startup round.
func (s *Server) startServiceRound() {
	s.round.once.Do(func() {
		ids := s.roundIDs()
		s.round.mu.Lock()
		s.round.started, s.round.ids = time.Now(), ids
		s.round.mu.Unlock()
		diaglog.Info("services.startup", "Checking services", "count", len(ids))
		if len(ids) == 0 {
			s.finishServiceRound()
			return
		}
		s.enqueueTests(ids)
		go func() {
			tick := time.NewTicker(50 * time.Millisecond)
			defer tick.Stop()
			for range tick.C {
				if s.roundSettled() {
					s.finishServiceRound()
					return
				}
			}
		}()
	})
}

// roundSettled: every check of the round has finished or is waiting for a
// request slot (it continues as Deferred).
func (s *Server) roundSettled() bool {
	s.round.mu.Lock()
	ids := append([]string(nil), s.round.ids...)
	s.round.mu.Unlock()
	s.diagMu.Lock()
	defer s.diagMu.Unlock()
	for _, id := range ids {
		if job := s.diagJobs[id]; job != nil && job.State != "waiting" {
			return false
		}
	}
	return true
}

func (s *Server) finishServiceRound() {
	s.round.mu.Lock()
	s.round.finished = time.Now()
	took := s.round.finished.Sub(s.round.process)
	s.round.mu.Unlock()
	diaglog.Info("services.startup", "Service checks answered", "afterStart", took.Round(time.Millisecond))
	s.openServiceGate("checks answered")
}

func stamp3339(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// serviceRoundView: results of this process only; nothing cached is shown
// as fresh.
func (s *Server) serviceRoundView() ServiceRoundView {
	s.round.mu.Lock()
	v := ServiceRoundView{State: "waiting", Started: stamp3339(s.round.started), Finished: stamp3339(s.round.finished), Gate: stamp3339(s.round.gateAt), Services: []ServiceRoundItem{}}
	started := s.round.started
	ids := append([]string(nil), s.round.ids...)
	finished := !s.round.finished.IsZero()
	s.round.mu.Unlock()
	if !started.IsZero() {
		v.State = "checking"
		if finished {
			v.State = "done"
		}
	}
	inRound := map[string]bool{}
	for _, id := range ids {
		inRound[id] = true
	}
	s.diagMu.Lock()
	jobs := map[string]diagJob{}
	for id, job := range s.diagJobs {
		jobs[id] = *job
	}
	var communityTest *providers.ServiceTest
	if s.communityTest != nil {
		t := s.communityTest
		communityTest = &providers.ServiceTest{ID: "community", Status: t.Status, Reason: t.Reason, Message: t.Message, RetryAt: t.RetryAt, At: t.At}
	}
	s.diagMu.Unlock()
	item := func(id string, enabled bool, last *providers.ServiceTest) ServiceRoundItem {
		it := ServiceRoundItem{ID: id, Name: serviceName(id), State: "disabled"}
		if !enabled {
			return it
		}
		if job, ok := jobs[id]; ok {
			it.State = "checking"
			if job.State == "waiting" && finished {
				it.State, it.Detail = "deferred", job.Until
			}
			return it
		}
		if last == nil {
			it.State = "checking"
			if started.IsZero() || !inRound[id] {
				it.State = "deferred"
			}
			return it
		}
		if at, err := time.Parse(time.RFC3339, last.At); err != nil || (!started.IsZero() && at.Before(started.Truncate(time.Second))) {
			it.State = "checking"
			if !inRound[id] {
				it.State = "deferred"
			}
			return it
		}
		it.State = roundState(last.Status)
		if it.State == "rate_limited" {
			it.Detail = last.RetryAt
		}
		return it
	}
	if s.community != nil {
		_, enabled := s.community.Revision()
		v.Services = append(v.Services, item("community", enabled, communityTest))
	}
	if s.providers != nil {
		for _, d := range s.providers.Diagnostics() {
			if len(d.Read) == 0 {
				continue // upload only: not tested
			}
			v.Services = append(v.Services, item(d.ID, d.ReadConsent && !d.Paused && d.Gate == "", d.LastTest))
		}
	}
	return v
}

func roundState(status string) string {
	switch status {
	case providers.TestSuccess:
		return "online"
	case providers.TestRateLimited, providers.TestLocalCooldown:
		return "rate_limited"
	case providers.TestAuthRejected:
		return "authentication_required"
	case providers.TestNotConfigured, providers.TestDisabled, providers.TestMissingConsent, providers.TestPublicationUnavailable:
		return "disabled"
	}
	return "unavailable"
}

var serviceNames = map[string]string{"community": "EDSM system information", "frontier": "Frontier", "inara": "Inara", "edsm": "EDSM account", "edsm-reference": "EDSM public reference", "spansh": "Spansh", "edastro": "EDAstro", "eddn": "EDDN", "elitebgs": "EliteBGS", "canonn": "Canonn", "raven": "Raven Colonial"}

func serviceName(id string) string {
	if n := serviceNames[id]; n != "" {
		return n
	}
	return id
}
