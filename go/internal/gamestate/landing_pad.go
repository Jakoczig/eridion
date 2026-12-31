package gamestate

import (
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/docking"
	"github.com/Jakoczig/eridion/go/internal/journal"
)

func (s *Service) landingAccountLocked() string {
	if s.summary.ImportInProgress ||
		s.active == "" || s.active != s.hostAccountLocked() || s.commanders[s.active].systemAddress == "" {
		return ""
	}
	return s.active
}

// 13 December (physical acceptance): the host keeps the verified current
// docking assignment whenever the game session and commander are valid.
// The former backend module switch (disabled by default, its control only
// in the removed Maintenance tools) blocked every grant and is no longer
// consulted, so an older profile's disabled record cannot block it; each
// display's header switch is the only control.
func (s *Service) observeLandingPadLocked(event journal.Event, phase journal.Phase) {
	noteLandingPad(s.landingPad.Observe(event, phase, s.landingAccountLocked()), event.Type)
}

// noteLandingPad writes one concise line when a grant is accepted or
// rejected, or an assignment ends. Never the station name or the raw event.
func noteLandingPad(o docking.Outcome, event string) {
	switch o.Action {
	case "accepted":
		diaglog.Info("landing_pad", "Docking grant accepted", "layout", o.Layout, "pad", o.Pad)
	case "rejected":
		diaglog.Info("landing_pad", "Docking grant not shown", "reason", o.Reason)
	case "cleared":
		diaglog.Info("landing_pad", "Docking assignment cleared", "reason", o.Reason, "event", event)
	}
}

func (s *Service) landingPadViewLocked() docking.Assignment {
	if s.summary.Cached || !s.liveTailingLocked() {
		noteLandingPad(s.landingPad.End("session_not_live"), "")
		return docking.Assignment{}
	}
	view, outcome := s.landingPad.View(s.landingAccountLocked())
	noteLandingPad(outcome, "")
	return view
}

func (s *Service) LandingPad() docking.Assignment {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.landingPadViewLocked()
}
