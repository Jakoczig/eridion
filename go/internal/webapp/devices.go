package webapp

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"math/big"
	"net"
	"strings"
	"time"
	"unicode"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"github.com/Jakoczig/eridion/go/internal/remotetls"
)

type device struct {
	Account string    `json:"account,omitempty"`
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Expires time.Time `json:"expires"`
	Hash    string    `json:"hash"`
}
type remoteState struct {
	Account string   `json:"account,omitempty"`
	Version int      `json:"version"`
	Enabled bool     `json:"enabled"`
	Active  bool     `json:"active"`
	Address string   `json:"address"`
	Port    int      `json:"port"`
	Devices []device `json:"devices"`
}
type pairingCode struct {
	Hash    string
	Expires time.Time
}

const pairingAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

func newPairingCode() (string, error) {
	var code [6]byte
	for i := range code {
		// rand.Int uses rejection sampling, with no modulo bias.
		n, err := rand.Int(rand.Reader, big.NewInt(32))
		if err != nil {
			return "", err
		}
		code[i] = pairingAlphabet[n.Int64()]
	}
	return string(code[:]), nil
}

func randomToken(size int) (string, error) {
	bytes := make([]byte, size)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
func tokenHash(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}
func validName(name string) bool {
	if len(name) == 0 || len(name) > 80 {
		return false
	}
	for _, char := range name {
		if unicode.IsControl(char) {
			return false
		}
	}
	return true
}

func (m *remoteManager) load() error {
	raw, err := privatefs.Read(m.dir, "remote.json")
	if errors.Is(err, fs.ErrNotExist) {
		for _, name := range []string{"tls.initialized", "tls.json"} {
			if _, e := privatefs.Read(m.dir, name); !errors.Is(e, fs.ErrNotExist) {
				return errors.New("remote settings are missing from an initialized profile")
			}
		}
		m.state = remoteState{Version: 1}
		return m.saveLocked()
	}
	if err != nil {
		return err
	}
	if json.Unmarshal(raw, &m.state) != nil || (m.state.Version != 1 && m.state.Version != 2) || len(m.state.Devices) > 32 || (m.state.Version == 2 && len(m.state.Account) != 64) {
		return errors.New("invalid remote settings")
	}
	m.legacyGrants = m.state.Version == 1 && m.state.Account == "" && len(m.state.Devices) > 0
	seen := map[string]bool{}
	for _, d := range m.state.Devices {
		if len(d.Hash) != 64 || len(d.ID) != 32 || !validName(d.Name) || seen[d.ID] || (d.Account != "" && len(d.Account) != 64) {
			return errors.New("invalid device state")
		}
		seen[d.ID] = true
		if d.Account == "" {
			m.notice = "Legacy display grants need a verified single-account association or new owner-issued pairing. Ambiguous grants remain stored but inactive; re-pair or revoke them in Remote Displays."
		}
	}
	if m.state.Enabled && (!validAddress(m.state.Address) || m.state.Port < 0 || m.state.Port > 65535 || (m.state.Port < 1024 && !(m.state.Port == 0 && net.ParseIP(m.state.Address).IsLoopback()))) {
		return errors.New("invalid saved remote endpoint")
	}
	// Validate initialized identity without creating keys, renewing certificates,
	// changing the crash latch, or rewriting a damaged file.
	required := m.state.Enabled || m.state.Address != "" || len(m.state.Devices) > 0
	for _, name := range []string{"tls.initialized", "tls.json"} {
		if _, e := privatefs.Read(m.dir, name); !errors.Is(e, fs.ErrNotExist) {
			required = true
		}
	}
	if required {
		if err := remotetls.ValidateStored(m.dir, m.now()); err != nil {
			return err
		}
	}
	if m.state.Active {
		m.state.Enabled = false
		m.state.Active = false
		m.state.Devices = nil
		m.notice = "Previous remote session ended unexpectedly. Enable and pair devices again."
		return m.saveLocked()
	}
	return nil
}
func (m *remoteManager) saveLocked() error {
	raw, err := json.Marshal(m.state)
	if err != nil {
		return err
	}
	name := "remote.json"
	if m.lan {
		name = "lan-remote.json"
	}
	return privatefs.Write(m.dir, name, raw)
}
func (m *remoteManager) findLocked(token string) (device, bool) {
	// The journal-free legacy shell has no commander projections to disclose.
	// Starting the journal-enabled app always requires identity proof instead.
	shellOnly := m.server != nil && m.server.game == nil
	if len(token) != 64 || m.fault || m.closed || !m.state.Enabled || (m.legacyGrants && m.state.Account == "" && !shellOnly) {
		return device{}, false
	}
	hash := tokenHash(token)
	for _, d := range m.state.Devices {
		if d.Hash == hash && d.Account == m.state.Account && m.now().Before(d.Expires) {
			return d, true
		}
	}
	return device{}, false
}
func (m *remoteManager) pruneLocked() {
	now := m.now()
	live := m.state.Devices[:0]
	for _, d := range m.state.Devices {
		if now.Before(d.Expires) {
			live = append(live, d)
		}
	}
	m.state.Devices = live
}
func (m *remoteManager) pairLocked(code, name string) (string, error) {
	now := m.now()
	if m.attemptStart.IsZero() || now.Sub(m.attemptStart) >= time.Minute {
		m.attemptStart = now
		m.attempts = 0
	}
	m.attempts++
	if m.attempts > 10 {
		return "", errors.New("pairing temporarily limited")
	}
	// Check the ASCII alphabet before Unicode case folding (e.g. long-s -> S).
	if len(code) != 6 || strings.Trim(code, pairingAlphabet+strings.ToLower(pairingAlphabet)) != "" {
		return "", errors.New("invalid or expired pairing code")
	}
	code = strings.ToUpper(code)
	if !m.state.Enabled || m.fault || m.pairing == nil || !now.Before(m.pairing.Expires) || subtle.ConstantTimeCompare([]byte(tokenHash(code)), []byte(m.pairing.Hash)) != 1 || !validName(name) {
		return "", errors.New("invalid or expired pairing code")
	}
	m.pruneLocked()
	if len(m.state.Devices) >= 32 {
		return "", errors.New("device limit reached")
	}
	token, err := randomToken(32)
	if err != nil {
		return "", err
	}
	id, err := randomToken(16)
	if err != nil {
		return "", err
	}
	m.pairing = nil
	m.state.Devices = append(m.state.Devices, device{Account: m.state.Account, ID: id, Name: name, Expires: now.Add(12 * time.Hour), Hash: tokenHash(token)})
	if err = m.saveLocked(); err != nil {
		m.failLocked()
		return "", errors.New("cannot persist device access")
	}
	return token, nil
}

// Called before selected-account projections are published while no default
// commander is resolved (journal-active fallback). Existing grants remain
// stored for their original commander; a fallback switch cannot move a grant.
func (m *remoteManager) selectAccount(fid string, verifiedSingle ...bool) {
	m.switchAccount(fid, len(verifiedSingle) == 1 && verifiedSingle[0], false)
}

// hostSelectAccount applies a host-authorized commander (launcher selection
// or resolved default). Every trusted display follows it without re-pairing:
// grants bound to any verified commander move to the new one, while open
// sockets are still closed so nothing delivered or requested under the old
// commander survives. Grants of unknown ownership stay quarantined.
func (m *remoteManager) hostSelectAccount(fid string, verifiedSingle bool) {
	m.switchAccount(fid, verifiedSingle, true)
}

func (m *remoteManager) switchAccount(fid string, verified, host bool) {
	if fid == "" {
		return
	}
	scope := tokenHash(fid)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fault || m.closed {
		return
	}
	if m.lan {
		if m.state.Account != scope {
			m.state.Account = scope
			m.state.Version = 2
			m.dropLocked("")
			if err := m.saveLocked(); err != nil {
				m.failLocked()
			}
		}
		return
	}
	moved := false
	if host {
		for i := range m.state.Devices {
			if a := m.state.Devices[i].Account; a != "" && a != scope {
				m.state.Devices[i].Account = scope
				moved = true
			}
		}
	}
	if m.state.Account == scope {
		// Same commander: only a stranded grant can need persisting.
		if moved {
			if e := m.saveLocked(); e != nil {
				m.failLocked()
			}
		}
		return
	}
	initialBinding := m.state.Account == ""
	legacySafe := !m.legacyGrants || verified
	if initialBinding && legacySafe {
		for i := range m.state.Devices {
			if m.state.Devices[i].Account == "" {
				m.state.Devices[i].Account = scope
			}
		}
	}
	m.state.Version = 2
	m.state.Account = scope
	// Only current-process grants or a proven single-account legacy profile can
	// inherit initial binding. Unknown legacy ownership is never inferred by FID order.
	if initialBinding && !legacySafe {
		m.notice = "Legacy paired devices are inactive because their original commander is ambiguous. Generate a new pairing code for the selected commander; old trust metadata is retained and may be revoked."
	}
	if !initialBinding || !legacySafe {
		m.pairing = nil
		for conn := range m.connections {
			conn.CloseNow()
		}
	}
	if e := m.saveLocked(); e != nil {
		m.failLocked()
	}
}
