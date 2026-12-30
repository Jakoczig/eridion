package providers

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"path"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/history"
)

// Service diagnostics (G4H). A test performs one real, supported read per
// provider and classifies the outcome. Requests carry only constant public
// identifiers (Sol) or what the owner typed into the launcher (API key and
// account name). Journal-derived data is never transmitted; identity is
// compared locally after the reply arrives. Nothing is cached as gameplay
// data, and no upload queue is touched.

// Test outcomes, in the order a test checks them.
const (
	TestNotConfigured          = "not_configured"
	TestDisabled               = "disabled"
	TestMissingConsent         = "missing_consent"
	TestBlockedPolicy          = "blocked_policy"
	TestPublicationUnavailable = "publication_unavailable"
	// TestUploadOnly: the service only receives uploads; nothing is sent to
	// test it.
	TestUploadOnly = "upload_only"
	// TestLocalCooldown: ERIDION's own request spacing has not yet freed a
	// slot. No request was made and nothing was recorded; the launcher queues
	// the test and runs it when the slot frees (G4H follow-up).
	TestLocalCooldown      = "local_cooldown"
	TestAuthRejected       = "auth_rejected"
	TestNetworkUnavailable = "network_unavailable"
	TestRateLimited        = "rate_limited"
	TestProviderError      = "provider_error"
	TestSuccess            = "success"
)

// Reasons refine an outcome so the owner can tell local and provider limits,
// and transport failures, apart.
const (
	ReasonLocalSpacing    = history.WaitLocalSpacing    // ERIDION's one-request-per-minute spacing
	ReasonProviderBackoff = history.WaitProviderBackoff // a wait the provider asked for earlier
	ReasonProviderHTTP429 = "provider_http_429"         // the provider answered HTTP 429
	ReasonProviderAPI429  = "provider_api_429"          // the provider's JSON reported a rate limit (EDSM msgnum 429)
	ReasonDNS             = "dns"
	ReasonTLS             = "tls"
	ReasonConnect         = "connect"
	ReasonConnectTimeout  = "connect_timeout"
	ReasonReplyTimeout    = "reply_timeout"
	ReasonTransport       = "transport"
	ReasonCancelled       = "cancelled"
	ReasonHTTPError       = "http_error"
	ReasonEndpointRetired = "endpoint_retired"
	ReasonMalformed       = "malformed"
)

// edsmAPIBackoff is how long ERIDION waits after EDSM reports its API rate
// limit in a JSON reply (msgnum 429) without a Retry-After header. It is a
// conservative local choice, longer than the HTTP 429 default, because the
// account endpoints are limited per hour.
const edsmAPIBackoff = 10 * time.Minute

// solID64 is Sol's public system address, a constant test identifier.
const solID64 = "10477373803"

type ServiceTest struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Reason    string `json:"reason,omitempty"`
	Operation string `json:"operation,omitempty"`
	Message   string `json:"message"`
	Action    string `json:"action,omitempty"`
	Identity  string `json:"identity,omitempty"`
	HTTPCode  int    `json:"httpStatus,omitempty"`
	LatencyMS int64  `json:"latencyMs,omitempty"`
	RetryAt   string `json:"retryAt,omitempty"`
	At        string `json:"at"`
}

// serviceOutcome is the newest success or failure of one service, with the
// operation that produced it.
type serviceOutcome struct {
	At        string `json:"at"`
	Operation string `json:"operation,omitempty"`
	Message   string `json:"message"`
	// Class (21 December): success, auth_rejected, rate_limited,
	// provider_error, network_unavailable or identity_mismatch; Seq orders
	// outcomes of this run (the newest decides the service round state).
	Class string `json:"class,omitempty"`
	Seq   uint64 `json:"-"`
}

type ServiceDiagnostics struct {
	ID                   string            `json:"id"`
	Budget               string            `json:"budget"`
	Read                 []string          `json:"read"`
	Upload               []string          `json:"upload"`
	Unavailable          map[string]string `json:"unavailable,omitempty"`
	Gate                 string            `json:"gate,omitempty"`
	ReadConsent          bool              `json:"readConsent"`
	UploadConsent        bool              `json:"uploadConsent"`
	Paused               bool              `json:"paused"`
	CredentialStored     bool              `json:"credentialStored"`
	PublicationAvailable bool              `json:"publicationAvailable"`
	PublicationNotice    string            `json:"publicationNotice,omitempty"`
	LastSuccess          *serviceOutcome   `json:"lastSuccess,omitempty"`
	// DeliveryConfirmed: when a recipient last confirmed a submission in
	// this run ("" before any).
	DeliveryConfirmed string `json:"deliveryConfirmed,omitempty"`
	// UploadState: disabled, waiting_session or sharing. Delivery: the
	// latest real submission's outcome in this run ("" none yet, delivered,
	// failed, uncertain), at DeliveryAt.
	UploadState string `json:"uploadState"`
	Delivery    string `json:"delivery,omitempty"`
	// Admission: how this recipient's upload decisions ended since start
	// (13 December), reason to count; bounded.
	Admission   map[string]uint64 `json:"admission,omitempty"`
	DeliveryAt  string            `json:"deliveryAt,omitempty"`
	LastFailure *serviceOutcome   `json:"lastFailure,omitempty"`
	LastTest    *ServiceTest      `json:"lastTest,omitempty"`
}

