package community

import (
	"context"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/history"
)

// G4I concurrency check 2: consent disabled while a status or summary read
// runs outside the manager mutex. Nothing read under the old consent is
// returned or remembered.
func TestConsentDisabledDuringUnlockedReads(t *testing.T) {
	ctx := context.WithValue(context.Background(), astronomyOnlyKey{}, astronomyQuery{})
	clock := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	store, err := history.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	fake := &g4iRoute{calls: map[string]int{}}
	m := g4iManager(t, t.TempDir(), store, fake.client(), &clock)
	m.SetPreferredAstronomy(func(context.Context, string) ([]byte, error) { return nil, history.ErrAstronomyNotRecorded })
	m.Refresh(ctx, "Fixture Alpha", "1")
	systems := map[string]string{"1": "Fixture Alpha"}
	// A restart-like state: the record is only in the persistent cache, so
	// both reads must query SQLite without the mutex.
	m.mu.Lock()
	m.cache = map[string]entry{}
	m.mu.Unlock()
	if s := m.AstronomyStatuses(context.Background(), systems)["1"]; s != "cached" {
		t.Fatalf("precondition: status %q", s)
	}
	if got := m.RouteSummaries(context.Background(), systems); got["1"].Status != "complete" {
		t.Fatalf("precondition: summaries %+v", got)
	}
	m.mu.Lock()
	m.summaries = nil
	m.mu.Unlock()

	testAfterUnlockedRead = func() {
		testAfterUnlockedRead = nil // once
		if err := m.SetEnabled(false); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { testAfterUnlockedRead = nil })
	if s := m.AstronomyStatuses(context.Background(), systems)["1"]; s != "disabled" {
		t.Fatalf("status read across a consent change returned %q, want disabled", s)
	}
	if err := m.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	testAfterUnlockedRead = func() {
		testAfterUnlockedRead = nil
		if err := m.SetEnabled(false); err != nil {
			t.Error(err)
		}
	}
	if got := m.RouteSummaries(context.Background(), systems); len(got) != 0 {
		t.Fatalf("summaries read across a consent change were returned: %+v", got)
	}
	m.mu.Lock()
	remembered := len(m.summaries)
	m.mu.Unlock()
	if remembered != 0 {
		t.Fatalf("%d summaries remembered from a read across a consent change", remembered)
	}
	// Re-enabled, a new read returns the cached record again.
	if err := m.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	if got := m.RouteSummaries(context.Background(), systems); got["1"].Status != "complete" {
		t.Fatalf("after re-enabling: %+v", got)
	}
}
