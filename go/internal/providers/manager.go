package providers

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Manager struct {
	// admission: publication gate counters (13 December, admission.go).
	admission                 admissionState
	spanshPlan                *spanshPlanRun
	gameplayReads             map[gameplayReadKey]*gameplayRead
	gameplayWaiters           map[gameplayDisplayKey]bool
	gameplayGoals             *Snapshot
	gameplayGoalsKey          gameplayReadKey
	goalsAttempt              time.Time         // the host's last scheduled global goals read
	consentNotice             map[string]string // one-line notices until the permission changes (EDSM merge)
	outcomeSeq                uint64            // orders service outcomes of this run
	consentEpoch              uint64            // changes with every permission or commander change
	onConsent                 func()
	galnet                    galnetCache
	accountFID, pinnedAccount string
	// blocked is the explicit "no commander chosen yet" state: no account
	// namespace, observation, upload, read or authorization runs until the
	// launcher (or single-commander adoption) pins a real commander.
	blocked bool
	// sessionCash/sessionLoan are the current session's witnessed LoadGame
	// Credits and Loan (Task 8 / F10); empty when unknown.
	sessionCash, sessionLoan json.Number
	accountConfigs           map[string]map[string]storedConfig
	hostCooldown             map[string]time.Time
	station                  stationSession
	history                  *history.Store
	fid                      string
	vaultMu                  sync.Mutex
	// frontierRefresh serializes Frontier token renewals.
	frontierRefresh                                sync.Mutex
	sourceFile                                     string
	sourceSequence                                 uint64
	client                                         *http.Client
	identityRefusal, identityRefusalAt             string
	mu                                             sync.Mutex
	ctx                                            context.Context
	cancel                                         context.CancelFunc
	wg                                             sync.WaitGroup
	dir                                            string
	opts                                           Options
	states                                         map[string]*providerState
	secrets                                        map[string]Credential
	ledger                                         map[string]int64
	uploader                                       string
	notice                                         string
	identity, name, gameVersion, gameBuild, system string
	position                                       []any
	address                                        any
	odyssey                                        bool
	// gameFlags are LoadGame's Horizons and Odyssey values, present only
	// when LoadGame carried them (EDDN: never send a flag that is unknown).
	gameFlags map[string]bool
	// shipID is the current ship's ShipID (EDSM transient state).
	shipID any
	// edsmDiscard is EDSM's current list of discarded journal events
	// (GET /api-journal-v1/discard), read at most daily.
	edsmDiscard   map[string]bool
	edsmDiscardAt time.Time
	layers        Layers
	oauth         *oauthFlow
	authorization string // outcome of the latest Frontier sign-in
	closed        bool

	// Diagnostics (G4H): newest request success/failure per provider and the
	// last owner-initiated connection test.
	outcomes map[string]*[2]*serviceOutcome
	tests    map[string]ServiceTest

	// session: the owner-attested live game session and the provider clock
	// comparison (publication_session.go).
	session sessionState
	// beforeSend runs between the last queue decision and the final
	// authorization check (tests: a revocation at that moment).
	beforeSend func(id string)
}

func New(parent context.Context, dir string, opts Options) *Manager {
	ctx, cancel := context.WithCancel(parent)
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Vault == nil {
		opts.Vault = newVault(dir)
	}
	opts.Vault = &scopedVault{backing: opts.Vault}
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if opts.Client != nil {
		client.Transport = opts.Client.Transport
	} else {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.Proxy = nil
		tr.ForceAttemptHTTP2 = false
		tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		tr.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
		client.Transport = tr
	}
	m := &Manager{client: client, ctx: ctx, cancel: cancel, dir: dir, opts: opts, states: map[string]*providerState{}, secrets: map[string]Credential{}, ledger: map[string]int64{}}
	for _, id := range ids {
		c, k := context.WithCancel(ctx)
		m.states[id] = &providerState{wake: make(chan struct{}, 1), ctx: c, cancel: k, counts: map[string]uint64{}}
	}
	var disk providerDisk
	if b, e := privatefs.Read(dir, "providers.json"); e == nil {
		if json.Unmarshal(b, &disk) != nil || len(disk.Ledger) > 4096 || len(disk.Accounts) > 64 {
			m.notice = "Invalid provider state: all external access disabled; preserve providers.json for diagnosis."
		} else {
			m.accountConfigs = disk.Accounts
			if m.accountConfigs == nil {
				m.accountConfigs = map[string]map[string]storedConfig{}
			}
			if disk.ActiveAccount != "" {
				m.accountConfigs[disk.ActiveAccount] = disk.Providers
			}
			m.ledger = disk.Ledger
			if m.ledger == nil {
				m.ledger = map[string]int64{}
			}
			m.uploader = disk.Uploader
			for id, c := range disk.Providers {
				if s := m.states[id]; s != nil && m.validConfig(id, c.Config) == nil {
					c.Config.CommanderHash = c.Identity
					s.config = c.Config
				}
			}
		}
	} else if !os.IsNotExist(e) {
		m.notice = "Provider storage unavailable; external access disabled."
	}
	if c, e := opts.Vault.Load(); e == nil && c != nil {
		m.secrets = c
	} else if e != nil {
		m.notice = "Credential vault unavailable. Windows uses DPAPI; Linux requires an unlocked Secret Service and secret-tool."
		diaglog.Warn("provider.vault", "Credential vault unavailable; external access disabled", "error", e)
	}
	stored := []string{}
	for id, c := range m.secrets {
		if c.APIKey != "" || c.RefreshToken != "" {
			stored = append(stored, id)
		}
	}
	diaglog.Info("provider.credentials", "Stored provider credentials loaded", "providers", stored)
	if !publicationAvailable() {
		diaglog.Info("publication.boundary", PublicationUnavailable)
	}
	if len(m.uploader) != 32 {
		b := make([]byte, 16)
		if _, err := rand.Read(b); err == nil {
			m.uploader = hex.EncodeToString(b)
		}
	}
	if m.notice != "" {
		for _, s := range m.states {
			s.config = Config{}
		}
	}
	if !opts.Manual {
		for _, id := range ids {
			m.wg.Add(1)
			go m.worker(id)
		}
	}
	return m
}
func (m *Manager) cap(id string) Capability {
	for _, c := range capabilities() {
		if c.ID == id {
			c.Evidence = "Contract-fixture tested; live authentication/publication acceptance not established"
			if id == "inara" && m.inaraAppName() == InaraApplicationName {
				c.Gate = ""
			}
			if id == "frontier" && (m.opts.FrontierClientID != "" || FrontierClientID != "") {
				c.Gate = ""
			}
			return c
		}
	}
	return Capability{}
}