// requestFailure keeps the original message while recording why a request
// never produced an HTTP status.
type requestFailure struct{ class, reason, detail string }

func (r requestFailure) Error() string { return "Provider request failed" }

// classifyTransport names why a request produced no HTTP status. connected
// reports whether a connection was established before the failure, which
// separates a provider that never answered from one that cannot be reached.
func classifyTransport(ctx context.Context, err error, connected bool) requestFailure {
	var dns *net.DNSError
	var op *net.OpError
	var ue *url.Error
	timeout := errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) || (errors.As(err, &ue) && ue.Timeout())
	switch {
	case errors.Is(err, context.Canceled) && ctx.Err() != nil:
		return requestFailure{"cancelled", ReasonCancelled, "request cancelled"}
	case timeout && connected:
		return requestFailure{TestNetworkUnavailable, ReasonReplyTimeout, "connected, but no reply arrived within the time limit"}
	case timeout:
		return requestFailure{TestNetworkUnavailable, ReasonConnectTimeout, "the connection timed out"}
	case errors.As(err, &dns):
		return requestFailure{TestNetworkUnavailable, ReasonDNS, "name lookup failed"}
	case tlsFailure(err):
		return requestFailure{TestNetworkUnavailable, ReasonTLS, "the secure connection (TLS) failed"}
	case errors.As(err, &op):
		return requestFailure{TestNetworkUnavailable, ReasonConnect, "connection failed (" + op.Op + ")"}
	}
	return requestFailure{TestNetworkUnavailable, ReasonTransport, "transport error"}
}

func tlsFailure(err error) bool {
	var verify *tls.CertificateVerificationError
	var header tls.RecordHeaderError
	var alert tls.AlertError
	var authority x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	return errors.As(err, &verify) || errors.As(err, &header) || errors.As(err, &alert) || errors.As(err, &authority) || errors.As(err, &hostname) || errors.As(err, &invalid) || strings.Contains(err.Error(), "tls: ")
}

// traceConnection marks when a request obtains a connection.
func traceConnection(req *http.Request) (*http.Request, *atomic.Bool) {
	connected := &atomic.Bool{}
	trace := &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { connected.Store(true) }}
	return req.WithContext(httptrace.WithClientTrace(req.Context(), trace)), connected
}

// providerForHost names the provider whose diagnostics own a request host.
func providerForHost(host string) string {
	switch host {
	case "www.edsm.net":
		return "edsm-reference"
	case "inara.cz":
		return "inara"
	case "spansh.co.uk":
		return "spansh"
	case "elitebgs.app":
		return "elitebgs"
	case canonnHost:
		return "canonn"
	case ravenHost:
		return "raven"
	case "edastro.com":
		return "edastro"
	case "eddn.edcd.io:4430":
		return "eddn"
	case "auth.frontierstore.net", "companion.orerve.net":
		return "frontier"
	}
	return host
}

// Request attribution (G4H follow-up). Outcomes belong to the service and
// operation that made the request, not to the host: EDSM's account, public
// reference and system endpoints share www.edsm.net.
type requestTagKey struct{}

type requestTag struct {
	service, operation string
	// semantic: the reply must be checked before it counts as a success
	// (an account accepted, a structure validated). The caller records it.
	semantic bool
}

func withRequestTag(ctx context.Context, service, operation string, semantic bool) context.Context {
	return context.WithValue(ctx, requestTagKey{}, requestTag{service, operation, semantic})
}

func tagFor(req *http.Request) requestTag {
	if t, ok := req.Context().Value(requestTagKey{}).(requestTag); ok {
		return t
	}
	service := providerForHost(req.URL.Host)
	if req.URL.Host == "www.edsm.net" && (strings.HasPrefix(req.URL.Path, "/api-logs-v1") || strings.HasPrefix(req.URL.Path, "/api-journal-v1")) {
		service = "edsm"
	}
	return requestTag{service: service, operation: path.Base(req.URL.Path)}
}

