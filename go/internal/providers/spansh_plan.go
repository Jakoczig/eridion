package providers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"github.com/Jakoczig/eridion/go/internal/history"
)

const spanshJobTimeout = 2 * time.Minute
const spanshPollInterval = 3 * time.Second

// SpanshPlannerBudget is the planner's own read budget (16 December): a
// calculation is admitted at once, without ERIDION's former one-minute
// spacing, while any wait Spansh imposed (HTTP 429 and Retry-After, recorded
// on "spansh") still applies. Submissions and polls are counted here,
// separately from route lookups ("spansh"), nearest-system reads
// ("spansh-nearest") and route astronomy ("spansh-astronomy"). Repeated
// submissions stay limited by one calculation at a time and by reuse of an
// identical request.
const SpanshPlannerBudget = "spansh-planner"

var spanshJobID = regexp.MustCompile(`^[A-Za-z0-9-]{1,96}$`)

type SpanshPlanView struct {
	Available   bool   `json:"available"`
	Mode        string `json:"mode,omitempty"`
	ID          string `json:"id,omitempty"`
	State       string `json:"state"`
	Origin      string `json:"origin,omitempty"`
	Destination string `json:"destination,omitempty"`
	// IntendedDestination: the destination Spansh did not know, replaced by
	// the player with Destination (plan metadata, 14 December).
	IntendedDestination string          `json:"intendedDestination,omitempty"`
	Error               string          `json:"error,omitempty"`
	RouteID             string          `json:"routeId,omitempty"`
	Stops               []fieldops.Stop `json:"stops,omitempty"`
}

type spanshPlanRun struct {
	fid, id    string
	generation uint64
	cancel     context.CancelFunc
}

func newPlannerID() (string, error) {
	var b [16]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}

func planPending(state string) bool {
	return state == "submitting" || state == "queued" || state == "running"
}

func (m *Manager) spanshPlanEnabledLocked(fid string) bool {
	owner := m.accountFID
	if owner == "" {
		owner = m.fid
	}
	p := m.states["spansh"]
	return !m.closed && !m.blocked && m.history != nil && fid != "" && fid == owner &&
		(m.pinnedAccount == "" || fid == m.pinnedAccount) && p.config.Read && !p.config.Paused && m.cap("spansh").Gate == ""
}

func plannerView(j history.PlannerJob, available bool) SpanshPlanView {
	view := SpanshPlanView{Available: available, Mode: j.Family, ID: j.ID, State: j.State, Error: j.Reason, RouteID: j.RouteID}
	if view.State == "" {
		view.State = "idle"
	}
	var q SpanshPlanRequest
	if json.Unmarshal(j.Input, &q) == nil {
		view.Origin, view.Destination, view.IntendedDestination = q.Origin, q.Destination, q.IntendedDestination
	}
	if view.State == "completed" {
		if json.Unmarshal(j.Result, &view.Stops) != nil || len(view.Stops) == 0 {
			view.State, view.Error = "failed", "Stored planner preview is invalid"
		}
	}
	return view
}

func (m *Manager) SpanshPlan(fid string) (SpanshPlanView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.spanshPlanEnabledLocked(fid) {
		return plannerView(history.PlannerJob{}, false), nil
	}
	j, err := m.currentSpanshJobLocked(fid)
	return plannerView(j, true), err
}

// currentSpanshJobLocked marks interrupted jobs without resubmitting an
// operation whose provider outcome is uncertain.
func (m *Manager) currentSpanshJobLocked(fid string) (history.PlannerJob, error) {
	j, err := m.history.LatestPlannerJob(fid)
	if err == nil && planPending(j.State) && (m.spanshPlan == nil || j.ID != m.spanshPlan.id) {
		j.State, j.Reason = "expired", "Planning was interrupted. Start a new calculation to continue."
		err = m.history.FinishPlannerStep(fid, j, m.opts.Now())
	}
	return j, err
}

// StartSpanshPlan records why a calculation did not start: the player sees
// the same reason, so a refusal is never a dead button or a generic error.
func (m *Manager) StartSpanshPlan(fid string, q SpanshPlanRequest) (SpanshPlanView, error) {
	view, err := m.startSpanshPlan(fid, q)
	if err != nil {
		diaglog.Info("spansh.plan", "Calculation not started", "mode", q.Mode, "reason", err.Error())
	}
	return view, err
}

