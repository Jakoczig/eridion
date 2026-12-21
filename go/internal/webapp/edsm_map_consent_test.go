package webapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/providers"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// seedEDSMLookups gives a test profile EDSM system map lookups. Since the
// merge of 19 December they need EDSM public reference's Read permission as
// well: a profile with only the old map switch (community.json) loses them
// at the merge, which never widens a permission. Tests that seeded only
// community.json before now use this.
// The permission belongs to the fixture commander (SYNTHETIC-G2B), as every
// provider permission belongs to a commander.
func seedEDSMLookups(t *testing.T, profile string) {
	t.Helper()
	if err := privatefs.Write(profile, "community.json", []byte(`{"enabled":true}`)); err != nil {
		t.Fatal(err)
	}
	if err := privatefs.Write(profile, "accounts-v1.json", []byte(`{"version":2,"multiple":false,"selected":"","defaultFID":"SYNTHETIC-G2B"}`)); err != nil {
		t.Fatal(err)
	}
	if err := privatefs.Write(profile, "providers.json", []byte(`{"activeAccount":"`+fixtureAccount+`","providers":{"edsm-reference":{"read":true}}}`)); err != nil {
		t.Fatal(err)
	}
}

var fixtureAccount = func() string { x := sha256.Sum256([]byte("SYNTHETIC-G2B")); return hex.EncodeToString(x[:]) }()

// activateFixtureCommander: a replayed fixture journal witnesses its
// commander without a live LoadGame, so the provider permissions of that
// commander (seedEDSMLookups) are activated here, as the launcher does when
// the owner opens provider settings.
func activateFixtureCommander(t *testing.T, s *Server) {
	t.Helper()
	deadline := time.Now().Add(fixtureReadyTimeout)
	planned := func() bool {
		s.round.mu.Lock()
		defer s.round.mu.Unlock()
		return !s.round.started.IsZero()
	}
	// After the startup round was planned, as when the owner opens the
	// provider settings of a new profile (activating earlier raced with the
	// round's planning on slow runners).
	for s.game.FieldCommander() == "" || s.edsmDB.Load() == nil || !planned() {
		if time.Now().After(deadline) {
			t.Fatal("fixture commander not witnessed")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := s.providers.ActivateAccount(s.game.FieldCommander(), false); err != nil {
		t.Fatal(err)
	}
	s.syncEDSMMap()
}

// 19 December (maintainer request): the separate map switch merges into EDSM
// public reference's Read permission once. A profile with only the map
// switch on loses it (never widened), says so on EDSM public reference until
// the owner changes that permission, and is not merged again on restart;
// the owner's Read then controls the map lookups.
func TestEDSMMapSwitchMergesIntoPublicReference(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	for _, pair := range [][2]string{{"replay.jsonl", "Journal.20260101.01.log"}, {"Status.json", "Status.json"}} {
		raw, err := os.ReadFile(filepath.Join("../../../tests/testdata/g2e", pair[0]))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, pair[1]), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	seedEDSMLookups(t, profile)
	// Only the old map switch: no EDSM public reference permission.
	if err := privatefs.Write(profile, "providers.json", []byte(`{"activeAccount":"`+fixtureAccount+`","providers":{}}`)); err != nil {
		t.Fatal(err)
	}
	none := transportFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("no requests in this test") })
	start := func() *Server {
		s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: profile, JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true,
			CommunityClient: &http.Client{Transport: none}, Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond,
			ProviderOptions: providers.Options{Vault: &accountTestVault{}, Manual: true, Client: &http.Client{Transport: none}}})
		if err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(fixtureReadyTimeout)
		for s.game.FieldCommander() == "" || s.edsmDB.Load() == nil {
			if time.Now().After(deadline) {
				t.Fatal("fixture not ready")
			}
			time.Sleep(5 * time.Millisecond)
		}
		if err = s.providers.ActivateAccount(s.game.FieldCommander(), false); err != nil {
			t.Fatal(err)
		}
		s.syncEDSMMap()
		return s
	}
	reference := func(s *Server) providers.Status {
		for _, v := range s.providers.Status() {
			if v.Capability.ID == providers.EDSMReferenceID {
				return v
			}
		}
		return providers.Status{}
	}
	s := start()
	if _, on := s.community.Revision(); on || reference(s).Config.Read {
		t.Fatal("a permission was widened by the merge")
	}
	if reference(s).ConsentNotice != edsmMergeNotice {
		t.Fatalf("notice %q", reference(s).ConsentNotice)
	}
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Restart: the merge does not run again; the notice remains.
	s = start()
	t.Cleanup(func() { s.Close(context.Background()) })
	if reference(s).ConsentNotice != edsmMergeNotice {
		t.Fatalf("notice after restart %q", reference(s).ConsentNotice)
	}
	// The owner allows EDSM public reference: the map lookups follow.
	if _, err := s.providerRPC(context.Background(), "configureGoProvider", json.RawMessage(`{"id":"edsm-reference","config":{"read":true}}`)); err != nil {
		t.Fatal(err)
	}
	if _, on := s.community.Revision(); !on || reference(s).ConsentNotice != "" {
		t.Fatalf("after Read on: map %v notice %q", on, reference(s).ConsentNotice)
	}
	if _, err := s.providerRPC(context.Background(), "configureGoProvider", json.RawMessage(`{"id":"edsm-reference","config":{"read":false}}`)); err != nil {
		t.Fatal(err)
	}
	if _, on := s.community.Revision(); on {
		t.Fatal("map lookups stayed on without the Read permission")
	}
}

// grantEDSMLookups gives the fixture's commander EDSM public reference's
// Read permission as the owner would (choose the commander, allow Read),
// which since 21 December is required for every system map lookup, and
// turns the lookups on. Tests that previously only called
// community.SetEnabled(true) use it.
func grantEDSMLookups(t *testing.T, s *Server) {
	t.Helper()
	deadline := time.Now().Add(fixtureReadyTimeout)
	for s.game.FieldCommander() == "" || s.edsmDB.Load() == nil {
		if time.Now().After(deadline) {
			t.Fatal("fixture commander not witnessed")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := s.providers.SetReadConsent(providers.EDSMReferenceID, true); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.providers.ReadConsentKey(providers.EDSMReferenceID); !ok {
		// No commander chosen yet: choose the fixture's, then allow Read.
		fid := s.game.FieldCommander()
		s.providers.PinAccount(fid)
		if err := s.providers.ActivateAccount(fid, false); err != nil {
			t.Fatal(err)
		}
		if err := s.providers.SetReadConsent(providers.EDSMReferenceID, true); err != nil {
			t.Fatal(err)
		}
	}
	s.community.ConsentChanged()
	if err := s.community.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
}
