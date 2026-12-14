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
// endpoints unknown: one calculation a minute, the start first.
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
	var clockMu sync.Mutex
	m.opts.Now = func() time.Time { clockMu.Lock(); defer clockMu.Unlock(); return clock }
	advance := func() { clockMu.Lock(); clock = clock.Add(61 * time.Second); clockMu.Unlock() }
	if err := m.Configure("spansh", Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	plan := func(q SpanshPlanRequest, state string) SpanshPlanView {
		t.Helper()
		if _, err := m.StartSpanshPlan("SYNTHETIC-A", q); err != nil {
			t.Fatal(err)
		}
		v := waitSpanshState(t, m, state)
		advance()
		return v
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
