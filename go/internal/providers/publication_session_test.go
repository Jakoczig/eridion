package providers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/journal"
)

// Publication trust model, option B (12 December, final round): owner-
// attested live sessions. Every transport here is a mock; nothing leaves
// the process. The commander ID has the Frontier shape but is synthetic.
const attestedFID = "F9000001"

// attestationDefault is the product value, read before TestMain changes it.
var attestationDefault = attestationRequired

func TestAttestationIsRequiredInTheProduct(t *testing.T) {
	if !attestationDefault || !publicationApproved {
		t.Fatal("the product must require an owner-attested session")
	}
}

func withAttestation(t *testing.T) {
	t.Helper()
	before := attestationRequired
	attestationRequired = true
	t.Cleanup(func() { attestationRequired = before })
}

type sessionRig struct {
	t       *testing.T
	m       *Manager
	db      *history.Store
	now     *time.Time
	mu      sync.Mutex
	uploads []string
	hosts   []string      // the host of each POST that reached the default answer
	skew    time.Duration // provider clock minus host clock
	// retryAfter, when set, is sent as the recipient's Retry-After.
	retryAfter string
	// block, when set, runs before the recipient answers (an outstanding
	// request).
	block   func(*http.Request) error
	fail    func(n int) (int, error)
	sources map[string]*journal.Checkpoint
}

func newSessionRig(t *testing.T, dir string, now *time.Time) *sessionRig {
	t.Helper()
	withAttestation(t)
	r := &sessionRig{t: t, now: now, sources: map[string]*journal.Checkpoint{}}
	db, err := history.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	r.db = db
	transport := transportFunc(func(req *http.Request) (*http.Response, error) {
		if r.block != nil && req.Method == "POST" {
			body, _ := io.ReadAll(req.Body)
			r.mu.Lock()
			r.uploads = append(r.uploads, string(body))
			r.mu.Unlock()
			if err := r.block(req); err != nil {
				return nil, err
			}
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("OK"))}, nil
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		header := http.Header{"Date": {r.now.Add(r.skew).UTC().Format(http.TimeFormat)}}
		if req.Method == "GET" {
			return &http.Response{StatusCode: 405, Header: header, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		body, _ := io.ReadAll(req.Body)
		r.uploads = append(r.uploads, string(body))
		r.hosts = append(r.hosts, req.URL.Host)
		if r.fail != nil {
			status, err := r.fail(len(r.uploads))
			if err != nil {
				return nil, err
			}
			if r.retryAfter != "" {
				header.Set("Retry-After", r.retryAfter)
			}
			if status == 200 {
				return &http.Response{StatusCode: 200, Header: header, Body: io.NopCloser(strings.NewReader("OK"))}, nil
			}
			return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader("busy"))}, nil
		}
		return &http.Response{StatusCode: 200, Header: header, Body: io.NopCloser(strings.NewReader("OK"))}, nil
	})
	r.m = New(context.Background(), t.TempDir(), Options{RequireHistory: true, Manual: true, Vault: &testVault{}, Now: func() time.Time { return *r.now }, Client: &http.Client{Transport: transport}})
	t.Cleanup(r.m.Close)
	if err := r.m.AttachHistory(db, history.ProviderSeed{}); err != nil {
		t.Fatal(err)
	}
	return r
}

// add commits a record to history as the journal would and hands it to the
// providers with its publication phase.
func (r *sessionRig) add(source, raw string, phase journal.Phase) journal.Event {
	r.t.Helper()
	cp := r.sources[source]
	if cp == nil {
		c, err := r.db.Resume(journal.Source{ID: source, Identity: "synthetic-" + source})
		if err != nil {
			r.t.Fatal(err)
		}
		cp = &c
		r.sources[source] = cp
	}
	e, err := journal.ParseLine([]byte(raw), journal.SourcePosition{FileID: source, Sequence: cp.Sequence + 1, Offset: cp.Offset, Length: 100})
	if err != nil {
		r.t.Fatal(err)
	}
	cp.Sequence++
	cp.Offset += 100
	if err := r.db.Commit(context.Background(), *cp, []journal.Record{{Event: e, Phase: phase, Publishable: phase == journal.Live}}, nil); err != nil {
		r.t.Fatal(err)
	}
	r.m.Observe(e, phase)
	return e
}

func (r *sessionRig) stamp(d time.Duration) string { return r.now.Add(d).UTC().Format(time.RFC3339) }

