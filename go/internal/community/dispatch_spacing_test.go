package community

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/history"
)

// stalled holds a manager's next request for as long as stall says, after its
// slot has been recorded and before it is sent, as a slow disk does. The
// consent that is read again just before sending is the place for it.
func stalled(m *Manager, store *history.Store, budget string, spacing time.Duration, now func() time.Time, stall func()) {
	before, _, _ := store.ReadAvailabilityEvery(budget, "", now(), spacing)
	done := false
	m.SetConsentGate(func() (string, bool) {
		if at, _, err := store.ReadAvailabilityEvery(budget, "", now(), spacing); err == nil && !done && at.After(before) && at.After(now()) {
			done = true
			stall()
		}
		return "synthetic", true
	})
}

// steadyClock advances exactly as the timers do. The computer's own clock is
// adjusted while it runs and can read a moment before the end of a wait that
// is over; the lookup is then refused once and asked again later (a Windows
// runner, 30 December; docs/release/verification.md).
func steadyClock() func() time.Time {
	start := time.Now()
	return func() time.Time { return start.Add(time.Since(start)) }
}

// The spacing of separate lookups counts from when the first request was
// sent, not from when its slot was recorded: a slow transaction between the
// two shortened it (a Windows runner, 30 December: 70 of 300 ms). The clock
// stands still except where the test moves it.
func TestSeparateLookupsAreSpacedFromDispatch(t *testing.T) {
	for _, c := range []struct {
		name, budget string
		spacing      time.Duration
		ctx          context.Context
	}{
		{"route astronomy", EDSMAstronomyBudget, EDSMAstronomySpacing, context.WithValue(context.Background(), astronomyOnlyKey{}, astronomyQuery{})},
		{"interactive", "edsm", time.Minute, context.Background()},
	} {
		for _, stall := range []time.Duration{0, 230 * time.Millisecond, c.spacing - time.Nanosecond, 3 * c.spacing} {
			t.Run(c.name+" "+stall.String(), func(t *testing.T) {
				clock := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
				store, err := history.Open(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				defer store.Close()
				var sent []time.Time
				client := &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
					sent = append(sent, clock)
					return reply(200, `{}`) // no record: a lookup of one request
				})}
				// Every lookup has a manager of its own, as after a restart.
				lookup := func(ctx context.Context, name, address string, stall func()) {
					t.Helper()
					m := g4iManager(t, t.TempDir(), store, client, &clock)
					defer m.Close()
					stalled(m, store, c.budget, c.spacing, func() time.Time { return clock }, stall)
					m.Refresh(ctx, name, address)
				}
				lookup(c.ctx, "Fixture Alpha", "1", func() {
					// Another lookup asks while the first is still to be sent.
					clock = clock.Add(stall)
					// A route lookup would wait for its slot: not for long here.
					ctx, cancel := context.WithTimeout(c.ctx, 50*time.Millisecond)
					defer cancel()
					lookup(ctx, "Fixture Delta", "4", func() {})
				})
				if want := clock; len(sent) != 1 || !sent[0].Equal(want) {
					t.Fatalf("the first request was sent at %v, not %v", sent, want)
				}
				first := sent[0]
				if at, reason, err := store.ReadAvailabilityEvery(c.budget, "edsm", clock, c.spacing); err != nil || !at.Equal(first.Add(c.spacing)) || reason != history.WaitLocalSpacing {
					t.Errorf("the next slot is %v after the first request (%s, %v), not %v", at.Sub(first), reason, err, c.spacing)
				}
				clock = first.Add(c.spacing - time.Millisecond)
				lookup(c.ctx, "Fixture Beta", "2", func() {})
				if len(sent) != 1 {
					t.Fatalf("a second lookup was sent %v after the first, not %v", sent[1].Sub(first), c.spacing)
				}
				clock = first.Add(c.spacing)
				lookup(c.ctx, "Fixture Gamma", "3", func() {})
				if len(sent) != 2 {
					t.Fatal("the slot did not open after its spacing")
				}
			})
		}
	}
}

// The same with a lookup that really waits for its slot, in one manager.
func TestRouteAstronomyWaitsFromDispatch(t *testing.T) {
	ctx := context.WithValue(context.Background(), astronomyOnlyKey{}, astronomyQuery{})
	const spacing = 300 * time.Millisecond
	for _, stall := range []time.Duration{230 * time.Millisecond, 5 * time.Second} {
		t.Run(stall.String(), func(t *testing.T) {
			store, err := history.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			// A clock that the stall puts forward.
			steady := steadyClock()
			var mu sync.Mutex
			var ahead time.Duration
			now := func() time.Time { mu.Lock(); defer mu.Unlock(); return steady().Add(ahead) }
			var sent []time.Time
			client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				sent = append(sent, now())
				name := r.URL.Query().Get("systemName")
				id := map[string]string{"Fixture Alpha": "1", "Fixture Beta": "2"}[name]
				return reply(200, `{"name":"`+name+`","id64":`+id+`,"bodyCount":1,"bodies":[{"bodyId":0,"name":"`+name+`","type":"Star"}]}`)
			})}
			m := NewWithClock(t.TempDir(), client, now)
			m.edsmAstronomySpacing, m.astronomySpacing = spacing, 0
			if err := m.AttachHistory(store); err != nil {
				t.Fatal(err)
			}
			if err := m.SetEnabled(true); err != nil {
				t.Fatal(err)
			}
			defer m.Close()
			stalled(m, store, EDSMAstronomyBudget, spacing, now, func() { mu.Lock(); ahead += stall; mu.Unlock() })
			for name, address := range map[string]string{"Fixture Alpha": "1", "Fixture Beta": "2"} {
				if v := m.Refresh(ctx, name, address); v.Status != "cached" {
					t.Fatalf("%s: %+v", name, v)
				}
			}
			if len(sent) != 2 || sent[1].Sub(sent[0]) < spacing-50*time.Millisecond {
				t.Fatalf("requests %v are not %v apart", sent, spacing)
			}
		})
	}
}
