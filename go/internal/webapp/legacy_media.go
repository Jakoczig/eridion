package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
	"unicode"
)

var legacyMediaActions = setOf("playPause", "play", "pause", "next", "previous")

// At most one OS helper runs at a time. Playback remains a gameplay action
// for authenticated main and paired displays, never a general command runner.
//
// G4G audit AUD-06: a metadata poll used to make a deliberate transport press
// fail with "Media service is busy". Reads now return the latest snapshot
// while a helper runs; transport presses wait, bounded, for their turn and
// are bound to the media application the displays were last shown.
var (
	legacyMediaGate     = make(chan struct{}, 1)
	legacyMediaMu       sync.Mutex
	legacyMediaSnapshot any
	legacyMediaAt       time.Time
	// runLegacyMediaHelper is replaced only by tests.
	runLegacyMediaHelper = runLegacyMedia
)

const (
	legacyMediaFresh       = 2 * time.Second
	legacyMediaHelperLimit = 5 * time.Second
	// A press waits for at most one running helper plus a margin.
	legacyMediaQueueLimit = legacyMediaHelperLimit + 2*time.Second
)

var errLegacyMediaChanged = errors.New("The media session changed. Check the player and try again.")

func legacyMediaApp(snapshot any) string {
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return ""
	}
	var state struct {
		Current *struct {
			AppID   string `json:"appId"`
			AppName string `json:"appName"`
		} `json:"current"`
	}
	if json.Unmarshal(raw, &state) != nil || state.Current == nil {
		return ""
	}
	app := state.Current.AppID
	if app == "" {
		app = state.Current.AppName
	}
	if len(app) > 512 {
		return ""
	}
	for _, r := range app {
		if unicode.IsControl(r) {
			return ""
		}
	}
	return app
}

func legacyMedia(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	action := "get"
	if name == "systemMediaTransport" {
		var request struct{ Action string }
		if strictDecode(raw, &request) != nil || !legacyMediaActions[request.Action] {
			return nil, errors.New("Unsupported media transport action")
		}
		action = request.Action
	}
	legacyMediaMu.Lock()
	snapshot, at := legacyMediaSnapshot, legacyMediaAt
	legacyMediaMu.Unlock()
	expected := ""
	if action == "get" {
		if snapshot != nil && time.Since(at) < legacyMediaFresh {
			return snapshot, nil
		}
		select {
		case legacyMediaGate <- struct{}{}:
		default:
			if snapshot != nil {
				return snapshot, nil // A helper is running; its result follows.
			}
			return nil, errors.New("Media service is busy")
		}
	} else {
		// The press applies to the application the displays were shown.
		if expected = legacyMediaApp(snapshot); expected == "" {
			return nil, errors.New("No media session is displayed")
		}
		wait, cancel := context.WithTimeout(ctx, legacyMediaQueueLimit)
		defer cancel()
		select {
		case legacyMediaGate <- struct{}{}:
		case <-wait.Done():
			return nil, errors.New("Media service is busy")
		}
	}
	defer func() { <-legacyMediaGate }()
	run, cancel := context.WithTimeout(ctx, legacyMediaHelperLimit)
	defer cancel()
	state, err := runLegacyMediaHelper(run, action, expected)
	if err == nil || action == "get" {
		legacyMediaMu.Lock()
		legacyMediaSnapshot, legacyMediaAt = state, time.Now()
		legacyMediaMu.Unlock()
	}
	return state, err
}
