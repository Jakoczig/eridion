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
// Command ownership (G4G audit AUD-06, re-audit M1): every snapshot served to
// a display carries an immutable snapshotRevision. A press names the revision
// the pressing display rendered; the host resolves it to the media session
// that snapshot showed and the OS helper refuses if that session is no longer
// the current one. A press never takes its target from whatever another
// display refreshed last. Polls share one in-flight helper run.
var (
	legacyMediaGate     = make(chan struct{}, 1)
	legacyMediaMu       sync.Mutex
	legacyMediaSnapshot any
	legacyMediaAt       time.Time
	legacyMediaRevision uint64
	legacyMediaTargets  = map[uint64]legacyMediaTarget{}
	legacyMediaOrder    []uint64
	legacyMediaFlight   *legacyMediaCall
	// runLegacyMediaHelper is replaced only by tests.
	runLegacyMediaHelper = runLegacyMedia
)

// legacyMediaTarget is the session a snapshot revision showed: the Windows
// AppUserModelId or the MPRIS player plus its unique D-Bus owner.
type legacyMediaTarget struct {
	expected  string
	ambiguous bool
}

type legacyMediaCall struct {
	done  chan struct{}
	state any
	err   error
}

const (
	legacyMediaFresh       = 2 * time.Second
	legacyMediaHelperLimit = 5 * time.Second
	// A press or cold poll waits for at most one running helper plus a margin.
	legacyMediaQueueLimit = legacyMediaHelperLimit + 2*time.Second
	legacyMediaTargetsCap = 32
)

var (
	errLegacyMediaChanged   = errors.New("The media session changed. Check the player and try again.")
	errLegacyMediaAmbiguous = errors.New("Several sessions of this application are active. Use the player directly.")
	errLegacyMediaOutdated  = errors.New("The media view is out of date. Wait for it to refresh and try again.")
)

func legacyMediaFields(snapshot any) (app, owner string, sessions []string, ok bool) {
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return "", "", nil, false
	}
	var state struct {
		Current *struct {
			AppID    string `json:"appId"`
			AppName  string `json:"appName"`
			BusOwner string `json:"busOwner"`
		} `json:"current"`
		Sessions []struct {
			AppID string `json:"appId"`
		} `json:"sessions"`
	}
	if json.Unmarshal(raw, &state) != nil || state.Current == nil {
		return "", "", nil, false
	}
	app = state.Current.AppID
	if app == "" {
		app = state.Current.AppName
	}
	owner = state.Current.BusOwner
	for _, s := range state.Sessions {
		sessions = append(sessions, s.AppID)
	}
	return app, owner, sessions, validMediaText(app) && (owner == "" || validMediaText(owner))
}

