package providers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type oauthFlow struct {
	state, verifier, redirect, receiver, clientID string
	expires                                       time.Time
	generation                                    uint64
}

// Authorization outcomes of the owner's latest Frontier sign-in in this run
// (22 December): the setup and the launcher show a declined, failed or
// expired attempt instead of waiting. It carries no secret or account data.
const (
	AuthorizationPending   = "pending"
	AuthorizationConnected = "connected"
	AuthorizationDeclined  = "declined"
	AuthorizationFailed    = "failed"
	AuthorizationExpired   = "expired"
	// authorizationExchanging: the browser returned and the tokens are being
	// fetched; reported as pending.
	authorizationExchanging = "exchanging"
)

func (m *Manager) authorizationLocked() string {
	if m.authorization == authorizationExchanging {
		return AuthorizationPending
	}
	if m.authorization == AuthorizationPending {
		if m.oauth == nil || m.oauth.generation != m.states["frontier"].generation {
			return AuthorizationFailed // ended by a permission or commander change
		}
		if !m.opts.Now().Before(m.oauth.expires) {
			return AuthorizationExpired
		}
	}
	return m.authorization
}

func randomURL() (string, error) {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		return "", e
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
func (m *Manager) clientID() string {
	var local struct {
		ClientID string `json:"clientId"`
	}
	if raw, err := privatefs.Read(m.dir, "frontier-client.json"); err == nil {
		if json.Unmarshal(raw, &local) != nil || !validClientID(local.ClientID) {
			return ""
		}
		return local.ClientID
	} else if !os.IsNotExist(err) {
		return ""
	}
	if m.opts.FrontierClientID != "" {
		return m.opts.FrontierClientID
	}
	return FrontierClientID
}
func (m *Manager) BeginAuthorization(base string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.states["frontier"]
	if m.closed || (m.opts.RequireHistory && m.history == nil) {
		return "", errors.New("Provider service closed")
	}
	if m.blocked {
		return "", errors.New("Choose a commander in the launcher before connecting Frontier")
	}
	if m.clientID() == "" {
		return "", errors.New("Frontier developer application approval required")
	}
	// Explicit authorization may bind to a verified persisted profile after the
	// game has shut down. This does not establish a live journal identity or relax
	// Read/Observe attribution. Pending selection and a different live FID fail closed.
	if m.opts.RequireHistory && (m.accountFID == "" || (m.fid != "" && m.accountFID != m.fid) || (m.pinnedAccount != "" && m.pinnedAccount != m.accountFID)) {
		return "", errors.New("Select a verified commander in Journal & Commander before connecting Frontier")
	}
	if !s.config.Read || s.config.Paused {
		return "", errors.New("Enable Frontier read consent first")
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" {
		return "", errors.New("callback must use the existing loopback service")
	}
	state, err := randomURL()
	if err != nil {
		return "", err
	}
	verifier, err := randomURL()
	if err != nil {
		return "", err
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1024 || port > 65535 {
		return "", errors.New("Invalid loopback receiver port")
	}
	state = "erid1." + strconv.Itoa(port) + "." + state
	redirect := FrontierRedirectURI
	m.oauth = &oauthFlow{state: state, verifier: verifier, redirect: redirect, clientID: m.clientID(), receiver: base + "/owner/frontier-callback", expires: m.opts.Now().Add(5 * time.Minute), generation: s.generation}
	m.authorization = AuthorizationPending
	challenge := sha256.Sum256([]byte(verifier))
	q := url.Values{"audience": {"frontier"}, "scope": {"auth capi"}, "response_type": {"code"}, "client_id": {m.clientID()}, "code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"}, "state": {state}, "redirect_uri": {redirect}}
	return "https://auth.frontierstore.net/auth?" + q.Encode(), nil
}
func (m *Manager) CompleteAuthorization(ctx context.Context, redirect, state, code string) error {
	m.mu.Lock()
	s := m.states["frontier"]
	f := m.oauth
	if f == nil || subtle.ConstantTimeCompare([]byte(state), []byte(f.state)) != 1 || redirect != f.receiver || !m.opts.Now().Before(f.expires) || s.generation != f.generation || !s.config.Read || s.config.Paused || code == "" || len(code) > 2048 {
		m.mu.Unlock()
		return errors.New("Invalid or expired Frontier authorization; start again")
	}
	m.oauth = nil // single use
	m.authorization = authorizationExchanging
	generation := s.generation
	sessionCtx := s.ctx
	m.mu.Unlock()
	connected := false
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.oauth != nil {
			return // a newer attempt owns the outcome
		}
		m.authorization = AuthorizationFailed
		if connected {
			m.authorization = AuthorizationConnected
		}
	}()
	tokenCtx, cancel := context.WithTimeout(sessionCtx, 8*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, cancel)
	defer stop()
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {f.verifier}, "redirect_uri": {f.redirect}, "client_id": {f.clientID}}
	raw, status, err := m.request(withRequestTag(tokenCtx, "frontier", "token", false), "POST", "https://auth.frontierstore.net/token", "application/x-www-form-urlencoded", []byte(form.Encode()), "")
	if err != nil || status != 200 {
		return errors.New("Frontier token exchange failed; approval and registered callback must match")
	}
	err = m.storeTokens(raw, generation, nil)
	connected = err == nil
	return err
}

// errFrontierSuperseded: a renewal finished after the stored sign-in had
// already been replaced (a new authorization, or another renewal).
var errFrontierSuperseded = errors.New("A newer Frontier sign-in replaced this one")

