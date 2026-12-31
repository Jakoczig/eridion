package providers

import (
	"context"
	"testing"
)

// 21 December (review finding 5): outcomes carry their class and order, so
// the service round shows the newest one; the system map's EDSM lookups
// count for EDSM public reference.
func TestGameplayOutcomesAreClassifiedAndOrdered(t *testing.T) {
	m := New(context.Background(), t.TempDir(), Options{Vault: &testVault{}, Manual: true})
	defer m.Close()
	for _, c := range []struct {
		status int
		class  string
	}{{401, TestAuthRejected}, {403, TestAuthRejected}, {503, TestProviderError}, {0, TestNetworkUnavailable}, {429, TestRateLimited}, {200, TestSuccess}} {
		m.RecordGameplayOutcome(EDSMReferenceID, "system map", c.status, "fixture")
		var d ServiceDiagnostics
		for _, x := range m.Diagnostics() {
			if x.ID == EDSMReferenceID {
				d = x
			}
		}
		newest := d.LastSuccess
		if f := d.LastFailure; f != nil && (newest == nil || f.Seq > newest.Seq) {
			newest = f
		}
		if newest == nil || newest.Class != c.class || newest.Operation != "system map" {
			t.Fatalf("HTTP %d: %+v", c.status, newest)
		}
	}
}