func (m *Manager) validConfig(id string, c Config) error {
	cap := m.cap(id)
	if cap.ID == "" || len(c.Categories) > 16 || c.Subscribe {
		return errors.New("unsupported provider or subscription")
	}
	for _, cat := range c.Categories {
		if !slices.Contains(cap.Upload, cat) {
			return errors.New("unsupported upload category")
		}
	}
	if (c.Read || c.Upload) && cap.Gate != "" {
		return errors.New(cap.Gate)
	}
	if c.Read && len(cap.Read) == 0 || c.Upload && (len(cap.Upload) == 0 || len(c.Categories) == 0) {
		return errors.New("explicit supported category required")
	}
	return nil
}
func (m *Manager) saveLocked() error {
	b, e := m.saveDiskLocked()
	if e != nil {
		return e
	}
	return m.persistConsentLocked(b)
}
func (m *Manager) persistConsentLocked(b []byte) error {
	if m.history != nil {
		return m.history.SaveProviderConsent(b)
	}
	if m.opts.RequireHistory {
		return errors.New("Database consent is not ready")
	}
	return privatefs.Write(m.dir, "providers.json", b)
}
func (m *Manager) Configure(id string, c Config) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	defer m.consentChangedLocked() // also after a persistence failure
	if m.closed || (m.opts.RequireHistory && m.history == nil) {
		return errors.New("Provider service or database consent unavailable")
	}
	s := m.states[id]
	if s == nil {
		return errors.New("unknown provider")
	}
	if err := m.validConfig(id, c); err != nil {
		return err
	}
	if c.Upload {
		identity, err := m.consentIdentityLocked()
		if err != nil {
			return err
		}
		c.CommanderHash = identity
	}
	selectedFID := m.accountFID
	if selectedFID == "" {
		selectedFID = m.fid
	}
	if m.history != nil && selectedFID != "" {
		if err := m.history.CancelCandidates(selectedFID, id); err != nil {
			return errors.New("Could not cancel durable queue")
		}
	}
	s.cancel()
	s.ctx, s.cancel = context.WithCancel(m.ctx)
	s.generation++
	s.queue = nil
	s.config = c
	select {
	case s.wake <- struct{}{}:
	default:
	}
	s.snapshot = nil
	delete(m.consentNotice, id)
	if id == "edastro" && !c.Read {
		m.layers = Layers{}
	}
	if err := m.saveLocked(); err != nil {
		s.cancel()
		s.config = Config{}
		s.lastError = "Cannot persist consent; provider disabled"
		return errors.New(s.lastError)
	}
	m.notice = ""
	return nil
}
func (m *Manager) SetCredential(id string, c Credential) error {
	m.vaultMu.Lock()
	defer m.vaultMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || (m.opts.RequireHistory && m.history == nil) {
		return errors.New("Provider service or database consent unavailable")
	}
	if id != "edsm" && id != "inara" {
		return errors.New("provider does not accept personal API keys")
	}
	if len(c.APIKey) > 512 || len(c.Commander) > 80 || strings.ContainsAny(c.APIKey+c.Commander, "\r\n\x00") {
		return errors.New("invalid credential")
	}
	if c.AccessToken != "" || c.RefreshToken != "" {
		return errors.New("OAuth tokens are server-owned")
	}
	next := map[string]Credential{}
	for k, v := range m.secrets {
		next[k] = v
	}
	c.JournalFID = m.accountFID
	next[id] = c
	m.mu.Unlock()
	vaultErr := m.opts.Vault.Save(next)
	m.mu.Lock()
	if vaultErr != nil {
		diaglog.Warn("provider.credentials", "Credential could not be stored in the OS vault", "provider", id, "error", vaultErr)
		return errors.New("Cannot store credential in OS vault; no key was accepted")
	}
	diaglog.Info("provider.credentials", "Credential stored", "provider", id, "apiKeyPresent", c.APIKey != "", "accountNamePresent", c.Commander != "")
	m.secrets = next
	s := m.states[id]
	s.cancel()
	s.ctx, s.cancel = context.WithCancel(m.ctx)
	s.generation++
	s.queue = nil
	return nil
}
func (m *Manager) Disconnect(id string, remove bool) error {
	if err := m.Configure(id, Config{Paused: true}); err != nil {
		return err
	}
	if remove {
		m.vaultMu.Lock()
		defer m.vaultMu.Unlock()
		m.mu.Lock()
		defer m.mu.Unlock()
		if _, exists := m.secrets[id]; !exists {
			return nil
		}
		next := map[string]Credential{}
		for k, v := range m.secrets {
			if k != id {
				next[k] = v
			}
		}
		m.mu.Unlock()
		vaultErr := m.opts.Vault.Save(next)
		m.mu.Lock()
		if vaultErr != nil {
			return errors.New("vault deletion failed")
		}
		m.secrets = next
	}
	return nil
}