// ReadBudget names the durable request budget a service's reads share. EDSM's
// account, public reference and community system lookups share "edsm".
func ReadBudget(id string) string {
	switch id {
	case "edsm-reference", "community":
		return "edsm"
	}
	return id
}

// authorizeRead admits one read. All of EDSM's lookups, those of package
// community as well, are spaced from when they are sent, so one of them keeps
// the budget until release (history.AuthorizeDispatch).
func authorizeRead(store *history.Store, budget, kind string, now time.Time) (release func(), err error) {
	if budget == "edsm" {
		return store.AuthorizeDispatch(budget, "", kind, now, time.Minute)
	}
	return func() {}, store.AuthorizeRead(budget, kind, now)
}

type dispatchBudgetKey struct{}

// withDispatch has the request of an admitted EDSM read noted when it is sent
// (history.RecordDispatch).
func withDispatch(ctx context.Context, budget string) context.Context {
	if budget != "edsm" {
		return ctx
	}
	return context.WithValue(ctx, dispatchBudgetKey{}, budget)
}

// testHosts are the hosts service tests contact.
var testHosts = map[string]string{"edsm": "www.edsm.net", "edsm-reference": "www.edsm.net", "inara": "inara.cz", "frontier": "companion.orerve.net", "spansh": "spansh.co.uk",
	"elitebgs": "elitebgs.app", "canonn": canonnHost, "raven": ravenHost, "edastro": "edastro.com"}

// recordRequestLocked keeps the newest success and failure per service.
func (m *Manager) recordRequestLocked(service, operation, class, message string) {
	if m.outcomes == nil {
		m.outcomes = map[string]*[2]*serviceOutcome{}
	}
	entry := m.outcomes[service]
	if entry == nil {
		entry = &[2]*serviceOutcome{}
		m.outcomes[service] = entry
	}
	m.outcomeSeq++
	o := &serviceOutcome{At: m.opts.Now().UTC().Format(time.RFC3339), Operation: operation, Message: message, Class: class, Seq: m.outcomeSeq}
	if class == TestSuccess {
		entry[0] = o
	} else {
		entry[1] = o
	}
}

func (m *Manager) recordOutcome(service, operation, class, message string) {
	m.mu.Lock()
	m.recordRequestLocked(service, operation, class, message)
	m.mu.Unlock()
}

// RecordGameplayOutcome records a verified outcome of a gameplay request
// made outside this manager (the system map's EDSM lookups, which belong to
// EDSM public reference): status is the HTTP status, 0 for no reply.
func (m *Manager) RecordGameplayOutcome(service, operation string, status int, message string) {
	class := TestSuccess
	switch {
	case status == 0:
		class = TestNetworkUnavailable
	case status == http.StatusTooManyRequests:
		class = TestRateLimited
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		class = TestAuthRejected
	case status >= 400 || status < 200:
		class = TestProviderError
	}
	m.recordOutcome(service, operation, class, message)
}

// providerBackoff records a wait the provider asked for, in memory and in the
// durable budget, never shortening an existing one.
func (m *Manager) providerBackoff(host, budget string, wait time.Duration) time.Time {
	until := m.opts.Now().Add(wait)
	m.mu.Lock()
	if m.hostCooldown == nil {
		m.hostCooldown = map[string]time.Time{}
	}
	if until.After(m.hostCooldown[host]) {
		m.hostCooldown[host] = until
	}
	until = m.hostCooldown[host]
	store := m.history
	m.mu.Unlock()
	if store != nil {
		_ = store.RecordReadBackoff(budget, until)
	}
	return until
}

// logRequest records one provider request without credentials, bodies or
// query values.
func (m *Manager) logRequest(req *http.Request, status int, started time.Time, failure *requestFailure) {
	tag := tagFor(req)
	latency := m.opts.Now().Sub(started)
	if failure != nil {
		m.recordOutcome(tag.service, tag.operation, TestNetworkUnavailable, "No reply: "+failure.detail)
		diaglog.Warn("provider.request", "Provider request failed", "provider", tag.service, "operation", tag.operation, "method", req.Method, "endpoint", diaglog.Endpoint(req.URL.String()), "class", failure.class, "reason", failure.reason, "detail", failure.detail, "latency", latency)
		return
	}
	class := TestSuccess
	switch {
	case status == http.StatusTooManyRequests:
		class = TestRateLimited
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		class = TestAuthRejected
	case tag.operation == "token" && status == http.StatusBadRequest:
		// Frontier refuses an expired or revoked refresh token with 400.
		class = TestAuthRejected
	case status >= 400 || status < 200:
		class = TestProviderError
	}
	if class != TestSuccess || !tag.semantic {
		m.recordOutcome(tag.service, tag.operation, class, fmt.Sprintf("HTTP %d", status))
	}
	if class == TestSuccess {
		diaglog.Debug("provider.request", "Provider request completed", "provider", tag.service, "operation", tag.operation, "method", req.Method, "endpoint", diaglog.Endpoint(req.URL.String()), "status", status, "latency", latency)
	} else {
		diaglog.Warn("provider.request", "Provider request not accepted", "provider", tag.service, "operation", tag.operation, "method", req.Method, "endpoint", diaglog.Endpoint(req.URL.String()), "status", status, "class", class, "latency", latency)
	}
}

