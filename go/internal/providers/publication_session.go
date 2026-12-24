package providers

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/journal"
)

// Owner-attested live sessions (publication trust model, option B; approved
// by the maintainer on 12 December). Journal monitoring cannot prove that
// the game wrote a record, so nothing journal-derived leaves the host unless
// all of these hold:
//
//   - the game's LoadGame was observed as an append in this run (the journal
//     publication watermark), for a Frontier commander ID, and is fresh;
//   - the owner confirmed "Share this game session" in the launcher for that
//     exact session (never a LAN display, never automatically);
//   - the record was appended to the same journal file after the
//     confirmation, is fresh against a verified clock, and was never claimed
//     for that recipient account before (durable ledger);
//   - this PC's clock agrees with a provider's Date header, measured within
//     the last six hours;
//   - every existing gate: consent, categories, commander policy, pauses,
//     identity, rate limits, history attribution.
//
// The session ends at Shutdown, a new LoadGame, a commander change, a new or
// replaced journal file, any non-append (replayed) record, fifteen minutes
// without game activity, a clock that no longer agrees, or the owner's Stop.
// It is held in memory only: every run starts unshared.

const (
	sessionOfferLifetime = 30 * time.Minute
	sessionInactivity    = 15 * time.Minute
	clockSampleLifetime  = 6 * time.Hour
	clockTolerance       = 60 * time.Second
	freshness            = 2 * time.Minute
)

// attestationRequired is always true in the product. Only the providers
// package's tests of the older upload contract (encoding, receipts, retries)
// clear it; the session tests set it.
var attestationRequired = true

var frontierFID = regexp.MustCompile(`^F[0-9]{1,12}$`)

type sessionOffer struct {
	id, fid, identity, name, source string
	loadOffset                      int64
	loadAt, seenAt                  time.Time
}

type sessionGrant struct {
	sessionOffer
	attestedAt, lastLive time.Time
	// fromOffset: records at or before this byte offset of the source were
	// appended before the owner confirmed the session.
	fromOffset int64
	// notBefore: records stamped before the second after the confirmation
	// (verified clock) are not published, even when read after it.
	notBefore time.Time
	// ctx is cancelled when the session ends; outbound submissions made
	// under it are bound to it.
	ctx    context.Context
	cancel context.CancelFunc
	// expiry ends the session when the inactivity period passes, without
	// waiting for another check.
	expiry *time.Timer
}

// PublicationSession is the launcher's view of the current game session.
type PublicationSession struct {
	State     string `json:"state"` // unavailable, waiting, offered, sharing
	ID        string `json:"id,omitempty"`
	Commander string `json:"commander,omitempty"`
	Since     string `json:"since,omitempty"`
	Ended     string `json:"ended,omitempty"`
	Clock     string `json:"clock"` // verified, unverified, disagrees
	// Uploads: at least one service has upload consent (the launcher shows
	// the session control only then).
	Uploads bool `json:"uploads"`
}

type sessionState struct {
	offer          *sessionOffer
	grant          *sessionGrant
	ended          string
	lastLiveOffset int64
	lastLiveSource string
	clockOffset    time.Duration
	clockAt        time.Time
}

func randomSessionID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

func (m *Manager) endSessionLocked(reason string) {
	g := m.session.grant
	if g == nil {
		return
	}
	diaglog.Info("publication.session", "Shared game session ended", "reason", reason)
	m.session.ended = reason
	m.session.grant = nil
	if g.expiry != nil {
		g.expiry.Stop()
	}
	// Outstanding submissions are cancelled where the transport still
	// allows; queued work under the session is held at once, never sent.
	if g.cancel != nil {
		g.cancel()
	}
	for id, s := range m.states {
		kept := s.queue[:0]
		var held []queued
		for _, item := range s.queue {
			if item.session == g.id {
				held = append(held, item)
			} else {
				kept = append(kept, item)
			}
		}
		s.queue = kept
		if len(held) > 0 {
			m.outcomeLocked(held, "held", "Not sent: the shared game session ended ("+reason+")")
			m.noteAdmissionLocked(id, DispatchSessionEnded, "", len(held))
		}
	}
}

