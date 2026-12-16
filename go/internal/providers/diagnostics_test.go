package providers

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Service tests classify each outcome from a real request on a mocked
// transport; no test reaches the network.
func TestServiceTestClassification(t *testing.T) {
	type answer struct {
		status int
		body   string
		err    error
	}
	for _, tc := range []struct {
		name, id, want, identity string
		setup                    func(m *Manager)
		reply                    *answer
		opts                     func(*Options)
	}{
		{name: "missing consent", id: "edsm-reference", want: TestMissingConsent},
		{name: "disabled", id: "spansh", want: TestDisabled, setup: func(m *Manager) { _ = m.Configure("spansh", Config{Paused: true}) }},
		{name: "not configured", id: "inara", want: TestNotConfigured, setup: func(m *Manager) { _ = m.Configure("inara", Config{Read: true}) }},
		{name: "blocked by policy", id: "inara", want: TestBlockedPolicy, opts: func(o *Options) { o.InaraAppName = "Unregistered" }},
		// 13 December: publication is enabled, so an upload-only service is
		// reported as upload only (previously publication_unavailable).
		{name: "upload only", id: "eddn", want: TestUploadOnly},
		{name: "network unavailable", id: "spansh", want: TestNetworkUnavailable, setup: readOn("spansh"), reply: &answer{err: &net.OpError{Op: "dial", Err: errors.New("refused")}}},
		{name: "rate limited", id: "elitebgs", want: TestRateLimited, setup: readOn("elitebgs"), reply: &answer{status: 429}},
		{name: "provider error", id: "canonn", want: TestProviderError, setup: readOn("canonn"), reply: &answer{status: 503}},
		{name: "auth rejected (EDSM)", id: "edsm", want: TestAuthRejected, setup: account("edsm"), reply: &answer{status: 200, body: `{"msgnum":203,"msg":"Commander name/API Key not found"}`}},
		{name: "auth rejected (Inara)", id: "inara", want: TestAuthRejected, setup: account("inara"), reply: &answer{status: 200, body: `{"header":{"eventStatus":400,"eventStatusText":"Invalid API key"}}`}},
		{name: "auth rejected (HTTP 401)", id: "spansh", want: TestAuthRejected, setup: readOn("spansh"), reply: &answer{status: 401}},
		{name: "successful read (Inara)", id: "inara", want: TestSuccess, identity: "matches the journal commander", setup: account("inara"),
			reply: &answer{status: 200, body: `{"header":{"eventStatus":200},"events":[{"eventStatus":200,"eventData":{"commanderName":"Fixture CMDR"}}]}`}},
		{name: "successful read (EDSM)", id: "edsm", want: TestSuccess, identity: "matches the journal commander", setup: account("edsm"), reply: &answer{status: 200, body: `{"msgnum":100,"logs":[]}`}},
		{name: "successful public read", id: "edsm-reference", want: TestSuccess, setup: readOn("edsm-reference"), reply: &answer{status: 200, body: `{"id64":10477373803,"stations":[]}`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			var sent string
			now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
			opts := Options{Manual: true, Vault: &testVault{}, Now: func() time.Time { return now }, FrontierClientID: "fixture-client",
				Client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
					calls++
					if r.Body != nil {
						b, _ := io.ReadAll(r.Body)
						sent = r.URL.String() + " " + string(b)
					}
					if tc.reply == nil {
						t.Fatalf("%s made a request", tc.name)
					}
					if tc.reply.err != nil {
						return nil, tc.reply.err
					}
					return reply(tc.reply.body, tc.reply.status), nil
				})}}
			if tc.opts != nil {
				tc.opts(&opts)
			}
			m := New(context.Background(), t.TempDir(), opts)
			t.Cleanup(m.Close)
			session(t, m) // journal commander "Fixture CMDR"
			if tc.setup != nil {
				tc.setup(m)
			}
			got := m.TestService(context.Background(), tc.id, "Fixture CMDR")
			if got.Status != tc.want || got.Message == "" || (got.Status != TestSuccess && got.Action == "") {
				t.Fatalf("%s: %+v, want %s", tc.name, got, tc.want)
			}
			if tc.identity != "" && got.Identity != tc.identity {
				t.Fatalf("identity %q, want %q", got.Identity, tc.identity)
			}
			if tc.reply == nil && calls != 0 {
				t.Fatalf("pre-check made %d requests", calls)
			}
			if tc.id == "inara" && calls > 0 && (strings.Contains(sent, "searchName") || strings.Contains(sent, "Journal")) {
				t.Fatalf("Inara test sent journal-derived data: %s", sent)
			}
			for _, d := range m.Diagnostics() {
				if d.ID == tc.id && (d.LastTest == nil || d.LastTest.Status != tc.want) {
					t.Fatalf("last test not recorded: %+v", d)
				}
			}
		})
	}
}

func readOn(id string) func(*Manager) {
	return func(m *Manager) { _ = m.Configure(id, Config{Read: true}) }
}

func account(id string) func(*Manager) {
	return func(m *Manager) {
		_ = m.SetCredential(id, Credential{APIKey: "synthetic-key", Commander: "Fixture CMDR"})
		_ = m.Configure(id, Config{Read: true})
	}
}

// Diagnostics report the publication boundary for every upload provider and
// record request outcomes without a network test.
func TestDiagnosticsReportPublicationAndOutcomes(t *testing.T) {
	withoutPublication(t)
	m, _ := testManager(t, func(*http.Request) (*http.Response, error) { return reply(`{}`, 500), nil })
	if err := m.Configure("spansh", Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	m.TestService(context.Background(), "spansh", "")
	for _, d := range m.Diagnostics() {
		switch d.ID {
		case "eddn", "inara", "edsm":
			if d.PublicationAvailable || d.PublicationNotice != PublicationUnavailable {
				t.Fatalf("%s publication not reported unavailable: %+v", d.ID, d)
			}
		case "spansh":
			if d.LastFailure == nil || !strings.Contains(d.LastFailure.Message, "500") || d.LastTest == nil || d.LastTest.Status != TestProviderError {
				t.Fatalf("spansh outcome: %+v", d)
			}
		}
	}
}
