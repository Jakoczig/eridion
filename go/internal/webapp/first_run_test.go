package webapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

type setupView struct {
	Completed          bool     `json:"completed"`
	Profile            string   `json:"profile"`
	ExistingSettings   []string `json:"existingSettings"`
	Notice             string   `json:"notice"`
	JournalConfirmed   bool     `json:"journalConfirmed"`
	CommanderConfirmed bool     `json:"commanderConfirmed"`
	Tested             []string `json:"tested"`
}

func setupCall(t *testing.T, s *Server, name string, message any) setupView {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r := rpcWithMessage(t, ctx, dialScoped(t, s, "launcher"), name, message)
	if r["error"] != nil {
		t.Fatalf("%s: %s", name, r["error"])
	}
	var v setupView
	if err := json.Unmarshal(r["message"], &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// 21 December (clean-installation physical test): the launcher's first-run
// setup. A partially reset profile keeps its settings and shows them for
// review; finishing records the setup, checks only the services the owner
// allowed, and survives a restart; nothing is enabled by the setup itself.
func TestFirstRunSetupKeepsSettingsAndChecksOnlyAllowedServices(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	writeGameEvent(t, dir, `{"event":"Fileheader","timestamp":"2026-12-16T10:00:00Z","part":1,"gameversion":"4.5.0.1","build":"r337574/r0 "}`)
	writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"2026-12-16T10:00:01Z","FID":"SYNTHETIC-W","Commander":"Fixture Writer","Odyssey":true}`)
	writeGameEvent(t, dir, `{"event":"Shutdown","timestamp":"2026-12-16T11:00:00Z"}`)
	// The partially reset profile kept the commander choice only.
	accounts := []byte(`{"version":2,"multiple":false,"selected":"","defaultFID":"SYNTHETIC-W"}`)
	if err := privatefs.Write(profile, "accounts-v1.json", accounts); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	hosts := []string{}
	transport := transportFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		hosts = append(hosts, r.URL.Host)
		mu.Unlock()
		return nil, errors.New("no network in this test")
	})
	start := func() *Server {
		s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: profile, JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true,
			Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond,
			ProviderOptions: providers.Options{Vault: &accountTestVault{}, Manual: true, Client: &http.Client{Transport: transport}}})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := start()
	v := setupCall(t, s, "getGoSetup", map[string]any{})
	if v.Completed || v.Profile != "existing" || !slices.Contains(v.ExistingSettings, "accounts-v1.json") {
		t.Fatalf("partially reset profile: %+v", v)
	}
	for _, d := range s.providers.Diagnostics() {
		if d.ReadConsent || d.UploadConsent {
			t.Fatalf("%s allowed before the owner chose it", d.ID)
		}
	}
	if raw, _ := privatefs.Read(profile, "accounts-v1.json"); !bytes.Equal(raw, accounts) {
		t.Fatalf("the commander choice changed: %s", raw)
	}

	// The owner allows Spansh Read in the setup and finishes.
	deadline := time.Now().Add(fixtureReadyTimeout)
	for s.game.FieldCommander() != "SYNTHETIC-W" || s.edsmDB.Load() == nil {
		if time.Now().After(deadline) {
			t.Fatal("commander not verified")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := s.providers.ActivateAccount("SYNTHETIC-W", false); err != nil {
		t.Fatal(err)
	}
	if err := s.providers.Configure("spansh", providers.Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	if code, body := setupRaw(t, s, map[string]any{"journalConfirmed": true, "commanderConfirmed": true, "everything": true}); code {
		t.Fatalf("unknown fields accepted: %s", body)
	}
	v = setupCall(t, s, "completeGoSetup", map[string]any{"journalConfirmed": true, "commanderConfirmed": true})
	if !v.Completed || !v.JournalConfirmed || !v.CommanderConfirmed || !slices.Equal(v.Tested, []string{"spansh"}) {
		t.Fatalf("finished: %+v", v)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		seen := slices.Clone(hosts)
		mu.Unlock()
		if len(seen) > 0 {
			for _, h := range seen {
				if h != "spansh.co.uk" {
					t.Fatalf("a service the owner did not allow was contacted: %v", seen)
				}
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the allowed service was not checked after setup")
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.Close(context.Background())

	// Restart: the setup stays completed; the settings are as the owner left them.
	s = start()
	t.Cleanup(func() { s.Close(context.Background()) })
	if v := setupCall(t, s, "getGoSetup", map[string]any{}); !v.Completed {
		t.Fatalf("after restart: %+v", v)
	}
	// A damaged record asks for review again and keeps everything else.
	if err := privatefs.Write(profile, setupFile, []byte("{")); err != nil {
		t.Fatal(err)
	}
	if v := setupCall(t, s, "getGoSetup", map[string]any{}); v.Completed || v.Notice == "" {
		t.Fatalf("damaged record: %+v", v)
	}
	if raw, _ := privatefs.Read(profile, "accounts-v1.json"); len(raw) == 0 {
		t.Fatal("the commander choice was removed")
	}
}

func TestFirstRunSetupOnANewProfile(t *testing.T) {
	s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: t.TempDir(), JournalDir: t.TempDir(), EnableJournal: true,
		Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond, ProviderOptions: providers.Options{Vault: &accountTestVault{}, Manual: true}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close(context.Background()) })
	if v := setupCall(t, s, "getGoSetup", map[string]any{}); v.Completed || v.Profile != "new" {
		t.Fatalf("%+v", v)
	}
}

// setupRaw reports whether completeGoSetup accepted the message.
func setupRaw(t *testing.T, s *Server, message any) (bool, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r := rpcWithMessage(t, ctx, dialScoped(t, s, "launcher"), "completeGoSetup", message)
	return r["error"] == nil, string(r["error"])
}