func (r *sessionRig) load(source string) {
	r.t.Helper()
	r.add(source, `{"event":"Fileheader","timestamp":"`+r.stamp(0)+`","gameversion":"4.5.0.0","build":"r1"}`, journal.Live)
	r.add(source, `{"event":"LoadGame","timestamp":"`+r.stamp(0)+`","FID":"`+attestedFID+`","Commander":"Fixture"}`, journal.Live)
}

func (r *sessionRig) consent() {
	r.t.Helper()
	r.m.PinAccount(attestedFID)
	if err := r.m.ActivateAccount(attestedFID, false); err != nil {
		r.t.Fatal(err)
	}
	if err := r.m.SetPublicationPolicy(attestedFID, "Live"); err != nil {
		r.t.Fatal(err)
	}
	if err := r.m.Configure("eddn", Config{Upload: true, Categories: []string{"travel", "exploration"}}); err != nil {
		r.t.Fatal(err)
	}
}

func (r *sessionRig) jump(source, system string, at time.Duration) journal.Event {
	return r.add(source, `{"event":"FSDJump","timestamp":"`+r.stamp(at)+`","StarSystem":"`+system+`","SystemAddress":9007199254740993,"StarPos":[1,2,3],"JumpDist":12}`, journal.Live)
}

func (r *sessionRig) share() PublicationSession {
	r.t.Helper()
	r.m.CheckPublicationClock(context.Background())
	v := r.m.PublicationSessionView()
	if v.State != "offered" {
		r.t.Fatalf("no session to share: %+v", v)
	}
	got, err := r.m.AttestPublicationSession(v.ID)
	if err != nil || got.State != "sharing" {
		r.t.Fatalf("share: %+v %v", got, err)
	}
	// Records stamped in the second of the confirmation are not published.
	*r.now = r.now.Add(time.Second)
	return got
}

func (r *sessionRig) send() int {
	r.t.Helper()
	for i := 0; i < 8; i++ {
		r.m.dispatch("eddn")
		*r.now = r.now.Add(time.Second)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.uploads)
}

func TestNoPublicationWithoutAnAttestedSession(t *testing.T) {
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	r := newSessionRig(t, t.TempDir(), &now)
	r.load("journal-1")
	r.consent()
	r.jump("journal-1", "Fixture One", 0)
	if n := r.send(); n != 0 {
		t.Fatalf("an unshared session published %d events", n)
	}
	for _, d := range r.m.Diagnostics() {
		if d.ID == "eddn" && (d.DeliveryConfirmed != "" || d.Delivery != "" || d.UploadState != "waiting_session") {
			t.Fatalf("status before sharing: %+v", d)
		}
	}
	// An upload-only service is reported as such, never as unavailable.
	if test := r.m.TestService(context.Background(), "eddn", ""); test.Status != TestUploadOnly {
		t.Fatalf("EDDN test: %+v", test)
	}
	if v := r.m.PublicationSessionView(); v.State != "offered" || v.Commander != "Fixture" {
		t.Fatalf("session view: %+v", v)
	}
	for _, s := range r.m.Status() {
		if s.Capability.ID == "eddn" && (!s.PublicationAvailable || s.PublicationNotice != PublicationNeedsSession) {
			t.Fatalf("status: %+v", s)
		}
	}
	// A replayed LoadGame or a non-Frontier commander offers nothing.
	r.add("journal-1", `{"event":"LoadGame","timestamp":"`+r.stamp(0)+`","FID":"`+attestedFID+`","Commander":"Fixture"}`, journal.Replay)
	if v := r.m.PublicationSessionView(); v.State != "waiting" {
		t.Fatalf("replayed LoadGame offered a session: %+v", v)
	}
	r.add("journal-1", `{"event":"LoadGame","timestamp":"`+r.stamp(0)+`","FID":"SYNTHETIC-A","Commander":"Fixture"}`, journal.Live)
	if v := r.m.PublicationSessionView(); v.State != "waiting" {
		t.Fatalf("a synthetic commander offered a session: %+v", v)
	}
	// Historical publication is never available.
	if _, err := r.m.Historical(context.Background(), HistorySelection{}, true); err == nil {
		t.Fatal("historical confirmation accepted")
	}
}

