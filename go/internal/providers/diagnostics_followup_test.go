package providers

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/history"
)

// followupRig is a manager with a durable request budget, a fake clock and a
// scripted transport. No test reaches the network.
type followupRig struct {
	m       *Manager
	db      *history.Store
	mu      sync.Mutex
	now     time.Time
	sent    []string
	replies map[string]func(*http.Request) (*http.Response, error)
}

func newFollowupRig(t *testing.T) *followupRig {
	t.Helper()
	db, err := history.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	r := &followupRig{db: db, now: time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC), replies: map[string]func(*http.Request) (*http.Response, error){}}
	r.m = New(context.Background(), t.TempDir(), Options{Manual: true, Vault: &testVault{}, FrontierClientID: "fixture-client",
		Now: func() time.Time { r.mu.Lock(); defer r.mu.Unlock(); return r.now },
		Client: &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			r.mu.Lock()
			r.sent = append(r.sent, req.URL.Host+req.URL.Path)
			reply := r.replies[req.URL.Host+req.URL.Path]
			r.mu.Unlock()
			if reply == nil {
				t.Fatalf("unexpected request %s", req.URL)
			}
			return reply(req)
		})}})
	if err := r.m.AttachHistory(db, history.ProviderSeed{FID: "FIXTURE-A", Name: "Fixture CMDR"}); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *followupRig) advance(d time.Duration) { r.mu.Lock(); r.now = r.now.Add(d); r.mu.Unlock() }