// observeSessionLocked follows the journal for session boundaries. It runs
// for every record, before the record's own processing.
func (m *Manager) observeSessionLocked(e journal.Event, phase journal.Phase, v map[string]any) {
	p := &m.session
	// 13 December: an expired session ends before this record can refresh
	// its activity; the next journal event never revives it.
	m.activeSessionLocked()
	if g := p.grant; g != nil {
		switch {
		case phase != journal.Live:
			m.endSessionLocked("A journal record was read that the game did not append now (replaced, truncated, copied or imported journal)")
		case e.Position.FileID != g.source:
			m.endSessionLocked("The journal file changed")
		case e.Type == "Shutdown":
			m.endSessionLocked("The game shut down")
		case e.Type == "LoadGame" || e.Type == "Fileheader":
			m.endSessionLocked("A new game session started")
		}
	}
	if e.Type == "Shutdown" || e.Type == "Fileheader" || e.Type == "LoadGame" {
		p.offer = nil
	}
	if phase == journal.Live {
		p.lastLiveSource, p.lastLiveOffset = e.Position.FileID, e.Position.Offset
		if p.grant != nil {
			p.grant.lastLive = m.opts.Now()
		}
	}
	if e.Type == "LoadGame" && phase == journal.Live && frontierFID.MatchString(e.FID) && e.Position.FileID != "" {
		now, ok := m.trustedNowLocked()
		if !ok {
			now = m.opts.Now()
		}
		if age := now.Sub(e.Timestamp); !e.Timestamp.IsZero() && age >= -freshness && age <= freshness {
			p.offer = &sessionOffer{id: randomSessionID(), fid: e.FID, identity: hash(e.FID), name: text(v["Commander"]), source: e.Position.FileID, loadOffset: e.Position.Offset, loadAt: e.Timestamp, seenAt: m.opts.Now()}
		}
	}
}

// observeClockLocked records a provider's Date header against this PC's
// clock. Only responses from approved provider endpoints reach it.
func (m *Manager) observeClockLocked(date string) {
	at, err := time.Parse(time.RFC1123, date)
	if err != nil {
		return
	}
	now := m.opts.Now()
	m.session.clockOffset = at.Sub(now)
	m.session.clockAt = now
	// A clock that no longer agrees ends the session at once.
	m.activeSessionLocked()
}

// trustedNowLocked is the current time corrected by the provider clock, and
// whether that correction is recent and within tolerance.
func (m *Manager) trustedNowLocked() (time.Time, bool) {
	now := m.opts.Now()
	p := m.session
	if p.clockAt.IsZero() || now.Sub(p.clockAt) > clockSampleLifetime || p.clockOffset > clockTolerance || p.clockOffset < -clockTolerance {
		return now, false
	}
	return now.Add(p.clockOffset), true
}

func (m *Manager) clockStateLocked() string {
	p := m.session
	if p.clockAt.IsZero() || m.opts.Now().Sub(p.clockAt) > clockSampleLifetime {
		return "unverified"
	}
	if _, ok := m.trustedNowLocked(); !ok {
		return "disagrees"
	}
	return "verified"
}

// activeSessionLocked returns the shared session if it still holds.
func (m *Manager) activeSessionLocked() *sessionGrant {
	g := m.session.grant
	if g == nil {
		return nil
	}
	switch {
	case m.opts.Now().Sub(g.lastLive) > sessionInactivity:
		m.endSessionLocked("No game activity for 15 minutes")
	case m.blocked || m.fid != g.fid || m.identity != g.identity || (m.accountFID != "" && m.accountFID != g.fid) || (m.pinnedAccount != "" && m.pinnedAccount != g.fid):
		m.endSessionLocked("The commander changed")
	case m.clockStateLocked() != "verified":
		m.endSessionLocked("This PC's clock no longer agrees with the services' clock")
	}
	return m.session.grant
}

