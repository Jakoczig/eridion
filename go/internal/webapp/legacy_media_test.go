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
	mu      sync.Mutex
	app     string
	delay   time.Duration
	calls   []string
	started chan string
}

func (f *fakeMedia) run(ctx context.Context, action, expected string) (any, error) {
	if f.started != nil {
		f.started <- action
	}
	select {
	case <-time.After(f.delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if action != "get" && expected != f.app {
		return nil, errLegacyMediaChanged
	}
	f.calls = append(f.calls, action+"@"+expected)
	return map[string]any{"supported": true, "available": true, "current": map[string]any{"appId": f.app}}, nil
}

func useFakeMedia(t *testing.T, f *fakeMedia) {
	t.Helper()
	previous := runLegacyMediaHelper
	runLegacyMediaHelper = f.run
	legacyMediaMu.Lock()
	legacyMediaSnapshot, legacyMediaAt = nil, time.Time{}
	legacyMediaMu.Unlock()
	t.Cleanup(func() {
		runLegacyMediaHelper = previous
		legacyMediaMu.Lock()
		legacyMediaSnapshot, legacyMediaAt = nil, time.Time{}
		legacyMediaMu.Unlock()
	})
}

func transport(action string) json.RawMessage {
	raw, _ := json.Marshal(map[string]string{"action": action})
	return raw
}

// AUD-06: a press made while a metadata helper runs waits for it and then
// acts once on the displayed application.
func TestMediaTransportWaitsForRunningPoll(t *testing.T) {
	f := &fakeMedia{app: "Spotify.exe", delay: 300 * time.Millisecond, started: make(chan string, 4)}
	useFakeMedia(t, f)
	f.delay = 0
	if _, err := legacyMedia(context.Background(), "getSystemMediaSession", nil); err != nil {
		t.Fatal(err)
	}
	legacyMediaMu.Lock()
	legacyMediaAt = time.Now().Add(-time.Minute) // force the next poll to run the helper
	legacyMediaMu.Unlock()
	<-f.started
	f.delay = 300 * time.Millisecond
	done := make(chan error, 1)
	go func() {
		_, err := legacyMedia(context.Background(), "getSystemMediaSession", nil)
		done <- err
	}()
	<-f.started // the poll holds the helper
	// Another display's poll during the helper gets the snapshot, not an error.
	if v, err := legacyMedia(context.Background(), "getSystemMediaSession", nil); err != nil || v == nil {
		t.Fatalf("concurrent poll failed: %v", err)
	}
	start := time.Now()
	if _, err := legacyMedia(context.Background(), "systemMediaTransport", transport("playPause")); err != nil {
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

// A press queued behind a helper never reaches an application that took
// over the session meanwhile.
func TestMediaTransportRefusesChangedSession(t *testing.T) {
	f := &fakeMedia{app: "Spotify.exe"}
	useFakeMedia(t, f)
	if _, err := legacyMedia(context.Background(), "getSystemMediaSession", nil); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.app = "msedge.exe"
	f.mu.Unlock()
	if _, err := legacyMedia(context.Background(), "systemMediaTransport", transport("next")); !errors.Is(err, errLegacyMediaChanged) {
		t.Fatalf("press reached another application: %v", err)
	}
	for _, call := range f.calls {
		if call != "get@" {
			t.Fatalf("unexpected action %s", call)
		}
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
	if _, err := legacyMedia(context.Background(), "getSystemMediaSession", nil); err != nil {
		t.Fatal(err)
	}
	legacyMediaGate <- struct{}{} // a helper that never finishes
	defer func() { <-legacyMediaGate }()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := legacyMedia(ctx, "systemMediaTransport", transport("pause")); err == nil {
		t.Fatal("press did not give up")
	}
}