// Diagnostics returns each provider's configuration, capability and most
// recent request outcomes. It performs no network request.
func (m *Manager) Diagnostics() []ServiceDiagnostics {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]ServiceDiagnostics, 0, len(ids))
	for _, id := range ids {
		s := m.states[id]
		cap := m.cap(id)
		d := ServiceDiagnostics{ID: id, Budget: ReadBudget(id), Read: append([]string{}, cap.Read...), Upload: append([]string{}, cap.Upload...), Unavailable: cap.Unavailable, Gate: cap.Gate,
			ReadConsent: s.config.Read, UploadConsent: s.config.Upload, Paused: s.config.Paused,
			CredentialStored:     m.secrets[id].APIKey != "" || m.secrets[id].RefreshToken != "",
			PublicationAvailable: len(cap.Upload) == 0 || publicationAvailable(), DeliveryConfirmed: s.delivered,
			UploadState: m.uploadStateLocked(id, s), Delivery: s.delivery, DeliveryAt: s.deliveryAt}
		if counts := m.admission.counts[id]; len(counts) > 0 {
			d.Admission = make(map[string]uint64, len(counts))
			for reason, n := range counts {
				d.Admission[reason] = n
			}
		}
		if !d.PublicationAvailable {
			d.PublicationNotice = PublicationUnavailable
		} else if len(cap.Upload) > 0 {
			d.PublicationNotice = m.sessionNoticeLocked()
		}
		if e := m.outcomes[id]; e != nil {
			d.LastSuccess, d.LastFailure = e[0], e[1]
		}
		if t, ok := m.tests[id]; ok {
			copy := t
			d.LastTest = &copy
		}
		out = append(out, d)
	}
	return out
}

// TestSlot reports when the request budget a service test uses next admits a
// request, and why it would wait until then (ReasonLocalSpacing or
// ReasonProviderBackoff). It records nothing.
func (m *Manager) TestSlot(id string) (time.Time, string) {
	now := m.opts.Now()
	m.mu.Lock()
	until, store := m.hostCooldown[testHosts[id]], m.history
	m.mu.Unlock()
	at, reason := now, ""
	if store != nil {
		if t, r, err := store.ReadAvailability(ReadBudget(id), now); err == nil && t.After(at) {
			at, reason = t, r
		}
	}
	if until.After(at) {
		at, reason = until, ReasonProviderBackoff
	}
	return at, reason
}

type testPlan struct {
	method, endpoint, contentType, bearer string
	body                                  []byte
	rateID, operation                     string
	// accept checks a 200 reply. A message prefixed "auth:" is an
	// authentication rejection, "ratelimit:" an API-level rate limit and
	// "malformed:" an unusable reply.
	accept func(status int, raw []byte) (ok bool, identity string, message string)
	// preset ends the test without a request (for example a rejected
	// token refresh).
	preset *ServiceTest
}

// TestService performs one owner-initiated connection test. localCommander
// is the verified journal commander name, used only for the local identity
// comparison and never sent.
func (m *Manager) TestService(ctx context.Context, id, localCommander string) ServiceTest {
	result := m.testService(ctx, id, localCommander)
	result.ID = id
	result.At = m.opts.Now().UTC().Format(time.RFC3339)
	if result.Status == TestLocalCooldown {
		// Nothing happened; the launcher queues the test. The previous result
		// stays visible.
		diaglog.Debug("diagnostics.test", "Service test waiting for a request slot", "provider", id, "retryAt", result.RetryAt)
		return result
	}
	m.mu.Lock()
	if m.tests == nil {
		m.tests = map[string]ServiceTest{}
	}
	m.tests[id] = result
	m.mu.Unlock()
	// Configuration states are the owner's choice; only failures warn.
	level := diaglog.Info
	switch result.Status {
	case TestAuthRejected, TestNetworkUnavailable, TestRateLimited, TestProviderError, TestBlockedPolicy:
		level = diaglog.Warn
	}
	attrs := []any{"provider", id, "status", result.Status}
	for _, kv := range [][2]string{{"reason", result.Reason}, {"operation", result.Operation}, {"identity", result.Identity}, {"retryAt", result.RetryAt}} {
		if kv[1] != "" {
			attrs = append(attrs, kv[0], kv[1])
		}
	}
	if result.HTTPCode != 0 {
		attrs = append(attrs, "httpStatus", result.HTTPCode)
	}
	if result.LatencyMS != 0 {
		attrs = append(attrs, "latency", time.Duration(result.LatencyMS)*time.Millisecond)
	}
	level("diagnostics.test", "Service test finished", attrs...)
	return result
}

