package explorestate

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

func signalModel(t *testing.T, lines []string) ExplorationView {
	t.Helper()
	m := NewModel()
	address := ""
	for i, line := range lines {
		e, err := journal.ParseLine([]byte(line), journal.SourcePosition{FileID: "signals", Offset: int64(i * 4096), Sequence: uint64(i + 1), Length: int64(len(line) + 1)})
		if err != nil {
			t.Fatal(err)
		}
		m.ApplyEvent("A", e)
		if e.Type == "FSDJump" {
			address = e.SystemAddress
		}
	}
	return m.View("A", address)
}

func signalBody(t *testing.T, v ExplorationView, id string) BodyView {
	t.Helper()
	for _, b := range v.Bodies {
		if b.BodyID == id {
			return b
		}
	}
	t.Fatalf("body %s is not in the survey", id)
	return BodyView{}
}

func recordedSignals(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("../../../tests/testdata/bio-signals/mining-only.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(strings.ReplaceAll(string(raw), "\r\n", "\n")), "\n")
}

// Two bodies from a real 4.5.0.0 session (names and addresses replaced): the
// FSS and the Detailed Surface Scan list mining locations only. The signal
// list is complete, so it is known that there is no biology.
func TestMiningOnlySignalsMeanNoBiology(t *testing.T) {
	lines := recordedSignals(t)
	for _, stage := range []string{"FSSAllBodiesFound", ""} { // after the FSS alone, then after both DSS
		part := lines
		for i, l := range lines {
			if stage != "" && strings.Contains(l, stage) {
				part = lines[:i+1]
			}
		}
		v := signalModel(t, part)
		for id, mining := range map[string]int{"7": 18, "11": 21} {
			b := signalBody(t, v, id)
			if b.BioSignals == nil || *b.BioSignals != 0 || b.MiningSignals == nil || *b.MiningSignals != mining || b.GeoSignals != nil || len(b.GenusIDs) != 0 {
				t.Errorf("stage %q body %s: bio %v mining %v geo %v", stage, id, b.BioSignals, b.MiningSignals, b.GeoSignals)
			}
		}
	}
}

// Only a complete, well-formed list is evidence of absence.
func TestIncompleteSignalListsAreNotZero(t *testing.T) {
	base := recordedSignals(t)[:3]
	scan := `{"timestamp":"2026-12-11T17:10:00Z","event":"Scan","BodyName":"Fixture Mining 9","BodyID":9,"SystemAddress":9007199254749001,"PlanetClass":"Rocky body","Landable":true}`
	event := func(kind, fields string) string {
		return fmt.Sprintf(`{"timestamp":"2026-12-11T17:11:00Z","event":%q,"BodyName":"Fixture Mining 9","BodyID":9,"SystemAddress":9007199254749001%s}`, kind, fields)
	}
	mining := `{"Type":"$PlanetaryMiningLocation_Name;","Count":3}`
	zero, two := 0, 2
	for name, c := range map[string]struct {
		events []string
		want   *int
	}{
		"missing":            {[]string{event("FSSBodySignals", ``)}, nil},
		"null":               {[]string{event("SAASignalsFound", `,"Signals":null`)}, nil},
		"malformed count":    {[]string{event("FSSBodySignals", `,"Signals":[`+mining+`,{"Type":"$SAA_SignalType_Geological;","Count":-1}]`)}, nil},
		"entry without type": {[]string{event("FSSBodySignals", `,"Signals":[{"Count":2}]`)}, nil},
		"wrong shape":        {[]string{event("FSSBodySignals", `,"Signals":{"Type":"x"}`)}, nil},
		"empty list":         {[]string{event("SAASignalsFound", `,"Signals":[],"Genuses":[]`)}, &zero},
		"geology only":       {[]string{event("FSSBodySignals", `,"Signals":[{"Type":"$SAA_SignalType_Geological;","Count":4}]`)}, &zero},
		"biology":            {[]string{event("FSSBodySignals", `,"Signals":[`+mining+`,{"Type":"$SAA_SignalType_Biological;","Count":2}]`)}, &two},
		"genera contradict":  {[]string{event("SAASignalsFound", `,"Signals":[`+mining+`],"Genuses":[{"Genus":"$Codex_Ent_Bacterial_Genus_Name;"}]`)}, nil},
		// The surface scan is the closer look: a later system scan never
		// undoes it, and it corrects an earlier one.
		"DSS corrects FSS": {[]string{event("FSSBodySignals", `,"Signals":[{"Type":"$SAA_SignalType_Biological;","Count":2}]`), event("SAAScanComplete", ``), event("SAASignalsFound", `,"Signals":[`+mining+`],"Genuses":[]`)}, &zero},
		"FSS after DSS":    {[]string{event("SAAScanComplete", ``), event("SAASignalsFound", `,"Signals":[{"Type":"$SAA_SignalType_Biological;","Count":2}]`), event("FSSBodySignals", `,"Signals":[`+mining+`]`)}, &two},
	} {
		b := signalBody(t, signalModel(t, append(append(append([]string{}, base...), scan), c.events...)), "9")
		if (b.BioSignals == nil) != (c.want == nil) || c.want != nil && *b.BioSignals != *c.want {
			t.Errorf("%s: biological signals %v, want %v", name, b.BioSignals, c.want)
		}
	}
}

// A ring or body known only from its mining signals is not a new survey row,
// and an organism witnessed on a body stays, whatever the list says.
func TestNegativeSignalsKeepWitnessedOrganisms(t *testing.T) {
	base := recordedSignals(t)[:3]
	ring := `{"timestamp":"2026-12-11T17:10:00Z","event":"SAASignalsFound","BodyName":"Fixture Mining 4 A Ring","BodyID":40,"SystemAddress":9007199254749001,"Signals":[{"Type":"Alexandrite","Count":2}],"Genuses":[]}`
	if v := signalModel(t, append(append([]string{}, base...), ring)); len(v.Bodies) != 0 {
		t.Fatalf("a ring became a body row: %+v", v.Bodies)
	}
	organic := `{"timestamp":"2026-12-11T17:11:00Z","event":"ScanOrganic","ScanType":"Log","Genus":"$Codex_Ent_Bacterial_Genus_Name;","Genus_Localised":"Bacterium","Species":"$Codex_Ent_Bacterial_01_Name;","Species_Localised":"Bacterium Aurasus","SystemAddress":9007199254749001,"Body":9}`
	none := `{"timestamp":"2026-12-11T17:12:00Z","event":"SAASignalsFound","BodyName":"Fixture Mining 9","BodyID":9,"SystemAddress":9007199254749001,"Signals":[],"Genuses":[]}`
	b := signalBody(t, signalModel(t, append(append([]string{}, base...), organic, none)), "9")
	if len(b.Organisms) != 1 || b.BioSignals == nil || *b.BioSignals != 0 {
		t.Fatalf("organisms %d, signals %v", len(b.Organisms), b.BioSignals)
	}
}
