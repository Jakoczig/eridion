package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeMedia struct {
	mu       sync.Mutex
	app      string
	sessions []string
	delay    time.Duration
	calls    []string
	started  chan string
	runs     int
}

func (f *fakeMedia) run(ctx context.Context, action, expected string) (any, error) {
	if f.started != nil {
		f.started <- action
	}
	f.mu.Lock()
	delay := f.delay
	f.runs++
	f.mu.Unlock()
	select {
	case <-time.After(delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if action != "get" && expected != f.app {
		return nil, errLegacyMediaChanged
	}
	f.calls = append(f.calls, action+"@"+expected)
	sessions := []any{}
	for _, id := range f.sessions {
		sessions = append(sessions, map[string]any{"appId": id})
	}
	return map[string]any{"supported": true, "available": true, "current": map[string]any{"appId": f.app}, "sessions": sessions}, nil
}

func (f *fakeMedia) set(app string, sessions ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.app, f.sessions = app, sessions
}

func resetLegacyMedia() {
	legacyMediaMu.Lock()
	defer legacyMediaMu.Unlock()
	legacyMediaSnapshot, legacyMediaAt = nil, time.Time{}
	legacyMediaTargets, legacyMediaOrder, legacyMediaFlight = map[uint64]legacyMediaTarget{}, nil, nil
}

func useFakeMedia(t *testing.T, f *fakeMedia) {
	t.Helper()
	previous := runLegacyMediaHelper
	runLegacyMediaHelper = f.run
	resetLegacyMedia()
	t.Cleanup(func() {
		runLegacyMediaHelper = previous
		resetLegacyMedia()
	})
}

func expireLegacyMedia() {
	legacyMediaMu.Lock()
	legacyMediaAt = time.Now().Add(-time.Minute)
	legacyMediaMu.Unlock()
}

// transport is a press without a rendered snapshot reference.
func transport(action string) json.RawMessage {
	raw, _ := json.Marshal(map[string]string{"action": action})
	return raw
}

// press is a press for the snapshot a display rendered.
func press(action string, shown any) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{"action": action, "snapshotRevision": shown.(map[string]any)["snapshotRevision"]})
	return raw
}

func poll(t *testing.T) any {
	t.Helper()
	v, err := legacyMedia(context.Background(), "getSystemMediaSession", nil)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// AUD-06: a press made while a metadata helper runs waits for it and then
// acts once on the displayed application.
func TestMediaTransportWaitsForRunningPoll(t *testing.T) {
	f := &fakeMedia{app: "Spotify.exe", started: make(chan string, 4)}
	useFakeMedia(t, f)
	shown := poll(t)
	<-f.started
	expireLegacyMedia()
	f.mu.Lock()
	f.delay = 300 * time.Millisecond
	f.mu.Unlock()
	done := make(chan error, 1)
	go func() {
		_, err := legacyMedia(context.Background(), "getSystemMediaSession", nil)
		done <- err
	}()
	<-f.started // the poll holds the helper
	start := time.Now()
	if _, err := legacyMedia(context.Background(), "systemMediaTransport", press("playPause", shown)); err != nil {
		t.Fatalf("press failed while a poll ran: %v", err)
	}
	if waited := time.Since(start); waited < 100*time.Millisecond {
		t.Fatalf("press did not wait for the running helper: %v", waited)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := f.calls[len(f.calls)-1]; got != "playPause@Spotify.exe" {
		t.Fatalf("press applied to %s", got)
	}
}

// Re-audit M1: each display's press targets the session that display
// rendered, never the latest snapshot another display refreshed.
func TestMediaPressTargetsTheInitiatingDisplaysSnapshot(t *testing.T) {
	f := &fakeMedia{app: "Player A"}
	useFakeMedia(t, f)
	shownA := poll(t)
	f.set("Player B")
	expireLegacyMedia()
	shownB := poll(t)
	if legacyMediaApp(shownA) != "Player A" || legacyMediaApp(shownB) != "Player B" {
		t.Fatalf("setup: %v %v", shownA, shownB)
	}
	before := len(f.calls)
	if _, err := legacyMedia(context.Background(), "systemMediaTransport", press("next", shownA)); !errors.Is(err, errLegacyMediaChanged) {
		t.Fatalf("display A's press was not refused after the session changed: %v", err)
	}
	if len(f.calls) != before {
		t.Fatalf("a refused press reached a player: %v", f.calls[before:])
	}
	if _, err := legacyMedia(context.Background(), "systemMediaTransport", press("next", shownB)); err != nil {
		t.Fatalf("display B's press for the shown player failed: %v", err)
	}
	if got := f.calls[len(f.calls)-1]; got != "next@Player B" {
		t.Fatalf("display B's press reached %s", got)
	}
	if _, err := legacyMedia(context.Background(), "systemMediaTransport", transport("next")); !errors.Is(err, errLegacyMediaOutdated) {
		t.Fatalf("a press without a rendered snapshot was accepted: %v", err)
	}
}

// Re-audit M1: concurrent cold polls share one helper run and all receive
// the resulting snapshot.
func TestMediaConcurrentColdPollsShareOneRun(t *testing.T) {
	f := &fakeMedia{app: "Player A", delay: 300 * time.Millisecond, started: make(chan string, 8)}
	useFakeMedia(t, f)
	var wg sync.WaitGroup
	results := make([]any, 5)
	errs := make([]error, 5)
	wg.Add(1)
	go func() { defer wg.Done(); results[0], errs[0] = legacyMedia(context.Background(), "getSystemMediaSession", nil) }()
	<-f.started
	for i := 1; i < 5; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); results[i], errs[i] = legacyMedia(context.Background(), "getSystemMediaSession", nil) }(i)
	}
	wg.Wait()
	for i := range results {
		if errs[i] != nil || legacyMediaApp(results[i]) != "Player A" {
			t.Fatalf("poll %d: %v %v", i, results[i], errs[i])
		}
	}
	if f.runs != 1 {
		t.Fatalf("helper ran %d times for concurrent cold polls", f.runs)
	}
}