func validMediaText(v string) bool {
	if v == "" || len(v) > 512 {
		return false
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// legacyMediaApp returns the application a snapshot shows.
func legacyMediaApp(snapshot any) string {
	app, _, _, ok := legacyMediaFields(snapshot)
	if !ok {
		return ""
	}
	return app
}

// publishLegacyMediaLocked stores a helper result as a new immutable
// revision and returns the response sent to displays.
func publishLegacyMediaLocked(state any) any {
	legacyMediaRevision++
	revision := legacyMediaRevision
	out := map[string]any{}
	if raw, err := json.Marshal(state); err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	out["snapshotRevision"] = revision
	target := legacyMediaTarget{}
	if app, owner, sessions, ok := legacyMediaFields(state); ok {
		target.expected = app
		if owner != "" {
			target.expected = app + "\x00" + owner
		}
		same := 0
		for _, id := range sessions {
			if id == app {
				same++
			}
		}
		target.ambiguous = same > 1
	}
	legacyMediaTargets[revision] = target
	legacyMediaOrder = append(legacyMediaOrder, revision)
	if len(legacyMediaOrder) > legacyMediaTargetsCap {
		delete(legacyMediaTargets, legacyMediaOrder[0])
		legacyMediaOrder = legacyMediaOrder[1:]
	}
	legacyMediaSnapshot, legacyMediaAt = out, time.Now()
	return out
}

func acquireLegacyMedia(ctx context.Context) error {
	wait, cancel := context.WithTimeout(ctx, legacyMediaQueueLimit)
	defer cancel()
	select {
	case legacyMediaGate <- struct{}{}:
		return nil
	case <-wait.Done():
		return errors.New("Media service is busy")
	}
}

func legacyMedia(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	if name != "systemMediaTransport" {
		return legacyMediaPoll(ctx)
	}
	var request struct {
		Action           string
		SnapshotRevision uint64 `json:"snapshotRevision"`
	}
	if strictDecode(raw, &request) != nil || !legacyMediaActions[request.Action] {
		return nil, errors.New("Unsupported media transport action")
	}
	legacyMediaMu.Lock()
	target, known := legacyMediaTargets[request.SnapshotRevision]
	legacyMediaMu.Unlock()
	switch {
	case request.SnapshotRevision == 0 || !known:
		return nil, errLegacyMediaOutdated
	case target.expected == "":
		return nil, errors.New("No media session is displayed")
	case target.ambiguous:
		return nil, errLegacyMediaAmbiguous
	}
	if err := acquireLegacyMedia(ctx); err != nil {
		return nil, err
	}
	defer func() { <-legacyMediaGate }()
	run, cancel := context.WithTimeout(ctx, legacyMediaHelperLimit)
	defer cancel()
	state, err := runLegacyMediaHelper(run, request.Action, target.expected)
	if err != nil {
		return nil, err
	}
	legacyMediaMu.Lock()
	defer legacyMediaMu.Unlock()
	return publishLegacyMediaLocked(state), nil
}

// legacyMediaPoll returns a fresh snapshot, joins the poll already running,
// or runs the helper once for every concurrent caller.
func legacyMediaPoll(ctx context.Context) (any, error) {
	legacyMediaMu.Lock()
	if legacyMediaSnapshot != nil && time.Since(legacyMediaAt) < legacyMediaFresh {
		snapshot := legacyMediaSnapshot
		legacyMediaMu.Unlock()
		return snapshot, nil
	}
	if call := legacyMediaFlight; call != nil {
		legacyMediaMu.Unlock()
		return waitLegacyMedia(ctx, call)
	}
	call := &legacyMediaCall{done: make(chan struct{})}
	legacyMediaFlight = call
	previous := legacyMediaSnapshot
	legacyMediaMu.Unlock()

	finish := func(state any, err error) (any, error) {
		legacyMediaMu.Lock()
		call.state, call.err = state, err
		legacyMediaFlight = nil
		legacyMediaMu.Unlock()
		close(call.done)
		return state, err
	}
	select {
	case legacyMediaGate <- struct{}{}:
	default:
		// A press is running; its result replaces this snapshot.
		if previous != nil {
			return finish(previous, nil)
		}
		if err := acquireLegacyMedia(ctx); err != nil {
			return finish(nil, err)
		}
	}
	defer func() { <-legacyMediaGate }()
	run, cancel := context.WithTimeout(ctx, legacyMediaHelperLimit)
	defer cancel()
	state, err := runLegacyMediaHelper(run, "get", "")
	if err != nil {
		return finish(nil, err)
	}
	legacyMediaMu.Lock()
	published := publishLegacyMediaLocked(state)
	legacyMediaMu.Unlock()
	return finish(published, nil)
}

func waitLegacyMedia(ctx context.Context, call *legacyMediaCall) (any, error) {
	wait, cancel := context.WithTimeout(ctx, legacyMediaQueueLimit)
	defer cancel()
	select {
	case <-call.done:
		return call.state, call.err
	case <-wait.Done():
		return nil, errors.New("Media service is busy")
	}
}