// storeTokens saves a token reply. renewing is the credential a refresh
// started from; nil means a new authorization (code exchange), which
// starts a new chain and must verify its own commander through /profile
// before other account reads. A renewal keeps its chain's verification,
// and only if that chain is still the stored one: an outstanding refresh
// never overwrites a newer sign-in.
func (m *Manager) storeTokens(raw []byte, generation uint64, renewing *Credential) error {
	var t struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Type    string `json:"token_type"`
		Expires int    `json:"expires_in"`
	}
	if json.Unmarshal(raw, &t) != nil || t.Access == "" || len(t.Access) > 8192 || len(t.Refresh) > 8192 || !strings.EqualFold(t.Type, "Bearer") || t.Expires < 1 || t.Expires > 172800 {
		return errors.New("Invalid Frontier token response")
	}
	if t.Refresh == "" && renewing != nil {
		t.Refresh = renewing.RefreshToken
	}
	if t.Refresh == "" {
		return errors.New("Frontier did not provide a refresh token")
	}
	m.vaultMu.Lock()
	defer m.vaultMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.states["frontier"]
	if m.closed || generation != s.generation || !s.config.Read || s.config.Paused {
		return errors.New("Frontier consent was revoked")
	}
	next := map[string]Credential{}
	for k, v := range m.secrets {
		next[k] = v
	}
	renewed := Credential{JournalFID: m.accountFID, AccessToken: t.Access, RefreshToken: t.Refresh, ExpiresAt: m.opts.Now().Add(time.Duration(t.Expires) * time.Second)}
	current := m.secrets["frontier"]
	if renewing == nil {
		// A new authorization: a new chain, not yet verified.
		renewed.Chain = randomSessionID()
	} else {
		if current.RefreshToken != renewing.RefreshToken || current.Chain != renewing.Chain {
			return errFrontierSuperseded
		}
		renewed.Chain = current.Chain
		// 13 December: a renewal of the same chain keeps the commander
		// its profile verified for the same journal commander.
		if current.JournalFID != "" && current.JournalFID == m.accountFID {
			renewed.Commander = current.Commander
		}
	}
	next["frontier"] = renewed
	m.mu.Unlock()
	vaultErr := m.opts.Vault.Save(next)
	m.mu.Lock()
	if vaultErr != nil {
		return errors.New("Cannot save Frontier tokens in OS vault")
	}
	m.secrets = next
	return nil
}

// A public client ID is configurable locally, never supplied by paired displays.
func validClientID(v string) bool {
	if len(v) != 36 {
		return false
	}
	for i, c := range v {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
		} else if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func (m *Manager) CancelAuthorization(receiver, state string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.oauth
	if f == nil || f.receiver != receiver || subtle.ConstantTimeCompare([]byte(state), []byte(f.state)) != 1 {
		return errors.New("Invalid authorization state")
	}
	m.oauth = nil
	m.authorization = AuthorizationDeclined
	return nil
}

func (m *Manager) ConfigureFrontierClient(id string) error {
	if !validClientID(id) {
		return errors.New("Enter the registered public client UUID, never a shared secret")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	raw, _ := json.Marshal(map[string]string{"clientId": id})
	if e := privatefs.Write(m.dir, "frontier-client.json", raw); e != nil {
		return errors.New("Cannot save private Frontier client settings")
	}
	m.oauth = nil
	return nil
}

func (m *Manager) verifyFrontierAccount(generation uint64, name, chain string) error {
	m.vaultMu.Lock()
	defer m.vaultMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.states["frontier"].generation != generation || name == "" || m.name != name || m.accountFID != m.fid {
		return errors.New("Frontier account changed during verification")
	}
	// The profile verifies only the sign-in it was read with.
	if m.secrets["frontier"].Chain != chain {
		return errors.New("Frontier sign-in changed during verification")
	}
	next := map[string]Credential{}
	for k, c := range m.secrets {
		next[k] = c
	}
	c := next["frontier"]
	c.Commander = name
	c.JournalFID = m.accountFID
	next["frontier"] = c
	m.mu.Unlock()
	e := m.opts.Vault.Save(next)
	m.mu.Lock()
	if e != nil {
		return errors.New("Cannot persist verified Frontier association")
	}
	m.secrets = next
	return nil
}

// frontierAccess returns a current Frontier credential, renewing the access
// token at most once for concurrent callers. Frontier replaces the refresh
// token on every renewal (oAuth2 notes), so two renewals with the same
// refresh token would invalidate the sign-in.
func (m *Manager) frontierAccess(ctx context.Context, generation uint64) (Credential, error) {
	m.frontierRefresh.Lock()
	defer m.frontierRefresh.Unlock()
	m.mu.Lock()
	cred := m.secrets["frontier"]
	m.mu.Unlock()
	if cred.AccessToken == "" || cred.RefreshToken == "" {
		return cred, errors.New("Frontier is not connected")
	}
	if m.opts.Now().Before(cred.ExpiresAt.Add(-30 * time.Second)) {
		return cred, nil // current, or renewed by a concurrent caller
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {cred.RefreshToken}, "client_id": {m.clientID()}}
	raw, status, err := m.request(withRequestTag(ctx, "frontier", "token", false), "POST", "https://auth.frontierstore.net/token", "application/x-www-form-urlencoded", []byte(form.Encode()), "")
	if err != nil || status != 200 {
		return cred, errors.New("Frontier did not renew the sign-in")
	}
	if err := m.storeTokens(raw, generation, &cred); err != nil {
		if errors.Is(err, errFrontierSuperseded) {
			m.mu.Lock()
			newer := m.secrets["frontier"]
			m.mu.Unlock()
			if m.opts.Now().Before(newer.ExpiresAt.Add(-30 * time.Second)) {
				return newer, nil
			}
		}
		return cred, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.secrets["frontier"], nil
}
