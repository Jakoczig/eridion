package providers

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// 14 December (physical finding: "Could not find finishing system"). The
// rejection is reported like the unknown origin; the recalculation to the
// chosen known system carries the intended destination as plan metadata,
// which is never sent to Spansh and survives the import of the plan. Both
// endpoints unknown: the start first. 16 December: the calculations follow
// one another without the former one-minute spacing (the clock no longer
// advances 61 s between them, at the maintainer's request).
func TestUnknownFinishingSystemKeepsTheIntendedDestination(t *testing.T) {
	var calls atomic.Int32
	var mu sync.Mutex
	var forms []map[string][]string
	m, db := setupSpanshManager(t, func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/route":
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			mu.Lock()
			forms = append(forms, r.PostForm)
			n := len(forms)
			mu.Unlock()
			switch {
			case r.PostForm.Get("from") == "Fixture Unknown Start":
				return spanshMock(400, `{"error":"Could not find starting system"}`), nil
			case r.PostForm.Get("to") == "Fixture Unknown End":
				return spanshMock(400, `{"error":"Could not find finishing system"}`), nil
			}
			return spanshMock(202, `{"status":"queued","job":"mock-`+string(rune('0'+n))+`"}`), nil
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/results/"):
			return spanshMock(200, `{"status":"ok","job":"x","result":{"system_jumps":[{"system":"Sol","id64":9007199254740993},{"system":"Fixture Known End","id64":9007199254740997}]}}`), nil
		}
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
		return spanshMock(500, `{}`), nil
	})
	clock := time.Now()
	m.opts.Now = func() time.Time { return clock }
	if err := m.Configure("spansh", Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	plan := func(q SpanshPlanRequest, state string) SpanshPlanView {
		t.Helper()
		if _, err := m.StartSpanshPlan("SYNTHETIC-A", q); err != nil {
			t.Fatal(err)
		}
		return waitSpanshState(t, m, state)
	}
	// Both endpoints unknown: Spansh names the starting system first.
	v := plan(SpanshPlanRequest{Origin: "Fixture Unknown Start", Destination: "Fixture Unknown End", Range: 45}, "rejected")
	if !strings.Contains(v.Error, "Could not find starting system") {
		t.Fatalf("%+v", v)
	}
	// With a known start, the finishing system.
	v = plan(SpanshPlanRequest{Origin: "Sol", Destination: "Fixture Unknown End", Range: 45}, "rejected")
	if !strings.Contains(v.Error, "Could not find finishing system") || v.Destination != "Fixture Unknown End" || v.IntendedDestination != "" {
		t.Fatalf("%+v", v)
	}
	if _, err := db.Itinerary("SYNTHETIC-A", ""); err == nil {
		t.Fatal("a rejected calculation created an itinerary")
	}
	// The intended destination is metadata only: never sent, and it may
	// not name the chosen destination itself.
	if _, err := m.StartSpanshPlan("SYNTHETIC-A", SpanshPlanRequest{Origin: "Sol", Destination: "Fixture Known End", IntendedDestination: "fixture known end", Range: 45}); err == nil {
		t.Fatal("intended destination equal to the destination accepted")
	}
	v = plan(SpanshPlanRequest{Origin: "Sol", Destination: "Fixture Known End", IntendedDestination: "Fixture Unknown End", Range: 45}, "completed")
	if v.Destination != "Fixture Known End" || v.IntendedDestination != "Fixture Unknown End" || len(v.Stops) != 2 {
		t.Fatalf("%+v", v)
	}
	mu.Lock()
	last := forms[len(forms)-1]
	mu.Unlock()
	if len(last) != 4 || last["to"][0] != "Fixture Known End" || strings.Contains(strings.ToLower(encodeForm(last)), "unknown") {
		t.Fatalf("the intended destination reached Spansh: %v", last)
	}
	if err := m.ActivateSpanshPlan("SYNTHETIC-A", v.ID, "Fixture plan"); err != nil {
		t.Fatal(err)
	}
	active, err := db.Itinerary("SYNTHETIC-A", "")
	var meta SpanshPlanRequest
	if err != nil || json.Unmarshal(active.Planner, &meta) != nil || meta.IntendedDestination != "Fixture Unknown End" || meta.Destination != "Fixture Known End" {
		t.Fatalf("imported plan metadata %s %v", active.Planner, err)
	}
	if calls.Load() != 4 {
		t.Fatalf("%d Spansh requests, want 4 (three calculations and one result)", calls.Load())
	}
}

func encodeForm(f map[string][]string) string {
	var b strings.Builder
	for k, v := range f {
		b.WriteString(k + "=" + strings.Join(v, ",") + "&")
	}
	return b.String()
}

