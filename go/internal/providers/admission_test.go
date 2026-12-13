package providers

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

// 13 December: each publication gate names its reason per recipient
// (physical session: shared, EDSM read fine, nothing ever uploaded and
// nothing said why). Mocked transport only.
func admission(t *testing.T, r *sessionRig, provider string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, part := range strings.Fields(r.m.AdmissionSummary()[provider]) {
		k, v, _ := strings.Cut(part, "=")
		out[k] = v
	}
	return out
}

func TestAdmissionNamesTheGateThatHeldAnEvent(t *testing.T) {
	now := time.Date(2026, 12, 13, 8, 50, 0, 0, time.UTC)
	r := newSessionRig(t, t.TempDir(), &now)
	r.load("journal-1")
	r.consent()

	// Not shared yet.
	r.jump("journal-1", "Fixture Unshared", 0)
	if a := admission(t, r, "eddn"); a[AdmitNoSharedSession] != "1" {
		t.Fatalf("%v", a)
	}

	// 13 December (maintainer): the commander timing is always Live; no
	// retired Never timing can hold an authorized event (this previously
	// showed one). Shared: the event goes out.
	if err := r.m.SetPublicationPolicy(attestedFID, "Never"); err == nil {
		t.Fatal("a Never timing was accepted")
	}
	r.load("journal-1")
	r.share()

	// An event no consenting recipient publishes is not counted at all.
	before := r.m.AdmissionSummary()["eddn"]
	r.add("journal-1", `{"event":"Music","timestamp":"`+r.stamp(0)+`","MusicTrack":"Exploration"}`, journal.Live)
	if r.m.AdmissionSummary()["eddn"] != before {
		t.Fatal("an irrelevant event was counted")
	}

	// Queued, then submitted and accepted.
	r.jump("journal-1", "Fixture Live", 0)
	if n := r.send(); n != 1 {
		t.Fatalf("sent %d", n)
	}
	a := admission(t, r, "eddn")
	if a[AdmitQueued] != "1" || a[DispatchAccepted] != "1" {
		t.Fatalf("%v", a)
	}

	// A record stamped before sharing is outside the session; one stamped
	// after it but older than two minutes by the verified clock is stale.
	r.jump("journal-1", "Fixture Before Sharing", -3*time.Minute)
	stamp := r.stamp(0)
	*r.now = r.now.Add(3 * time.Minute)
	r.add("journal-1", `{"event":"FSDJump","timestamp":"`+stamp+`","StarSystem":"Fixture Stale","SystemAddress":9007199254740993,"StarPos":[1,2,3],"JumpDist":12}`, journal.Live)
	r.m.CheckPublicationClock(context.Background())
	again := r.jump("journal-1", "Fixture Twin", 0)
	r.send()
	r.add("journal-1", string(again.Raw), journal.Live)
	r.send()
	a = admission(t, r, "eddn")
	if a[AdmitNotFresh] != "1" || a[AdmitDuplicate] != "1" {
		t.Fatalf("%v", a)
	}

	// A category the owner did not select.
	if err := r.m.Configure("eddn", Config{Upload: true, Categories: []string{"exploration"}}); err != nil {
		t.Fatal(err)
	}
	r.load("journal-1")
	r.share()
	r.jump("journal-1", "Fixture Category", 0)
	if a = admission(t, r, "eddn"); a[AdmitCategory] != "1" {
		t.Fatalf("%v", a)
	}
}

// Delivery failures say whether the recipient was unreachable, failed on
// its side or refused: an outage is not an internal admission failure.
func TestAdmissionSeparatesRecipientOutagesFromRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		fail func(int) (int, error)
		want string
	}{
		"unreachable":  {func(int) (int, error) { return 0, errors.New("dial tcp: connection refused") }, DispatchNetwork},
		"server error": {func(int) (int, error) { return 503, nil }, DispatchRecipientFailed},
		"refused":      {func(int) (int, error) { return 400, nil }, DispatchRejected},
	} {
		t.Run(name, func(t *testing.T) {
			now := time.Date(2026, 12, 13, 8, 50, 0, 0, time.UTC)
			r := newSessionRig(t, t.TempDir(), &now)
			r.load("journal-1")
			r.consent()
			r.share()
			r.fail = tc.fail
			r.jump("journal-1", "Fixture Outage", 0)
			r.send()
			a := admission(t, r, "eddn")
			if a[AdmitQueued] != "1" {
				t.Fatalf("%v", a)
			}
			if a[tc.want] != "1" {
				t.Fatalf("want %s: %v", tc.want, a)
			}
		})
	}
}

// A new LoadGame ends sharing; queued work under the old session is held
// and the launcher offers the new session, which needs the owner.
func TestNewGameSessionNeedsSharingAgain(t *testing.T) {
	now := time.Date(2026, 12, 13, 8, 50, 0, 0, time.UTC)
	r := newSessionRig(t, t.TempDir(), &now)
	r.load("journal-1")
	r.consent()
	r.share()
	r.jump("journal-1", "Fixture Queued", 0)
	r.add("journal-1", `{"event":"LoadGame","timestamp":"`+r.stamp(0)+`","FID":"`+attestedFID+`","Commander":"Fixture"}`, journal.Live)
	v := r.m.PublicationSessionView()
	if v.State != "offered" || v.Ended != "A new game session started" {
		t.Fatalf("%+v", v)
	}
	if n := r.send(); n != 0 {
		t.Fatalf("work of the ended session was sent: %d", n)
	}
	if a := admission(t, r, "eddn"); a[DispatchSessionEnded] != "1" {
		t.Fatalf("%v", a)
	}
	r.jump("journal-1", "Fixture After Reload", 0)
	if a := admission(t, r, "eddn"); a[AdmitNoSharedSession] != "1" {
		t.Fatalf("the old grant was restored: %v", a)
	}
}

// 13 December (maintainer): Live is the standard timing with no setting of
// its own. Upload consent and a shared session decide: without either
// nothing is sent; with both a fresh event is sent once. History that
// predates sharing is never sent.
func TestLiveIsStandardWithoutAnyTimingSetting(t *testing.T) {
	now := time.Date(2026, 12, 13, 8, 50, 0, 0, time.UTC)
	r := newSessionRig(t, t.TempDir(), &now)
	r.load("journal-1")
	r.m.PinAccount(attestedFID)
	if err := r.m.ActivateAccount(attestedFID, false); err != nil {
		t.Fatal(err)
	}
	if err := r.m.Configure("eddn", Config{Upload: true, Categories: []string{"travel"}}); err != nil {
		t.Fatal(err)
	}
	// Consent, but the session is not shared: nothing.
	r.jump("journal-1", "Fixture Not Shared", 0)
	if n := r.send(); n != 0 {
		t.Fatalf("sent without a shared session: %d", n)
	}
	r.share()
	r.jump("journal-1", "Fixture Shared", 0)
	if n := r.send(); n != 1 {
		t.Fatalf("an authorized fresh event was not sent: %d", n)
	}
	// Consent withdrawn: nothing more, even in the same session.
	if err := r.m.Configure("eddn", Config{Upload: false, Categories: []string{"travel"}}); err != nil {
		t.Fatal(err)
	}
	r.jump("journal-1", "Fixture Withdrawn", 0)
	if n := r.send(); n != 1 {
		t.Fatalf("sent after consent was withdrawn: %d", n)
	}
}
