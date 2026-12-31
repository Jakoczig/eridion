package webapp

import (
	"testing"

	"github.com/Jakoczig/eridion/go/internal/activitystate"
	"github.com/Jakoczig/eridion/go/internal/gamestate"
)

// Final verification (persistence): an incomplete limpet tally is shown as
// unknown, never as a confirmed count.
func TestLegacyMiningOmitsIncompleteLimpetTally(t *testing.T) {
	var w gamestate.WorkspaceView
	w.Activity.Mining = activitystate.MiningView{Evidence: "journal_last_known", LimpetsLaunched: 3}
	if got := legacyMining(w)["limpets"].(map[string]any); got["used"] != uint64(3) {
		t.Fatalf("complete tally: %#v", got)
	}
	w.Activity.Mining.Evidence = "partial"
	if got := legacyMining(w)["limpets"].(map[string]any); got["used"] != nil {
		t.Fatalf("incomplete tally reported as a count: %#v", got)
	}
}
