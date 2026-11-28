package gamestate

import (
	"testing"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

func TestLegacyTransitionsUseOnlyLiveHostEvidence(t *testing.T) {
	s := Service{
		opts:       Options{LegacyTrial: true},
		active:     "A",
		accounts:   AccountSettings{Default: "A"},
		commanders: map[string]commanderState{"A": {systemAddress: "123"}},
	}
	jump := journal.Event{Type: "StartJump", Raw: []byte(`{"JumpType":"Hyperspace","Private":"sentinel"}`)}
	s.captureLegacyTransitionLocked(jump, journal.Replay)
	if s.legacyTransition.Sequence != 0 {
		t.Fatal("historical jump emitted a transition")
	}
	s.captureLegacyTransitionLocked(jump, journal.Live)
	if s.legacyTransition.Sequence != 1 || s.legacyTransition.JumpType != "Hyperspace" {
		t.Fatal("live hyperspace transition absent")
	}
	s.captureLegacyTransitionLocked(journal.Event{Type: "ApproachBody", SystemAddress: "999"}, journal.Live)
	if s.legacyTransition.Sequence != 1 {
		t.Fatal("unrelated system produced a transition")
	}
	s.captureLegacyTransitionLocked(journal.Event{Type: "ApproachBody", SystemAddress: "123"}, journal.Live)
	if s.legacyTransition.Sequence != 2 || s.legacyTransition.Event != "ApproachBody" {
		t.Fatal("verified approach did not produce a transition")
	}
	s.captureLegacyTransitionLocked(journal.Event{Type: "Loadout", Raw: []byte(`{"ShipName":"PRIVATE"}`)}, journal.Live)
	if s.legacyTransition.Sequence != 3 || s.legacyTransition.Event != "Loadout" {
		t.Fatal("verified live loadout did not request a scoped refresh")
	}
	s.active = "B"
	s.captureLegacyTransitionLocked(jump, journal.Live)
	if s.legacyTransition.Sequence != 3 {
		t.Fatal("another commander's transition was emitted")
	}
}