func TestAttestedSessionPublishesOnlyLaterFreshRecordsOnce(t *testing.T) {
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	r := newSessionRig(t, dir, &now)
	r.load("journal-1")
	r.consent()
	before := r.jump("journal-1", "Fixture Before", 0)
	// Wrong ID and an unverified clock are refused.
	if _, err := r.m.AttestPublicationSession("not-this-session"); err == nil {
		t.Fatal("a wrong session ID was accepted")
	}
	if _, err := r.m.AttestPublicationSession(r.m.PublicationSessionView().ID); err == nil {
		t.Fatal("sharing without a clock comparison was accepted")
	}
	r.share()
	if n := r.send(); n != 0 {
		t.Fatalf("a record appended before sharing was sent: %d", n)
	}
	r.jump("journal-1", "Fixture After", 0)
	if n := r.send(); n != 1 {
		t.Fatalf("after sharing: %d uploads", n)
	}
	// Stale (older than two minutes by the verified clock): not sent.
	r.jump("journal-1", "Fixture Stale", -3*time.Minute)
	if n := r.send(); n != 1 {
		t.Fatalf("a stale record was sent: %d", n)
	}
	// The same line again, from another file name: not sent again.
	after := r.add("journal-1", `{"event":"FSDJump","timestamp":"`+r.stamp(0)+`","StarSystem":"Fixture Twin","SystemAddress":9007199254740993,"StarPos":[1,2,3],"JumpDist":12}`, journal.Live)
	r.send()
	r.add("journal-1", string(after.Raw), journal.Live)
	if n := r.send(); n != 2 {
		t.Fatalf("a repeated line was sent again: %d", n)
	}
	if status, _ := r.db.PublicationClaim("eddn", hash(attestedFID), logicalKey("eddn", hash(attestedFID), before.Raw)); status != "" {
		t.Fatalf("a record from before sharing was claimed: %q", status)
	}
	if status, _ := r.db.PublicationClaim("eddn", hash(attestedFID), logicalKey("eddn", hash(attestedFID), after.Raw)); status != "confirmed" {
		t.Fatalf("ledger: %q", status)
	}

	// Restart: nothing is shared; after sharing again, the same record is
	// still not sent (durable ledger).
	r.m.Close()
	r2 := &sessionRig{t: t, now: &now, sources: r.sources, skew: 0}
	r2.db = r.db
	r2.m = New(context.Background(), t.TempDir(), Options{RequireHistory: true, Manual: true, Vault: &testVault{}, Now: func() time.Time { return now }, Client: r.m.client})
	t.Cleanup(r2.m.Close)
	if err := r2.m.AttachHistory(r.db, history.ProviderSeed{}); err != nil {
		t.Fatal(err)
	}
	if v := r2.m.PublicationSessionView(); v.State == "sharing" {
		t.Fatal("a restart kept the shared session")
	}
	r2.load("journal-2")
	r2.consent()
	r2.share()
	r2.add("journal-2", string(after.Raw), journal.Live)
	r2.send()
	r.mu.Lock()
	n := len(r.uploads)
	r.mu.Unlock()
	if n != 2 {
		t.Fatalf("a record sent before the restart was sent again: %d", n)
	}
}

func TestSharedSessionEnds(t *testing.T) {
	for _, tc := range []struct {
		name string
		end  func(r *sessionRig)
	}{
		{"shutdown", func(r *sessionRig) {
			r.add("journal-1", `{"event":"Shutdown","timestamp":"`+r.stamp(0)+`"}`, journal.Live)
		}},
		{"new game session", func(r *sessionRig) {
			r.add("journal-1", `{"event":"LoadGame","timestamp":"`+r.stamp(0)+`","FID":"`+attestedFID+`","Commander":"Fixture"}`, journal.Live)
		}},
		{"new journal file", func(r *sessionRig) {
			r.add("journal-2", `{"event":"Music","timestamp":"`+r.stamp(0)+`","MusicTrack":"NoTrack"}`, journal.Live)
		}},
		{"replayed record (replaced, copied or imported journal)", func(r *sessionRig) {
			r.add("journal-1", `{"event":"Music","timestamp":"`+r.stamp(0)+`","MusicTrack":"NoTrack"}`, journal.Replay)
		}},
		{"inactivity", func(r *sessionRig) { *r.now = r.now.Add(16 * time.Minute) }},
		{"commander change", func(r *sessionRig) {
			// The launcher selects another commander.
			r.m.PinAccount("F9000002")
		}},
		{"clock disagreement", func(r *sessionRig) {
			r.skew = 5 * time.Minute
			r.m.CheckPublicationClock(context.Background()) // verified: no request
			r.m.mu.Lock()
			r.m.session.clockAt = time.Time{}
			r.m.mu.Unlock()
			r.m.CheckPublicationClock(context.Background())
		}},
		{"stopped by the owner", func(r *sessionRig) { r.m.EndPublicationSession() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
			r := newSessionRig(t, t.TempDir(), &now)
			r.load("journal-1")
			r.consent()
			r.share()
			// Queued before the end, sent after it: held, never sent.
			r.jump("journal-1", "Fixture Queued", 0)
			tc.end(r)
			if n := r.send(); n != 0 {
				t.Fatalf("queued work left after the session ended: %d", n)
			}
			if v := r.m.PublicationSessionView(); v.State == "sharing" || v.Ended == "" {
				t.Fatalf("session view: %+v", v)
			}
			r.jump("journal-1", "Fixture Later", 0)
			if n := r.send(); n != 0 {
				t.Fatalf("published after the session ended: %d", n)
			}
		})
	}
}

