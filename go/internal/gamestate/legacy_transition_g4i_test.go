package gamestate

import (
	"fmt"
	"testing"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

// G4I final refinement, item 1: every live transition is kept in order (an
// arrival and the arrival star's Scan land together), with the identity the
// terminal's auto-switch needs: system, body, scan type and the number of
// biological signals. Replay still produces nothing.
func TestLegacyTransitionsKeepOrderAndIdentity(t *testing.T) {
	s := Service{
		opts:       Options{LegacyTrial: true},
		active:     "A",
		accounts:   AccountSettings{Default: "A"},
		commanders: map[string]commanderState{"A": {systemAddress: "123"}},
		views:      newProjectionState(),
	}
	s.captureLegacyTransitionLocked(journal.Event{Type: "Scan", SystemAddress: "123", Raw: []byte(`{"ScanType":"AutoScan","BodyID":0}`)}, journal.Replay)
	if len(s.legacyTransitions) != 0 {
		t.Fatal("a replayed scan became a live transition")
	}
	s.captureLegacyTransitionLocked(journal.Event{Type: "FSDJump", SystemAddress: "123", SystemName: "Arrival"}, journal.Live)
	s.captureLegacyTransitionLocked(journal.Event{Type: "Scan", SystemAddress: "123", Raw: []byte(`{"ScanType":"AutoScan","BodyID":0}`)}, journal.Live)
	s.captureLegacyTransitionLocked(journal.Event{Type: "SAASignalsFound", SystemAddress: "123", Raw: []byte(`{"BodyID":7,"Signals":[{"Type":"$SAA_SignalType_Biological;","Count":3},{"Type":"$SAA_SignalType_Geological;","Count":2}]}`)}, journal.Live)
	s.captureLegacyTransitionLocked(journal.Event{Type: "FSSBodySignals", SystemAddress: "123", Raw: []byte(`{"BodyID":8,"Signals":[{"Type":"$SAA_SignalType_Geological;","Count":1}]}`)}, journal.Live)
	s.captureLegacyTransitionLocked(journal.Event{Type: "ApproachBody", SystemAddress: "123", Raw: []byte(`{"BodyID":7}`)}, journal.Live)
	got := s.legacyTransitions
	if len(got) != 5 || got[0].Event != "FSDJump" || got[1].Event != "Scan" || got[0].SystemAddress != "123" {
		t.Fatalf("transitions: %+v", got)
	}
	if got[1].ScanType != "AutoScan" || got[1].BodyID != "0" {
		t.Fatalf("scan identity: %+v", got[1])
	}
	if got[2].BodyID != "7" || got[2].BioSignals == nil || *got[2].BioSignals != 3 || got[3].BioSignals == nil || *got[3].BioSignals != 0 {
		t.Fatalf("signal counts: %+v %+v", got[2], got[3])
	}
	if got[4].BodyID != "7" || got[4].BioSignals != nil {
		t.Fatalf("approach without journal signal data must leave the count unknown: %+v", got[4])
	}
	for i := 0; i < 40; i++ {
		s.captureLegacyTransitionLocked(journal.Event{Type: "Scan", SystemAddress: "123", Raw: []byte(fmt.Sprintf(`{"ScanType":"Detailed","BodyID":%d}`, i))}, journal.Live)
	}
	if n := len(s.legacyTransitions); n != legacyTransitionWindow || s.legacyTransitions[n-1].BodyID != "39" {
		t.Fatalf("window: %d, last %+v", n, s.legacyTransitions[n-1])
	}
}

func TestSidecarReadClassificationIsAllowlisted(t *testing.T) {
	for in, want := range map[string]string{"changing": "changing", "invalid": "invalid", "valid": "valid", "oauth-like-secret": "other", "": "other"} {
		if got := sidecarReadState(in); got != want {
			t.Fatalf("%q -> %q", in, got)
		}
	}
	for in, want := range map[string]string{"": "none", "empty": "empty", "partial": "partial", "something": "other"} {
		if got := sidecarReadDetail(in); got != want {
			t.Fatalf("%q -> %q", in, got)
		}
	}
}
