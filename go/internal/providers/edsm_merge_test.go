package providers

import (
	"context"
	"testing"
)

// 19 December: the map's EDSM switch merges into EDSM public reference's
// Read permission for every stored commander, never widening either.
func TestEDSMMergeNeverWidensAPermission(t *testing.T) {
	setup := func(read bool) *Manager {
		m := New(context.Background(), t.TempDir(), Options{Vault: &testVault{}, Manual: true})
		t.Cleanup(m.Close)
		m.mu.Lock()
		m.accountFID = "SYNTHETIC-A"
		m.states[EDSMReferenceID].config = Config{Read: read}
		m.accountConfigs = map[string]map[string]storedConfig{
			hash("SYNTHETIC-B"): {EDSMReferenceID: {Config: Config{Read: true}}},
			hash("SYNTHETIC-C"): {},
		}
		m.mu.Unlock()
		return m
	}
	other := func(m *Manager, fid string) bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.accountConfigs[hash(fid)][EDSMReferenceID].Read
	}
	// The map lookups were off: no commander keeps EDSM public reads.
	m := setup(true)
	if changed, err := m.MergeEDSMMapConsent(false); err != nil || !changed {
		t.Fatalf("map off: %v %v", changed, err)
	}
	if m.ReadConsent(EDSMReferenceID) || other(m, "SYNTHETIC-B") {
		t.Fatal("EDSM public reads kept without the map permission")
	}
	// The map lookups were on: Read is not turned on for anyone; the
	// commanders without it lose the map lookups, which is reported.
	m = setup(false)
	if changed, err := m.MergeEDSMMapConsent(true); err != nil || !changed {
		t.Fatalf("map on, read off: %v %v", changed, err)
	}
	if m.ReadConsent(EDSMReferenceID) || !other(m, "SYNTHETIC-B") || other(m, "SYNTHETIC-C") {
		t.Fatal("a Read permission was widened or dropped")
	}
	// Both on everywhere: nothing changes and nothing is reported.
	m = setup(true)
	m.mu.Lock()
	delete(m.accountConfigs, hash("SYNTHETIC-C"))
	m.mu.Unlock()
	if changed, err := m.MergeEDSMMapConsent(true); err != nil || changed || !m.ReadConsent(EDSMReferenceID) || !other(m, "SYNTHETIC-B") {
		t.Fatalf("both on: %v %v", changed, err)
	}
	// The notice stays until the permission changes.
	m.SetConsentNotice(EDSMReferenceID, "fixture notice")
	if got := statusOf(m, EDSMReferenceID).ConsentNotice; got != "fixture notice" {
		t.Fatalf("notice %q", got)
	}
	if err := m.SetReadConsent(EDSMReferenceID, false); err != nil {
		t.Fatal(err)
	}
	if got := statusOf(m, EDSMReferenceID); got.ConsentNotice != "" || got.Config.Read {
		t.Fatalf("after the owner's change: %+v", got)
	}
}

func statusOf(m *Manager, id string) Status {
	for _, s := range m.Status() {
		if s.Capability.ID == id {
			return s
		}
	}
	return Status{}
}
