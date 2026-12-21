package providers

import "errors"

// Configuration identity versus live publication identity (23 December,
// physical acceptance: Write permissions failed with "Selected account
// differs from live journal" while the game was closed, because the live
// commander is cleared by Shutdown).
//
// Upload consent belongs to the verified selected local commander (the
// account the owner chose; ActivateAccount accepts only a commander verified
// in the local journal). It can be given while the game is closed. A running
// game with another commander is a genuine mismatch and stays refused. The
// publication boundaries are unchanged: an upload is admitted only when the
// live commander's identity equals the consent's (Observe), within a game
// session the owner shared (publication_session.go); nothing is shared
// automatically and history is never replayed.

// Publication identity states, for the launcher and diagnostics.
const (
	IdentityMatching   = "matching"    // live commander is the selected commander
	IdentityNoLive     = "no_live"     // game closed or no commander loaded yet
	IdentityMismatch   = "mismatch"    // live commander differs from the selected one
	IdentityNoSelected = "no_selected" // no commander chosen yet
)

var errIdentityMismatch = errors.New("The game is running with another commander than the selected one; upload consent cannot be changed here")

// consentIdentityLocked is the commander identity upload consent is stored
// for (caller holds mu).
func (m *Manager) consentIdentityLocked() (string, error) {
	switch m.publicationIdentityLocked() {
	case IdentityNoSelected:
		if m.identity != "" && !m.blocked {
			return m.identity, nil // no selection: the verified live commander
		}
		return "", errors.New("Choose your commander in the launcher before allowing uploads")
	case IdentityMismatch:
		return "", errIdentityMismatch
	}
	return hash(m.accountFID), nil
}

func (m *Manager) publicationIdentityLocked() string {
	switch {
	case m.blocked || m.accountFID == "":
		return IdentityNoSelected
	case m.fid == "" || m.identity == "":
		return IdentityNoLive
	case m.fid != m.accountFID:
		return IdentityMismatch
	}
	return IdentityMatching
}

// PublicationIdentity reports whether uploads could be admitted for the
// selected commander now, and if not, why (diagnostics, 23 December).
func (m *Manager) PublicationIdentity() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.publicationIdentityLocked()
}