// sessionAllowsLocked: a journal record may become a publication candidate.
// It returns the session ID the record is queued under.
func (m *Manager) sessionAllowsLocked(e journal.Event, phase journal.Phase) (string, bool) {
	if !publicationAvailable() {
		return "", false
	}
	if !attestationRequired {
		return "", phase == journal.Live
	}
	g := m.activeSessionLocked()
	if g == nil || phase != journal.Live || m.history == nil || e.Position.FileID != g.source || e.Position.Offset <= g.fromOffset || e.Position.Offset <= g.loadOffset || e.Timestamp.Before(g.notBefore) {
		return "", false
	}
	return g.id, true
}

// sessionCurrentLocked: queued work may leave the host.
func (m *Manager) sessionCurrentLocked(id string) bool {
	if !attestationRequired {
		return true
	}
	g := m.activeSessionLocked()
	return g != nil && id != "" && g.id == id
}

// AttestPublicationSession is the owner's "Share this game session". Only
// the launcher calls it, with the session ID it was shown.
func (m *Manager) AttestPublicationSession(id string) (PublicationSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o := m.session.offer
	switch {
	case !publicationAvailable():
		return m.sessionViewLocked(), errors.New(PublicationUnavailable)
	case o == nil || id == "" || o.id != id:
		return m.sessionViewLocked(), errors.New("This game session can no longer be shared. Start sharing from the current session.")
	case m.opts.Now().Sub(o.seenAt) > sessionOfferLifetime:
		m.session.offer = nil
		return m.sessionViewLocked(), errors.New("This game session started too long ago to be shared. Reload the game to share a new session.")
	case m.blocked || m.fid != o.fid || m.identity != o.identity || (m.accountFID != "" && m.accountFID != o.fid) || (m.pinnedAccount != "" && m.pinnedAccount != o.fid):
		return m.sessionViewLocked(), errors.New("The game session belongs to a commander other than the selected one")
	case m.clockStateLocked() != "verified":
		return m.sessionViewLocked(), errors.New("This PC's clock could not be compared with the services' clock. Check the connection, then try again.")
	case m.history == nil:
		return m.sessionViewLocked(), errors.New("Publication records are unavailable")
	}
	offset := o.loadOffset
	if m.session.lastLiveSource == o.source && m.session.lastLiveOffset > offset {
		offset = m.session.lastLiveOffset
	}
	now := m.opts.Now()
	trusted, _ := m.trustedNowLocked()
	ctx, cancel := context.WithCancel(m.ctx)
	g := &sessionGrant{sessionOffer: *o, attestedAt: now, lastLive: now, fromOffset: offset, notBefore: trusted.Truncate(time.Second).Add(time.Second), ctx: ctx, cancel: cancel}
	m.session.grant = g
	g.expiry = time.AfterFunc(sessionInactivity, func() { m.expireSession(g) })
	m.session.offer = nil
	m.session.ended = ""
	diaglog.Info("publication.session", "Owner shared the current game session")
	return m.sessionViewLocked(), nil
}

// EndPublicationSession is the owner's Stop sharing.
func (m *Manager) EndPublicationSession() PublicationSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.endSessionLocked("Stopped by you")
	return m.sessionViewLocked()
}

func (m *Manager) PublicationSessionView() PublicationSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessionViewLocked()
}

func (m *Manager) sessionViewLocked() PublicationSession {
	v := PublicationSession{State: "waiting", Clock: m.clockStateLocked(), Ended: m.session.ended}
	for _, id := range []string{"eddn", "edsm", "inara", "edastro"} {
		if s := m.states[id]; s != nil && s.config.Upload && !s.config.Paused {
			v.Uploads = true
		}
	}
	if !publicationAvailable() {
		v.State = "unavailable"
		return v
	}
	if g := m.activeSessionLocked(); g != nil {
		v.State, v.ID, v.Commander, v.Since = "sharing", g.id, g.name, g.attestedAt.UTC().Format(time.RFC3339)
		v.Ended = ""
		return v
	}
	v.Ended = m.session.ended
	if o := m.session.offer; o != nil && m.opts.Now().Sub(o.seenAt) <= sessionOfferLifetime && o.fid == m.fid {
		v.State, v.ID, v.Commander, v.Since = "offered", o.id, o.name, o.loadAt.UTC().Format(time.RFC3339)
	}
	return v
}