// KeepTestResult stores a waiting outcome as the service's last test when
// the launcher stops following a wait that is too long.
func (m *Manager) KeepTestResult(t ServiceTest) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.states[t.ID] == nil {
		return
	}
	if m.tests == nil {
		m.tests = map[string]ServiceTest{}
	}
	m.tests[t.ID] = t
}

// waitResult reports a request slot that has not freed yet.
func (m *Manager) waitResult(name, budget string, at time.Time, reason string) ServiceTest {
	retry := at.UTC().Format(time.RFC3339)
	if reason == ReasonProviderBackoff {
		return ServiceTest{Status: TestRateLimited, Reason: reason, RetryAt: retry, Message: name + " asked ERIDION to wait until " + retry + " (a provider rate limit, not ERIDION's own spacing).", Action: "The test runs automatically when the wait ends."}
	}
	shared := ""
	if budget == "edsm" {
		shared = " EDSM's account, public reference and system information tests share one EDSM request per minute."
	}
	return ServiceTest{Status: TestLocalCooldown, Reason: reason, RetryAt: retry, Message: "Waiting for ERIDION's own request spacing until " + retry + "." + shared, Action: "No request was sent. The test runs automatically when the slot frees."}
}

func (m *Manager) testService(ctx context.Context, id, localCommander string) ServiceTest {
	m.mu.Lock()
	s := m.states[id]
	if s == nil {
		m.mu.Unlock()
		return ServiceTest{Status: TestNotConfigured, Message: "Unknown service."}
	}
	cap := m.cap(id)
	cfg, cred, closed, blocked, store := s.config, m.secrets[id], m.closed, m.blocked, m.history
	m.mu.Unlock()
	name := serviceNames[id]
	if closed {
		return ServiceTest{Status: TestBlockedPolicy, Message: "The service is shutting down."}
	}
	if cap.Gate != "" {
		return ServiceTest{Status: TestBlockedPolicy, Message: name + " is blocked by application policy: " + cap.Gate + ".", Action: "Uploads and reads stay off until the application is approved by the service."}
	}
	if len(cap.Read) == 0 {
		if !publicationAvailable() {
			return ServiceTest{Status: TestPublicationUnavailable, Message: name + " only receives uploads. " + PublicationUnavailable, Action: "Nothing to test while publication is switched off."}
		}
		// 13 December: an upload-only service has no non-mutating test
		// endpoint, and no gameplay data is manufactured to test it.
		// Its delivery is reported from real uploads.
		return ServiceTest{Status: TestUploadOnly, Message: name + " only receives uploads; it is not tested with a made-up event. Delivery is shown after real uploads during a shared game session.", Action: "Share a game session in the launcher; delivery appears after the first upload."}
	}
	if blocked {
		return ServiceTest{Status: TestBlockedPolicy, Message: "Choose a commander in the launcher before testing account services.", Action: "Select a commander under Journal & Commander."}
	}
	if cfg.Paused {
		return ServiceTest{Status: TestDisabled, Message: name + " is paused.", Action: "Enable Read for " + name + " in External Services."}
	}
	if !cfg.Read {
		return ServiceTest{Status: TestMissingConsent, Message: "Read access to " + name + " is not enabled.", Action: "Enable Read for " + name + " in External Services, then test again."}
	}
	plan, missing := m.testPlanFor(ctx, id, cred, localCommander)
	if missing != "" {
		return ServiceTest{Status: TestNotConfigured, Message: missing, Action: "Store the account details in External Services."}
	}
	if plan.preset != nil {
		return *plan.preset
	}
	// Check the slot without recording anything, so a refused test never
	// extends a cooldown; only then reserve it, immediately before sending.
	host := hostOf(plan.endpoint)
	if at, reason := m.TestSlot(id); at.After(m.opts.Now()) {
		return m.waitResult(name, plan.rateID, at, reason)
	}
	if store != nil {
		release, err := authorizeRead(store, plan.rateID, "diagnostic", m.opts.Now())
		if err != nil {
			if errors.Is(err, history.ErrProviderCooldown) {
				// Another lookup took the slot between the check and now.
				at, reason := m.TestSlot(id)
				return m.waitResult(name, plan.rateID, at, reason)
			}
			return ServiceTest{Status: TestBlockedPolicy, Message: "The local request budget could not be checked.", Action: "Review Data/History in Advanced."}
		}
		defer release()
	}
	requestCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	started := m.opts.Now()
	raw, status, err := m.request(withDispatch(withRequestTag(requestCtx, id, plan.operation, true), plan.rateID), plan.method, plan.endpoint, plan.contentType, plan.body, plan.bearer)
	latency := m.opts.Now().Sub(started).Milliseconds()
	result := func(t ServiceTest) ServiceTest {
		t.Operation, t.LatencyMS = plan.operation, latency
		if t.Status == TestSuccess {
			m.recordOutcome(id, plan.operation, TestSuccess, "Connection test succeeded")
		} else if t.HTTPCode == http.StatusOK || (t.HTTPCode == 0 && t.Reason == ReasonMalformed) {
			// Replies that arrived but were not accepted. Transport and
			// HTTP-status failures were recorded with the request.
			m.recordOutcome(id, plan.operation, t.Status, t.Message)
		}
		return t
	}
	var failure requestFailure
	switch {
	case errors.As(err, &failure):
		return result(ServiceTest{Status: TestNetworkUnavailable, Reason: failure.reason, Message: name + " could not be reached: " + failure.detail + ".", Action: transportAction(failure.reason)})
	case err != nil:
		return result(ServiceTest{Status: TestProviderError, Reason: ReasonMalformed, Message: name + " returned an unreadable reply.", Action: "Test again later; if it persists, the service may have changed."})
	case status == http.StatusTooManyRequests:
		m.mu.Lock()
		until := m.hostCooldown[host]
		m.mu.Unlock()
		return result(ServiceTest{Status: TestRateLimited, Reason: ReasonProviderHTTP429, HTTPCode: status, RetryAt: until.UTC().Format(time.RFC3339), Message: name + " answered HTTP 429 (too many requests); ERIDION waits until " + until.UTC().Format(time.RFC3339) + " before contacting it again.", Action: "Test again after that time."})
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return result(ServiceTest{Status: TestAuthRejected, HTTPCode: status, Message: name + " rejected the stored credentials.", Action: "Re-enter the API key or reconnect the account in External Services."})
	case status == http.StatusNotFound || status == http.StatusGone:
		return result(ServiceTest{Status: TestProviderError, Reason: ReasonEndpointRetired, HTTPCode: status, Message: fmt.Sprintf("%s no longer serves this endpoint (HTTP %d); the service may have retired or moved it.", name, status), Action: "No action on your side; a future ERIDION update must follow the service's current interface."})
	case status != http.StatusOK:
		if id == "frontier" && status >= 500 {
			// 13 December: a 5xx is Frontier's profile service failing, not
			// the sign-in (which was renewed or still valid). No
			// re-authorization is asked for; last-known data is kept.
			return result(ServiceTest{Status: TestProviderError, Reason: ReasonHTTPError, HTTPCode: status, Message: fmt.Sprintf("Frontier sign-in is valid; Frontier's profile service answered HTTP %d (a server error on Frontier's side).", status), Action: "No action on your side; ERIDION keeps the last known data and the journal works as usual. Test again later."})
		}
		return result(ServiceTest{Status: TestProviderError, Reason: ReasonHTTPError, HTTPCode: status, Message: fmt.Sprintf("%s answered with HTTP %d.", name, status), Action: "The service may be down; test again later."})
	}
	ok, identity, message := plan.accept(status, raw)
	if ok {
		return result(ServiceTest{Status: TestSuccess, HTTPCode: status, Identity: identity, Message: message})
	}
	switch {
	case strings.HasPrefix(message, "auth:"):
		return result(ServiceTest{Status: TestAuthRejected, HTTPCode: status, Identity: identity, Message: strings.TrimPrefix(message, "auth:"), Action: "Check the API key and the account name in External Services."})
	case strings.HasPrefix(message, "ratelimit:"):
		until := m.providerBackoff(host, plan.rateID, edsmAPIBackoff)
		retry := until.UTC().Format(time.RFC3339)
		return result(ServiceTest{Status: TestRateLimited, Reason: ReasonProviderAPI429, HTTPCode: status, RetryAt: retry, Message: strings.TrimPrefix(message, "ratelimit:") + " ERIDION waits until " + retry + " before contacting it again.", Action: "Test again after that time."})
	case strings.HasPrefix(message, "malformed:"):
		return result(ServiceTest{Status: TestProviderError, Reason: ReasonMalformed, HTTPCode: status, Message: strings.TrimPrefix(message, "malformed:"), Action: "Test again later; if it persists, the service may have changed its reply format."})
	}
	return result(ServiceTest{Status: TestProviderError, HTTPCode: status, Identity: identity, Message: message, Action: "Test again later."})
}