func (m *Manager) startSpanshPlan(fid string, q SpanshPlanRequest) (SpanshPlanView, error) {
	if q.Mode == "" {
		q.Mode = "neutron"
	}
	if q.Mode == "neutron" && q.SuperchargeMultiplier == 0 {
		q.SuperchargeMultiplier = 4
	}
	q.Origin, q.Destination = strings.TrimSpace(q.Origin), strings.TrimSpace(q.Destination)
	for i, v := range q.Vias {
		q.Vias[i] = strings.TrimSpace(v)
	}
	path, values, err := q.submission()
	if err != nil {
		return SpanshPlanView{}, err
	}
	raw, err := json.Marshal(q)
	if err != nil {
		return SpanshPlanView{}, err
	}
	h := sha256.Sum256(raw)
	hash := hex.EncodeToString(h[:])
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.spanshPlanEnabledLocked(fid) {
		return SpanshPlanView{}, errors.New("Enable Spansh reads in the launcher and choose a verified commander")
	}
	j, err := m.currentSpanshJobLocked(fid)
	if err != nil {
		return SpanshPlanView{}, err
	}
	if j.Hash == hash && (planPending(j.State) || j.State == "completed") {
		diaglog.Info("spansh.plan", "Stored calculation reused", "mode", q.Mode, "state", j.State, "imported", j.RouteID != "")
		return plannerView(j, true), nil
	}
	now := m.opts.Now()
	p := m.states["spansh"]
	if m.spanshPlan != nil {
		return SpanshPlanView{}, errors.New("A Spansh calculation is already running")
	}
	until := m.hostCooldown["spansh.co.uk"]
	if p.backoff.After(until) {
		until = p.backoff
	}
	if now.Before(until) {
		return SpanshPlanView{}, errors.New("Spansh asked ERIDION to wait. Try again in " + waitText(until.Sub(now)))
	}
	id, err := newPlannerID()
	if err != nil {
		return SpanshPlanView{}, err
	}
	if err := m.history.AuthorizeReadEvery(SpanshPlannerBudget, "spansh", "planner-"+q.Mode, now, 0); err != nil {
		if errors.Is(err, history.ErrProviderCooldown) {
			if at, _, aerr := m.history.ReadAvailabilityEvery(SpanshPlannerBudget, "spansh", now, 0); aerr == nil && at.After(now) {
				return SpanshPlanView{}, errors.New("Spansh asked ERIDION to wait. Try again in " + waitText(at.Sub(now)))
			}
		}
		return SpanshPlanView{}, err
	}
	j = history.PlannerJob{ID: id, Family: q.Mode, Hash: hash, Input: raw, State: "submitting"}
	if err := m.history.BeginPlannerJob(fid, p.generation, j, now); err != nil {
		return SpanshPlanView{}, err
	}
	ctx, cancel := context.WithTimeout(p.ctx, spanshJobTimeout)
	run := &spanshPlanRun{fid: fid, id: j.ID, generation: p.generation, cancel: cancel}
	m.spanshPlan = run
	diaglog.Info("spansh.plan", "Calculation requested", "mode", q.Mode)
	m.wg.Add(1)
	go m.runSpanshPlan(ctx, run, j, q, path, values.Encode())
	return plannerView(j, true), nil
}

func waitText(d time.Duration) string {
	if seconds := int((d + time.Second - 1) / time.Second); seconds < 90 {
		return strconv.Itoa(seconds) + " seconds"
	}
	return strconv.Itoa(int((d+time.Minute-1)/time.Minute)) + " minutes"
}

