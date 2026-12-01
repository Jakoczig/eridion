package gamestate

import (
	"time"

	"github.com/Jakoczig/eridion/go/internal/docking"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/journal"
)

func (s *Service) landingAccountLocked() string {
	if s.summary.ImportInProgress ||
		s.active == "" || s.active != s.hostAccountLocked() || s.commanders[s.active].systemAddress == "" {
		return ""
	}
	return s.active
}

func (s *Service) observeLandingPadLocked(event journal.Event, phase journal.Phase) {
	// Only grants consult the persisted module toggle. Routine ticks and
	// unrelated journal events do no database work on this projection's behalf.
	enabled := event.Type == "DockingGranted" && phase == journal.Live && s.store != nil && s.store.BuiltinEnabled(history.LandingPadModule)
	s.landingPad.Observe(event, phase, s.landingAccountLocked(), enabled, time.Now())
}

func (s *Service) landingPadViewLocked() docking.Assignment {
	if s.summary.Cached || s.summary.SourceState != "live" {
		s.landingPad.Clear()
		return docking.Assignment{}
	}
	return s.landingPad.View(s.landingAccountLocked(), time.Now())
}

func (s *Service) LandingPad() docking.Assignment {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.landingPadViewLocked()
}

func (s *Service) ClearLandingPad() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.landingPad.Clear()
	s.publishProjectionsLocked()
}
