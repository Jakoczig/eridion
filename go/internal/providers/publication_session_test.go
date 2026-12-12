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
	skew    time.Duration // provider clock minus host clock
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
		r.mu.Lock()
		defer r.mu.Unlock()
		header := http.Header{"Date": {r.now.Add(r.skew).UTC().Format(http.TimeFormat)}}
		if req.Method == "GET" {
			return &http.Response{StatusCode: 405, Header: header, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		body, _ := io.ReadAll(req.Body)
		r.uploads = append(r.uploads, string(body))
		if r.fail != nil {
			status, err := r.fail(len(r.uploads))
			if err != nil {
				return nil, err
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

// Ambiguous delivery is held for reconciliation, never retried; an explicit
// refusal (429/503) is retried under the same claim, at most once sent.
func TestDeliveryOutcomesAreDurableAndNotRepeated(t *testing.T) {
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	r := newSessionRig(t, t.TempDir(), &now)
	r.load("journal-1")
	r.consent()
	r.share()
	r.fail = func(n int) (int, error) { return 0, errors.New("connection reset after the request was written") }
	uncertain := r.jump("journal-1", "Fixture Uncertain", 0)
	if n := r.send(); n != 1 {
		t.Fatalf("uncertain delivery: %d attempts", n)
	}
	*r.now = r.now.Add(10 * time.Minute)
	if n := r.send(); n != 1 {
		t.Fatalf("an uncertain delivery was retried: %d", n)
	}
	account := hash(attestedFID)
	if status, _ := r.db.PublicationClaim("eddn", account, logicalKey("eddn", account, uncertain.Raw)); status != "unknown_delivery" {
		t.Fatalf("uncertain ledger status %q", status)
	}
	// The session is still shared (activity keeps it); a refusal retries.
	r.add("journal-1", `{"event":"Music","timestamp":"`+r.stamp(0)+`","MusicTrack":"NoTrack"}`, journal.Live)
	r.fail = func(n int) (int, error) {
		if n == 2 {
			return 503, nil
		}
		return 200, nil
	}
	refused := r.jump("journal-1", "Fixture Refused", 0)
	r.send()
	*r.now = r.now.Add(3 * time.Minute)
	r.add("journal-1", `{"event":"Music","timestamp":"`+r.stamp(0)+`","MusicTrack":"NoTrack"}`, journal.Live)
	r.send()
	r.mu.Lock()
	attempts := 0
	for _, body := range r.uploads {
		if strings.Contains(body, "Fixture Refused") {
			attempts++
		}
	}
	r.mu.Unlock()
	if attempts != 2 {
		t.Fatalf("refused record attempts: %d", attempts)
	}
	if status, _ := r.db.PublicationClaim("eddn", account, logicalKey("eddn", account, refused.Raw)); status != "confirmed" {
		t.Fatalf("refused then accepted: ledger %q", status)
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