// acquireSpansh waits for the single in-flight Spansh request slot. A route
// lookup holds it for a moment every few seconds; a calculation the player
// asked for waits its turn instead of being refused.
func (m *Manager) acquireSpansh(ctx context.Context) bool {
	for {
		m.mu.Lock()
		p := m.states["spansh"]
		if !p.busy && ctx.Err() == nil {
			p.busy = true
			m.mu.Unlock()
			return true
		}
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return false
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func (m *Manager) CancelSpanshPlan(fid, id string) (SpanshPlanView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.spanshPlanEnabledLocked(fid) {
		return SpanshPlanView{}, errors.New("Spansh planner unavailable")
	}
	j, err := m.currentSpanshJobLocked(fid)
	if err != nil {
		return SpanshPlanView{}, err
	}
	if j.ID != id || id == "" {
		return SpanshPlanView{}, errors.New("This planner job changed")
	}
	if planPending(j.State) {
		j.State, j.Reason = "cancelled", "Local polling was cancelled"
		if err := m.history.FinishPlannerStep(fid, j, m.opts.Now()); err != nil {
			return SpanshPlanView{}, err
		}
		if m.spanshPlan != nil && m.spanshPlan.id == id {
			m.spanshPlan.cancel()
		}
	}
	return plannerView(j, true), nil
}

func (m *Manager) ActivateSpanshPlan(fid, id, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.spanshPlanEnabledLocked(fid) {
		return errors.New("Spansh planner unavailable")
	}
	route, err := m.history.ActivatePlannerRoute(fid, id, name)
	if err != nil {
		diaglog.Warn("spansh.plan", "Import and follow refused", "reason", err.Error())
		return err
	}
	diaglog.Info("spansh.plan", "Itinerary imported and followed", "stops", len(route.Stops), "completed", route.Completed, "lifecycle", route.Lifecycle, "revision", route.Revision)
	return nil
}

// spanshErrorText extracts Spansh's "error" message from a reply, as plain
// printable text of at most 160 characters. Planner requests carry no
// credentials, so the reply holds no secret; it may repeat a system name the
// commander entered.
func spanshErrorText(raw []byte) string {
	var reply struct {
		Error any `json:"error"`
	}
	if json.Unmarshal(raw, &reply) != nil {
		return ""
	}
	text, _ := reply.Error.(string)
	var b strings.Builder
	for _, r := range strings.TrimSpace(text) {
		if b.Len() >= 160 {
			b.WriteString("…")
			break
		}
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// spanshFieldShapes describes a submitted form without its values, for
// local diagnostics: field names with the value kind and text length.
func spanshFieldShapes(form string) string {
	values, err := url.ParseQuery(form)
	if err != nil {
		return "unparseable"
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		kinds := make([]string, 0, len(values[k]))
		for _, v := range values[k] {
			if _, err := strconv.ParseFloat(v, 64); err == nil {
				kinds = append(kinds, "number")
			} else if v == "" {
				kinds = append(kinds, "empty")
			} else {
				kinds = append(kinds, "text("+strconv.Itoa(len(v))+")")
			}
		}
		parts = append(parts, k+"="+strings.Join(kinds, "|"))
	}
	return strings.Join(parts, " ")
}

func (m *Manager) runSpanshPlan(ctx context.Context, run *spanshPlanRun, j history.PlannerJob, q SpanshPlanRequest, path, form string) {
	defer m.wg.Done()
	defer run.cancel()
	acquired := false
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if acquired {
			m.states["spansh"].busy = false
		}
		if m.spanshPlan == run {
			m.spanshPlan = nil
		}
	}()
	finish := func(state, reason string) bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		q := m.states["spansh"]
		if q.generation != run.generation || !m.spanshPlanEnabledLocked(run.fid) || ctx.Err() == context.Canceled {
			state, reason = "cancelled", "Planning context changed"
			j.Result = nil
		} else if ctx.Err() == context.DeadlineExceeded {
			state, reason = "expired", "Spansh did not complete within the planning window"
			j.Result = nil
		}
		j.State, j.Reason = state, reason
		if err := m.history.FinishPlannerStep(run.fid, j, m.opts.Now()); err != nil {
			q.lastError = "Spansh job status could not be saved"
			return false
		}
		if !planPending(state) {
			diaglog.Info("spansh.plan", "Calculation finished", "mode", j.Family, "state", state, "reason", reason, "resultBytes", len(j.Result))
			// 20 December: the finished calculation no longer blocks a new
			// one; a calculation started at once was refused as "already
			// running" between this state and the end of the run (seen
			// under the race detector). A new one waits for the request
			// slot as usual.
			if m.spanshPlan == run {
				m.spanshPlan = nil
			}
		}
		return planPending(state)
	}
	if acquired = m.acquireSpansh(ctx); !acquired {
		finish("cancelled", "Planning context changed")
		return
	}
	method := http.MethodPost
	endpoint := spanshPlannerHost + path
	for {
		req, err := http.NewRequestWithContext(ctx, method, endpoint, strings.NewReader(form))
		if err != nil {
			finish("failed", "Invalid Spansh request")
			return
		}
		if method == http.MethodPost {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if method == http.MethodGet {
			if err := m.history.RecordNestedReadEvery(SpanshPlannerBudget, "spansh", "planner-poll", m.opts.Now()); err != nil {
				finish("rate_limited", "Spansh polling is in cooldown")
				return
			}
		}
		raw, code, err := m.providerRequest(req)
		if err != nil {
			finish("failed", "Spansh request outcome could not be verified")
			return
		}
		if code == http.StatusNotFound && method == http.MethodGet {
			finish("expired", "Spansh no longer has this calculation")
			return
		}
		if code < 200 || code >= 300 {
			// G4I: Spansh's planner contract is undocumented. Its own reason
			// and the submitted field shapes (no values) are recorded locally
			// so a rejection can be diagnosed; the reason is shown, bounded.
			reason := spanshErrorText(raw)
			diaglog.Warn("spansh.planner", "Spansh did not accept the planner request", "mode", q.Mode, "method", method,
				"endpoint", diaglog.Endpoint(endpoint), "status", code, "fields", spanshFieldShapes(form), "providerError", reason)
			message := "Spansh did not accept the calculation"
			if reason != "" {
				message += ": " + reason
			} else {
				message += " (HTTP " + strconv.Itoa(code) + ")"
			}
			finish("rejected", message)
			return
		}
		var r spanshResponse
		if json.Unmarshal(raw, &r) != nil && !(method == http.MethodGet && code == http.StatusAccepted && len(raw) == 0) {
			finish("failed", "Spansh returned an invalid calculation reply")
			return
		}
		if (r.Status == "ok" || r.State == "completed") && len(r.Result) > 0 {
			stops, err := parseSpanshResult(q, r.Result)
			if err != nil {
				finish("failed", "Spansh result is incomplete or could not be verified")
				return
			}
			j.Result, err = json.Marshal(stops)
			if err != nil || len(j.Result) > 320<<10 {
				j.Result = nil
				finish("failed", "Spansh result exceeds the preview limit")
				return
			}
			finish("completed", "")
			return
		}
		if r.Status == "error" || r.State == "failed" {
			reason := spanshErrorText(raw)
			diaglog.Info("spansh.planner", "Spansh could not calculate the route", "mode", q.Mode, "providerError", reason)
			message := "Spansh could not calculate a route for these inputs"
			if reason != "" {
				message += ": " + reason
			}
			finish("rejected", message)
			return
		}
		if r.Job != "" && (!spanshJobID.MatchString(r.Job) || (j.ProviderJob != "" && j.ProviderJob != r.Job)) {
			finish("failed", "Spansh returned an invalid calculation ID")
			return
		}
		if method == http.MethodPost {
			if !spanshJobID.MatchString(r.Job) || (r.Status != "queued" && code != http.StatusAccepted) {
				finish("failed", "Spansh did not confirm the calculation ID")
				return
			}
			j.ProviderJob = r.Job
			method, endpoint, form = http.MethodGet, spanshPlannerHost+"/api/results/"+j.ProviderJob, ""
			if !finish("queued", "") {
				return
			}
		} else {
			if code != http.StatusAccepted && r.Status != "queued" && r.Status != "running" && r.State != "queued" && r.State != "running" {
				finish("failed", "Spansh returned an unrecognized calculation status")
				return
			}
			if !finish("running", "") {
				return
			}
		}
		select {
		case <-ctx.Done():
			finish("expired", "The Spansh planning window expired")
			return
		case <-time.After(spanshPollInterval):
		}
	}
}
