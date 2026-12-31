package providers

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

// 13 December (production qualification): a publishing release sends
// isBeingDeveloped false (it only skips Inara's global events; inara
// README). These tests previously expected true for the preview build.
func TestInaraRegisteredPreviewAndOrderedReceipts(t *testing.T) {
	for _, tc := range []struct {
		name, response string
		sent           uint64
	}{
		{"mixed", `{"header":{"eventStatus":200},"events":[{"eventStatus":200},{"eventStatus":400}]}`, 1},
		{"short", `{"header":{"eventStatus":200},"events":[{"eventStatus":200}]}`, 0},
		{"refused", `{"header":{"eventStatus":400},"events":[{"eventStatus":200},{"eventStatus":200}]}`, 0},
		{"warning", `{"header":{"eventStatus":200},"events":[{"eventStatus":204},{"eventStatus":202}]}`, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
			calls := 0
			m := New(context.Background(), t.TempDir(), Options{Manual: true, Vault: &testVault{}, Now: func() time.Time { return now }, Client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				raw, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatal(err)
				}
				payload := object(raw)
				header, _ := payload["header"].(map[string]any)
				events, _ := payload["events"].([]any)
				if r.Method != "POST" || r.URL.String() != "https://inara.cz/inapi/v1/" || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Authorization") != "" ||
					header["appName"] != "ERIDION" || header["appVersion"] != version || header["isBeingDeveloped"] != false || header["APIkey"] != "synthetic-key" || header["commanderName"] != "Fixture CMDR" || len(events) != 2 {
					t.Fatalf("unexpected preview contract: %s %s %s", r.Method, r.URL, raw)
				}
				for i, name := range []string{"Fixture", "Fixture Second"} {
					row, _ := events[i].(map[string]any)
					data, _ := row["eventData"].(map[string]any)
					if row["eventName"] != "addCommanderTravelFSDJump" || data["starsystemName"] != name {
						t.Fatalf("out-of-order batch event %d", i)
					}
				}
				return reply(tc.response, 200), nil
			})}})
			t.Cleanup(m.Close)
			session(t, m)
			state := m.states["inara"]
			if state.config.Upload || state.config.Read || state.lastSuccess != "" {
				t.Fatal("registration enabled consent or implied a live connection")
			}
			if err := m.SetCredential("inara", Credential{APIKey: "synthetic-key", Commander: "Fixture CMDR"}); err != nil {
				t.Fatal(err)
			}
			m.Observe(event(t, jump), journal.Live)
			if len(state.queue) != 0 {
				t.Fatal("queued before consent")
			}
			if err := m.Configure("inara", Config{Upload: true, Categories: []string{"travel"}}); err != nil {
				t.Fatal(err)
			}
			m.Observe(event(t, jump), journal.Live)
			m.Observe(event(t, strings.Replace(jump, `"Fixture"`, `"Fixture Second"`, 1)), journal.Live)
			m.dispatch("inara")
			if calls != 1 || state.sent != tc.sent || state.counts["travel"] != tc.sent {
				t.Fatalf("calls=%d confirmed=%d by category=%d", calls, state.sent, state.counts["travel"])
			}
		})
	}
}

func TestInaraMaterialsRequiresUnambiguousFullSnapshot(t *testing.T) {
	m, _ := testManager(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("adapter test contacted transport")
		return nil, nil
	})
	for _, tc := range []struct {
		name, fields string
		want         bool
	}{
		{"complete", `"Raw":[{"Name":"iron","Count":1}],"Manufactured":[],"Encoded":[]`, true},
		{"missing category", `"Raw":[{"Name":"iron","Count":1}],"Manufactured":[]`, false},
		{"null category", `"Raw":null,"Manufactured":[],"Encoded":[]`, false},
		{"malformed count", `"Raw":[{"Name":"iron","Count":1.5}],"Manufactured":[],"Encoded":[]`, false},
		{"duplicate material", `"Raw":[{"Name":"iron","Count":1}],"Manufactured":[{"Name":"Iron","Count":2}],"Encoded":[]`, false},
		{"empty material name", `"Raw":[{"Name":" ","Count":1}],"Manufactured":[],"Encoded":[]`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := event(t, `{"event":"Materials","timestamp":"2026-11-14T12:00:00Z",`+tc.fields+`}`)
			raw, _, _, err := m.encode("inara", e, object(e.Raw), Credential{APIKey: "synthetic-key"})
			if (err == nil) != tc.want {
				t.Fatalf("material upload permitted=%v", err == nil)
			}
			if tc.want && !strings.Contains(string(raw), `"eventName":"setCommanderInventoryMaterials"`) {
				t.Fatal("missing full inventory event")
			}
		})
	}
}

func TestInaraRegisteredReadOnlyPreview(t *testing.T) {
	calls := 0
	m := New(context.Background(), t.TempDir(), Options{Manual: true, Vault: &testVault{}, Client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		payload := object(raw)
		header, _ := payload["header"].(map[string]any)
		events, _ := payload["events"].([]any)
		if header["appName"] != "ERIDION" || header["isBeingDeveloped"] != false || header["commanderName"] != "Fixture CMDR" || header["APIkey"] != "synthetic-key" || len(events) != 1 {
			t.Fatalf("unexpected read contract: %s", raw)
		}
		row, _ := events[0].(map[string]any)
		query, _ := row["eventData"].(map[string]any)
		if row["eventName"] != "getCommanderProfile" || query["searchName"] != "Fixture CMDR" {
			t.Fatalf("unexpected profile query: %s", raw)
		}
		return reply(`{"header":{"eventStatus":200,"eventData":{"userID":555}},"events":[{"eventStatus":200,"eventData":{"userID":555,"commanderName":"Fixture CMDR"}}]}`, 200), nil
	})}})
	t.Cleanup(m.Close)
	session(t, m)
	if err := m.SetCredential("inara", Credential{APIKey: "synthetic-key", Commander: "Fixture CMDR"}); err != nil {
		t.Fatal(err)
	}
	if err := m.Configure("inara", Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := m.Read(context.Background(), "inara", "profile", "")
	if err != nil || snapshot == nil || calls != 1 || m.states["inara"].config.Upload {
		t.Fatalf("read-only profile request: calls=%d err=%v", calls, err)
	}
}
