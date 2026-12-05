package community

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/history"
)

func reply(status int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// G4H route reliability: a temporary failure is offline or failed, never a
// blanket "unavailable", and is retried automatically with bounded backoff.
func TestLookupFailuresRetryWithBoundedBackoff(t *testing.T) {
	ctx := context.WithValue(context.Background(), astronomyOnlyKey{}, astronomyQuery{})
	clock := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	calls := 0
	mode := "offline"
	m := NewWithClock(t.TempDir(), &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		calls++
		switch mode {
		case "offline":
			return nil, &net.OpError{Op: "dial", Err: errors.New("network unreachable")}
		case "failed":
			return reply(503, "")
		}
		return reply(200, `{"name":"Fixture Alpha","id64":1,"bodyCount":1,"bodies":[{"bodyId":0,"name":"Fixture Alpha A","type":"Star"}]}`)
	})}, func() time.Time { return clock })
	if err := m.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	m.Refresh(ctx, "Fixture Alpha", "1")
	if s := m.AstronomyStatus("Fixture Alpha", "1"); s != "offline" {
		t.Fatalf("network failure status %q", s)
	}
	// 30 s backoff, then retry; the next delay doubles.
	clock = clock.Add(29 * time.Second)
	if s := m.AstronomyStatus("Fixture Alpha", "1"); s != "offline" {
		t.Fatalf("retried before backoff: %q", s)
	}
	clock = clock.Add(32 * time.Second) // also past the 1-minute lookup cooldown
	if s := m.AstronomyStatus("Fixture Alpha", "1"); s != "not_cached" {
		t.Fatalf("not eligible for retry after backoff: %q", s)
	}
	mode = "failed"
	m.Refresh(ctx, "Fixture Alpha", "1")
	if s := m.AstronomyStatus("Fixture Alpha", "1"); s != "failed" {
		t.Fatalf("provider failure status %q", s)
	}
	clock = clock.Add(59 * time.Second)
	if s := m.AstronomyStatus("Fixture Alpha", "1"); s != "failed" {
		t.Fatalf("second backoff shorter than a minute: %q", s)
	}
	clock = clock.Add(2 * time.Second)
	mode = "ok"
	m.Refresh(ctx, "Fixture Alpha", "1")
	if s := m.AstronomyStatus("Fixture Alpha", "1"); s != "cached" || calls != 3 {
		t.Fatalf("recovered status %q after %d calls", s, calls)
	}
	// Backoff never exceeds 15 minutes.
	for i := 0; i < 12; i++ {
		m.mu.Lock()
		d := m.backoffLocked("x")
		m.mu.Unlock()
		if d > 15*time.Minute {
			t.Fatalf("backoff %s", d)
		}
	}
}

// A conclusive "no record" is evidence that survives restarts for its
// freshness period, is never overwritten by a later record, and records
// which providers were checked.
func TestDiscoveryEvidencePersistsAndIsNeverUpgraded(t *testing.T) {
	ctx := context.WithValue(context.Background(), astronomyOnlyKey{}, astronomyQuery{})
	clock := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	profile := t.TempDir()
	store, err := history.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	calls := 0
	recorded := false
	client := &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		calls++
		if !recorded {
			return reply(404, "")
		}
		return reply(200, `{"name":"Fixture Beta","id64":2,"bodyCount":1,"bodies":[{"bodyId":3,"name":"Fixture Beta 1","type":"Planet"}]}`)
	})}
	newManager := func() *Manager {
		m := NewWithClock(profile, client, func() time.Time { return clock })
		if err := m.AttachHistory(store); err != nil {
			t.Fatal(err)
		}
		if err := m.SetEnabled(true); err != nil {
			t.Fatal(err)
		}
		m.SetPreferredAstronomy(func(context.Context, string) ([]byte, error) { return nil, history.ErrAstronomyNotRecorded })
		return m
	}
	m := newManager()
	m.Refresh(ctx, "Fixture Beta", "2")
	e, ok := m.DiscoveryEvidence(context.Background(), "Fixture Beta", "2")
	if !ok || e.Status != "not_recorded" || e.Checked["edsm"] != "no_record" || e.Checked["spansh"] != "no_record" {
		t.Fatalf("evidence %+v", e)
	}
	m.Close()
	// Restart: no repeated request within the freshness period.
	m = newManager()
	defer m.Close()
	if s := m.AstronomyStatus("Fixture Beta", "2"); s != "not_recorded" || calls != 1 {
		t.Fatalf("after restart status %q, %d requests", s, calls)
	}
	// After 24 hours the system may be checked again; a new record (for
	// example from the commander's own upload) does not replace the first
	// answer.
	clock = clock.Add(25 * time.Hour)
	if s := m.AstronomyStatus("Fixture Beta", "2"); s != "not_cached" {
		t.Fatalf("freshness not honoured: %q", s)
	}
	recorded = true
	m.Refresh(ctx, "Fixture Beta", "2")
	if e, _ := m.DiscoveryEvidence(context.Background(), "Fixture Beta", "2"); e.Status != "not_recorded" {
		t.Fatalf("first evidence overwritten: %+v", e)
	}
}

