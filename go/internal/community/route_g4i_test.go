package community

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/history"
)

// g4iRoute is a mocked EDSM for route astronomy: Alpha has full bodies with
// a discoverer, Gamma is unknown to EDSM, Delta is known but its record has
// no bodies.
type g4iRoute struct {
	mu    sync.Mutex
	calls map[string]int
}

func (f *g4iRoute) count(k string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[k]
}

func (f *g4iRoute) client() *http.Client {
	return &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		q := r.URL.Query()
		switch r.URL.Path {
		case "/api-v1/systems":
			f.calls["metadata"]++
			f.calls["metadataNames"] = len(q["systemName[]"])
			if q.Get("showId") != "1" {
				return reply(400, "")
			}
			return reply(200, `[{"name":"Fixture Alpha","id":1,"id64":1},{"name":"Fixture Delta","id":4,"id64":4},{"name":"Fixture Beta","id":2,"id64":2}]`)
		case "/api-system-v1/bodies":
			name := q.Get("systemName")
			f.calls[name]++
			switch name {
			case "Fixture Alpha":
				return reply(200, `{"name":"Fixture Alpha","id64":1,"bodyCount":2,"bodies":[
					{"bodyId":0,"name":"Fixture Alpha","type":"Star","subType":"K (Yellow-Orange) Star","solarMasses":0.8,"isMainStar":true,"discovery":{"commander":"Fixture Pilot","date":"3305-01-01 00:00:00"}},
					{"bodyId":1,"name":"Fixture Alpha 1","type":"Planet","subType":"Earth-like world","earthMasses":1,"terraformingState":"Not terraformable","signals":{"signals":{"$SAA_SignalType_Biological;":2}}}]}`)
			case "Fixture Delta":
				return reply(200, `{"name":"Fixture Delta","id64":4,"bodies":[]}`)
			case "Fixture Beta":
				return reply(200, `{"name":"Fixture Beta","id64":2,"bodyCount":1,"bodies":[{"bodyId":0,"name":"Fixture Beta","type":"Star","subType":"M (Red dwarf) Star","solarMasses":0.4,"isMainStar":true}]}`)
			}
			return reply(200, `{}`)
		}
		return reply(404, "")
	})}
}

func g4iManager(t *testing.T, profile string, store *history.Store, client *http.Client, clock *time.Time) *Manager {
	t.Helper()
	m := NewWithClock(profile, client, func() time.Time { return *clock })
	if err := m.AttachHistory(store); err != nil {
		t.Fatal(err)
	}
	if err := m.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	return m
}

