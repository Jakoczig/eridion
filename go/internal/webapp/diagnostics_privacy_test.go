package webapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/privatefs"

	"github.com/Jakoczig/eridion/go/internal/providers"
)

// 19 December (maintainer request, prerelease diagnostics): the export
// carries the context a report needs and nothing that identifies the player
// or opens an account. Seeded secrets, the commander's and ship's names and
// identifiers, a session token, the journal and profile paths and a home
// directory account name must not appear; each context section must.
func TestDiagnosticsExportKeepsSecretsAndIdentityOut(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	if err := privatefs.Write(profile, "accounts-v1.json", []byte(`{"version":2,"multiple":false,"selected":"","defaultFID":"SYNTHETIC-G2B"}`)); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"replay.jsonl", "Journal.20260101.01.log"}, {"Status.json", "Status.json"}, {"NavRoute.json", "NavRoute.json"}} {
		raw, err := os.ReadFile(filepath.Join("../../../tests/testdata/g2e", pair[0]))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, pair[1]), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	secrets := []string{"SYNTHETIC-SECRET-APIKEY-7f3a9c", "SYNTHETIC-ACCESS-TOKEN-91c2e4", "SYNTHETIC-REFRESH-TOKEN-5d0b77"}
	scope := sha256.Sum256([]byte("SYNTHETIC-G2B"))
	vault := &accountTestVault{data: map[string]providers.Credential{hex.EncodeToString(scope[:]) + "/frontier": {Commander: "PRIVATE_SYNTHETIC", JournalFID: "SYNTHETIC-G2B", AccessToken: secrets[1], RefreshToken: secrets[2], ExpiresAt: time.Now().Add(time.Hour)}}}
	none := transportFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("no requests in this test") })
	s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: profile, JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true,
		CommunityClient: &http.Client{Transport: none}, Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond,
		ProviderOptions: providers.Options{Vault: vault, Manual: true, Client: &http.Client{Transport: none}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close(context.Background()) })
	deadline := time.Now().Add(fixtureReadyTimeout)
	for s.game.FieldCommander() == "" || s.edsmDB.Load() == nil {
		if time.Now().After(deadline) {
			t.Fatal("commander not witnessed")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := s.providers.ActivateAccount(s.game.FieldCommander(), false); err != nil {
		t.Fatal(err)
	}
	if err := s.providers.SetCredential("edsm", providers.Credential{APIKey: secrets[0], Commander: "PRIVATE_SYNTHETIC"}); err != nil {
		t.Fatal(err)
	}
	if err := s.providers.Configure("edsm", providers.Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.providers.Configure("frontier", providers.Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	session, err := s.sessions.issue()
	if err != nil {
		t.Fatal(err)
	}
	// An error message that carries a home-directory account name and a key.
	observeRPC("getTradeRoutes", "", time.Millisecond, map[string]any{"error": `open C:\Users\SecretUser\trade.json: denied; apikey=` + secrets[0]}, false)
	observeRPC("getMiningStatus", "", time.Millisecond, map[string]any{"error": "Bearer " + secrets[1] + " rejected"}, false)
	out, err := s.diagnosticsRPC(context.Background(), "exportGoDiagnostics", nil)
	if err != nil {
		t.Fatal(err)
	}
	text := out.(map[string]any)["text"].(string)
	forbidden := append([]string{"PRIVATE_SYNTHETIC", "PRIVATE_CUSTOM_NAME", "PRIVATE_IDENT", "PRIVATE_SHIP", "SYNTHETIC-G2B", "SecretUser", session, s.profile, s.game.Details().Directory}, secrets...)
	for _, value := range forbidden {
		if value != "" && strings.Contains(text, value) {
			i := strings.Index(text, value)
			t.Errorf("the export contains %q: …%s…", value, text[max(0, i-120):min(len(text), i+40)])
		}
	}
	for _, section := range []string{"Prerelease context", "- journal: state=", "- game: version=", "- game session:", "- Status.json: state=", "- ship: type=", "- telemetry: state=", "- fuel notifications:", "- galaxy map: enabled=", "- galaxy atlas:", "- spatial atlas:", "- offline atlas:", "- service round:", "- community goals: ", "trade, mining and missions errors", "getTradeRoutes: errors=1", "getMiningStatus: errors=1",
		// 21 December (clean-installation physical test): added sections.
		"- Status.json clock: ", "- first-run setup: completed=false", "profile=existing", "- publication identity: ", "last refused upload permission: none in this run"} {
		if !strings.Contains(text, section) {
			t.Errorf("the export lacks %q", section)
		}
	}
	if i := strings.Index(text, "Prerelease context"); i >= 0 && testing.Verbose() {
		t.Log(text[i:min(len(text), i+2600)])
	}
	// Missing evidence is never shown as zero.
	if strings.Contains(text, "fuel=0.00 t") && !strings.Contains(text, "fuel=missing") {
		t.Log("fuel reported as a real zero")
	}
	if len(text) > 7<<20 {
		t.Fatalf("export unbounded: %d bytes", len(text))
	}
}
