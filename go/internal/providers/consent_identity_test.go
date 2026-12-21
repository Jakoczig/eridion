package providers

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

// 23 December (physical acceptance, clean profile): the journal read at
// startup ended with Shutdown, so no commander was live, and allowing
// uploads failed with a false account mismatch. Consent is stored for the
// verified selected commander while the game is closed. Nothing is sent
// from the historical journal or from an unshared session; the next live
// session of that commander publishes to all four recipients once the owner
// shares it; another live commander is refused.
func TestConsentWhileTheGameIsClosedThenALiveSharedSession(t *testing.T) {
	now := time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC)
	r := newSessionRig(t, t.TempDir(), &now)
	// The journal read at startup, ending with Shutdown.
	past := now.Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	r.add("journal-old", `{"event":"Fileheader","timestamp":"`+past+`","gameversion":"4.5.0.0","build":"r1"}`, journal.Replay)
	r.add("journal-old", `{"event":"LoadGame","timestamp":"`+past+`","FID":"`+attestedFID+`","Commander":"Fixture"}`, journal.Replay)
	r.add("journal-old", `{"event":"FSDJump","timestamp":"`+past+`","StarSystem":"Fixture Old","SystemAddress":9007199254740993,"StarPos":[1,2,3],"JumpDist":12}`, journal.Replay)
	r.add("journal-old", `{"event":"Shutdown","timestamp":"`+past+`"}`, journal.Replay)

	r.m.PinAccount(attestedFID)
	if err := r.m.ActivateAccount(attestedFID, false); err != nil {
		t.Fatal(err)
	}
	if got := r.m.PublicationIdentity(); got != IdentityNoLive {
		t.Fatalf("identity with the game closed: %s", got)
	}
	if err := r.m.SetPublicationPolicy(attestedFID, "Live"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"edsm", "inara"} {
		if err := r.m.SetCredential(id, Credential{APIKey: "SYNTHETIC-KEY", Commander: "Fixture"}); err != nil {
			t.Fatal(id, err)
		}
	}
	for id, categories := range map[string][]string{"edsm": {"travel"}, "inara": {"travel"}, "eddn": {"travel"}, "edastro": {"biology"}} {
		if err := r.m.Configure(id, Config{Upload: true, Categories: categories}); err != nil {
			t.Fatalf("%s with the game closed: %v", id, err)
		}
	}
	if n := r.sendAll(); n != 0 {
		t.Fatalf("%d uploads from the historical journal", n)
	}

	// The next game session of the same commander: nothing until shared.
	r.load("journal-new")
	if got := r.m.PublicationIdentity(); got != IdentityMatching {
		t.Fatalf("identity in game: %s", got)
	}
	r.jump("journal-new", "Fixture Unshared", 0)
	if n := r.sendAll(); n != 0 {
		t.Fatalf("%d uploads from an unshared session", n)
	}
	r.share()
	r.jump("journal-new", "Fixture Shared", 2*time.Second)
	r.add("journal-new", `{"event":"ScanOrganic","timestamp":"`+r.stamp(3*time.Second)+`","ScanType":"Log","SystemAddress":9007199254740993,"Body":1,"Genus":"$Codex_Ent_Bacterial_Genus_Name;","Species":"$Codex_Ent_Bacterial_01_Name;","Variant":"$Codex_Ent_Bacterial_01_A_Name;"}`, journal.Live)
	r.sendAll()
	r.mu.Lock()
	hosts := strings.Join(r.hosts, " ")
	bodies := strings.Join(r.uploads, "\n")
	r.mu.Unlock()
	for _, host := range []string{"eddn", "edsm", "inara", "edastro"} {
		if !strings.Contains(hosts, host) {
			t.Errorf("no upload to %s after the session was shared (hosts %s)", host, hosts)
		}
	}
	if strings.Contains(bodies, "Fixture Old") || strings.Contains(bodies, "Fixture Unshared") {
		t.Fatal("a historical or unshared record was published")
	}

	// Another commander in game: the permission cannot be changed here.
	r.add("journal-new", `{"event":"LoadGame","timestamp":"`+r.stamp(4*time.Second)+`","FID":"F9000002","Commander":"Other"}`, journal.Live)
	if got := r.m.PublicationIdentity(); got != IdentityMismatch {
		t.Fatalf("identity with another commander: %s", got)
	}
	if err := r.m.Configure("eddn", Config{Upload: true, Categories: []string{"travel"}}); err == nil || !strings.Contains(err.Error(), "another commander") {
		t.Fatalf("Configure with another commander in game: %v", err)
	}
}

func (r *sessionRig) sendAll() int {
	r.t.Helper()
	for i := 0; i < 8; i++ {
		for _, id := range []string{"eddn", "edsm", "inara", "edastro"} {
			r.m.dispatch(id)
		}
		*r.now = r.now.Add(time.Second)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.uploads)
}

// A Write-only service can be shared: the clock is compared without the
// read test that Write-only consent refuses.
func TestTheClockIsComparedForWriteOnlyServices(t *testing.T) {
	for _, c := range []struct {
		id, category, want string
	}{
		{"edastro", "biology", "GET edastro.com/api/journal"},
		{"edsm", "travel", "GET www.edsm.net/api-journal-v1/discard"},
		{"eddn", "travel", "GET eddn.edcd.io:4430/upload/"},
	} {
		now := time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC)
		r := newSessionRig(t, t.TempDir(), &now)
		var requests []string
		r.block = nil
		r.m.client.Transport = recordTransport(r.m.client.Transport, &requests)
		r.load("journal-1")
		r.m.PinAccount(attestedFID)
		if err := r.m.ActivateAccount(attestedFID, false); err != nil {
			t.Fatal(err)
		}
		if c.id == "edsm" {
			if err := r.m.SetCredential("edsm", Credential{APIKey: "SYNTHETIC-KEY", Commander: "Fixture"}); err != nil {
				t.Fatal(err)
			}
		}
		if err := r.m.Configure(c.id, Config{Upload: true, Categories: []string{c.category}}); err != nil {
			t.Fatal(c.id, err)
		}
		r.m.CheckPublicationClock(t.Context())
		if v := r.m.PublicationSessionView(); v.Clock != "verified" || strings.Join(requests, ",") != c.want {
			t.Fatalf("%s: clock %s, requests %v", c.id, v.Clock, requests)
		}
	}
}

func recordTransport(next http.RoundTripper, requests *[]string) http.RoundTripper {
	return transportFunc(func(req *http.Request) (*http.Response, error) {
		*requests = append(*requests, req.Method+" "+req.URL.Host+req.URL.Path)
		return next.RoundTrip(req)
	})
}