// G4I item 1: one documented multi-system EDSM request covers the route; a
// system neither Spansh nor EDSM knows is conclusively unrecorded without a
// bodies request; a record with no bodies is incomplete, never "zero
// bodies"; route summaries carry value, signals and EDSM's discoverer and
// survive a restart without any request; the interactive one-minute EDSM
// budget is not consumed by route astronomy.
func TestRouteAstronomyMetadataIncompleteAndRestart(t *testing.T) {
	ctx := context.WithValue(context.Background(), astronomyOnlyKey{}, astronomyQuery{})
	clock := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	profile, dir := t.TempDir(), t.TempDir()
	store, err := history.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	fake := &g4iRoute{calls: map[string]int{}}
	m := g4iManager(t, profile, store, fake.client(), &clock)
	// Spansh: Alpha and Gamma are not recorded; Delta is recorded without
	// bodies (the physical Eord Prau WR-K b25-11 case).
	m.SetPreferredAstronomy(func(_ context.Context, address string) ([]byte, error) {
		if address == "4" {
			return []byte(`{"system":{"name":"Fixture Delta","id64":4,"bodies":[]}}`), nil
		}
		return nil, history.ErrAstronomyNotRecorded
	})
	route := map[string]string{"1": "Fixture Alpha", "2": "Fixture Beta", "3": "Fixture Gamma", "4": "Fixture Delta"}
	m.SetRouteSystems(route)
	for _, stop := range []struct{ address, name, want string }{
		{"1", "Fixture Alpha", "cached"},
		{"3", "Fixture Gamma", "not_recorded"},
		{"4", "Fixture Delta", "partial"},
	} {
		m.Refresh(ctx, stop.name, stop.address)
		if got := m.AstronomyStatus(stop.name, stop.address); got != stop.want {
			t.Fatalf("%s: %q, want %q", stop.name, got, stop.want)
		}
		clock = clock.Add(AstronomySpacing)
	}
	if fake.count("metadata") != 1 || fake.count("metadataNames") != 4 {
		t.Fatalf("metadata requests %d covering %d systems, want one covering the route", fake.count("metadata"), fake.count("metadataNames"))
	}
	if fake.count("Fixture Gamma") != 0 {
		t.Fatal("EDSM bodies requested for a system EDSM's metadata lookup does not know")
	}
	if fake.count("Fixture Delta") != 1 {
		t.Fatal("an incomplete Spansh record did not lead to the complementary EDSM lookup")
	}
	if e, ok := m.DiscoveryEvidence(context.Background(), "Fixture Gamma", "3"); !ok || e.Checked["spansh"] != "no_record" || e.Checked["edsm"] != "no_record" {
		t.Fatalf("unrecorded evidence %+v", e)
	}
	if err := store.AuthorizeRead("edsm", "api-v1/system", clock); err != nil {
		t.Fatalf("route astronomy consumed the interactive EDSM budget: %v", err)
	}
	check := func(m *Manager) {
		t.Helper()
		s := m.RouteSummaries(context.Background(), route)
		alpha := s["1"] // value: original getSystemValue for the same bodies
		if alpha.Status != "complete" || alpha.Value != 2049642 || alpha.ValuableBodies != 1 || alpha.Discoverer != "Fixture Pilot" || alpha.BioSignals == nil || *alpha.BioSignals != 2 {
			t.Fatalf("Alpha summary %+v", alpha)
		}
		if s["3"].Status != "unrecorded" || s["4"].Status != "incomplete" || s["4"].Bodies != 0 {
			t.Fatalf("Gamma %+v Delta %+v", s["3"], s["4"])
		}
		if _, ok := s["2"]; ok {
			t.Fatalf("Beta has a summary without any lookup: %+v", s["2"])
		}
	}
	check(m)
	m.Close()
	before := fake.count("metadata") + fake.count("Fixture Alpha") + fake.count("Fixture Delta")
	m = g4iManager(t, profile, store, fake.client(), &clock)
	defer m.Close()
	check(m)
	if after := fake.count("metadata") + fake.count("Fixture Alpha") + fake.count("Fixture Delta"); after != before {
		t.Fatalf("restart repeated requests: %d -> %d", before, after)
	}
	if err := store.Close(); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// Route astronomy waits for its own request spacing instead of failing: a
// second lookup inside the spacing is delayed, not reported rate limited.
func TestRouteAstronomyWaitsForItsOwnSpacing(t *testing.T) {
	ctx := context.WithValue(context.Background(), astronomyOnlyKey{}, astronomyQuery{})
	store, err := history.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var mu sync.Mutex
	sent := []time.Time{}
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		sent = append(sent, time.Now())
		mu.Unlock()
		name := r.URL.Query().Get("systemName")
		id := map[string]string{"Fixture Alpha": "1", "Fixture Beta": "2"}[name]
		return reply(200, `{"name":"`+name+`","id64":`+id+`,"bodyCount":1,"bodies":[{"bodyId":0,"name":"`+name+`","type":"Star","subType":"M (Red dwarf) Star"}]}`)
	})}
	m := NewWithClock(t.TempDir(), client, steadyClock())
	m.edsmAstronomySpacing = 300 * time.Millisecond
	m.astronomySpacing = 0
	if err := m.AttachHistory(store); err != nil {
		t.Fatal(err)
	}
	if err := m.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	m.Refresh(ctx, "Fixture Alpha", "1")
	m.Refresh(ctx, "Fixture Beta", "2")
	if a, b := m.AstronomyStatus("Fixture Alpha", "1"), m.AstronomyStatus("Fixture Beta", "2"); a != "cached" || b != "cached" {
		t.Fatalf("statuses %q %q", a, b)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(sent) != 2 || sent[1].Sub(sent[0]) < 250*time.Millisecond {
		t.Fatalf("requests %v not spaced by the astronomy budget", sent)
	}
	if strings.Contains(m.AstronomyStatus("Fixture Beta", "2"), "rate") {
		t.Fatal("waiting reported as a rate limit")
	}
}