// 16 December: no hidden cooldown. A new calculation goes out as soon as the
// previous one has finished, at the same instant, even right after result
// polling and a route lookup on the general Spansh budget; one calculation
// runs at a time, and an identical request is reused instead of resent.
func TestSpanshPlannerHasNoLocalCooldown(t *testing.T) {
	var posts, gets atomic.Int32
	release := make(chan struct{})
	m, db := setupSpanshManager(t, func(r *http.Request) (*http.Response, error) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/route":
			n := posts.Add(1)
			if n == 3 {
				<-release
			}
			return spanshMock(202, `{"status":"queued","job":"mock-`+string(rune('0'+n))+`"}`), nil
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/results/"):
			gets.Add(1)
			return spanshMock(200, `{"status":"ok","job":"x","result":{"system_jumps":[{"system":"Sol","id64":9007199254740993},{"system":"Fixture Known End","id64":9007199254740997}]}}`), nil
		}
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
		return spanshMock(500, `{}`), nil
	})
	clock := time.Now()
	m.opts.Now = func() time.Time { return clock }
	if err := m.Configure("spansh", Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.StartSpanshPlan("SYNTHETIC-A", SpanshPlanRequest{Origin: "Sol", Destination: "Fixture Known End", Range: 45}); err != nil {
		t.Fatal(err)
	}
	waitSpanshState(t, m, "completed")
	// A route lookup on the general Spansh budget does not hold the planner.
	if err := db.AuthorizeRead("spansh", "system", clock); err != nil {
		t.Fatal(err)
	}
	// An identical request is reused: nothing is sent.
	if _, err := m.StartSpanshPlan("SYNTHETIC-A", SpanshPlanRequest{Origin: "Sol", Destination: "Fixture Known End", Range: 45}); err != nil || posts.Load() != 1 {
		t.Fatalf("identical request: %v, %d submissions", err, posts.Load())
	}
	// A changed request goes out at once, at the same instant.
	if _, err := m.StartSpanshPlan("SYNTHETIC-A", SpanshPlanRequest{Origin: "Sol", Destination: "Fixture Known End", Range: 46}); err != nil {
		t.Fatalf("immediate recalculation refused: %v", err)
	}
	waitSpanshState(t, m, "completed")
	// One calculation at a time: a third is refused while it runs.
	if _, err := m.StartSpanshPlan("SYNTHETIC-A", SpanshPlanRequest{Origin: "Sol", Destination: "Fixture Known End", Range: 47}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.StartSpanshPlan("SYNTHETIC-A", SpanshPlanRequest{Origin: "Sol", Destination: "Fixture Known End", Range: 48}); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("a second concurrent calculation: %v", err)
	}
	close(release)
	waitSpanshState(t, m, "completed")
	if posts.Load() != 3 || gets.Load() != 3 {
		t.Fatalf("%d submissions, %d polls", posts.Load(), gets.Load())
	}
}

// 16 December: removing ERIDION's own spacing leaves Spansh's limits in
// force. An HTTP 429 with Retry-After refuses the next calculation until
// that time, also after a restart (the backoff is durable), and the wait is
// shown; afterwards the calculation is admitted.
func TestSpanshPlannerHonoursProviderBackoff(t *testing.T) {
	var posts atomic.Int32
	m, db := setupSpanshManager(t, func(r *http.Request) (*http.Response, error) {
		if r.Method == "POST" && r.URL.Path == "/api/route" {
			if posts.Add(1) == 1 {
				res := spanshMock(429, `{"error":"Too many requests"}`)
				res.Header.Set("Retry-After", "120")
				return res, nil
			}
			return spanshMock(202, `{"status":"queued","job":"mock-ok"}`), nil
		}
		return spanshMock(200, `{"status":"ok","job":"x","result":{"system_jumps":[{"system":"Sol","id64":9007199254740993},{"system":"Fixture Known End","id64":9007199254740997}]}}`), nil
	})
	clock := time.Now()
	var clockMu sync.Mutex
	m.opts.Now = func() time.Time { clockMu.Lock(); defer clockMu.Unlock(); return clock }
	if err := m.Configure("spansh", Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.StartSpanshPlan("SYNTHETIC-A", SpanshPlanRequest{Origin: "Sol", Destination: "Fixture Known End", Range: 45}); err != nil {
		t.Fatal(err)
	}
	waitSpanshState(t, m, "rejected")
	q := SpanshPlanRequest{Origin: "Sol", Destination: "Fixture Known End", Range: 46}
	if _, err := m.StartSpanshPlan("SYNTHETIC-A", q); err == nil || !strings.Contains(err.Error(), "Spansh asked ERIDION to wait") {
		t.Fatalf("during the provider backoff: %v", err)
	}
	// The durable backoff alone (as after a restart) still refuses.
	m.mu.Lock()
	delete(m.hostCooldown, "spansh.co.uk")
	m.states["spansh"].backoff = time.Time{}
	m.mu.Unlock()
	if _, err := m.StartSpanshPlan("SYNTHETIC-A", q); err == nil || !strings.Contains(err.Error(), "Spansh asked ERIDION to wait") {
		t.Fatalf("durable backoff ignored: %v", err)
	}
	if at, reason, err := db.ReadAvailabilityEvery(SpanshPlannerBudget, "spansh", clock, 0); err != nil || reason != "provider_backoff" || at.Sub(clock) < 119*time.Second {
		t.Fatalf("backoff %v %q %v", at.Sub(clock), reason, err)
	}
	if posts.Load() != 1 {
		t.Fatalf("%d submissions during the backoff", posts.Load())
	}
	clockMu.Lock()
	clock = clock.Add(121 * time.Second)
	clockMu.Unlock()
	if _, err := m.StartSpanshPlan("SYNTHETIC-A", q); err != nil {
		t.Fatalf("after the backoff: %v", err)
	}
	waitSpanshState(t, m, "completed")
}