// A press queued behind a running helper is refused when the session
// changed meanwhile; it never reaches the new application.
func TestMediaQueuedPressRefusedAfterSessionChange(t *testing.T) {
	f := &fakeMedia{app: "Spotify.exe", started: make(chan string, 4)}
	useFakeMedia(t, f)
	shown := poll(t)
	<-f.started
	expireLegacyMedia()
	f.mu.Lock()
	f.delay = 200 * time.Millisecond
	f.mu.Unlock()
	go func() { _, _ = legacyMedia(context.Background(), "getSystemMediaSession", nil) }()
	<-f.started
	f.set("msedge.exe") // another application takes over while the press waits
	if _, err := legacyMedia(context.Background(), "systemMediaTransport", press("pause", shown)); !errors.Is(err, errLegacyMediaChanged) {
		t.Fatalf("queued press reached another application: %v", err)
	}
	for _, call := range f.calls {
		if call != "get@" {
			t.Fatalf("unexpected action %s", call)
		}
	}
}

// Several sessions of the same application cannot be told apart on Windows:
// the press is refused rather than guessing.
func TestMediaAmbiguousApplicationRefused(t *testing.T) {
	f := &fakeMedia{app: "chrome.exe"}
	useFakeMedia(t, f)
	f.set("chrome.exe", "chrome.exe", "chrome.exe")
	shown := poll(t)
	if _, err := legacyMedia(context.Background(), "systemMediaTransport", press("pause", shown)); !errors.Is(err, errLegacyMediaAmbiguous) || len(f.calls) != 1 {
		t.Fatalf("ambiguous session was controlled: %v %v", err, f.calls)
	}
}

// Without a displayed session a press has no intended application.
func TestMediaTransportRequiresDisplayedSession(t *testing.T) {
	f := &fakeMedia{app: "Spotify.exe"}
	useFakeMedia(t, f)
	if _, err := legacyMedia(context.Background(), "systemMediaTransport", transport("pause")); err == nil || len(f.calls) != 0 {
		t.Fatalf("press ran without a displayed session: %v %v", err, f.calls)
	}
}

// The queue is bounded: a press gives up instead of waiting indefinitely.
func TestMediaTransportQueueIsBounded(t *testing.T) {
	f := &fakeMedia{app: "Spotify.exe"}
	useFakeMedia(t, f)
	shown := poll(t)
	legacyMediaGate <- struct{}{} // a helper that never finishes
	defer func() { <-legacyMediaGate }()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := legacyMedia(ctx, "systemMediaTransport", press("pause", shown)); err == nil {
		t.Fatal("press did not give up")
	}
}