// The game's clock (journal timestamps) can differ from this PC's clock; the
// providers' Date header corrects the PC's (the 12 December physical
// session showed a 13 s difference).
func TestFreshnessUsesTheVerifiedClock(t *testing.T) {
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	r := newSessionRig(t, t.TempDir(), &now)
	r.skew = 13 * time.Second // the PC is 13 s slow
	r.load("journal-1")
	r.consent()
	r.share()
	r.jump("journal-1", "Fixture Ahead", 13*time.Second)
	if n := r.send(); n != 1 {
		t.Fatalf("a current record stamped by the game's clock was refused: %d", n)
	}
}

// Nothing that left the host is ever resent: an uncertain transport, and
// any recipient response, are terminal. 12 December (final round, review):
// no recipient documents a refusal that guarantees the submission was not
// processed (EDDN calls 503 "not running, or not responding"). This test
// previously expected a 503 refusal to be retried three minutes later,
// beyond the two-minute freshness window. A recipient's Retry-After holds
// later work, which is sent only while still fresh.
func TestDeliveryOutcomesAreDurableAndNotRepeated(t *testing.T) {
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	r := newSessionRig(t, t.TempDir(), &now)
	r.load("journal-1")
	r.consent()
	r.share()
	account := hash(attestedFID)
	attempts := func(text string) int {
		r.mu.Lock()
		defer r.mu.Unlock()
		n := 0
		for _, body := range r.uploads {
			if strings.Contains(body, text) {
				n++
			}
		}
		return n
	}
	ledger := func(e journal.Event) string {
		status, _ := r.db.PublicationClaim("eddn", account, logicalKey("eddn", account, e.Raw))
		return status
	}
	alive := func() {
		r.add("journal-1", `{"event":"Music","timestamp":"`+r.stamp(0)+`","MusicTrack":"NoTrack"}`, journal.Live)
	}

	r.fail = func(n int) (int, error) { return 0, errors.New("connection reset after the request was written") }
	uncertain := r.jump("journal-1", "Fixture Uncertain", 0)
	r.send()
	*r.now = r.now.Add(10 * time.Minute)
	alive()
	r.send()
	if attempts("Fixture Uncertain") != 1 || ledger(uncertain) != "unknown_delivery" {
		t.Fatalf("uncertain delivery: %d attempts, ledger %q", attempts("Fixture Uncertain"), ledger(uncertain))
	}

	// 503: the gateway may have processed it. Uncertain, never resent; its
	// Retry-After is respected.
	r.fail, r.retryAfter = func(int) (int, error) { return 503, nil }, "120"
	ambiguous := r.jump("journal-1", "Fixture Ambiguous", 0)
	r.m.dispatch("eddn")
	r.retryAfter = ""
	if until := r.m.hostCooldown["eddn.edcd.io:4430"]; !until.After(r.now.Add(100 * time.Second)) {
		t.Fatalf("503 Retry-After not respected: %v", until)
	}
	*r.now = r.now.Add(121 * time.Second)
	r.send()
	*r.now = r.now.Add(time.Minute)
	alive()
	r.send()
	if attempts("Fixture Ambiguous") != 1 || ledger(ambiguous) != "unknown_delivery" {
		t.Fatalf("503: %d attempts, ledger %q", attempts("Fixture Ambiguous"), ledger(ambiguous))
	}
	// 13 December: the service status reports the real outcome.
	for _, d := range r.m.Diagnostics() {
		if d.ID == "eddn" && (d.UploadState != "sharing" || d.Delivery != "uncertain") {
			t.Fatalf("status after a 503: %s / %s", d.UploadState, d.Delivery)
		}
	}

	// 429 with Retry-After: refused, not retried, and the wait is respected.
	r.fail, r.retryAfter = func(int) (int, error) { return 429, nil }, "90"
	refused := r.jump("journal-1", "Fixture Refused", 0)
	r.m.dispatch("eddn")
	r.fail, r.retryAfter = func(int) (int, error) { return 200, nil }, ""
	waiting := r.jump("journal-1", "Fixture Waiting", 0)
	*r.now = r.now.Add(60 * time.Second)
	r.m.dispatch("eddn")
	if attempts("Fixture Refused") != 1 || ledger(refused) != "failed" || attempts("Fixture Waiting") != 0 || ledger(waiting) != "queued" {
		t.Fatalf("429: refused %d (%q), waiting %d (%q)", attempts("Fixture Refused"), ledger(refused), attempts("Fixture Waiting"), ledger(waiting))
	}
	*r.now = r.now.Add(31 * time.Second) // the wait ended; 91 s old: still fresh
	r.m.dispatch("eddn")
	if attempts("Fixture Waiting") != 1 || ledger(waiting) != "confirmed" {
		t.Fatalf("after the wait: %d attempts, ledger %q", attempts("Fixture Waiting"), ledger(waiting))
	}
	for _, d := range r.m.Diagnostics() {
		if d.ID == "eddn" && (d.DeliveryConfirmed == "" || d.Delivery != "delivered") {
			t.Fatal("a confirmed delivery was not recorded for the service status")
		}
	}

	// A record still waiting when it is no longer fresh is never sent; its
	// claim stays.
	*r.now = r.now.Add(10 * time.Second)
	r.fail, r.retryAfter = func(int) (int, error) { return 429, nil }, "300"
	r.jump("journal-1", "Fixture Trigger", 0)
	r.m.dispatch("eddn")
	r.fail, r.retryAfter = func(int) (int, error) { return 200, nil }, ""
	expiring := r.jump("journal-1", "Fixture Expiring", 0)
	*r.now = r.now.Add(301 * time.Second)
	r.m.dispatch("eddn")
	if attempts("Fixture Expiring") != 0 || ledger(expiring) != "held" || len(r.m.states["eddn"].queue) != 0 {
		t.Fatalf("expired: %d attempts, ledger %q, queue %d", attempts("Fixture Expiring"), ledger(expiring), len(r.m.states["eddn"].queue))
	}
}