func TestConnectionTestChecksExactIdentity(t *testing.T) {
	body := `{"name":"Sol","id64":10477373803}`
	m := New("", &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("systemName") != "Sol" {
			t.Fatalf("connection test sent %s", r.URL)
		}
		return reply(200, body)
	})})
	if got := m.TestConnection(context.Background()); got.Status != "missing_consent" {
		t.Fatalf("disabled: %+v", got)
	}
	if err := m.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	if got := m.TestConnection(context.Background()); got.Status != "success" {
		t.Fatalf("success: %+v", got)
	}
	body = `{"name":"Sol","id64":1}`
	if got := m.TestConnection(context.Background()); got.Status != "provider_error" {
		t.Fatalf("identity mismatch accepted: %+v", got)
	}
}

// G4H follow-up: the connection test shares the EDSM budget with the account
// and public reference tests. A busy slot is ERIDION's spacing (no request,
// nothing recorded); an EDSM 429 is the provider's limit.
func TestConnectionTestSeparatesLocalSpacingFromEDSMLimits(t *testing.T) {
	db, err := history.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	requests, status := 0, 200
	m := NewWithClock(t.TempDir(), &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		requests++
		if status == 429 {
			return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {"120"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		return reply(200, `{"name":"Sol","id64":10477373803}`)
	})}, func() time.Time { return now })
	if err := m.AttachHistory(db); err != nil {
		t.Fatal(err)
	}
	if err := m.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	if err := db.AuthorizeRead("edsm", "diagnostic", now); err != nil {
		t.Fatal(err)
	}
	got := m.TestConnection(context.Background())
	if got.Status != "local_cooldown" || got.Reason != history.WaitLocalSpacing || got.RetryAt != "2026-12-05T12:01:00Z" || requests != 0 {
		t.Fatalf("busy shared slot: %+v (requests %d)", got, requests)
	}
	if at, _, _ := db.ReadAvailability("edsm", now); !at.Equal(now.Add(time.Minute)) {
		t.Fatalf("a refused test extended the cooldown: %v", at)
	}
	now = now.Add(61 * time.Second)
	if got := m.TestConnection(context.Background()); got.Status != "success" || requests != 1 {
		t.Fatalf("after the slot frees: %+v", got)
	}
	now, status = now.Add(61*time.Second), 429
	got = m.TestConnection(context.Background())
	if got.Status != "rate_limited" || got.Reason != "provider_http_429" || got.RetryAt != "2026-12-05T12:04:02Z" {
		t.Fatalf("EDSM HTTP 429: %+v", got)
	}
	now = now.Add(61 * time.Second)
	if got := m.TestConnection(context.Background()); got.Status != "rate_limited" || got.Reason != history.WaitProviderBackoff || requests != 2 {
		t.Fatalf("during EDSM's wait: %+v (requests %d)", got, requests)
	}
}