func (r *followupRig) clock() time.Time        { r.mu.Lock(); defer r.mu.Unlock(); return r.now }
func (r *followupRig) requests() int           { r.mu.Lock(); defer r.mu.Unlock(); return len(r.sent) }
func (r *followupRig) reply(path string, status int, body string, header ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.replies[path] = func(*http.Request) (*http.Response, error) {
		h := http.Header{}
		for i := 0; i+1 < len(header); i += 2 {
			h.Set(header[i], header[i+1])
		}
		return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
}
func (r *followupRig) fail(path string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.replies[path] = func(*http.Request) (*http.Response, error) { return nil, err }
}
func (r *followupRig) diagnostics(id string) ServiceDiagnostics {
	for _, d := range r.m.Diagnostics() {
		if d.ID == id {
			return d
		}
	}
	return ServiceDiagnostics{}
}

const (
	edsmLogs     = "www.edsm.net/api-logs-v1/get-logs"
	edsmStations = "www.edsm.net/api-system-v1/stations"
)

// The physical report: community EDSM lookup, then the EDSM account test,
// then EDSM public reference, then the account test again.
func TestEDSMTestsShareTheBudgetWithoutFailingEachOther(t *testing.T) {
	r := newFollowupRig(t)
	account("edsm")(r.m)
	readOn("edsm-reference")(r.m)
	r.reply(edsmLogs, 200, `{"msgnum":100,"logs":[]}`)
	r.reply(edsmStations, 200, `{"id64":10477373803,"stations":[]}`)
	// The community system information test spends the shared EDSM slot.
	if err := r.db.AuthorizeRead("edsm", "api-v1/system", r.clock()); err != nil {
		t.Fatal(err)
	}
	before, _, _ := r.db.ReadAvailability("edsm", r.clock())

	got := r.m.TestService(context.Background(), "edsm", "Fixture CMDR")
	if got.Status != TestLocalCooldown || got.Reason != ReasonLocalSpacing || got.RetryAt != "2026-12-05T12:01:00Z" || r.requests() != 0 {
		t.Fatalf("account test while the shared slot is busy: %+v (requests %d)", got, r.requests())
	}
	if !strings.Contains(got.Message, "ERIDION's own request spacing") || strings.Contains(got.Message, "asked ERIDION") {
		t.Fatalf("local spacing must not read as a provider limit: %q", got.Message)
	}
	if d := r.diagnostics("edsm"); d.LastTest != nil || d.LastFailure != nil {
		t.Fatalf("a queued test is not a failure: %+v", d)
	}
	if after, _, _ := r.db.ReadAvailability("edsm", r.clock()); !after.Equal(before) {
		t.Fatalf("a refused test extended the cooldown: %v -> %v", before, after)
	}

	// When the slot frees, the public reference test runs and is attributed
	// to the public reference service only.
	r.advance(61 * time.Second)
	if got := r.m.TestService(context.Background(), "edsm-reference", ""); got.Status != TestSuccess || got.Operation != "stations" {
		t.Fatalf("public reference test: %+v", got)
	}
	if d := r.diagnostics("edsm"); d.LastSuccess != nil {
		t.Fatalf("public reference success attributed to the EDSM account: %+v", d.LastSuccess)
	}
	if d := r.diagnostics("edsm-reference"); d.LastSuccess == nil || d.LastSuccess.Operation != "stations" {
		t.Fatalf("public reference success missing: %+v", d.LastSuccess)
	}
	// The account test waits for the next slot, then succeeds with an
	// authenticated request.
	if got := r.m.TestService(context.Background(), "edsm", "Fixture CMDR"); got.Status != TestLocalCooldown {
		t.Fatalf("account test must wait for the next slot: %+v", got)
	}
	r.advance(61 * time.Second)
	got = r.m.TestService(context.Background(), "edsm", "Fixture CMDR")
	if got.Status != TestSuccess || got.Operation != "get-logs" || got.Identity != "matches the journal commander" {
		t.Fatalf("account test after the wait: %+v", got)
	}
	if d := r.diagnostics("edsm"); d.LastSuccess == nil || d.LastSuccess.Operation != "get-logs" {
		t.Fatalf("account success not attributed: %+v", d.LastSuccess)
	}
	if r.requests() != 2 {
		t.Fatalf("requests %v", r.sent)
	}
}

// An HTTP 200 whose JSON rejects the key is not an account success.
func TestEDSMAccountSuccessRequiresAnAcceptedAccount(t *testing.T) {
	r := newFollowupRig(t)
	account("edsm")(r.m)
	r.reply(edsmLogs, 200, `{"msgnum":203,"msg":"Commander name/API Key not found"}`)
	if got := r.m.TestService(context.Background(), "edsm", "Fixture CMDR"); got.Status != TestAuthRejected {
		t.Fatalf("rejected key: %+v", got)
	}
	d := r.diagnostics("edsm")
	if d.LastSuccess != nil || d.LastFailure == nil || d.LastFailure.Operation != "get-logs" {
		t.Fatalf("HTTP 200 with a rejected key counted as success: %+v / %+v", d.LastSuccess, d.LastFailure)
	}
	// The interactive account read follows the same rule.
	r.advance(2 * time.Minute)
	if _, err := r.m.Read(context.Background(), "edsm", "flightlog", ""); err == nil || r.requests() != 2 {
		t.Fatalf("rejected account read: %v (requests %v)", err, r.sent)
	}
	if d := r.diagnostics("edsm"); d.LastSuccess != nil {
		t.Fatalf("rejected account read counted as success: %+v", d.LastSuccess)
	}
}

// EDSM's documented JSON message 429 is a provider rate limit: ERIDION backs
// off and the next test reports the provider's wait without a request.
func TestEDSMMessage429IsAProviderRateLimit(t *testing.T) {
	r := newFollowupRig(t)
	account("edsm")(r.m)
	r.reply(edsmLogs, 200, `{"msgnum":429,"msg":"Too many requests"}`)
	got := r.m.TestService(context.Background(), "edsm", "Fixture CMDR")
	if got.Status != TestRateLimited || got.Reason != ReasonProviderAPI429 || got.RetryAt != "2026-12-05T12:10:00Z" {
		t.Fatalf("msgnum 429: %+v", got)
	}
	r.advance(2 * time.Minute)
	if at, reason := r.m.TestSlot("edsm-reference"); reason != ReasonProviderBackoff || !at.Equal(time.Date(2026, 12, 5, 12, 10, 0, 0, time.UTC)) {
		t.Fatalf("EDSM backoff not shared with the public reference: %v %s", at, reason)
	}
	got = r.m.TestService(context.Background(), "edsm", "Fixture CMDR")
	if got.Status != TestRateLimited || got.Reason != ReasonProviderBackoff || r.requests() != 1 || !strings.Contains(got.Message, "not ERIDION's own spacing") {
		t.Fatalf("second test during the provider wait: %+v (requests %d)", got, r.requests())
	}
	// The durable budget keeps the provider's wait across a restart.
	if at, reason, _ := r.db.ReadAvailability("edsm", r.clock()); reason != history.WaitProviderBackoff || !at.Equal(time.Date(2026, 12, 5, 12, 10, 0, 0, time.UTC)) {
		t.Fatalf("durable backoff: %v %s", at, reason)
	}
}

func TestHTTP429IsReportedAsTheProvidersLimit(t *testing.T) {
	r := newFollowupRig(t)
	readOn("spansh")(r.m)
	r.reply("spansh.co.uk/api/system/10477373803", 429, `{}`, "Retry-After", "300")
	got := r.m.TestService(context.Background(), "spansh", "")
	if got.Status != TestRateLimited || got.Reason != ReasonProviderHTTP429 || got.HTTPCode != 429 || got.RetryAt != "2026-12-05T12:05:00Z" {
		t.Fatalf("HTTP 429: %+v", got)
	}
	if !strings.Contains(got.Message, "answered HTTP 429") {
		t.Fatalf("message: %q", got.Message)
	}
}

func TestTransportFailuresAreDistinguished(t *testing.T) {
	ctx := context.Background()
	expired, cancel := context.WithDeadline(ctx, time.Now().Add(-time.Second))
	defer cancel()
	for _, c := range []struct {
		name      string
		ctx       context.Context
		err       error
		connected bool
		want      string
	}{
		{"dns", ctx, &url.Error{Op: "Get", Err: &net.DNSError{Err: "no such host", Name: "elitebgs.app"}}, false, ReasonDNS},
		{"tls", ctx, &url.Error{Op: "Get", Err: x509.UnknownAuthorityError{}}, true, ReasonTLS},
		{"connect", ctx, &url.Error{Op: "Get", Err: &net.OpError{Op: "dial", Err: errors.New("connection refused")}}, false, ReasonConnect},
		{"connect timeout", expired, &url.Error{Op: "Get", Err: context.DeadlineExceeded}, false, ReasonConnectTimeout},
		{"reply timeout", expired, &url.Error{Op: "Get", Err: context.DeadlineExceeded}, true, ReasonReplyTimeout},
	} {
		if got := classifyTransport(c.ctx, c.err, c.connected); got.reason != c.want || got.class != TestNetworkUnavailable {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

// EliteBGS: the diagnostic asks for a bounded tick window and validates the
// reply; retirement, HTTP errors and malformed replies are told apart.
func TestEliteBGSDiagnosticIsBoundedAndValidated(t *testing.T) {
	const ticks = "elitebgs.app/api/ebgs/v5/ticks"
	for _, c := range []struct {
		name, body string
		status     int
		want       string
		reason     string
	}{
		{"tick records", `[{"_id":"a","time":"2026-12-04T13:12:00.000Z","updated_at":"2026-12-04T13:20:00.000Z","__v":0}]`, 200, TestSuccess, ""},
		{"specification shape", `[{"_id":"a","last_tick":"2026-12-04T13:12:00.000Z","updated_at":"2026-12-04T13:20:00.000Z","history":[{"time":"2026-12-03T13:00:00.000Z"},{"time":"2026-12-04T13:12:00.000Z"}]}]`, 200, TestSuccess, ""},
		{"no tick in the window", `[]`, 200, TestSuccess, ""},
		{"malformed record", `[{"name":"Sol"}]`, 200, TestProviderError, ReasonMalformed},
		{"malformed time", `[{"time":"yesterday"}]`, 200, TestProviderError, ReasonMalformed},
		{"not JSON", `<html>`, 200, TestProviderError, ReasonMalformed},
		{"retired", `{}`, 410, TestProviderError, ReasonEndpointRetired},
		{"server error", `{}`, 502, TestProviderError, ReasonHTTPError},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newFollowupRig(t)
			readOn("elitebgs")(r.m)
			var query url.Values
			r.mu.Lock()
			r.replies[ticks] = func(req *http.Request) (*http.Response, error) {
				query = req.URL.Query()
				return &http.Response{StatusCode: c.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(c.body))}, nil
			}
			r.mu.Unlock()
			got := r.m.TestService(context.Background(), "elitebgs", "")
			if got.Status != c.want || got.Reason != c.reason {
				t.Fatalf("%+v", got)
			}
			if query.Get("timeMax") != "1796472000000" || query.Get("timeMin") != "1795780800000" {
				t.Fatalf("unbounded tick request: %v", query)
			}
		})
	}
	r := newFollowupRig(t)
	readOn("elitebgs")(r.m)
	r.fail(ticks, &url.Error{Op: "Get", Err: &net.DNSError{Err: "no such host", Name: "elitebgs.app"}})
	if got := r.m.TestService(context.Background(), "elitebgs", ""); got.Status != TestNetworkUnavailable || got.Reason != ReasonDNS {
		t.Fatalf("DNS failure: %+v", got)
	}
}

// Canonn: the retired api.canonn.tech host is never contacted; the current
// per-system endpoint is read with a constant name and validated.
func TestCanonnUsesTheCurrentEndpoint(t *testing.T) {
	r := newFollowupRig(t)
	readOn("canonn")(r.m)
	var query url.Values
	r.mu.Lock()
	r.replies[canonnHost+canonnPOIPath] = func(req *http.Request) (*http.Response, error) {
		query = req.URL.Query()
		body := `{"system":"Sol","cmdrName":null,"odyssey":"Y","codex":[{"body":null,"english_name":"Water Ice Fumarole","entryid":1400158,"hud_category":"Geology","index_id":null,"latitude":"-40.2","longitude":"136.2","scanned":"false"},{"body":"Europa","english_name":"Thargoid Barnacle","entryid":2100101,"hud_category":"Thargoid","index_id":1,"latitude":null,"longitude":null,"scanned":"false"}],"SAAsignals":[{"body":"Europa","count":1,"english_name":"Thargoid","hud_category":"Thargoid"}]}`
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
	r.mu.Unlock()
	got := r.m.TestService(context.Background(), "canonn", "")
	if got.Status != TestSuccess || got.Operation != "getSystemPoi" || got.Identity != "exact system name echoed" {
		t.Fatalf("Canonn test: %+v", got)
	}
	if query.Get("system") != "Sol" || query.Get("odyssey") != "Y" || query.Has("cmdr") {
		t.Fatalf("Canonn query: %v", query)
	}
	// The interactive read filters by category and keeps the one-hour cache.
	r.advance(2 * time.Minute)
	snap, err := r.m.Read(context.Background(), "canonn", "thargoid", "Sol")
	if err != nil {
		t.Fatal(err)
	}
	joined := ""
	for _, f := range snap.Facts {
		joined += f.Name + "=" + f.Value + ";"
	}
	if !strings.Contains(joined, "Europa / Thargoid Barnacle=reported") || !strings.Contains(joined, "Europa / Thargoid=1 signals") || strings.Contains(joined, "Fumarole") {
		t.Fatalf("Canonn facts: %s", joined)
	}
	if expires, _ := time.Parse(time.RFC3339, snap.ExpiresAt); !expires.Equal(r.clock().Add(time.Hour)) {
		t.Fatalf("cache lifetime: %s", snap.ExpiresAt)
	}
	if _, err := r.m.Read(context.Background(), "canonn", "generation", "Sol"); err == nil {
		t.Fatal("generation ships have no supported source")
	}
	for _, sent := range r.sent {
		if strings.Contains(sent, "api.canonn.tech") {
			t.Fatal("retired host contacted")
		}
	}
	d := r.diagnostics("canonn")
	if d.Unavailable["generation"] == "" || len(d.Read) != 3 {
		t.Fatalf("capabilities: %+v", d)
	}
}

// An unreadable (oversize) reply is a recorded failure, never a success.
func TestUnreadableDiagnosticReplyIsARecordedFailure(t *testing.T) {
	r := newFollowupRig(t)
	readOn("spansh")(r.m)
	r.reply("spansh.co.uk/api/system/10477373803", 200, strings.Repeat(" ", (2<<20)+2))
	got := r.m.TestService(context.Background(), "spansh", "")
	d := r.diagnostics("spansh")
	if got.Status != TestProviderError || got.Reason != ReasonMalformed || d.LastSuccess != nil || d.LastFailure == nil || d.LastFailure.Operation != "system" {
		t.Fatalf("oversize reply: %+v / %+v / %+v", got, d.LastSuccess, d.LastFailure)
	}
}