func transportAction(reason string) string {
	switch reason {
	case ReasonReplyTimeout:
		return "The service accepted the connection but did not answer; it may be overloaded or down. Test again later."
	case ReasonTLS:
		return "Check the system clock and any proxy or antivirus that inspects secure connections."
	case ReasonDNS:
		return "Check the internet connection and DNS settings."
	}
	return "Check the internet connection, firewall or proxy, then test again."
}

var serviceNames = map[string]string{"frontier": "Frontier", "edsm": "EDSM account", "edsm-reference": "EDSM public reference", "edastro": "EDAstro", "spansh": "Spansh", "elitebgs": "EliteBGS", "canonn": "Canonn", "raven": "Raven Colonial", "eddn": "EDDN", "inara": "Inara"}

func hostOf(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return u.Host
}

func identityMatch(remote, typed, local string) string {
	switch {
	case remote == "":
		return "unknown"
	case local != "" && strings.EqualFold(remote, local):
		return "matches the journal commander"
	case local != "":
		return "differs from the journal commander (" + local + ")"
	case typed != "" && strings.EqualFold(remote, typed):
		return "matches the stored account name"
	}
	return "reported as " + remote
}

func jsonOK(_ int, raw []byte) (bool, string, string) {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return false, "", "malformed:The reply was not valid JSON."
	}
	return true, "", "Connection works; a public read succeeded."
}

