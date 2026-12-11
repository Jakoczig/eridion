package navcontext

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

// Real 4.5.0.0 records (see "source" in the file): every security token the
// game writes gets its own level, and the government stays a separate fact.
func TestUpdate45RealSystemRecords(t *testing.T) {
	raw, err := os.ReadFile("testdata/eddn-4.5.0.0-systems.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct{ Records []json.RawMessage }
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i, record := range file.Records {
		var fields struct {
			Timestamp                        time.Time
			StarSystem, Event                string
			SystemSecurity, SystemGovernment string
			SystemAddress                    json.Number
		}
		if err := json.Unmarshal(record, &fields); err != nil {
			t.Fatal(err)
		}
		m := New()
		m.Apply("F1", event(t, fmt.Sprintf(`{"timestamp":%q,"event":"LoadGame","FID":"F1"}`, fields.Timestamp.Add(-time.Minute).Format(time.RFC3339))), journal.Replay)
		m.Apply("F1", event(t, string(record)), journal.Live)
		p := m.states["F1"].current
		if p == nil || p.Name != fields.StarSystem || p.SecurityClass == "" || p.Security == "" {
			t.Fatalf("record %d (%s): %+v", i, fields.SystemSecurity, p)
		}
		criminalLevel := p.SecurityClass == "low_criminal" || p.SecurityClass == "medium_criminal" || p.SecurityClass == "high_criminal"
		if criminalLevel != (fields.SystemGovernment == "$government_Anarchy;") || criminalLevel != (p.Government == "Criminal") {
			t.Errorf("%s: level %s with government %q", fields.StarSystem, p.SecurityClass, p.Government)
		}
		if (p.SecurityClass == "unpoliced") != (fields.SystemGovernment == "$government_None;") {
			t.Errorf("%s: %s is not the uninhabited level", fields.StarSystem, p.SecurityClass)
		}
		seen[p.SecurityClass] = true
	}
	if len(seen) != 7 {
		t.Fatalf("levels covered: %v", seen)
	}
}

// A record written before 4.5 keeps its own words.
func TestLegacyAnarchyRecordKeepsItsMeaning(t *testing.T) {
	m := New()
	m.Apply("F1", event(t, `{"timestamp":"2026-11-01T10:00:00Z","event":"LoadGame","FID":"F1"}`), journal.Replay)
	m.Apply("F1", event(t, `{"timestamp":"2026-11-01T10:01:00Z","event":"FSDJump","StarSystem":"Old","SystemAddress":7,"StarPos":[1,2,3],"SystemSecurity":"$GAlAXY_MAP_INFO_state_anarchy;","SystemSecurity_Localised":"Anarchy","SystemGovernment":"$government_Anarchy;","SystemGovernment_Localised":"Anarchy"}`), journal.Replay)
	if p := m.states["F1"].current; p == nil || p.Security != "Anarchy" || p.SecurityClass != "anarchy" || p.Government != "Anarchy" {
		t.Fatalf("%+v", p)
	}
}

func event(t *testing.T, line string) journal.Event {
	t.Helper()
	e, err := journal.ParseLine([]byte(line), journal.SourcePosition{})
	if err != nil {
		t.Fatal(err)
	}
	return e
}
