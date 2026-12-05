package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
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
	TestAuthRejected           = "auth_rejected"
	TestNetworkUnavailable     = "network_unavailable"
	TestRateLimited            = "rate_limited"
	TestProviderError          = "provider_error"
	TestSuccess                = "success"
)

// solID64 is Sol's public system address, a constant test identifier.
const solID64 = "10477373803"

type ServiceTest struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Message   string `json:"message"`
	Action    string `json:"action,omitempty"`
	Identity  string `json:"identity,omitempty"`
	HTTPCode  int    `json:"httpStatus,omitempty"`
	LatencyMS int64  `json:"latencyMs,omitempty"`
	At        string `json:"at"`
}

type serviceOutcome struct {
	At      string `json:"at"`
	Message string `json:"message"`
}

type ServiceDiagnostics struct {
	ID                   string          `json:"id"`
	Read                 []string        `json:"read"`
	Upload               []string        `json:"upload"`
	Gate                 string          `json:"gate,omitempty"`
	ReadConsent          bool            `json:"readConsent"`
	UploadConsent        bool            `json:"uploadConsent"`
	Paused               bool            `json:"paused"`
	CredentialStored     bool            `json:"credentialStored"`
	PublicationAvailable bool            `json:"publicationAvailable"`
	PublicationNotice    string          `json:"publicationNotice,omitempty"`
	LastSuccess          *serviceOutcome `json:"lastSuccess,omitempty"`
	LastFailure          *serviceOutcome `json:"lastFailure,omitempty"`
	LastTest             *ServiceTest    `json:"lastTest,omitempty"`
}

// requestFailure keeps the original message while recording why a request
// never produced an HTTP status.
type requestFailure struct{ class, detail string }

func (r requestFailure) Error() string { return "Provider request failed" }

func classifyTransport(ctx context.Context, err error) requestFailure {
	var dns *net.DNSError
	var op *net.OpError
	switch {
	case errors.Is(err, context.Canceled) && ctx.Err() != nil:
		return requestFailure{"cancelled", "request cancelled"}
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded):
		return requestFailure{TestNetworkUnavailable, "timed out"}
	case errors.As(err, &dns):
		return requestFailure{TestNetworkUnavailable, "name lookup failed"}
	case errors.As(err, &op):
		return requestFailure{TestNetworkUnavailable, "connection failed (" + op.Op + ")"}
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue.Timeout() {
		return requestFailure{TestNetworkUnavailable, "timed out"}
	}
	return requestFailure{TestNetworkUnavailable, "transport error"}
}