// edsmRateLimited reports EDSM's API-level rate limit reply (msgnum 429).
func edsmRateLimited(raw []byte) bool {
	n, _ := object(raw)["msgnum"].(json.Number)
	code, err := n.Int64()
	return err == nil && code == 429
}

func (m *Manager) testPlanFor(ctx context.Context, id string, cred Credential, localCommander string) (testPlan, string) {
	switch id {
	case "edsm":
		if cred.APIKey == "" || cred.Commander == "" {
			return testPlan{}, "No EDSM account name and API key are stored."
		}
		// A one-minute flight-log window with the typed account name.
		now := m.opts.Now().UTC()
		body := url.Values{"commanderName": {cred.Commander}, "apiKey": {cred.APIKey}, "startDateTime": {now.Add(-time.Minute).Format("2006-01-02 15:04:05")}, "endDateTime": {now.Format("2006-01-02 15:04:05")}}.Encode()
		return testPlan{method: "POST", endpoint: "https://www.edsm.net/api-logs-v1/get-logs", contentType: "application/x-www-form-urlencoded", body: []byte(body), rateID: "edsm", operation: "get-logs",
			accept: func(_ int, raw []byte) (bool, string, string) {
				v := object(raw)
				n, _ := v["msgnum"].(json.Number)
				code, err := n.Int64()
				identity := identityMatch(cred.Commander, cred.Commander, localCommander)
				switch {
				case err != nil:
					return false, "", "malformed:EDSM returned an unexpected reply."
				case code == 429:
					return false, "", "ratelimit:EDSM reported its API rate limit (message 429)."
				case code >= 100 && code < 200:
					return true, identity, "EDSM accepted the account name and API key."
				case code == 203:
					return false, "", "auth:EDSM did not recognise this account name and API key."
				}
				return false, "", fmt.Sprintf("EDSM answered with message %d.", code)
			}}, ""
	case "inara":
		if cred.APIKey == "" {
			return testPlan{}, "No Inara API key is stored."
		}
		// Without searchName Inara returns the key owner's own profile.
		header := map[string]any{"appName": m.inaraAppName(), "appVersion": version, "isBeingDeveloped": false, "APIkey": cred.APIKey}
		if cred.Commander != "" {
			header["commanderName"] = cred.Commander
		}
		body, _ := json.Marshal(map[string]any{"header": header, "events": []any{map[string]any{"eventName": "getCommanderProfile", "eventTimestamp": m.opts.Now().UTC().Format(time.RFC3339), "eventData": map[string]any{}}}})
		return testPlan{method: "POST", endpoint: "https://inara.cz/inapi/v1/", contentType: "application/json", body: body, rateID: "inara", operation: "getCommanderProfile",
			accept: func(_ int, raw []byte) (bool, string, string) {
				v := object(raw)
				h, _ := v["header"].(map[string]any)
				hs, _ := h["eventStatus"].(json.Number)
				headerStatus, _ := hs.Int64()
				if headerStatus == 400 {
					text, _ := h["eventStatusText"].(string)
					return false, "", "auth:Inara rejected the request (" + diaglog.RedactText(text) + ")."
				}
				events, _ := v["events"].([]any)
				if len(events) != 1 {
					return false, "", "Inara returned an unexpected reply."
				}
				e, _ := events[0].(map[string]any)
				es, _ := e["eventStatus"].(json.Number)
				status, _ := es.Int64()
				data, _ := e["eventData"].(map[string]any)
				remote, _ := data["commanderName"].(string)
				if status != 200 && status != 202 {
					text, _ := e["eventStatusText"].(string)
					return false, "", fmt.Sprintf("Inara answered with status %d (%s).", status, diaglog.RedactText(text))
				}
				return true, identityMatch(remote, cred.Commander, localCommander), "Inara accepted the key for application " + m.inaraAppName() + "."
			}}, ""
	case "frontier":
		if cred.AccessToken == "" || cred.RefreshToken == "" {
			return testPlan{}, "No Frontier account is connected."
		}
		m.mu.Lock()
		generation := m.states[id].generation
		m.mu.Unlock()
		renewed, err := m.frontierAccess(ctx, generation)
		if err != nil {
			return testPlan{preset: &ServiceTest{Status: TestAuthRejected, Message: "Frontier did not renew the sign-in.", Action: "Reconnect the Frontier account in External Services."}}, ""
		}
		bearer := renewed.AccessToken
		return testPlan{method: "GET", endpoint: "https://companion.orerve.net/profile", bearer: bearer, rateID: "frontier", operation: "profile",
			accept: func(_ int, raw []byte) (bool, string, string) {
				v := object(raw)
				c, _ := v["commander"].(map[string]any)
				remote, _ := c["name"].(string)
				if c == nil {
					return false, "", "Frontier returned an unexpected profile."
				}
				return true, identityMatch(remote, cred.Commander, localCommander), "Frontier account access works."
			}}, ""
	case "edsm-reference":
		return testPlan{method: "GET", endpoint: "https://www.edsm.net/api-system-v1/stations?systemName=Sol", rateID: "edsm", operation: "stations", accept: jsonOK}, ""
	case "spansh":
		return testPlan{method: "GET", endpoint: "https://spansh.co.uk/api/system/" + solID64, rateID: "spansh", operation: "system", accept: jsonOK}, ""
	case "elitebgs":
		// Bounded: only ticks updated in the last eight days (G4H follow-up).
		return testPlan{method: "GET", endpoint: eliteBGSTicksEndpoint(m.opts.Now()), rateID: "elitebgs", operation: "ticks", accept: func(_ int, raw []byte) (bool, string, string) {
			ticks, err := eliteBGSTicks(raw)
			if err != nil {
				return false, "", "malformed:Elite BGS returned a tick reply that does not match its V5 specification."
			}
			if len(ticks) == 0 {
				return true, "", "Elite BGS answered; no tick was recorded in the last eight days."
			}
			return true, "", fmt.Sprintf("Elite BGS answered with %d tick(s) from the last eight days; latest %s.", len(ticks), ticks[len(ticks)-1])
		}}, ""
	case "canonn":
		// Sol is a constant public name; no commander name is sent.
		endpoint, _ := communityEndpoint("canonn", "biology", "Sol", 1)
		return testPlan{method: "GET", endpoint: endpoint, rateID: "canonn", operation: "getSystemPoi", accept: func(_ int, raw []byte) (bool, string, string) {
			d := json.NewDecoder(strings.NewReader(string(raw)))
			d.UseNumber()
			var root any
			if d.Decode(&root) != nil {
				return false, "", "malformed:Canonn returned a reply that is not JSON."
			}
			total := 0
			for kind := range canonnCategories {
				entries, err := canonnEntries(root, kind, "Sol")
				if err != nil {
					return false, "", "malformed:Canonn returned an unexpected reply: " + err.Error() + "."
				}
				total += len(entries)
			}
			return true, "exact system name echoed", fmt.Sprintf("Canonn answered for Sol with %d codex report(s).", total)
		}}, ""
	case "raven":
		endpoint, _ := communityEndpoint("raven", "system", solID64, 1)
		return testPlan{method: "GET", endpoint: endpoint, rateID: "raven", operation: "system", accept: jsonOK}, ""
	case "edastro":
		return testPlan{method: "GET", endpoint: "https://edastro.com/gec/json/rare", rateID: "edastro", operation: "gec", accept: jsonOK}, ""
	}
	return testPlan{}, "No read test is defined for this service."
}
