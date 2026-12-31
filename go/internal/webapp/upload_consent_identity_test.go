package webapp

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

// 21 December (clean-installation physical test): with a clean profile and a historical
// journal ending in Shutdown, Write permission for EDSM, EDAstro, EDDN and
// Inara is given for the verified selected commander while the game is
// closed (it failed with "Selected account differs from live journal").
// A later game session of the same commander keeps it; a session of another
// commander is a genuine mismatch and stays refused. Nothing is uploaded
// without a shared game session.
func TestUploadConsentForTheSelectedCommanderWhileTheGameIsClosed(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	writeGameEvent(t, dir, `{"event":"Fileheader","timestamp":"2026-12-16T10:00:00Z","part":1,"gameversion":"4.5.0.1","build":"r337574/r0 "}`)
	writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"2026-12-16T10:00:01Z","FID":"SYNTHETIC-W","Commander":"Fixture Writer","Odyssey":true}`)
	writeGameEvent(t, dir, `{"event":"Location","timestamp":"2026-12-16T10:00:02Z","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`)
	writeGameEvent(t, dir, `{"event":"Shutdown","timestamp":"2026-12-16T11:00:00Z"}`)
	if err := privatefs.Write(profile, "accounts-v1.json", []byte(`{"version":2,"multiple":false,"selected":"","defaultFID":"SYNTHETIC-W"}`)); err != nil {
		t.Fatal(err)
	}
	var uploads atomic.Int32
	transport := transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost {
			uploads.Add(1)
		}
		return nil, errors.New("no network in this test")
	})
	s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: profile, JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true,
		Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond,
		ProviderOptions: providers.Options{Vault: &accountTestVault{}, Manual: true, Client: &http.Client{Transport: transport}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close(context.Background()) })
	deadline := time.Now().Add(fixtureReadyTimeout)
	for v := s.game.Snapshot(); v.ImportInProgress || s.game.FieldCommander() != "SYNTHETIC-W" || s.edsmDB.Load() == nil; v = s.game.Snapshot() {
		if time.Now().After(deadline) {
			t.Fatal("history not ready")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := s.providers.ActivateAccount("SYNTHETIC-W", false); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"edsm", "inara"} {
		if err := s.providers.SetCredential(id, providers.Credential{APIKey: "SYNTHETIC-KEY", Commander: "Fixture Writer"}); err != nil {
			t.Fatal(id, err)
		}
	}
	if got := s.providers.PublicationIdentity(); got != providers.IdentityNoLive {
		t.Fatalf("publication identity after Shutdown: %s", got)
	}
	categories := map[string]string{"edsm": "travel", "edastro": "biology", "eddn": "travel", "inara": "travel"}
	configure := func() map[string]error {
		out := map[string]error{}
		for id, category := range categories {
			out[id] = s.providers.Configure(id, providers.Config{Upload: true, Categories: []string{category}})
		}
		return out
	}
	for id, err := range configure() {
		if err != nil {
			t.Fatalf("%s Write with the game closed: %v", id, err)
		}
	}
	// A later session of the same commander keeps the permission.
	writeGameEvent(t, dir, `{"event":"Fileheader","timestamp":"2026-12-23T10:00:00Z","part":1,"gameversion":"4.5.0.1","build":"r337574/r0 "}`)
	writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"2026-12-23T10:00:01Z","FID":"SYNTHETIC-W","Commander":"Fixture Writer","Odyssey":true}`)
	waitIdentity(t, s, providers.IdentityMatching)
	for id, err := range configure() {
		if err != nil {
			t.Fatalf("%s Write with the same commander in game: %v", id, err)
		}
	}
	for _, st := range s.providers.Status() {
		if categories[st.Capability.ID] != "" && (!st.Config.Upload || st.Config.Paused) {
			t.Fatalf("%s permission lost: %+v", st.Capability.ID, st.Config)
		}
	}
	writeGameEvent(t, dir, `{"event":"FSDJump","timestamp":"2026-12-23T10:01:00Z","StarSystem":"Fixture Beta","SystemAddress":9007199254740994,"StarPos":[3,4,0],"JumpDist":5}`)
	time.Sleep(300 * time.Millisecond)
	if n := uploads.Load(); n != 0 {
		t.Fatalf("%d uploads without a shared game session", n)
	}
	// Another commander in game: a genuine mismatch, still refused.
	writeGameEvent(t, dir, `{"event":"Fileheader","timestamp":"2026-12-23T11:00:00Z","part":1,"gameversion":"4.5.0.1","build":"r337574/r0 "}`)
	writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"2026-12-23T11:00:01Z","FID":"SYNTHETIC-OTHER","Commander":"Fixture Other","Odyssey":true}`)
	waitIdentity(t, s, providers.IdentityMismatch)
	for id, err := range configure() {
		if err == nil || !strings.Contains(err.Error(), "another commander") {
			t.Fatalf("%s Write with another commander in game: %v", id, err)
		}
	}
	if n := uploads.Load(); n != 0 {
		t.Fatalf("%d uploads", n)
	}
}

func waitIdentity(t *testing.T, s *Server, want string) {
	t.Helper()
	deadline := time.Now().Add(fixtureReadyTimeout)
	for s.providers.PublicationIdentity() != want {
		if time.Now().After(deadline) {
			t.Fatalf("publication identity %s, want %s", s.providers.PublicationIdentity(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