// Concurrent claims of one logical record: exactly one wins.
func TestPublicationLedgerClaimsOnce(t *testing.T) {
	db, err := history.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	key := logicalKey("eddn", "account", []byte(`{"event":"FSDJump"}`))
	var wins sync.WaitGroup
	won := make(chan bool, 16)
	for i := 0; i < 16; i++ {
		wins.Add(1)
		go func() {
			defer wins.Done()
			ok, err := db.ClaimPublication("eddn", "account", key, "")
			if err != nil {
				t.Error(err)
			}
			won <- ok
		}()
	}
	wins.Wait()
	close(won)
	n := 0
	for ok := range won {
		if ok {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d claims won", n)
	}
	// Another recipient or account is a separate record.
	for _, pair := range [][2]string{{"edsm", "account"}, {"eddn", "other"}} {
		if ok, err := db.ClaimPublication(pair[0], pair[1], key, ""); !ok || err != nil {
			t.Fatalf("%v: %v %v", pair, ok, err)
		}
	}
	// Whitespace does not make a different record.
	if logicalKey("eddn", "a", []byte(`{ "event" : "FSDJump" }`)) != logicalKey("eddn", "a", []byte(`{"event":"FSDJump"}`)) {
		t.Fatal("formatting changed the logical identity")
	}
	_ = strconv.Itoa
}

// Revoking the shared session immediately before the transport begins sends
// nothing; revoking it (Stop sharing or a commander switch) while a request
// is outstanding cancels the request, and the outcome is recorded as
// uncertain, never resent (an accepted submission cannot be recalled).
func TestSessionRevocationDuringDispatch(t *testing.T) {
	account := hash(attestedFID)
	setup := func(t *testing.T) *sessionRig {
		now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
		r := newSessionRig(t, t.TempDir(), &now)
		r.load("journal-1")
		r.consent()
		r.share()
		return r
	}
	ledger := func(r *sessionRig, e journal.Event) string {
		status, _ := r.db.PublicationClaim("eddn", account, logicalKey("eddn", account, e.Raw))
		return status
	}
	t.Run("before the transport begins", func(t *testing.T) {
		r := setup(t)
		e := r.jump("journal-1", "Fixture Revoked Early", 0)
		r.m.beforeSend = func(string) { r.m.EndPublicationSession() }
		r.m.dispatch("eddn")
		r.m.beforeSend = nil
		r.mu.Lock()
		n := len(r.uploads)
		r.mu.Unlock()
		if n != 0 || ledger(r, e) != "held" || len(r.m.states["eddn"].queue) != 0 {
			t.Fatalf("uploads %d, ledger %q, queue %d", n, ledger(r, e), len(r.m.states["eddn"].queue))
		}
	})
	for name, revoke := range map[string]func(r *sessionRig){
		"stop sharing while outstanding":     func(r *sessionRig) { r.m.EndPublicationSession() },
		"commander switch while outstanding": func(r *sessionRig) { r.m.PinAccount("F9000002") },
	} {
		t.Run(name, func(t *testing.T) {
			r := setup(t)
			started, cancelled := make(chan struct{}), make(chan bool, 1)
			r.block = func(req *http.Request) error {
				close(started)
				select {
				case <-req.Context().Done():
					cancelled <- true
					return req.Context().Err()
				case <-time.After(5 * time.Second):
					cancelled <- false
					return nil
				}
			}
			e := r.jump("journal-1", "Fixture Outstanding", 0)
			done := make(chan struct{})
			go func() { r.m.dispatch("eddn"); close(done) }()
			<-started
			revoke(r)
			<-done
			if !<-cancelled {
				t.Fatal("the outstanding request was not cancelled")
			}
			r.block = nil
			if ledger(r, e) != "unknown_delivery" {
				t.Fatalf("ledger %q", ledger(r, e))
			}
			// Nothing is resent, even after the session is shared again.
			r.m.dispatch("eddn")
			r.mu.Lock()
			n := len(r.uploads)
			r.mu.Unlock()
			if n != 1 || len(r.m.states["eddn"].queue) != 0 {
				t.Fatalf("uploads %d, queue %d", n, len(r.m.states["eddn"].queue))
			}
		})
	}
}

// 13 December: an expired session is never revived by the next journal
// event (observeSessionLocked used to refresh the activity first), and the
// expiry check ends it on its own, cancelling its outbound context.
func TestExpiredSessionIsNotRevived(t *testing.T) {
	now := time.Date(2026, 12, 13, 7, 0, 0, 0, time.UTC)
	r := newSessionRig(t, t.TempDir(), &now)
	r.load("journal-1")
	r.consent()
	r.share()
	*r.now = r.now.Add(sessionInactivity + time.Second)
	late := r.jump("journal-1", "Fixture After Idle", 0)
	if v := r.m.PublicationSessionView(); v.State == "sharing" || !strings.Contains(v.Ended, "15 minutes") {
		t.Fatalf("an expired session was revived: %+v", v)
	}
	if n := r.send(); n != 0 {
		t.Fatalf("published after expiry: %d", n)
	}
	account := hash(attestedFID)
	if status, _ := r.db.PublicationClaim("eddn", account, logicalKey("eddn", account, late.Raw)); status != "" {
		t.Fatalf("a record after expiry was claimed: %q", status)
	}

	// The expiry check (run by the session's timer) needs no journal event.
	r2 := newSessionRig(t, t.TempDir(), &now)
	r2.load("journal-1")
	r2.consent()
	r2.share()
	r2.m.mu.Lock()
	g := r2.m.session.grant
	r2.m.mu.Unlock()
	*r2.now = r2.now.Add(sessionInactivity + time.Second)
	r2.m.expireSession(g)
	if g.ctx.Err() == nil {
		t.Fatal("the expired session's context was not cancelled")
	}
	if v := r2.m.PublicationSessionView(); v.State == "sharing" {
		t.Fatalf("still sharing: %+v", v)
	}
}
