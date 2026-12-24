package webapp

import (
	"context"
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
	// deferred: low-priority checks of the EDSM budget group; quiet and
	// poll tune when they may run (tests shorten them).
	deferred    []string
	quiet, poll time.Duration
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
// authentication_required, not_connected (read allowed, no account details
// or sign-in stored), disabled, deferred, or unverified (an upload-only
// service before a confirmed delivery in this run).
type ServiceRoundItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
	// Reason and At (19 December): the latest check's message and time in
	// this process, for the launcher's status tooltips.
	Reason string `json:"reason,omitempty"`
	At     string `json:"at,omitempty"`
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

// roundIDs: the services the owner enabled for reading. Since the EDSM merge
// (19 December) the system map's EDSM lookups follow EDSM public reference's
// Read permission and are checked once, as EDSM public reference; the
// separate "EDSM system information" check is gone. A check never takes
// a request slot gameplay needs: while EDSM system information is on, its
// one-request-per-minute EDSM budget belongs to system lookups, so it and
// the services sharing that budget (EDSM account, EDSM public reference)
// are deferred: low-priority checks that run, through the same queue and
// budget, once system lookups are idle (runDeferredChecks).
func (s *Server) roundIDs() (now, deferred []string) {
	now, deferred = []string{}, []string{}
	communityOn := false
	if s.community != nil {
		_, communityOn = s.community.Revision()
		// The lookups follow EDSM public reference's Read permission, and
		// that follow-up is asynchronous: the permission itself decides, so
		// a round started just after it was given still defers (found by
		// the race detector, 21 December).
		if s.providers != nil && s.providers.ReadConsent(providers.EDSMReferenceID) {
			communityOn = true
		}
	}
	if s.providers != nil {
		for _, d := range s.providers.Diagnostics() {
			if !d.ReadConsent || d.Paused || d.Gate != "" || len(d.Read) == 0 {
				continue
			}
			if communityOn && providers.ReadBudget(d.ID) == "edsm" {
				deferred = append(deferred, d.ID)
			} else {
				now = append(now, d.ID)
			}
		}
	}
	return now, deferred
}

// startServiceRound runs the process's one startup round.
func (s *Server) startServiceRound() {
	s.round.once.Do(func() {
		ids, deferred := s.roundIDs()
		s.round.mu.Lock()
		s.round.started, s.round.ids, s.round.deferred = time.Now(), ids, deferred
		s.round.mu.Unlock()
		diaglog.Info("services.startup", "Checking services", "count", len(ids), "deferred", len(deferred))
		if len(deferred) > 0 {
			quiet, poll := s.round.quiet, s.round.poll
			if quiet == 0 {
				quiet = 30 * time.Second
			}
			if poll == 0 {
				poll = 2 * time.Second
			}
			go s.runDeferredChecks(deferred, s.serviceGate(), quiet, poll)
		}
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
	tested := map[string]bool{}
	for id := range s.tested {
		tested[id] = true
	}
	jobs := map[string]diagJob{}
	for id, job := range s.diagJobs {
		jobs[id] = *job
	}
	s.diagMu.Unlock()
	item := func(id string, enabled bool, last *providers.ServiceTest, outcome *roundOutcome) ServiceRoundItem {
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
		// 21 December (review): the newest verified outcome of this run,
		// a gameplay request or a check, decides; a later failure or
		// reconnection shows without another manual test. Checks record
		// their outcome too, so a check is never overruled by an older
		// request.
		if outcome != nil {
			it.State, it.Reason, it.At = outcome.state, outcome.message, outcome.at
			return it
		}
		if last == nil || !tested[id] {
			// No result from this process: nothing cached is shown as
			// current.
			it.State = "checking"
			if started.IsZero() || !inRound[id] {
				it.State = "deferred"
			}
			return it
		}
		it.State = roundState(last.Status)
		it.Reason, it.At = last.Message, last.At
		if it.State == "rate_limited" {
			it.Detail = last.RetryAt
		}
		return it
	}
	if s.providers != nil {
		for _, d := range s.providers.Diagnostics() {
			if len(d.Read) == 0 || (!d.ReadConsent && d.UploadConsent) {
				// Upload only: never tested with a manufactured event.
				// Delivery is unverified until a recipient confirms a real
				// submission in this run.
				// disabled; waiting_session (consented, not shared yet);
				// unverified (sharing, no upload yet); then the latest real
				// delivery: online (delivered), delivery_failed, uncertain.
				it := ServiceRoundItem{ID: d.ID, Name: serviceName(d.ID), State: "disabled"}
				switch {
				case d.UploadState == "disabled":
				case d.Delivery == "delivered":
					it.State, it.Detail = "online", d.DeliveryAt
				case d.Delivery == "failed":
					it.State, it.Detail = "delivery_failed", d.DeliveryAt
				case d.Delivery == "uncertain":
					it.State, it.Detail = "uncertain", d.DeliveryAt
				case d.UploadState == "waiting_session":
					it.State = "waiting_session"
				default:
					it.State = "unverified"
				}
				v.Services = append(v.Services, it)
				continue
			}
			v.Services = append(v.Services, item(d.ID, d.ReadConsent && !d.Paused && d.Gate == "", d.LastTest, newestOutcome(d)))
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
	case providers.TestUploadOnly:
		return "unverified"
	case providers.TestNotConfigured:
		// Read is allowed but the account details or the sign-in are
		// missing: not a disabled service (19 December).
		return "not_connected"
	case providers.TestDisabled, providers.TestMissingConsent, providers.TestPublicationUnavailable:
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

// runDeferredChecks runs the deferred startup checks one at a time, after
// gameplay terminals may open, each only when no system lookup is running
// or waiting, none started in the last quiet period, and the shared budget
// has a free slot. They go through the launcher's test queue (enqueueTests),
// which still applies ERIDION's spacing and the providers' Retry-After; a
// check another path (Test all) already answered is not repeated. A lookup
// requested after a deferred check took the slot waits for the usual
// spacing, as after any other request.
func (s *Server) runDeferredChecks(ids []string, gate <-chan struct{}, quiet, poll time.Duration) {
	ctx := s.gameContext
	if ctx == nil {
		ctx = context.Background()
	}
	// Terminals open first: their system lookups go ahead of any deferred
	// check.
	select {
	case <-gate:
	case <-ctx.Done():
		return
	}
	select {
	case <-time.After(quiet):
	case <-ctx.Done():
		return
	}
	tick := time.NewTicker(poll)
	defer tick.Stop()
	for _, id := range ids {
		for {
			if s.answeredThisRound(id) {
				break
			}
			if s.deferredSlotFree(id, quiet) {
				diaglog.Debug("services.startup", "Running a deferred service check", "service", id)
				s.enqueueTests([]string{id})
				for s.testQueued(id) {
					select {
					case <-ctx.Done():
						return
					case <-tick.C:
					}
				}
				break
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}
}

// deferredSlotFree: no system lookup is active or waiting, none started
// within quiet, and the budget would admit a request now.
func (s *Server) deferredSlotFree(id string, quiet time.Duration) bool {
	if s.community != nil && !s.community.LookupIdle(quiet) {
		return false
	}
	if s.testQueued(id) {
		return false
	}
	// The budget's own clock decides; a reason means a wait is pending.
	var reason string
	switch {
	case id == "community" && s.community != nil:
		_, reason = s.community.TestSlot()
	case s.providers != nil:
		_, reason = s.providers.TestSlot(id)
	}
	return reason == ""
}

func (s *Server) testQueued(id string) bool {
	s.diagMu.Lock()
	defer s.diagMu.Unlock()
	return s.diagJobs[id] != nil
}

// markTested records that the launcher's queue produced a result for id in
// this process; only such results are shown as current.
func (s *Server) markTested(id string) {
	s.diagMu.Lock()
	if s.tested == nil {
		s.tested = map[string]bool{}
	}
	s.tested[id] = true
	s.diagMu.Unlock()
}

// answeredThisRound: a test of id finished in this process.
func (s *Server) answeredThisRound(id string) bool {
	s.diagMu.Lock()
	defer s.diagMu.Unlock()
	return s.tested[id]
}

// roundOutcome is a recorded request outcome as a service round state.
type roundOutcome struct{ state, message, at string }

// newestOutcome is the newest verified request outcome of this run for d.
func newestOutcome(d providers.ServiceDiagnostics) *roundOutcome {
	o := d.LastSuccess
	if f := d.LastFailure; f != nil && (o == nil || f.Seq > o.Seq) {
		o = f
	}
	if o == nil {
		return nil
	}
	state := "unavailable"
	switch o.Class {
	case providers.TestSuccess:
		state = "online"
	case providers.TestRateLimited, providers.TestLocalCooldown:
		state = "rate_limited"
	case providers.TestAuthRejected:
		state = "authentication_required"
	case "identity_mismatch", providers.TestNotConfigured:
		state = "not_connected"
	}
	message := o.Message
	if o.Operation != "" {
		message = o.Operation + ": " + message
	}
	return &roundOutcome{state: state, message: message, at: o.At}
}