// logicalKey identifies a journal record by its content for one recipient
// account: the same line read from another file, offset or run is the same
// record.
func logicalKey(provider, account string, raw []byte) string {
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		b.Reset()
		b.Write(raw)
	}
	return hash(provider + "\x00" + account + "\x00" + b.String())
}

// CheckPublicationClock compares this PC's clock with a service the owner
// already uses, when no recent comparison exists. It is called only by the
// owner's Share action. EDDN is asked for its upload address without a body
// and EDSM for its documented discard list (no data is sent; any reply
// carries the Date header); otherwise a service with Read allowed runs its
// own connection test; otherwise a Write-only EDAstro or Inara is asked for
// its upload address without a body. Only the reply's Date header is used;
// what these addresses answer to a GET is not a documented contract.
//
// 21 December (clean-installation physical test): Read and Write are independent. The
// check used the first uploading service's read test, which a Write-only
// EDAstro or EDSM refuses without sending anything, so the clock was never
// compared and the session could not be shared.
func (m *Manager) CheckPublicationClock(ctx context.Context) {
	m.mu.Lock()
	if m.clockStateLocked() == "verified" {
		m.mu.Unlock()
		return
	}
	usable := func(id string) *providerState {
		if s := m.states[id]; s != nil && !s.config.Paused && m.cap(id).Gate == "" {
			return s
		}
		return nil
	}
	pick, name := "", m.name
	switch {
	case usable("eddn") != nil && usable("eddn").config.Upload:
		pick = "eddn"
	case usable("edsm") != nil && usable("edsm").config.Upload:
		pick = "edsm-discard"
	default:
		for _, id := range []string{"edastro", "edsm", "inara", "spansh", "edsm-reference", "elitebgs"} {
			if s := usable(id); s != nil && s.config.Read && len(m.cap(id).Read) > 0 && !m.blocked {
				pick = id
				break
			}
		}
		// A Write-only service: its upload address, without a body.
		for _, id := range []string{"edastro", "inara"} {
			if s := usable(id); pick == "" && s != nil && s.config.Upload {
				pick = "upload-address:" + id
			}
		}
	}
	m.mu.Unlock()
	switch {
	case pick == "":
	case pick == "eddn":
		_, _, _ = m.request(withRequestTag(ctx, "eddn", "clock", false), "GET", m.cap("eddn").Endpoint, "", nil, "")
	case strings.HasPrefix(pick, "upload-address:"):
		id := strings.TrimPrefix(pick, "upload-address:")
		_, _, _ = m.request(withRequestTag(ctx, id, "clock", false), "GET", m.cap(id).Endpoint, "", nil, "")
	case pick == "edsm-discard":
		_, _, _ = m.request(withRequestTag(ctx, "edsm", "clock", false), "GET", "https://www.edsm.net/api-journal-v1/discard", "", nil, "")
	default:
		m.TestService(ctx, pick, name)
	}
}

// PublicationNeedsSession is shown while uploads wait for a shared session.
const PublicationNeedsSession = "Uploads are sent only during a game session you share from the launcher. Journal history is never sent."

func (m *Manager) sessionNoticeLocked() string {
	if !attestationRequired || m.activeSessionLocked() != nil {
		return ""
	}
	return PublicationNeedsSession
}

// Recipient freshness (12 December, final round, review). Every recipient
// receives live observations only: EDDN relays them to live consumers, and
// ERIDION publishes nothing older to EDSM, Inara or EDAstro (historical
// publication is excluded). A record older than its recipient's window by
// the verified clock is never sent, even if it was queued in time.
var recipientFreshness = map[string]time.Duration{"eddn": freshness, "edsm": freshness, "inara": freshness, "edastro": freshness}

func maxAge(id string) time.Duration {
	if d, ok := recipientFreshness[id]; ok {
		return d
	}
	return freshness
}

