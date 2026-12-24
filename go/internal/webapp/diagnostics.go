package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/buildinfo"
	"github.com/Jakoczig/eridion/go/internal/community"
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

// Launcher diagnostics (G4H). Every RPC here is launcher-only (see
// launcherRPC): LAN and gameplay displays never see private logs. Service
// tests are owner-initiated, one real read each; viewing the workspace
// makes no network request.

type diagnosticsHooks struct {
	save       func(string, string) error
	copy       func(string) error
	openFolder func() error
}

type communityDiagnostics struct {
	ID       string                    `json:"id"`
	Enabled  bool                      `json:"enabled"`
	LastTest *community.ConnectionTest `json:"lastTest,omitempty"`
}

type diagnosticsView struct {
	Identity    buildinfo.Identity             `json:"identity"`
	Publication map[string]any                 `json:"publication"`
	Services    []providers.ServiceDiagnostics `json:"services"`
	Community   *communityDiagnostics          `json:"community,omitempty"`
	Logging     diaglog.Stats                  `json:"logging"`
	Running     []string                       `json:"running"`
	Queue       []diagJob                      `json:"queue"`
	Recent      []diaglog.Record               `json:"recent"`
	Native      map[string]bool                `json:"native"`
}

// Test queue (G4H follow-up). Services that share a request budget (EDSM's
// account, public reference and system information tests share "edsm") run
// one at a time, each when ERIDION's spacing or the provider's requested wait
// frees a slot, so Test all never makes its own tests fail. Repeated clicks
// on a queued test are ignored.
type diagJob struct {
	ID     string `json:"id"`
	Budget string `json:"budget"`
	// State is queued, waiting (Until and Reason say for what) or running.
	State  string `json:"state"`
	Until  string `json:"until,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// diagMaxWait bounds how long one queued test follows a wait. A longer
// provider wait ends the test as rate limited with its retry time.
const diagMaxWait = 5 * time.Minute

// testAttempt is one service test outcome, normalised for the queue.
type testAttempt struct {
	result  any
	status  string
	reason  string
	at      string
	retryAt string
}

// waiting reports an outcome where no request was made because a slot has
// not freed yet.
func (a testAttempt) waiting() bool {
	return a.status == providers.TestLocalCooldown || (a.status == providers.TestRateLimited && a.reason == providers.ReasonProviderBackoff)
}

func (s *Server) enqueueTests(ids []string) (started, already []string) {
	s.diagMu.Lock()
	defer s.diagMu.Unlock()
	if s.diagJobs == nil {
		s.diagJobs, s.diagWorkers = map[string]*diagJob{}, map[string]bool{}
	}
	for _, id := range ids {
		if s.diagJobs[id] != nil {
			already = append(already, id)
			continue
		}
		job := &diagJob{ID: id, Budget: providers.ReadBudget(id), State: "queued"}
		s.diagJobs[id] = job
		s.diagOrder = append(s.diagOrder, id)
		started = append(started, id)
		if !s.diagWorkers[job.Budget] {
			s.diagWorkers[job.Budget] = true
			go s.diagWorker(job.Budget)
		}
	}
	return started, already
}

// diagWorker runs one budget's queued tests in order, then exits.
func (s *Server) diagWorker(budget string) {
	parent := s.gameContext
	if parent == nil {
		parent = context.Background()
	}
	for {
		s.diagMu.Lock()
		var job *diagJob
		for _, id := range s.diagOrder {
			if j := s.diagJobs[id]; j != nil && j.Budget == budget {
				job = j
				break
			}
		}
		if job == nil {
			delete(s.diagWorkers, budget)
			s.diagMu.Unlock()
			return
		}
		s.diagMu.Unlock()
		s.runQueuedTest(parent, job)
		s.diagMu.Lock()
		delete(s.diagJobs, job.ID)
		for i, id := range s.diagOrder {
			if id == job.ID {
				s.diagOrder = append(s.diagOrder[:i], s.diagOrder[i+1:]...)
				break
			}
		}
		s.diagMu.Unlock()
	}
}

func (s *Server) setJob(job *diagJob, state, until, reason string) {
	s.diagMu.Lock()
	job.State, job.Until, job.Reason = state, until, reason
	s.diagMu.Unlock()
}

func (s *Server) runQueuedTest(ctx context.Context, job *diagJob) {
	sleep := s.diagSleep
	if sleep == nil {
		sleep = func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		}
	}
	var waited time.Duration
	for {
		s.setJob(job, "running", "", "")
		attempt, err := s.testService(ctx, job.ID)
		if err == nil && !attempt.waiting() {
			s.markTested(job.ID)
		}
		if err != nil || !attempt.waiting() {
			return
		}
		at, e1 := time.Parse(time.RFC3339, attempt.at)
		retry, e2 := time.Parse(time.RFC3339, attempt.retryAt)
		d := retry.Sub(at)
		if e1 != nil || e2 != nil || d <= 0 {
			d = time.Second
		}
		if waited+d > diagMaxWait {
			// Too long to follow: report the wait as the result.
			s.keepTestResult(job.ID, attempt.result)
			s.markTested(job.ID)
			return
		}
		diaglog.Debug("diagnostics.test", "Service test queued for a request slot", "provider", job.ID, "budget", job.Budget, "reason", attempt.reason, "until", attempt.retryAt)
		s.setJob(job, "waiting", attempt.retryAt, attempt.reason)
		if sleep(ctx, d) != nil {
			return
		}
		waited += d
	}
}

// keepTestResult stores a final waiting outcome as the service's last test.
func (s *Server) keepTestResult(id string, result any) {
	switch t := result.(type) {
	case providers.ServiceTest:
		if s.providers != nil {
			s.providers.KeepTestResult(t)
		}
	case community.ConnectionTest:
		s.diagMu.Lock()
		s.communityTest = &t
		s.diagMu.Unlock()
	}
}

func (s *Server) diagnosticsSnapshot() diagnosticsView {
	v := diagnosticsView{Identity: buildinfo.Current(), Services: []providers.ServiceDiagnostics{},
		Publication: map[string]any{"available": false, "notice": providers.PublicationUnavailable, "session": "unavailable"},
		Logging:     diaglog.CurrentStats(), Recent: diaglog.Recent(300),
		Native: map[string]bool{"save": s.diagnostics.save != nil, "copy": s.diagnostics.copy != nil, "openFolder": s.diagnostics.openFolder != nil}}
	if s.providers != nil {
		v.Services = s.providers.Diagnostics()
		for _, d := range v.Services {
			if len(d.Upload) > 0 {
				v.Publication["available"] = d.PublicationAvailable
				break
			}
		}
		// 13 December: one source for the launcher, Advanced diagnostics
		// and exports. With publication enabled the notice is the shared
		// session's state, never the earlier test-build text.
		session := s.providers.PublicationSessionView()
		v.Publication["session"] = session.State
		if v.Publication["available"] == true {
			v.Publication["notice"] = map[string]string{"sharing": "Sharing this game session.", "offered": "Waiting for you to share this game session.", "waiting": "Uploads start when you share a game session."}[session.State]
		}
	}
	s.diagMu.Lock()
	v.Running, v.Queue = []string{}, []diagJob{}
	for _, id := range s.diagOrder {
		if job := s.diagJobs[id]; job != nil {
			v.Queue = append(v.Queue, *job)
			v.Running = append(v.Running, id)
		}
	}
	s.diagMu.Unlock()
	if s.community != nil {
		_, enabled := s.community.Revision()
		v.Community = &communityDiagnostics{ID: "community", Enabled: enabled}
		s.diagMu.Lock()
		if s.communityTest != nil {
			t := *s.communityTest
			v.Community.LastTest = &t
		}
		s.diagMu.Unlock()
	}
	return v
}

// localCommanderName is the verified journal commander used only for a local
// identity comparison; it is never sent by a test.
func (s *Server) localCommanderName(ctx context.Context) string {
	if s.game == nil {
		return ""
	}
	overview, err := s.game.CommanderOverview(ctx)
	if err != nil {
		return ""
	}
	name, _ := overview["name"].(string)
	return name
}

func (s *Server) testService(ctx context.Context, id string) (testAttempt, error) {
	if id == "community" {
		if s.community == nil {
			return testAttempt{}, errors.New("Community system information unavailable")
		}
		t := s.community.TestConnection(ctx)
		a := testAttempt{result: t, status: t.Status, reason: t.Reason, at: t.At, retryAt: t.RetryAt}
		if a.waiting() {
			return a, nil
		}
		s.diagMu.Lock()
		s.communityTest = &t
		s.diagMu.Unlock()
		attrs := []any{"provider", "community", "status", t.Status, "latency", time.Duration(t.LatencyMS) * time.Millisecond}
		if t.Reason != "" {
			attrs = append(attrs, "reason", t.Reason)
		}
		diaglog.Info("diagnostics.test", "Service test finished", attrs...)
		return a, nil
	}
	if s.providers == nil {
		return testAttempt{}, errors.New("External services unavailable")
	}
	t := s.providers.TestService(ctx, id, s.localCommanderName(ctx))
	return testAttempt{result: t, status: t.Status, reason: t.Reason, at: t.At, retryAt: t.RetryAt}, nil
}

// diagnosticsSummary is the sanitized, human-readable header of exports and
// copied diagnostics. It never includes keys, tokens or journal paths.
func (s *Server) diagnosticsSummary() string {
	v := s.diagnosticsSnapshot()
	var b strings.Builder
	fmt.Fprintf(&b, "ERIDION diagnostics\nVersion %s (revision %s) %s/%s\nGenerated %s\n", v.Identity.Version, v.Identity.ShortRevision, v.Identity.Target.OS, v.Identity.Target.Arch, time.Now().UTC().Format(time.RFC3339))
	if v.Publication["available"] == true {
		fmt.Fprintf(&b, "Publication: enabled; session %v — %s\n", v.Publication["session"], v.Publication["notice"])
	} else {
		fmt.Fprintf(&b, "Publication: unavailable — %s\n", v.Publication["notice"])
	}
	fmt.Fprintf(&b, "Verbose logging: %v; log write failing: %v\n", v.Logging.Verbose, v.Logging.WriteFailing)
	if s.gameControls != nil {
		// 15 December: the timing the next Spansh targeting operation uses.
		fmt.Fprintf(&b, "Spansh targeting timings (ms): %s\n", s.gameControls.TargetTiming().Millis())
	}
	b.WriteString(s.runtimeSummary())
	b.WriteString(s.prereleaseSummary())
	b.WriteString("\nServices\n")
	admission := map[string]string{}
	if s.providers != nil {
		admission = s.providers.AdmissionSummary()
	}
	for _, d := range v.Services {
		line := fmt.Sprintf("- %s: read=%v upload=%v paused=%v credential=%v", d.ID, d.ReadConsent, d.UploadConsent, d.Paused, d.CredentialStored)
		if len(d.Upload) > 0 {
			delivery := d.Delivery
			if delivery == "" {
				delivery = "none yet"
			}
			line += fmt.Sprintf(" publication=%s delivery=%s", d.UploadState, delivery)
			if d.DeliveryAt != "" {
				line += " at " + d.DeliveryAt
			}
		}
		if d.Gate != "" {
			line += " gate=" + d.Gate
		}
		if counts := admission[d.ID]; counts != "" {
			line += " admission=[" + counts + "]"
		}
		if d.LastTest != nil {
			line += fmt.Sprintf(" lastTest=%s (%s) at %s", d.LastTest.Status, d.LastTest.Message, d.LastTest.At)
		}
		if d.LastSuccess != nil {
			line += " lastSuccess=" + d.LastSuccess.At
		}
		if d.LastFailure != nil {
			line += fmt.Sprintf(" lastFailure=%s (%s)", d.LastFailure.At, d.LastFailure.Message)
		}
		b.WriteString(diaglog.RedactText(line) + "\n")
	}
	if v.Community != nil {
		line := fmt.Sprintf("- community (EDSM system map lookups; follow edsm-reference read): enabled=%v", v.Community.Enabled)
		if v.Community.LastTest != nil {
			line += fmt.Sprintf(" lastTest=%s (%s)", v.Community.LastTest.Status, v.Community.LastTest.Message)
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func (s *Server) diagnosticsRPC(ctx context.Context, name string, message json.RawMessage) (any, error) {
	switch name {
	case "getGoDiagnostics":
		return s.diagnosticsSnapshot(), nil
	case "getGoServiceRound":
		return s.serviceRoundView(), nil
	case "testGoService", "testGoServices":
		var q struct {
			ID string `json:"id"`
		}
		if len(message) != 0 && strictDecode(message, &q) != nil {
			return nil, errors.New("Choose a service to test")
		}
		ids := []string{}
		if name == "testGoService" {
			if q.ID == "" || len(q.ID) > 32 {
				return nil, errors.New("Choose a service to test")
			}
			ids = append(ids, q.ID)
		} else {
			// The system map's EDSM lookups are tested as EDSM public
			// reference, whose Read permission controls them (19 December).
			if s.providers != nil {
				for _, d := range s.providers.Diagnostics() {
					ids = append(ids, d.ID)
				}
			}
			diaglog.Info("diagnostics.test", "Testing all services", "count", len(ids))
		}
		// Tests run in the background so the launcher stays responsive; the
		// workspace polls getGoDiagnostics for queue states and results.
		started, already := s.enqueueTests(ids)
		return map[string]any{"started": started, "alreadyQueued": already}, nil
	case "setGoVerboseLogging":
		var q struct {
			Enabled *bool `json:"enabled"`
		}
		if strictDecode(message, &q) != nil || q.Enabled == nil || s.companion == nil {
			return nil, errors.New("Invalid verbose logging setting")
		}
		s.companion.mu.Lock()
		c := s.companion.config
		s.companion.mu.Unlock()
		c.VerboseLogging = *q.Enabled
		raw, _ := json.Marshal(c)
		if err := s.saveDisplayConfig(raw); err != nil {
			return nil, err
		}
		return diaglog.CurrentStats(), nil
	case "exportGoDiagnostics":
		text := s.diagnosticsSummary() + "\nLog (sanitized JSON lines)\n" + string(diaglog.Export(ctx, 6<<20))
		filename := "eridion-diagnostics-" + time.Now().UTC().Format("20060102-150405") + ".txt"
		if s.diagnostics.save != nil {
			if err := s.diagnostics.save(filename, text); err != nil {
				return nil, err
			}
			diaglog.Info("diagnostics.export", "Diagnostics exported through the native save dialog", "bytes", len(text))
			return map[string]any{"saved": true, "filename": filename}, nil
		}
		return map[string]any{"saved": false, "filename": filename, "text": text}, nil
	case "copyGoDiagnostics":
		text := s.diagnosticsSummary()
		if s.diagnostics.copy != nil {
			if err := s.diagnostics.copy(text); err != nil {
				return nil, err
			}
			return map[string]any{"copied": true}, nil
		}
		return map[string]any{"copied": false, "text": text}, nil
	case "openGoLogFolder":
		if s.diagnostics.openFolder == nil {
			return nil, errors.New("Opening the log folder needs the native launcher")
		}
		return map[string]any{"opened": true}, s.diagnostics.openFolder()
	}
	return nil, errors.New("Unknown diagnostics request")
}

// runtimeSummary describes the terminal connections and history store for
// the export (G4I P1-04): no payloads, identities or credentials.
func (s *Server) runtimeSummary() string {
	var b strings.Builder
	s.socketMu.Lock()
	sockets := len(s.sockets)
	s.socketMu.Unlock()
	fmt.Fprintf(&b, "\nRuntime\n- goroutines=%d terminalConnections=%d\n", runtime.NumGoroutine(), sockets)
	if s.game != nil {
		db, dbErr := s.game.History()
		summary := s.game.Snapshot()
		fmt.Fprintf(&b, "- history available=%v stage=%s source=%s importInProgress=%v", db != nil, summary.Stage, summary.SourceState, summary.ImportInProgress)
		if dbErr != "" {
			fmt.Fprintf(&b, " error=%q", dbErr)
		}
		b.WriteString("\n")
		if db != nil {
			for name, st := range db.PoolStats() {
				fmt.Fprintf(&b, "- history %s pool: open=%d inUse=%d idle=%d maxOpen=%d waits=%d waitMs=%d\n", name, st["open"], st["inUse"], st["idle"], st["maxOpen"], st["waits"], st["waitMs"])
			}
		}
	}
	stats := RPCStatistics()
	requests, _ := stats["requests"].(map[string]rpcStat)
	fmt.Fprintf(&b, "- terminal requests: laneBusyRefusals=%v\n", stats["laneBusyRefusals"])
	for name, st := range requests {
		if st.Slow > 0 || st.Errors > 0 || st.MaxMs >= 500 {
			fmt.Fprintf(&b, "  - %s: count=%d slow=%d errors=%d maxMs=%d avgMs=%d\n", name, st.Count, st.Slow, st.Errors, st.MaxMs, st.TotalMs/max(1, st.Count))
		}
	}
	return b.String()
}
