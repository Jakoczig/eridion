package atlas

import (
	"context"

	"github.com/Jakoczig/eridion/go/internal/netcost"
)

// Metered connections (22 December, first-launch round). "Pause on metered
// connection" used to pause every download while it was on, whatever the
// connection. It now follows the operating system's connection cost: with
// the setting on, downloads run on an unmetered connection, pause on a
// metered one, and on a connection whose cost the system does not report
// they wait until the owner allows that case (allowUnknown). With the
// setting off nothing is paused.
type connection struct {
	cost         netcost.State // "" before the first reading: unknown
	allowUnknown bool
}

func (c connection) paused(pauseOnMetered bool) bool {
	return pauseOnMetered && c.cost != netcost.Unmetered && !(c.known() == netcost.Unknown && c.allowUnknown)
}

func (c connection) known() netcost.State {
	if c.cost == "" {
		return netcost.Unknown
	}
	return c.cost
}

// SetConnection applies a connection reading. A new pause stops running
// transfers at once; everything stored so far is kept and continues later.
func (m *Manager) SetConnection(cost netcost.State, allowUnknown bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	before := m.connection.paused(m.state.Metered)
	m.connection = connection{cost, allowUnknown}
	after := m.connection.paused(m.state.Metered)
	if before == after || m.ctx.Err() != nil {
		return
	}
	if after {
		m.networkCancel()
		m.networkCtx, m.networkCancel = context.WithCancel(m.ctx)
		m.viewPending = false
		m.viewKey = ""
		if m.viewCancel != nil {
			m.viewCancel()
		}
		return
	}
	// The startup check that waited for the connection (at most daily).
	if m.state.Automatic && !m.state.Disabled {
		m.wg.Add(1)
		go func() { defer m.wg.Done(); _ = m.Check(m.ctx, true) }()
	}
}

// SetConnection is the spatial atlas's counterpart: a pause stops regional,
// install and offline transfers; a resume continues an offline download.
func (m *SpatialManager) SetConnection(cost netcost.State, allowUnknown bool) {
	m.mu.Lock()
	before := m.connection.paused(m.state.Metered)
	m.connection = connection{cost, allowUnknown}
	after := m.connection.paused(m.state.Metered)
	if before == after || m.closed {
		m.mu.Unlock()
		return
	}
	m.revision.Add(1)
	if after {
		m.networkCancel()
		m.network, m.networkCancel = context.WithCancel(m.ctx)
		if m.queueCancel != nil {
			m.queueCancel()
		}
		m.queueKey = ""
		m.pending = false
	}
	check := !after && m.state.Automatic && m.allowed() && m.current != nil
	m.mu.Unlock()
	if after {
		return
	}
	if check {
		_ = m.StartCheck(true)
	}
	m.resumeOffline()
}
