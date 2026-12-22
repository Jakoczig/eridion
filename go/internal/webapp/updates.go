package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Jakoczig/eridion/go/internal/update"
)

// Updates is the application's updater (internal/update.Manager; fixtures
// show its states without a repository). Only the local launcher reaches it:
// its requests are launcher RPCs, which no paired or gameplay display can
// make (rpc_authority.go).
type Updates interface {
	State() update.State
	Check() error
	CheckAtStart()
	Download() error
	Cancel()
	Install() error
	Postpone() error
	SetAutomatic(bool) error
	DismissResult()
	Close()
}

// startCheckDelay keeps the automatic check out of the busy first moments.
const startCheckDelay = 10 * time.Second

// UpdateBusy names what has to finish before ERIDION may close for an
// update. Everything else ends safely with an ordinary quit.
func (s *Server) UpdateBusy() string {
	if s.game != nil && s.game.Snapshot().ImportInProgress {
		return "ERIDION is still reading your journals. Install the update when it has finished."
	}
	if s.gameControls != nil {
		if op := s.gameControls.View().Operation; op != nil && (op.State == "waiting_focus" || op.State == "checking") {
			return "A game control is being operated. Try again in a moment."
		}
	}
	if s.providers != nil && s.providers.PublicationSessionView().State == "sharing" {
		return "This game session is being shared. Stop sharing or end the session first."
	}
	return ""
}

// Working is closed once the launcher has loaded and the player's history is
// open. A new version proves with it that it works.
func (s *Server) Working() <-chan struct{} {
	done := make(chan struct{})
	go func() {
		for _, wait := range []<-chan struct{}{s.launcherReady, s.historyReady} {
			select {
			case <-wait:
			case <-s.done:
				return
			}
		}
		close(done)
	}()
	return done
}

// followUpdates makes the automatic check after a completed setup.
func (s *Server) followUpdates(ctx context.Context) {
	defer s.updates.Close()
	select {
	case <-s.launcherReady:
	case <-ctx.Done():
		return
	}
	for {
		select {
		case <-time.After(startCheckDelay):
		case <-ctx.Done():
			return
		}
		if s.setupCompleted() {
			s.updates.CheckAtStart()
			<-ctx.Done()
			return
		}
	}
}

func (s *Server) updateRPC(name string, message json.RawMessage) (any, error) {
	if s.updates == nil {
		return nil, errors.New("Updates are unavailable")
	}
	var err error
	if name == "setGoUpdates" {
		var q struct {
			Automatic *bool `json:"automatic"`
		}
		if strictDecode(message, &q) != nil || q.Automatic == nil {
			return nil, errors.New("Invalid update setting")
		}
		if err = s.updates.SetAutomatic(*q.Automatic); err != nil {
			return nil, err
		}
		return s.updates.State(), nil
	}
	var q struct{}
	if len(message) != 0 && strictDecode(message, &q) != nil {
		return nil, errors.New("Invalid update request")
	}
	switch name {
	case "checkGoUpdates":
		err = s.updates.Check()
	case "downloadGoUpdate":
		err = s.updates.Download()
	case "cancelGoUpdate":
		s.updates.Cancel()
	case "installGoUpdate":
		err = s.updates.Install()
	case "postponeGoUpdate":
		err = s.updates.Postpone()
	case "dismissGoUpdateResult":
		s.updates.DismissResult()
	case "openGoReleasePage":
		if s.openReleasePage == nil {
			return nil, errors.New("Open the ERIDION website in your browser")
		}
		err = s.openReleasePage()
	}
	if err != nil {
		return nil, err
	}
	return s.updates.State(), nil
}
