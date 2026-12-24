package community

import (
	"context"
	"errors"
)

// Consent for the system map's EDSM lookups (21 December, review). The
// lookups belong to EDSM public reference's Read permission, which is per
// commander. A gate supplied by the host reports whether that permission
// holds now and a key that changes with every permission or commander
// change. A lookup is admitted only when the gate allows it under the key
// this manager last accepted, and every request checks the gate again just
// before it is sent: a lookup admitted under an earlier permission or
// commander, queued or in flight, never sends a request, whatever the
// timing of the host's notification. ConsentChanged (the notification)
// starts a new generation, dropping queued lookups, so new lookups are
// admitted under the new key.

// ConsentGate reports whether lookups are allowed now and the consent key.
type ConsentGate func() (key string, ok bool)

var errStaleConsent = errors.New("EDSM lookups are not allowed for the current commander")

type consentGenKey struct{}

// SetConsentGate installs the gate and accepts its current key.
func (m *Manager) SetConsentGate(gate ConsentGate) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gate = gate
	if gate != nil {
		m.consentKey, _ = gate()
	}
}

// ConsentChanged re-reads the gate; a new key drops every queued and
// running lookup and the cached results of the previous consent.
func (m *Manager) ConsentChanged() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.gate == nil {
		return
	}
	key, _ := m.gate()
	if key == m.consentKey {
		return
	}
	m.consentKey = key
	m.generation++
	m.clearLookupsLocked()
	if m.cancel != nil {
		m.cancel()
	}
	m.cache = map[string]entry{}
	m.addresses = map[string]string{}
	m.order = nil
	m.summaries = nil
}

// consentAllowsLocked (caller holds mu): the gate allows lookups under the
// accepted key.
func (m *Manager) consentAllowsLocked() bool {
	if m.gate == nil {
		return true
	}
	key, ok := m.gate()
	return ok && key == m.consentKey
}

// withConsentGeneration marks ctx with the generation a lookup was admitted in.
func withConsentGeneration(ctx context.Context, gen uint64) context.Context {
	return context.WithValue(ctx, consentGenKey{}, gen)
}

// requestAllowed is checked immediately before every EDSM request.
func (m *Manager) requestAllowed(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if gen, ok := ctx.Value(consentGenKey{}).(uint64); ok && gen != m.generation {
		return errStaleConsent
	}
	if !m.consentAllowsLocked() {
		return errStaleConsent
	}
	return nil
}

// SetOutcomeListener receives the HTTP status (0 for no reply) of every EDSM
// request sent, for EDSM public reference's service status.
func (m *Manager) SetOutcomeListener(f func(status int, message string)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onOutcome = f
}

func (m *Manager) reportOutcome(status int, message string) {
	m.mu.Lock()
	f := m.onOutcome
	m.mu.Unlock()
	if f != nil {
		f(status, message)
	}
}
