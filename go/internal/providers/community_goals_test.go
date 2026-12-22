package providers

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// 19 December: the host reads the global Community Goals itself, only with
// Frontier read consent and authorization, when they are older than 30
// minutes, at most once per 10 minutes after an attempt, and never during a
// wait Frontier asked for.
func TestCommunityGoalsAreDueOnlyWhenAllowed(t *testing.T) {
	m := New(context.Background(), t.TempDir(), Options{Vault: &testVault{}, Manual: true, Client: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`)), Header: http.Header{}}, nil
	})}})
	defer m.Close()
	session(t, m)
	clock := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	m.opts.Now = func() time.Time { return clock }
	if m.CommunityGoalsDue("SYNTHETIC-A") {
		t.Fatal("due without Frontier read consent")
	}
	m.mu.Lock()
	m.states["frontier"].config = Config{Read: true}
	m.mu.Unlock()
	if m.CommunityGoalsDue("SYNTHETIC-A") {
		t.Fatal("due without a Frontier authorization")
	}
	m.mu.Lock()
	m.secrets["frontier"] = Credential{Commander: "Fixture CMDR", JournalFID: "SYNTHETIC-A", AccessToken: "SYNTHETIC", RefreshToken: "SYNTHETIC"}
	m.mu.Unlock()
	if m.CommunityGoalsDue("SYNTHETIC-B") {
		t.Fatal("due for another commander")
	}
	if !m.CommunityGoalsDue("SYNTHETIC-A") {
		t.Fatal("not due with consent and authorization")
	}
	if m.CommunityGoalsDue("SYNTHETIC-A") {
		t.Fatal("an attempt is repeated before 10 minutes")
	}
	clock = clock.Add(11 * time.Minute)
	m.mu.Lock()
	gen := m.states["frontier"].generation
	m.gameplayGoalsKey = gameplayReadKey{id: "frontier", kind: "communitygoals", fid: "SYNTHETIC-A", generation: gen}
	m.gameplayGoals = &Snapshot{FetchedAt: clock.Add(-20 * time.Minute).Format(time.RFC3339)}
	m.mu.Unlock()
	if m.CommunityGoalsDue("SYNTHETIC-A") {
		t.Fatal("due although the goals are 20 minutes old")
	}
	clock = clock.Add(11 * time.Minute)
	m.mu.Lock()
	m.states["frontier"].backoff = clock.Add(time.Hour)
	m.mu.Unlock()
	if m.CommunityGoalsDue("SYNTHETIC-A") {
		t.Fatal("due during a wait Frontier asked for")
	}
	m.mu.Lock()
	m.states["frontier"].backoff = time.Time{}
	m.mu.Unlock()
	if !m.CommunityGoalsDue("SYNTHETIC-A") {
		t.Fatal("not due with 31-minute-old goals")
	}
}

// A Refresh waits for ERIDION's own spacing or a read in flight, but not
// for a wait Frontier asked for, and not without consent.
func TestWaitFrontierRead(t *testing.T) {
	m := New(context.Background(), t.TempDir(), Options{Vault: &testVault{}, Manual: true})
	defer m.Close()
	session(t, m)
	ctx := context.Background()
	if err := m.WaitFrontierRead(ctx, "SYNTHETIC-A"); err == nil {
		t.Fatal("no consent, no wait")
	}
	m.mu.Lock()
	m.states["frontier"].config = Config{Read: true}
	m.secrets["frontier"] = Credential{JournalFID: "SYNTHETIC-A", AccessToken: "SYNTHETIC"}
	m.states["frontier"].next = time.Now().Add(400 * time.Millisecond)
	m.mu.Unlock()
	started := time.Now()
	if err := m.WaitFrontierRead(ctx, "SYNTHETIC-A"); err != nil || time.Since(started) < 350*time.Millisecond {
		t.Fatalf("spacing: %v after %v", err, time.Since(started))
	}
	m.mu.Lock()
	m.states["frontier"].backoff = time.Now().Add(time.Hour)
	m.mu.Unlock()
	started = time.Now()
	if err := m.WaitFrontierRead(ctx, "SYNTHETIC-A"); err == nil || time.Since(started) > time.Second {
		t.Fatalf("backoff: %v after %v", err, time.Since(started))
	}
}

// CAPI times reach displays as RFC 3339 UTC; unknown forms stay as given.
func TestCAPIGoalDeadline(t *testing.T) {
	for in, want := range map[string]string{
		"2026-12-24 12:00:00":       "2026-12-24T12:00:00Z",
		"2026-12-24T12:00:00Z":      "2026-12-24T12:00:00Z",
		"2026-12-24T14:00:00+02:00": "2026-12-24T12:00:00Z",
		"next Thursday":             "next Thursday",
	} {
		if got := capiTime(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	x, err := normalizeCAPISnapshot("communitygoals", "SYNTHETIC-A", map[string]any{"activeCommunityGoals": []any{map[string]any{"id": "801", "title": "Fixture Goal", "starsystem_name": "Fixture Alpha", "market_name": "Fixture Port", "expiry": "2026-12-24 12:00:00", "qty": 10, "target_qty": 100}}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	goals := x.Fields["communityGoals"].(map[string]any)["global"].([]map[string]any)
	if goals[0]["expiry"] != "2026-12-24T12:00:00Z" || goals[0]["system"] != "Fixture Alpha" {
		t.Fatalf("%v", goals[0])
	}
}