// expiredLocked: the queued record is no longer fresh for its recipient.
func (m *Manager) expiredLocked(id string, item queued) bool {
	now := m.opts.Now()
	if attestationRequired {
		trusted, ok := m.trustedNowLocked()
		if !ok || item.observed.IsZero() {
			return true
		}
		now = trusted
	} else if item.observed.IsZero() {
		return false
	}
	age := now.Sub(item.observed)
	return age > maxAge(id) || age < -5*time.Second
}

// dropUnsendableLocked holds queued work whose session ended or whose
// observation is no longer fresh. Claims stay: it is never sent later.
func (m *Manager) dropUnsendableLocked(id string, s *providerState) {
	// Ending the session holds its queued work itself; iterate a copy.
	m.activeSessionLocked()
	items := append([]queued(nil), s.queue...)
	kept := make([]queued, 0, len(items))
	var ended, expired []queued
	for _, item := range items {
		switch {
		case !m.sessionCurrentLocked(item.session):
			ended = append(ended, item)
		case m.expiredLocked(id, item):
			expired = append(expired, item)
		default:
			kept = append(kept, item)
		}
	}
	s.queue = kept
	if len(ended) > 0 {
		m.outcomeLocked(ended, "held", "Not sent: the shared game session ended")
		m.noteAdmissionLocked(id, DispatchSessionEnded, "", len(ended))
	}
	if len(expired) > 0 {
		m.outcomeLocked(expired, "held", "Not sent: the observation was no longer fresh for this recipient")
		m.noteAdmissionLocked(id, DispatchExpired, "", len(expired))
	}
}

// sendProbe records whether a submission may have left the host.
type sendProbe struct{ sent atomic.Bool }
type sendProbeKey struct{}

func withSendProbe(ctx context.Context, p *sendProbe) context.Context {
	return context.WithValue(ctx, sendProbeKey{}, p)
}

// RefreshEDSMDiscard reads EDSM's current list of discarded journal events
// (documented as dynamic; edsm README) when EDSM uploads are enabled and the
// list is older than a day. Called when the owner shares a session; a failed
// read keeps the previous list (EDSM itself answers 304 for a discarded
// event, which is recorded as rejected).
func (m *Manager) RefreshEDSMDiscard(ctx context.Context) {
	m.mu.Lock()
	s := m.states["edsm"]
	due := s != nil && s.config.Upload && !s.config.Paused && m.opts.Now().Sub(m.edsmDiscardAt) > 24*time.Hour
	m.mu.Unlock()
	if !due {
		return
	}
	raw, status, err := m.request(withRequestTag(ctx, "edsm", "discard", false), "GET", "https://www.edsm.net/api-journal-v1/discard", "", nil, "")
	if err != nil || status != 200 {
		return
	}
	var names []string
	if json.Unmarshal(raw, &names) != nil || len(names) > 4096 {
		return
	}
	list := map[string]bool{}
	for _, n := range names {
		if n != "" && len(n) <= 64 {
			list[n] = true
		}
	}
	m.mu.Lock()
	m.edsmDiscard, m.edsmDiscardAt = list, m.opts.Now()
	m.mu.Unlock()
}

func (m *Manager) noteDeliveryLocked(s *providerState, state string) {
	s.delivery, s.deliveryAt = state, m.opts.Now().UTC().Format(time.RFC3339)
}

// uploadStateLocked is a service's publication state: disabled (no upload
// consent or no uploads), waiting_session (consented, nothing shared yet)
// or sharing.
func (m *Manager) uploadStateLocked(id string, s *providerState) string {
	if len(m.cap(id).Upload) == 0 || !s.config.Upload || s.config.Paused || m.cap(id).Gate != "" || !publicationAvailable() {
		return "disabled"
	}
	if attestationRequired && m.activeSessionLocked() == nil {
		return "waiting_session"
	}
	return "sharing"
}

// expireSession runs when a shared session's inactivity period may have
// passed: it ends the session if it did, or waits for the remainder.
func (m *Manager) expireSession(g *sessionGrant) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.session.grant != g {
		return
	}
	if m.activeSessionLocked() == g {
		if remaining := sessionInactivity - m.opts.Now().Sub(g.lastLive); remaining > 0 {
			g.expiry.Reset(remaining)
		} else {
			g.expiry.Reset(time.Second)
		}
	}
}
