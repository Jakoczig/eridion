package providers

import (
	"context"
	"errors"
	"strconv"
)

// One EDSM public permission (19 December, maintainer request). The system
// map's EDSM lookups (internal/community) had their own switch beside the
// EDSM public reference provider, although both send a system name and the
// network address to the same public EDSM endpoints within the same "edsm"
// request budget. EDSM public reference's Read permission now controls both;
// the host keeps the map lookups in step with it (webapp/edsm_reference.go).
const EDSMReferenceID = "edsm-reference"

// ReadConsent reports the active account's stored Read permission for id
// (not paused). Unlike ReadEnabled it ignores a transient wait for the
// commander, so following it never rewrites a dependent setting.
func (m *Manager) ReadConsent(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.states[id]
	return s != nil && s.config.Read && !s.config.Paused
}

// SetReadConsent changes only the Read permission of id.
func (m *Manager) SetReadConsent(id string, read bool) error {
	m.mu.Lock()
	s := m.states[id]
	if s == nil {
		m.mu.Unlock()
		return errors.New("unknown provider")
	}
	c := s.config
	c.Categories = append([]string(nil), c.Categories...)
	m.mu.Unlock()
	c.Read = read
	if read {
		c.Paused = false
	}
	return m.Configure(id, c)
}

// MergeEDSMMapConsent is the one-time merge of the map's EDSM switch into
// EDSM public reference's Read permission, for the active account and every
// stored one. It never widens a permission: Read stays on only where the map
// lookups were also allowed, and the map lookups stay on only where Read was
// on. changed reports whether either side lost a permission somewhere, so the
// launcher can say so once.
func (m *Manager) MergeEDSMMapConsent(mapEnabled bool) (changed bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	defer m.consentChangedLocked()
	if m.closed {
		return false, errors.New("Provider service closed")
	}
	merge := func(c storedConfig, present bool) (storedConfig, bool) {
		on := present && c.Read && !c.Paused
		if on && !mapEnabled {
			c.Read = false
			return c, true
		}
		return c, on != mapEnabled
	}
	// The active account's permissions are in the provider states; with no
	// active account they are empty and not anyone's.
	if s := m.states[EDSMReferenceID]; s != nil && m.accountFID != "" {
		next, lost := merge(storedConfig{Config: s.config}, true)
		changed = changed || lost
		if next.Read != s.config.Read {
			s.cancel()
			s.ctx, s.cancel = context.WithCancel(m.ctx)
			s.generation++
			s.queue = nil
			s.snapshot = nil
			s.config = next.Config
		}
	}
	active := ""
	if m.accountFID != "" {
		active = hash(m.accountFID)
	}
	for account, configs := range m.accountConfigs {
		if account == active {
			continue
		}
		c, present := configs[EDSMReferenceID]
		next, lost := merge(c, present)
		changed = changed || lost
		if present && next.Read != c.Read {
			configs[EDSMReferenceID] = next
		}
	}
	if err = m.saveLocked(); err != nil {
		return changed, err
	}
	return changed, nil
}

// SetConsentNotice shows a one-line notice on id's settings until its
// permission next changes ("" clears it).
func (m *Manager) SetConsentNotice(id, text string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.consentNotice == nil {
		m.consentNotice = map[string]string{}
	}
	if text == "" {
		delete(m.consentNotice, id)
	} else {
		m.consentNotice[id] = text
	}
}

// ReadConsentKey reports whether id may be read now for the active
// commander, and a key that changes with every permission or commander
// change (21 December, review). The system map's EDSM lookups check it when
// a lookup is admitted and again before each request, so a lookup admitted
// under an earlier permission or commander never sends anything.
func (m *Manager) ReadConsentKey(id string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.states[id]
	ok := !m.closed && !m.blocked && s != nil && s.config.Read && !s.config.Paused
	return strconv.FormatUint(m.consentEpoch, 10), ok
}

// OnConsentChange is told (asynchronously) after every permission or
// commander change, so dependent lookups are re-admitted at once.
func (m *Manager) OnConsentChange(f func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onConsent = f
}

// consentChangedLocked (caller holds mu): a new consent epoch.
func (m *Manager) consentChangedLocked() {
	m.consentEpoch++
	if f := m.onConsent; f != nil {
		go f()
	}
}