// providerForHost names the provider whose diagnostics own a request host.
func providerForHost(host string) string {
	switch host {
	case "www.edsm.net":
		return "edsm"
	case "inara.cz":
		return "inara"
	case "spansh.co.uk":
		return "spansh"
	case "elitebgs.app":
		return "elitebgs"
	case "api.canonn.tech":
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

// recordRequestLocked keeps the newest success and failure per provider.
func (m *Manager) recordRequestLocked(provider string, ok bool, message string) {
	if m.outcomes == nil {
		m.outcomes = map[string]*[2]*serviceOutcome{}
	}
	entry := m.outcomes[provider]
	if entry == nil {
		entry = &[2]*serviceOutcome{}
		m.outcomes[provider] = entry
	}
	o := &serviceOutcome{At: m.opts.Now().UTC().Format(time.RFC3339), Message: message}
	if ok {
		entry[0] = o
	} else {
		entry[1] = o
	}
}

// logRequest records one provider request without credentials, bodies or
// query values.
func (m *Manager) logRequest(req *http.Request, status int, started time.Time, failure *requestFailure) {
	provider := providerForHost(req.URL.Host)
	latency := m.opts.Now().Sub(started)
	if failure != nil {
		m.mu.Lock()
		m.recordRequestLocked(provider, false, "No reply: "+failure.detail)
		m.mu.Unlock()
		diaglog.Warn("provider.request", "Provider request failed", "provider", provider, "method", req.Method, "endpoint", diaglog.Endpoint(req.URL.String()), "class", failure.class, "detail", failure.detail, "latency", latency)
		return
	}
	class := TestSuccess
	switch {
	case status == http.StatusTooManyRequests:
		class = TestRateLimited
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		class = TestAuthRejected
	case status >= 400 || status < 200:
		class = TestProviderError
	}
	m.mu.Lock()
	m.recordRequestLocked(provider, class == TestSuccess, fmt.Sprintf("HTTP %d", status))
	m.mu.Unlock()
	if class == TestSuccess {
		diaglog.Debug("provider.request", "Provider request completed", "provider", provider, "method", req.Method, "endpoint", diaglog.Endpoint(req.URL.String()), "status", status, "latency", latency)
	} else {
		diaglog.Warn("provider.request", "Provider request not accepted", "provider", provider, "method", req.Method, "endpoint", diaglog.Endpoint(req.URL.String()), "status", status, "class", class, "latency", latency)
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
		d := ServiceDiagnostics{ID: id, Read: append([]string{}, cap.Read...), Upload: append([]string{}, cap.Upload...), Gate: cap.Gate,
			ReadConsent: s.config.Read, UploadConsent: s.config.Upload, Paused: s.config.Paused,
			CredentialStored:     m.secrets[id].APIKey != "" || m.secrets[id].RefreshToken != "",
			PublicationAvailable: len(cap.Upload) == 0 || publicationAvailable()}
		if !d.PublicationAvailable {
			d.PublicationNotice = PublicationUnavailable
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

type testPlan struct {
	method, endpoint, contentType, bearer string
	body                                  []byte
	rateID                                string
	accept                                func(status int, raw []byte) (ok bool, identity string, message string)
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
	if result.HTTPCode != 0 {
		attrs = append(attrs, "httpStatus", result.HTTPCode)
	}
	if result.LatencyMS != 0 {
		attrs = append(attrs, "latency", time.Duration(result.LatencyMS)*time.Millisecond)
	}
	if result.Identity != "" {
		attrs = append(attrs, "identity", result.Identity)
	}
	level("diagnostics.test", "Service test finished", attrs...)
	return result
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
	until := time.Time{}
	m.mu.Unlock()
	name := serviceNames[id]
	if closed {
		return ServiceTest{Status: TestBlockedPolicy, Message: "The service is shutting down."}
	}
	if cap.Gate != "" {
		return ServiceTest{Status: TestBlockedPolicy, Message: name + " is blocked by application policy: " + cap.Gate + ".", Action: "No action is possible in this build."}
	}
	if len(cap.Read) == 0 {
		return ServiceTest{Status: TestPublicationUnavailable, Message: name + " only receives uploads. " + PublicationUnavailable, Action: "Nothing to test in this build; uploads stay off until the publication trust model is approved."}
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
	if store != nil {
		if err := store.AuthorizeRead(plan.rateID, "diagnostic", m.opts.Now()); err != nil {
			if errors.Is(err, history.ErrProviderCooldown) {
				return ServiceTest{Status: TestRateLimited, Message: name + " was contacted less than a minute ago or asked ERIDION to wait.", Action: "Wait a minute, then test again."}
			}
			return ServiceTest{Status: TestBlockedPolicy, Message: "The local request budget could not be checked.", Action: "Review Data/History in Advanced."}
		}
	}
	m.mu.Lock()
	until = m.hostCooldown[hostOf(plan.endpoint)]
	m.mu.Unlock()
	if m.opts.Now().Before(until) {
		return ServiceTest{Status: TestRateLimited, Message: name + " asked ERIDION to wait until " + until.UTC().Format(time.RFC3339) + ".", Action: "Wait until then and test again."}
	}
	requestCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	started := m.opts.Now()
	raw, status, err := m.request(requestCtx, plan.method, plan.endpoint, plan.contentType, plan.body, plan.bearer)
	latency := m.opts.Now().Sub(started).Milliseconds()
	var failure requestFailure
	switch {
	case errors.As(err, &failure):
		return ServiceTest{Status: TestNetworkUnavailable, LatencyMS: latency, Message: name + " could not be reached: " + failure.detail + ".", Action: "Check the internet connection, firewall or proxy, then test again."}
	case err != nil:
		return ServiceTest{Status: TestProviderError, LatencyMS: latency, Message: name + " returned an unreadable reply.", Action: "Test again later; if it persists, the service may have changed."}
	case status == http.StatusTooManyRequests:
		return ServiceTest{Status: TestRateLimited, HTTPCode: status, LatencyMS: latency, Message: name + " is rate limiting requests.", Action: "Wait a few minutes before testing again."}
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return ServiceTest{Status: TestAuthRejected, HTTPCode: status, LatencyMS: latency, Message: name + " rejected the stored credentials.", Action: "Re-enter the API key or reconnect the account in External Services."}
	case status != http.StatusOK:
		return ServiceTest{Status: TestProviderError, HTTPCode: status, LatencyMS: latency, Message: fmt.Sprintf("%s answered with HTTP %d.", name, status), Action: "The service may be down; test again later."}
	}
	ok, identity, message := plan.accept(status, raw)
	if !ok {
		st := TestProviderError
		if strings.HasPrefix(message, "auth:") {
			st, message = TestAuthRejected, strings.TrimPrefix(message, "auth:")
		}
		action := "Test again later."
		if st == TestAuthRejected {
			action = "Check the API key and the account name in External Services."
		}
		return ServiceTest{Status: st, HTTPCode: status, LatencyMS: latency, Identity: identity, Message: message, Action: action}
	}
	m.mu.Lock()
	m.recordRequestLocked(id, true, "Connection test succeeded")
	m.mu.Unlock()
	return ServiceTest{Status: TestSuccess, HTTPCode: status, LatencyMS: latency, Identity: identity, Message: message}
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
		return false, "", "The reply was not valid JSON."
	}
	return true, "", "Connection works; a public read succeeded."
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
		return testPlan{method: "POST", endpoint: "https://www.edsm.net/api-logs-v1/get-logs", contentType: "application/x-www-form-urlencoded", body: []byte(body), rateID: "edsm",
			accept: func(_ int, raw []byte) (bool, string, string) {
				v := object(raw)
				n, _ := v["msgnum"].(json.Number)
				code, err := n.Int64()
				identity := identityMatch(cred.Commander, cred.Commander, localCommander)
				switch {
				case err != nil:
					return false, "", "EDSM returned an unexpected reply."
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
		header := map[string]any{"appName": m.inaraAppName(), "appVersion": version, "isBeingDeveloped": true, "APIkey": cred.APIKey}
		if cred.Commander != "" {
			header["commanderName"] = cred.Commander
		}
		body, _ := json.Marshal(map[string]any{"header": header, "events": []any{map[string]any{"eventName": "getCommanderProfile", "eventTimestamp": m.opts.Now().UTC().Format(time.RFC3339), "eventData": map[string]any{}}}})
		return testPlan{method: "POST", endpoint: "https://inara.cz/inapi/v1/", contentType: "application/json", body: body, rateID: "inara",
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
		bearer := cred.AccessToken
		if m.opts.Now().After(cred.ExpiresAt.Add(-30 * time.Second)) {
			form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {cred.RefreshToken}, "client_id": {m.clientID()}}
			raw, status, err := m.request(ctx, "POST", "https://auth.frontierstore.net/token", "application/x-www-form-urlencoded", []byte(form.Encode()), "")
			m.mu.Lock()
			generation := m.states[id].generation
			m.mu.Unlock()
			if err != nil || status != 200 || m.storeTokens(raw, generation, cred.RefreshToken) != nil {
				return testPlan{preset: &ServiceTest{Status: TestAuthRejected, Message: "Frontier did not renew the sign-in.", Action: "Reconnect the Frontier account in External Services."}}, ""
			}
			m.mu.Lock()
			bearer = m.secrets[id].AccessToken
			m.mu.Unlock()
		}
		return testPlan{method: "GET", endpoint: "https://companion.orerve.net/profile", bearer: bearer, rateID: "frontier",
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
		return testPlan{method: "GET", endpoint: "https://www.edsm.net/api-system-v1/stations?systemName=Sol", rateID: "edsm", accept: jsonOK}, ""
	case "spansh":
		return testPlan{method: "GET", endpoint: "https://spansh.co.uk/api/system/" + solID64, rateID: "spansh", accept: jsonOK}, ""
	case "elitebgs":
		return testPlan{method: "GET", endpoint: "https://elitebgs.app/api/ebgs/v5/ticks", rateID: "elitebgs", accept: jsonOK}, ""
	case "canonn":
		endpoint, _ := communityEndpoint("canonn", "biology", solID64, 1)
		return testPlan{method: "GET", endpoint: endpoint, rateID: "canonn", accept: jsonOK}, ""
	case "raven":
		endpoint, _ := communityEndpoint("raven", "system", solID64, 1)
		return testPlan{method: "GET", endpoint: endpoint, rateID: "raven", accept: jsonOK}, ""
	case "edastro":
		return testPlan{method: "GET", endpoint: "https://edastro.com/gec/json/rare", rateID: "edastro", accept: jsonOK}, ""
	}
	return testPlan{}, "No read test is defined for this service."
}
