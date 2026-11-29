package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var legacyMediaActions = setOf("playPause", "play", "pause", "next", "previous")

// At most one OS helper runs at a time. Playback remains a gameplay action
// for authenticated main and paired displays, never a general command runner.
var legacyMediaGate = make(chan struct{}, 1)
var legacyMediaSnapshot any
var legacyMediaAt time.Time

func legacyMedia(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	action := "get"
	if name == "systemMediaTransport" {
		var request struct{ Action string }
		if strictDecode(raw, &request) != nil || !legacyMediaActions[request.Action] {
			return nil, errors.New("Unsupported media transport action")
		}
		action = request.Action
	}
	select {
	case legacyMediaGate <- struct{}{}:
		defer func() { <-legacyMediaGate }()
	default:
		return nil, errors.New("Media service is busy")
	}
	if action == "get" && legacyMediaSnapshot != nil && time.Since(legacyMediaAt) < 2*time.Second {
		return legacyMediaSnapshot, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	state, err := runLegacyMedia(ctx, action)
	legacyMediaSnapshot, legacyMediaAt = state, time.Now()
	return state, err
}
