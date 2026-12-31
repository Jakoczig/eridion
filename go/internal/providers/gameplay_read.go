package providers

import (
	"context"
	"errors"
	"time"
)

type gameplayReadKey struct {
	id, kind, query, fid string
	generation           uint64
}

type gameplayRead struct {
	done     chan struct{}
	cancel   context.CancelFunc
	waiters  int
	snapshot *Snapshot
	err      error
}

type gameplayDisplayKey struct {
	id, display string
}

// ReadGameplay shares the fixed gameplay read for a verified context. The
// provider's Read path still owns consent, persistence and its rate budget.
// A disconnected display only cancels network work when the last waiter leaves.
func (m *Manager) ReadGameplay(ctx context.Context, display, fid, id, kind, query string) (*Snapshot, error) {
	if (id != "frontier" || kind != "communitygoals" || query != "") &&
		(id != "spansh" || kind != "powerplay-nearby") {
		return nil, errors.New("Unsupported gameplay lookup")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	state := m.states[id]
	if m.closed || m.blocked || state == nil || !state.config.Read || state.config.Paused || fid == "" || fid != m.fid || (id == "frontier" && m.accountFID != "" && m.accountFID != fid) {
		m.mu.Unlock()
		return nil, errors.New("Verified commander and provider read consent required")
	}
	key := gameplayReadKey{id, kind, query, fid, state.generation}
	if id == "frontier" && m.gameplayGoalsKey == key && m.gameplayGoals != nil {
		expiry, err := time.Parse(time.RFC3339, m.gameplayGoals.ExpiresAt)
		if err == nil && m.opts.Now().Before(expiry) {
			snapshot := m.gameplayGoals
			m.mu.Unlock()
			return snapshot, nil
		}
	}
	displayKey := gameplayDisplayKey{id, display}
	if m.gameplayWaiters[displayKey] || len(m.gameplayWaiters) >= 64 {
		m.mu.Unlock()
		return nil, errors.New("Display already has a provider lookup pending")
	}
	if m.gameplayWaiters == nil {
		m.gameplayWaiters = map[gameplayDisplayKey]bool{}
		m.gameplayReads = map[gameplayReadKey]*gameplayRead{}
	}
	call := m.gameplayReads[key]
	if call == nil {
		work, cancel := context.WithCancel(m.ctx)
		call = &gameplayRead{done: make(chan struct{}), cancel: cancel}
		m.gameplayReads[key] = call
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			defer cancel()
			snapshot, err := m.read(work, id, kind, query, &key)
			m.mu.Lock()
			defer m.mu.Unlock()
			call.snapshot, call.err = snapshot, err
			if m.gameplayReads[key] == call {
				delete(m.gameplayReads, key)
				if id == "frontier" && err == nil && m.fid == fid && state.generation == key.generation {
					m.gameplayGoalsKey, m.gameplayGoals = key, snapshot
				}
			}
			close(call.done)
		}()
	}
	m.gameplayWaiters[displayKey] = true
	call.waiters++
	m.mu.Unlock()

	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.gameplayWaiters, displayKey)
		call.waiters--
		if call.waiters == 0 && m.gameplayReads[key] == call {
			delete(m.gameplayReads, key)
			call.cancel()
		}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-call.done:
		m.mu.Lock()
		authorized := !m.closed && !m.blocked && m.fid == fid && m.states[id] == state && state.generation == key.generation
		m.mu.Unlock()
		if !authorized || ctx.Err() != nil {
			return nil, context.Canceled
		}
		return call.snapshot, call.err
	}
}