// ReadEnabled gates reuse of cached provider observations after consent changes.
func (m *Manager) ReadEnabled(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	state := m.states[id]
	return !m.closed && !m.blocked && state != nil && state.config.Read && !state.config.Paused
}

func (m *Manager) Status() []Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Status{}
	for _, id := range ids {
		s := m.states[id]
		state := "disabled"
		if m.cap(id).Gate != "" {
			state = "approval_needed"
		} else if s.config.Paused {
			state = "paused"
		} else if s.config.Read || s.config.Upload {
			state = "configured_live_unverified"
		}
		if s.lastSuccess != "" && (s.config.Read || s.config.Upload) && !s.config.Paused && m.cap(id).Gate == "" {
			state = "last_request_succeeded"
		}
		if s.noNewLast && s.config.Upload && !s.config.Paused && m.cap(id).Gate == "" {
			state = "no_new_observations"
		}
		if m.notice != "" {
			state = "storage_warning"
		}
		if m.blocked {
			state = "awaiting_commander"
		}
		counts := map[string]uint64{}
		for k, v := range s.counts {
			counts[k] = v
		}
		cfg := s.config
		cfg.Categories = slices.Clone(cfg.Categories)
		var snapshot *Snapshot
		if s.snapshot != nil {
			copy := *s.snapshot
			copy.ActiveCommander = copy.commanderHash != "" && copy.commanderHash == m.identity
			copy.Facts = slices.Clone(copy.Facts)
			snapshot = &copy
		}
		retry := ""
		if s.next.After(m.opts.Now()) {
			retry = s.next.UTC().Format(time.RFC3339)
		}
		publication := len(m.cap(id).Upload) == 0 || publicationAvailable()
		notice := ""
		if !publication {
			notice = PublicationUnavailable
		} else if len(m.cap(id).Upload) > 0 {
			notice = m.sessionNoticeLocked()
		}
		authorization := ""
		if id == "frontier" {
			authorization = m.authorizationLocked()
		}
		out = append(out, Status{Authorization: authorization, PublicationAvailable: publication, PublicationNotice: notice, ConsentNotice: m.consentNotice[id], Capability: m.cap(id), Config: cfg, State: state, CredentialStored: m.secrets[id].APIKey != "" || m.secrets[id].RefreshToken != "", Queue: len(s.queue), Sent: s.sent, NoNewObservations: s.noNewObservations, Dropped: s.dropped, LastSuccess: s.lastSuccess, LastError: strings.TrimSpace(m.notice + " " + s.lastError), RetryAt: retry, Counts: counts, Snapshot: snapshot})
	}
	return out
}
func (m *Manager) Close() {
	m.vaultMu.Lock()
	defer m.vaultMu.Unlock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	m.cancel()
	for _, s := range m.states {
		s.cancel()
		s.queue = nil
	}
	m.mu.Unlock()
	m.wg.Wait()
	m.client.CloseIdleConnections()
}
func object(b []byte) map[string]any {
	if len(b) > 2<<20 {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v map[string]any
	if d.Decode(&v) != nil || d.Decode(new(any)) != io.EOF {
		return nil
	}
	return v
}
func hash(s string) string { x := sha256.Sum256([]byte(s)); return hex.EncodeToString(x[:]) }
func text(v any) string {
	s, _ := v.(string)
	if len(s) > 128 || strings.ContainsAny(s, "\r\n\x00") {
		return ""
	}
	return s
}
func (m *Manager) Observe(e journal.Event, phase journal.Phase) {
	if len(e.Raw) > 256<<10 {
		return
	}
	v := object(e.Raw)
	if v == nil {
		return
	}
	if e.Type == "LoadGame" && e.FID != "" && phase == journal.Live {
		m.mu.Lock()
		pin, blocked := m.pinnedAccount, m.blocked
		m.mu.Unlock()
		if !blocked && (pin == "" || pin == e.FID) {
			m.activateObservedAccount(e.FID)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	if e.Position.Sequence != 0 {
		if e.Type != "Fileheader" && m.sourceSequence != 0 && (e.Position.FileID != m.sourceFile || e.Position.Sequence != m.sourceSequence+1) {
			m.identity = ""
			m.station = stationSession{}
			m.fid = ""
			m.name = ""
			m.sessionCash, m.sessionLoan = "", ""
			m.system = ""
			m.position = nil
			m.address = nil
		}
		m.sourceFile = e.Position.FileID
		m.sourceSequence = e.Position.Sequence
	}
	m.observeSessionLocked(e, phase, v)
	m.stationEventLocked(e, phase, v)
	if e.Type == "Fileheader" {
		m.gameFlags, m.shipID = nil, nil
		m.identity = ""
		m.fid = ""
		m.name = ""
		m.sessionCash, m.sessionLoan = "", ""
		m.system = ""
		m.position = nil
		m.address = nil
		m.gameVersion = e.GameVersion
		m.gameBuild = e.GameBuild
		return
	}
	if e.Type == "LoadGame" {
		m.identity = ""
		m.fid = ""
		m.name = ""
		if e.FID != "" {
			m.identity = hash(e.FID)
			m.fid = e.FID
			m.name = text(v["Commander"])
		}
		m.sessionCash, m.sessionLoan = "", ""
		if cash, ok := v["Credits"].(json.Number); ok && e.FID != "" && validID(cash) {
			if loan, ok := v["Loan"].(json.Number); ok && validID(loan) {
				m.sessionCash, m.sessionLoan = cash, loan
			}
		}
		m.odyssey, _ = v["Odyssey"].(bool)
		m.gameFlags = map[string]bool{}
		if b, ok := v["Horizons"].(bool); ok {
			m.gameFlags["horizons"] = b
		}
		if b, ok := v["Odyssey"].(bool); ok {
			m.gameFlags["odyssey"] = b
		}
		m.shipID = nil
		if validID(v["ShipID"]) {
			m.shipID = v["ShipID"]
		}
		return
	}
	if (e.Type == "Loadout" || e.Type == "ShipyardSwap") && validID(v["ShipID"]) {
		m.shipID = v["ShipID"]
	}
	if e.Type == "Shutdown" {
		m.identity = ""
		m.fid = ""
		m.sessionCash, m.sessionLoan = "", ""
		return
	}
	if e.Type == "FSDJump" || e.Type == "Location" || e.Type == "CarrierJump" {
		m.system = text(v["StarSystem"])
		m.position = nil
		m.address = nil
		if validPosition(v["StarPos"]) {
			m.position = v["StarPos"].([]any)
			m.address = v["SystemAddress"]
		}
	}
	if !publicationAvailable() && phase == journal.Live && diaglog.Enabled(slog.LevelDebug) {
		for _, id := range ids {
			if st := m.states[id]; st.config.Upload && slices.Contains(st.config.Categories, category(id, e.Type)) {
				if n, ok := suppressedOnce(id + "/" + e.Type); ok {
					diaglog.Debug("publication.suppressed", "Event not queued: automatic publication is switched off", "provider", id, "event", e.Type, "sinceLastLog", n)
				}
			}
		}
	}
	// 13 December: every gate below names its reason for each recipient
	// with upload consent that publishes this event type (admission.go).
	// Replayed records and event types no consenting recipient publishes
	// are not counted.
	consented := func(id string) bool { s := m.states[id]; return s != nil && s.config.Upload }
	relevant := false
	for _, id := range ids {
		if consented(id) && publishes(id, e.Type) {
			relevant = true
		}
	}
	refuse := func(reason string) {
		if !relevant || phase != journal.Live {
			return
		}
		for _, id := range ids {
			if consented(id) && publishes(id, e.Type) {
				m.noteAdmissionLocked(id, reason, e.Type, 1)
			}
		}
	}
	switch {
	case !publicationAvailable():
		refuse(AdmitUnavailable)
		return
	case m.blocked:
		refuse(AdmitBlocked)
		return
	case m.opts.RequireHistory && m.history == nil:
		refuse(AdmitNoHistory)
		return
	case phase != journal.Live:
		return
	case (m.pinnedAccount != "" && m.pinnedAccount != m.fid) || (m.accountFID != "" && m.accountFID != m.fid):
		refuse(AdmitCommanderMismatch)
		return
	case m.identity == "":
		refuse(AdmitNoCommander)
		return
	case !strings.HasPrefix(m.gameVersion, "4.") || strings.ContainsAny(strings.ToLower(m.gameVersion), "abcdefghijklmnopqrstuvwxyz"):
		refuse(AdmitGameVersion)
		return
	}
	// Owner-attested session (option B): only records appended after the
	// owner shared this game session.
	session, shared := m.sessionAllowsLocked(e, phase)
	if !shared {
		refuse(AdmitNoSharedSession)
		return
	}
	now := m.opts.Now()
	if attestationRequired {
		now, _ = m.trustedNowLocked()
	}
	age := now.Sub(e.Timestamp)
	if e.Timestamp.IsZero() || age < -5*time.Second || age > freshness {
		refuse(AdmitNotFresh)
		return
	}
	for _, id := range ids {
		s := m.states[id]
		if !s.config.Upload {
			continue // no upload consent: not a recipient
		}
		cat := category(id, e.Type)
		note := func(reason string) { m.noteAdmissionLocked(id, reason, e.Type, 1) }
		switch {
		case cat == "" || !publishes(id, e.Type):
			// 14 December: checked before the category consent, so an event
			// this recipient never takes is not reported as a category or
			// payload problem.
			if relevant {
				note(AdmitUnsupported)
			}
			continue
		case s.config.Paused:
			note(AdmitPaused)
			continue
		case s.config.CommanderHash != m.identity:
			note(AdmitOtherCommander)
			continue
		case m.cap(id).Gate != "":
			note(AdmitPolicyGate)
			continue
		case !slices.Contains(s.config.Categories, cat):
			note(AdmitCategory)
			continue
		case id == "edsm" && m.edsmDiscard[e.Type]:
			note(AdmitDiscarded) // EDSM currently discards this event type
			continue
		}
		candidateID := ""
		if m.history != nil {
			candidate, err := m.history.Candidate(m.fid, id, cat, e, phase, false, now)
			if err != nil {
				s.lastError = "Database publication authorization failed"
				note(AdmitAttribution)
				continue
			}
			if candidate.Status != "eligible" {
				note(policyReason(candidate.Reason))
				continue
			}
			candidateID = candidate.ID
		}
		cred := m.secrets[id]
		if (id == "edsm" || id == "inara") && (cred.APIKey == "" || cred.Commander != m.name || m.name == "") {
			s.lastError = "API key/account must match the active journal commander"
			note(AdmitCredentials)
			continue
		}
		body, endpoint, ct, err := m.encode(id, e, v, cred)
		if err != nil {
			if errors.Is(err, errUnsupportedEvent) {
				note(AdmitUnsupported)
				continue
			}
			s.lastError = "Event lacks required public fields; not queued"
			note(AdmitPayload)
			continue
		}
		key := hash(id + "/" + m.identity + "/" + string(e.Raw))
		if _, seen := m.ledger[key]; seen {
			note(AdmitDuplicate)
			continue
		}
		if slices.ContainsFunc(s.queue, func(q queued) bool { return q.key == key }) {
			note(AdmitDuplicate)
			continue
		}
		queuedBytes := len(body)
		for _, q := range s.queue {
			queuedBytes += len(q.body)
		}
		if len(s.queue) >= 64 || queuedBytes > 2<<20 {
			s.dropped++
			s.lastError = "Queue full (64 events / 2 MiB); newest event dropped"
			note(AdmitQueueFull)
			continue
		}
		if m.history != nil && candidateID != "" {
			// Durable claim of the logical record for this recipient
			// account, before it is queued: never sent twice.
			claimed, err := m.history.ClaimPublication(id, m.identity, logicalKey(id, m.identity, e.Raw), candidateID)
			if err != nil {
				s.lastError = "Cannot persist publication ledger"
				note(AdmitLedger)
				continue
			}
			if !claimed {
				_ = m.history.CandidateOutcome(candidateID, "held", "Already submitted to this recipient for this commander; not sent again")
				note(AdmitDuplicate)
				continue
			}
			if err := m.history.CandidateOutcome(candidateID, "queued", "Fresh authorized event queued"); err != nil {
				s.lastError = "Cannot persist publication queue"
				note(AdmitLedger)
				continue
			}
		} else if attestationRequired {
			note(AdmitNoHistory)
			continue
		}
		note(AdmitQueued)
		s.queue = append(s.queue, queued{candidateID: candidateID, key: key, category: cat, body: body, endpoint: endpoint, contentType: ct, generation: s.generation, session: session, observed: e.Timestamp})
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
}
func (m *Manager) dispatch(id string) {
	m.mu.Lock()
	s := m.states[id]
	if m.closed || s == nil || s.busy || !s.config.Upload || s.config.Paused || len(s.queue) == 0 || m.opts.Now().Before(s.next) {
		m.mu.Unlock()
		return
	}
	if !publicationAvailable() {
		// Final outbound boundary: queued work and retries never leave the
		// host in this build; they are held for review, never resent.
		diaglog.Warn("publication.held", "Queued uploads held at the publication boundary", "provider", id, "count", len(s.queue), "reason", publicationHeld)
		m.outcomeLocked(s.queue, "held", publicationHeld)
		s.queue = nil
		m.mu.Unlock()
		return
	}
	q := s.queue[0]
	if q.generation != s.generation {
		s.queue = s.queue[1:]
		m.mu.Unlock()
		return
	}
	// Work queued under a shared session leaves only while that session
	// holds, and a live observation only while it is fresh for its
	// recipient; otherwise it is held, never sent (its claim stays).
	m.dropUnsendableLocked(id, s)
	if len(s.queue) == 0 {
		m.mu.Unlock()
		return
	}
	// A wait the recipient asked for (Retry-After) or ERIDION's own
	// spacing: nothing is sent before it ends, and the work is checked for
	// freshness again then.
	if until := m.hostCooldown[hostOf(s.queue[0].endpoint)]; m.opts.Now().Before(until) {
		if s.next.Before(until) {
			m.noteAdmissionLocked(id, DispatchWaiting, "", len(s.queue))
		}
		s.next = until
		m.mu.Unlock()
		return
	}
	q = s.queue[0]
	for k, at := range m.ledger {
		if m.opts.Now().Unix()-at > 600 {
			delete(m.ledger, k)
		}
	}
	if len(m.ledger) >= 4096 {
		s.lastError = "Dedupe budget exhausted; uploads stopped"
		m.mu.Unlock()
		return
	}
	batch, body := batchRequest(id, s.queue)
	if len(m.ledger)+len(batch) > 4096 {
		s.lastError = "Dedupe budget exhausted; uploads stopped"
		m.mu.Unlock()
		return
	}
	for _, item := range batch {
		m.ledger[item.key] = m.opts.Now().Unix()
	}
	if err := m.saveLocked(); err != nil {
		s.lastError = "Cannot persist dedupe; upload suppressed"
		s.queue = nil
		s.config.Upload = false
		m.mu.Unlock()
		return
	}
	s.busy = true
	generation := s.generation
	// The request is bound to the provider and, under a shared session, to
	// that session: Stop sharing, a commander change or any other end of the
	// session cancels it wherever the transport still allows.
	ctx, cancel := context.WithTimeout(s.ctx, 8*time.Second)
	stopWatch := func() bool { return false }
	if g := m.session.grant; attestationRequired && g != nil && g.ctx != nil {
		stopWatch = context.AfterFunc(g.ctx, cancel)
	}
	s.next = m.opts.Now().Add(time.Duration(m.cap(id).IntervalSeconds) * time.Second)
	hook := m.beforeSend
	m.mu.Unlock()
	if hook != nil {
		hook(id)
	}
	// Authorization and freshness are checked again immediately before the
	// transport begins.
	m.mu.Lock()
	authorized := ctx.Err() == nil
	for _, item := range batch {
		if !m.sessionCurrentLocked(item.session) || m.expiredLocked(id, item) {
			authorized = false
		}
	}
	m.mu.Unlock()
	probe := &sendProbe{}
	var raw []byte
	var status int
	var err error
	if authorized {
		// Uploads are judged by their per-event receipts, never by HTTP 200 alone.
		raw, status, err = m.request(withSendProbe(withRequestTag(ctx, id, "upload", true), probe), "POST", q.endpoint, q.contentType, body, "")
	}
	requestCancelled := ctx.Err() != nil
	stopWatch()
	cancel()
	m.mu.Lock()
	defer m.mu.Unlock()
	s.busy = false
	sent := probe.sent.Load()
	if generation != s.generation {
		// Publication was cancelled (consent, commander) meanwhile. A
		// submission already on its way may have been accepted: say so.
		if sent {
			m.outcomeLocked(batch, "unknown_delivery", "Publication was cancelled while the submission was in flight; it may have been accepted and is never resent")
		}
		return
	}
	if len(s.queue) > 0 && s.queue[0].key == q.key {
		s.queue = s.queue[len(batch):]
	}
	if !sent {
		// Nothing left the host.
		switch {
		case !authorized || requestCancelled:
			m.outcomeLocked(batch, "held", "Not sent: the shared game session ended or the record was no longer fresh before the submission began")
		default:
			// ERIDION's own cooldown held the request: keep the same claim
			// and wait; the record is checked for freshness again.
			m.outcomeLocked(batch, "queued", "Waiting for the recipient's requested delay; not sent yet")
			s.queue = append(batch, s.queue...)
			if until := m.hostCooldown[hostOf(q.endpoint)]; until.After(s.next) {
				s.next = until
			}
		}
		return
	}
	// EDAstro's JSON status 401 means no new observations, not HTTP authentication failure.
	if err == nil && status >= 200 && status < 300 && id == "edastro" && fmt.Sprint(object(raw)["status"]) == "401" {
		m.outcomeLocked(batch, "no_new_observations", "Recipient reported no new observations")
		m.noteAdmissionLocked(id, DispatchNoNew, "", len(batch))
		m.noteDeliveryLocked(s, "delivered")
		s.noNewObservations += uint64(len(batch))
		s.noNewLast = true
		s.lastError = ""
		return
	}
	s.noNewLast = false
	if err == nil && status >= 200 && status < 300 && (id == "edsm" || id == "inara") {
		// Task 7 / F08: one truthful durable outcome per event from the
		// per-event receipts; only confirmed events count as sent.
		confirmed := 0
		var outcomes []eventOutcome
		recipient := "EDSM"
		if id == "inara" {
			recipient = "Inara"
			outcomes = inaraEventOutcomes(raw, len(batch))
		} else {
			outcomes = edsmEventOutcomes(raw, len(batch))
		}
		for i, o := range outcomes {
			m.outcomeLocked(batch[i:i+1], o.Status, o.Reason)
			switch o.Status {
			case "confirmed":
				m.noteAdmissionLocked(id, DispatchAccepted, "", 1)
			case "unknown_delivery":
				m.noteAdmissionLocked(id, DispatchUncertain, "", 1)
			default:
				m.noteAdmissionLocked(id, DispatchRejected, "", 1)
			}
			if o.Status == "confirmed" {
				confirmed++
				s.sent++
				s.counts[batch[i].category]++
			}
		}
		if confirmed > 0 {
			s.lastSuccess = m.opts.Now().UTC().Format(time.RFC3339)
			s.delivered = s.lastSuccess
			m.noteDeliveryLocked(s, "delivered")
		} else {
			state := "failed"
			for _, o := range outcomes {
				if o.Status == "unknown_delivery" {
					state = "uncertain"
				}
			}
			m.noteDeliveryLocked(s, state)
		}
		if confirmed == len(batch) {
			s.lastError = ""
		} else {
			s.lastError = recipient + " did not confirm every event; see publication outcomes"
		}
		return
	}
	if err == nil && status >= 200 && status < 300 && accepted(id, raw) {
		m.outcomeLocked(batch, "confirmed", "Recipient acceptance contract satisfied")
		m.noteAdmissionLocked(id, DispatchAccepted, "", len(batch))
		for _, item := range batch {
			s.sent++
			s.counts[item.category]++
		}
		s.lastSuccess = m.opts.Now().UTC().Format(time.RFC3339)
		s.delivered = s.lastSuccess
		m.noteDeliveryLocked(s, "delivered")
		s.lastError = ""
		return
	}
	// 12 December (final round, review): no recipient documents a refusal
	// that guarantees the submission was not processed (docs/api-reference:
	// EDDN forbids retrying 400/426 and calls 503 "not running, or not
	// responding"; EDSM and Inara document no such code; EDAstro documents
	// none), so nothing that left the host is ever resent. A duplicate is
	// worse than a missing report.
	reason, outcome := deliveryFailure(err, status, requestCancelled)
	m.outcomeLocked(batch, outcome, reason)
	// The cause (no reply, a recipient server error, a refusal) and, apart,
	// whether the submission may still have been processed.
	switch {
	case err != nil:
		m.noteAdmissionLocked(id, DispatchNetwork, "", len(batch))
	case status >= 500:
		m.noteAdmissionLocked(id, DispatchRecipientFailed, "", len(batch))
	case outcome != "unknown_delivery":
		m.noteAdmissionLocked(id, DispatchRejected, "", len(batch))
	}
	if outcome == "unknown_delivery" {
		m.noteAdmissionLocked(id, DispatchUncertain, "", len(batch))
	}
	if outcome == "unknown_delivery" {
		m.noteDeliveryLocked(s, "uncertain")
	} else {
		m.noteDeliveryLocked(s, "failed")
	}
	s.lastError = "Submission not confirmed; not resent"
}

// deliveryFailure classifies a submission that left the host without a
// confirmation. Outcomes are terminal: never retried.
func deliveryFailure(err error, status int, cancelled bool) (string, string) {
	switch {
	case cancelled:
		return "Sharing ended or publication was cancelled while the submission was in flight; it may have been accepted and is never resent", "unknown_delivery"
	case err != nil:
		return "Transport outcome uncertain; it may have been accepted and is never resent", "unknown_delivery"
	case status == 408 || status >= 500:
		return "Recipient did not confirm (HTTP " + strconv.Itoa(status) + "); it may have been processed and is never resent", "unknown_delivery"
	case status == 429:
		return "Recipient refused (HTTP 429); not retried", "failed"
	case status >= 400:
		return "Recipient rejected the submission (HTTP " + strconv.Itoa(status) + "); not retried", "rejected"
	}
	return "Recipient did not confirm acceptance; not retried", "failed"
}

func (m *Manager) request(ctx context.Context, method, endpoint, ct string, body []byte, bearer string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, 0, errors.New("invalid provider request")
	}
	if !allowedEndpoint(req.URL) {
		return nil, 0, errors.New("unapproved provider endpoint")
	}
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	return m.providerRequest(req)
}

// providerRequest is shared transport; callers must validate the endpoint
// and construct the request before entering it.
func (m *Manager) providerRequest(req *http.Request) ([]byte, int, error) {
	req.Header.Set("User-Agent", software+"/"+version)
	ctx := req.Context()
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	m.mu.Lock()
	until := m.hostCooldown[req.URL.Host]
	m.mu.Unlock()
	if m.opts.Now().Before(until) {
		diaglog.Debug("provider.request", "Request held by a provider cooldown", "provider", providerForHost(req.URL.Host), "endpoint", diaglog.Endpoint(req.URL.String()), "until", until)
		return nil, 429, nil
	}
	started := m.opts.Now()
	req, connected := traceConnection(req)
	if probe, ok := ctx.Value(sendProbeKey{}).(*sendProbe); ok {
		// From here the request may reach the recipient.
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		probe.sent.Store(true)
	}
	sent := m.opts.Now()
	resp, err := m.client.Do(req)
	if budget, ok := ctx.Value(dispatchBudgetKey{}).(string); ok {
		m.mu.Lock()
		store := m.history
		m.mu.Unlock()
		if store != nil {
			if err := store.RecordDispatch(budget, sent); err != nil {
				diaglog.Warn("provider.request", "The time of a request could not be recorded", "budget", budget, "error", err)
			}
		}
	}
	if err != nil {
		failure := classifyTransport(ctx, err, connected.Load())
		m.logRequest(req, 0, started, &failure)
		return nil, 0, failure
	}
	defer resp.Body.Close()
	m.logRequest(req, resp.StatusCode, started, nil)
	if date := resp.Header.Get("Date"); date != "" {
		// Publication compares this PC's clock with the services' clock.
		m.mu.Lock()
		m.observeClockLocked(date)
		m.mu.Unlock()
	}
	// A recipient's requested wait: 429, or 503 with Retry-After (RFC 9110).
	if resp.StatusCode == 429 || (resp.StatusCode == 503 && resp.Header.Get("Retry-After") != "") {
		wait := time.Minute
		if seconds, e := strconv.Atoi(resp.Header.Get("Retry-After")); e == nil && seconds > 0 {
			wait = time.Duration(min(seconds, 3600)) * time.Second
		} else if at, e := http.ParseTime(resp.Header.Get("Retry-After")); e == nil {
			wait = at.Sub(m.opts.Now())
			if wait < time.Minute {
				wait = time.Minute
			}
			if wait > time.Hour {
				wait = time.Hour
			}
		}
		m.mu.Lock()
		if m.hostCooldown == nil {
			m.hostCooldown = map[string]time.Time{}
		}
		limit := m.opts.Now().Add(wait)
		m.hostCooldown[req.URL.Host] = limit
		store := m.history
		m.mu.Unlock()
		if store != nil {
			switch req.URL.Host {
			case "spansh.co.uk":
				_ = store.RecordReadBackoff("spansh", limit)
			case "www.edsm.net":
				_ = store.RecordReadBackoff("edsm", limit)
			}
		}
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil || len(raw) > 2<<20 {
		return nil, resp.StatusCode, errors.New("Provider response exceeds limit")
	}
	return raw, resp.StatusCode, nil
}
func accepted(id string, b []byte) bool {
	if id == "eddn" {
		return true
	}
	if id == "inara" {
		return inaraEventOutcomes(b, 1)[0].Status == "confirmed"
	}
	v := object(b)
	if v == nil {
		return false
	}
	switch id {
	case "edsm":
		n, _ := v["msgnum"].(json.Number)
		code, err := n.Int64()
		return err == nil && code >= 100 && code < 200
	case "edastro":
		return fmt.Sprint(v["status"]) == "200"
	}
	return false
}

// suppressedOnce rate-limits the publication-suppressed debug record to one
// per provider and event type every 10 minutes, reporting how many
// occurrences it summarises (G4I P1-04: logs stay actionable).
var suppressedLog = struct {
	sync.Mutex
	last  map[string]time.Time
	count map[string]int
}{last: map[string]time.Time{}, count: map[string]int{}}

func suppressedOnce(key string) (int, bool) {
	suppressedLog.Lock()
	defer suppressedLog.Unlock()
	suppressedLog.count[key]++
	if t, ok := suppressedLog.last[key]; ok && time.Since(t) < 10*time.Minute {
		return 0, false
	}
	if len(suppressedLog.last) > 512 {
		clear(suppressedLog.last)
		clear(suppressedLog.count)
	}
	n := suppressedLog.count[key]
	suppressedLog.last[key], suppressedLog.count[key] = time.Now(), 0
	return n, true
}
