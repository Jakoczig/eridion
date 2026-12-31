package providers

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

// 13 December (production qualification): EDDN journal/1 messages carry
// the horizons and odyssey flags from LoadGame ("MUST be added"), and only
// the flags LoadGame reported; the public system facts are kept; personal
// faction fields and _Localised keys are removed; the result validates
// against the bundled live schema. Mocked transport.
func TestEDDNJournalContract(t *testing.T) {
	for name, load := range map[string]string{
		"both flags":        `{"event":"LoadGame","FID":"SYNTHETIC-A","Commander":"Fixture CMDR","Horizons":true,"Odyssey":true}`,
		"no Odyssey in 3.8": `{"event":"LoadGame","FID":"SYNTHETIC-A","Commander":"Fixture CMDR","Horizons":true}`,
	} {
		t.Run(name, func(t *testing.T) {
			var sent map[string]any
			m, _ := testManager(t, func(r *http.Request) (*http.Response, error) {
				b, _ := io.ReadAll(r.Body)
				d := json.NewDecoder(strings.NewReader(string(b)))
				d.UseNumber()
				if err := d.Decode(&sent); err != nil {
					t.Fatal(err)
				}
				return reply(`OK`, 200), nil
			})
			m.Observe(event(t, load), journal.Replay)
			if err := m.Configure("eddn", Config{Upload: true, Categories: []string{"travel"}}); err != nil {
				t.Fatal(err)
			}
			m.Observe(event(t, `{"timestamp":"2026-11-14T12:00:00Z","event":"FSDJump","StarSystem":"Fixture","SystemAddress":9007199254740993,"StarPos":[1,2,3],"JumpDist":12,"FuelUsed":2,"FuelLevel":20,"BoostUsed":1,"Wanted":true,`+
				`"SystemEconomy":"$economy_Extraction;","SystemEconomy_Localised":"Extraction","SystemSecurity":"$SYSTEM_SECURITY_low;","Population":1200,"SystemAllegiance":"Independent",`+
				`"Factions":[{"Name":"Fixture Union","FactionState":"None","Influence":0.6,"MyReputation":40.0,"HappiestSystem":true,"HomeSystem":true,"SquadronFaction":false,"Happiness_Localised":"Happy"}],"SystemFaction":{"Name":"Fixture Union"}}`), journal.Live)
			m.dispatch("eddn")
			if sent == nil {
				t.Fatal("nothing sent")
			}
			if err := validateEDDN(sent); err != nil {
				t.Fatalf("schema: %v", err)
			}
			msg := sent["message"].(map[string]any)
			if msg["horizons"] != true {
				t.Fatalf("horizons: %v", msg["horizons"])
			}
			if _, has := msg["odyssey"]; has != (name == "both flags") {
				t.Fatalf("odyssey present %v for %s", has, name)
			}
			raw, _ := json.Marshal(msg)
			for _, private := range []string{"JumpDist", "FuelUsed", "FuelLevel", "BoostUsed", "Wanted", "MyReputation", "HappiestSystem", "HomeSystem", "SquadronFaction", "_Localised"} {
				if strings.Contains(string(raw), private) {
					t.Fatalf("%s sent: %s", private, raw)
				}
			}
			for _, public := range []string{`"Population":1200`, `"SystemSecurity"`, `"SystemEconomy"`, `"Fixture Union"`, `"Influence":0.6`} {
				if !strings.Contains(string(raw), public) {
					t.Fatalf("%s missing: %s", public, raw)
				}
			}
		})
	}
}

// EDSM: the documented discard list is read (once a day) and discarded
// event types are not queued; other events go as the unmodified line with
// the transient state.
func TestEDSMDiscardListAndTransientState(t *testing.T) {
	var discardReads, uploads int
	var message string
	m, _ := testManager(t, func(r *http.Request) (*http.Response, error) {
		if r.Method == "GET" && r.URL.Path == "/api-journal-v1/discard" {
			discardReads++
			return reply(`["Scan","Music"]`, 200), nil
		}
		uploads++
		b, _ := io.ReadAll(r.Body)
		message = string(b)
		return reply(`{"msgnum":100,"msg":"OK","events":[{"msgnum":100}]}`, 200), nil
	})
	if err := m.SetCredential("edsm", Credential{APIKey: "fixture-key", Commander: "Fixture CMDR"}); err != nil {
		t.Fatal(err)
	}
	if err := m.Configure("edsm", Config{Upload: true, Categories: []string{"travel", "exploration"}}); err != nil {
		t.Fatal(err)
	}
	m.RefreshEDSMDiscard(t.Context())
	m.RefreshEDSMDiscard(t.Context()) // within a day: not read again
	if discardReads != 1 {
		t.Fatalf("discard list read %d times", discardReads)
	}
	m.Observe(event(t, `{"timestamp":"2026-11-14T12:00:00Z","event":"Scan","BodyName":"Fixture 1","BodyID":1,"StarSystem":"Fixture","SystemAddress":9007199254740993}`), journal.Live)
	if q := len(m.states["edsm"].queue); q != 0 {
		t.Fatalf("a discarded event was queued: %d", q)
	}
	m.Observe(event(t, jump), journal.Live)
	m.dispatch("edsm")
	if uploads != 1 || !strings.Contains(message, "_systemAddress") || !strings.Contains(message, "_systemName") {
		t.Fatalf("uploads %d, message %s", uploads, message)
	}
}
