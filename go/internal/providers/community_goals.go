package providers

import (
	"context"
	"errors"
	"time"

	"github.com/Jakoczig/eridion/go/internal/history"
)

// Global Community Goals (19 December, maintainer report of a missing
// active goal). Frontier's /communitygoals lists every active goal, whether
// or not the commander joined it; ERIDION read it only when a display
// pressed Refresh, and that press was refused at once whenever another
// Frontier read (the startup profile check) had used the shared one-minute
// Frontier budget. The host now reads the global goals itself when they are
// older than communityGoalsMaxAge, only with the owner's Frontier read
// consent and within the same budget, and a Refresh waits its turn.
const (
	communityGoalsMaxAge = 30 * time.Minute
	communityGoalsRetry  = 10 * time.Minute
	frontierReadWait     = 70 * time.Second
)

// frontierReadyLocked: read consent, a verified Frontier account for this
// commander, a stored authorization, and no wait Frontier asked for.
func (m *Manager) frontierReadyLocked(fid string, now time.Time) (*providerState, bool) {
	s := m.states["frontier"]
	if m.closed || m.blocked || s == nil || !s.config.Read || s.config.Paused || fid == "" || fid != m.fid ||
		(m.accountFID != "" && m.accountFID != fid) || m.cap("frontier").Gate != "" {
		return s, false
	}
	if c := m.secrets["frontier"]; c.AccessToken == "" && c.RefreshToken == "" {
		return s, false
	}
	if now.Before(s.backoff) || now.Before(m.hostCooldown["companion.orerve.net"]) {
		return s, false
	}
	return s, true
}

// CommunityGoalsDue reports whether the host should read the global goals
// now: Frontier is ready, the last read for this commander is older than
// communityGoalsMaxAge, no attempt failed in the last communityGoalsRetry,
// and the shared Frontier budget admits a request at once. A true answer
// counts as the attempt.
func (m *Manager) CommunityGoalsDue(fid string) bool {
	now := m.opts.Now()
	m.mu.Lock()
	s, ready := m.frontierReadyLocked(fid, now)
	if !ready || s.busy || now.Before(s.next) || now.Before(m.goalsAttempt.Add(communityGoalsRetry)) {
		m.mu.Unlock()
		return false
	}
	if g := m.gameplayGoals; g != nil && m.gameplayGoalsKey.fid == fid && m.gameplayGoalsKey.generation == s.generation {
		if fetched, err := time.Parse(time.RFC3339, g.FetchedAt); err == nil && now.Sub(fetched) < communityGoalsMaxAge {
			m.mu.Unlock()
			return false
		}
	}
	store := m.history
	m.mu.Unlock()
	if store != nil {
		if at, _, err := store.ReadAvailability("frontier", now); err != nil || at.After(now) {
			return false
		}
	}
	m.mu.Lock()
	m.goalsAttempt = now
	m.mu.Unlock()
	return true
}

// WaitFrontierRead waits, at most frontierReadWait, until the shared
// Frontier read budget admits a request: ERIDION's own spacing and a read
// in flight are waited out; a wait Frontier asked for is reported at once.
func (m *Manager) WaitFrontierRead(ctx context.Context, fid string) error {
	deadline := time.Now().Add(frontierReadWait)
	for {
		now := m.opts.Now()
		m.mu.Lock()
		s, ready := m.frontierReadyLocked(fid, now)
		busy := s != nil && (s.busy || now.Before(s.next))
		store := m.history
		m.mu.Unlock()
		if !ready {
			return errors.New("Frontier goals unavailable: connect Frontier and allow reads in the launcher, or wait for Frontier")
		}
		free := !busy
		if free && store != nil {
			at, reason, err := store.ReadAvailability("frontier", now)
			if err != nil {
				return err
			}
			if reason == history.WaitProviderBackoff && at.After(now) {
				return errors.New("Frontier asked ERIDION to wait; try again later")
			}
			free = !at.After(now)
		}
		if free {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("Frontier is busy; try again shortly")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// CommunityGoalsState describes the global goals for diagnostics: fresh or
// stale with the time of the read, not read yet, or why they cannot be read
// (19 December). Nothing identifying is included.
func (m *Manager) CommunityGoalsState(fid string) string {
	now := m.opts.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.states["frontier"]
	if s == nil || !s.config.Read || s.config.Paused {
		return "unavailable (Frontier reads not allowed)"
	}
	if c := m.secrets["frontier"]; c.AccessToken == "" && c.RefreshToken == "" {
		return "sign-in needed (Frontier not connected)"
	}
	if now.Before(s.backoff) {
		return "waiting (Frontier asked ERIDION to wait)"
	}
	g := m.gameplayGoals
	if g == nil || m.gameplayGoalsKey.fid != fid {
		if !m.goalsAttempt.IsZero() {
			return "not read yet (last attempt " + now.Sub(m.goalsAttempt).Round(time.Second).String() + " ago)"
		}
		return "not read yet"
	}
	fetched, err := time.Parse(time.RFC3339, g.FetchedAt)
	if err != nil {
		return "missing (read time unknown)"
	}
	ago := now.Sub(fetched).Round(time.Second).String() + " ago"
	if now.Sub(fetched) >= communityGoalsMaxAge {
		return "stale (read " + ago + ")"
	}
	return "fresh (read " + ago + ")"
}

// GameVersion is the game version and build from the latest journal file
// header, for diagnostics ("" when no header was read yet).
func (m *Manager) GameVersion() (version, build string, odyssey bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.gameVersion, m.gameBuild, m.odyssey
}
