package gamestate

import (
	"context"
	"errors"
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"time"
)

func (s *Service) RebuildDerived(ctx context.Context, source string) error {
	kind := "rebuild"
	if source != "" {
		kind = "reimport"
	}
	request := maintenanceRequest{kind: kind, source: source, reply: make(chan error, 1)}
	select {
	case s.maintenance <- request:
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return errors.New("Journal service stopped")
	}
	select {
	case err := <-request.reply:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return errors.New("Journal service stopped")
	}
}
func (s *Service) rebuildDerived(ctx context.Context) (err error) {
	started := time.Now()
	diaglog.Info("history.rebuild", "Rebuilding derived views from journal history")
	defer func() {
		if err != nil {
			diaglog.Error("history.rebuild", "Derived view rebuild failed; previous cache kept", "error", err, "duration", time.Since(started))
		} else {
			diaglog.Info("history.rebuild", "Derived views rebuilt", "duration", time.Since(started))
		}
	}()
	s.mu.Lock()
	if s.store == nil {
		s.mu.Unlock()
		return errors.New("Database not ready")
	}
	before, err := s.cacheLocked()
	if err != nil {
		s.mu.Unlock()
		return err
	}
	previous := s.projectionLocked()
	s.holdProjectionLocked(previous)
	s.resetProjectionsLocked()
	s.commanders = map[string]commanderState{}
	s.order = nil
	s.unknown = commanderState{}
	s.active = ""
	s.activeSource = ""
	s.stopped = false
	s.hasFreshLive = false
	s.summary = Summary{Stage: "CATCHING_UP", SourceState: "replaying", ImportInProgress: true, Cached: true}
	s.publishLocked()
	s.mu.Unlock()
	// Restore replay inputs earlier builds kept without payload, from
	// verified original journals only (G4G final verification).
	_, err = s.store.RecoverReplayPayloads(ctx)
	last := time.Now()
	if err == nil {
		err = s.store.Walk(ctx, func(e journal.Event) error {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.applyEventLocked(e, journal.Replay)
			s.activeSource = e.Position.FileID
			if time.Since(last) > 100*time.Millisecond {
				last = time.Now()
				s.publishLocked()
			}
			return ctx.Err()
		})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		s.summary.Cached = true
		s.summary.CachedAt = time.Now().UTC().Format(time.RFC3339Nano)
		s.summary.ImportInProgress = false
		s.summary.Stage = "WAITING_FOR_GAME"
		s.summary.SourceState = "waiting_game"
		var raw []byte
		raw, err = s.cacheLocked()
		if err == nil {
			err = s.store.SaveCache(ctx, raw)
		}
	}
	if err != nil {
		_ = s.restoreCacheLocked(before)
		s.databaseError = "Derived rebuild failed; original events and committed cache retained"
		s.summary.Stage = "DB_ERROR"
	} else {
		s.databaseError = ""
		s.restored = true
		s.needsStartupRebuild = false
		// A catch-up import follows every rebuild. Hold the rebuilt view for
		// it, as a normal cache restore does, so no display reads empty
		// views in between; the completed import releases it.
		s.holdProjectionLocked(s.projectionLocked())
	}
	s.publishLocked()
	return err
}
