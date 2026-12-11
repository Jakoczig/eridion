package providers

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
)

// G4I item 2: physical tests saw HTTP 400 from POST /api/route with no
// reason. A rejection now records Spansh's own error text and the submitted
// field shapes (never values) in the local log, and the planner shows the
// bounded reason. Mocked transport only; no planner job is created.
func TestSpanshPlannerRejectionKeepsProviderReasonWithoutValues(t *testing.T) {
	logs := t.TempDir()
	if err := diaglog.Init(logs, true); err != nil {
		t.Fatal(err)
	}
	// Close before the temporary directory is removed (Windows keeps open
	// files undeletable); cleanups run in reverse order.
	t.Cleanup(diaglog.Close)
	var form string
	m, _ := setupSpanshManager(t, func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/route" || r.ParseForm() != nil {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		form = r.PostForm.Encode()
		return spanshMock(400, `{"error":"Could not find system \"Fixture Nowhere\"\u0007"}`), nil
	})
	if err := m.Configure("spansh", Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.StartSpanshPlan("SYNTHETIC-A", SpanshPlanRequest{Origin: "Fixture Nowhere", Destination: "Fixture Beta", Range: 56.5, Efficiency: 60, Vias: []string{"Fixture Via"}}); err != nil {
		t.Fatal(err)
	}
	view := waitSpanshState(t, m, "rejected")
	if view.Error != `Spansh did not accept the calculation: Could not find system "Fixture Nowhere"` {
		t.Fatalf("planner reason %q", view.Error)
	}
	var record *diaglog.Record
	for _, r := range diaglog.Recent(200) {
		if r.Event == "spansh.planner" {
			r := r
			record = &r
		}
	}
	if record == nil {
		t.Fatal("rejection not recorded")
	}
	fields := fmt.Sprint(record.Attrs["fields"])
	if fields != "from=text(15) range=number supercharge_multiplier=number to=text(12) via=text(11)" {
		t.Fatalf("field shapes %q (form %s)", fields, form)
	}
	for _, value := range []string{"Fixture Beta", "Fixture Via", "56.5"} {
		if strings.Contains(fields, value) || strings.Contains(fmt.Sprint(record.Attrs["endpoint"]), value) {
			t.Fatalf("diagnostic recorded a submitted value %q: %+v", value, record.Attrs)
		}
	}
	if record.Attrs["status"] != float64(400) && fmt.Sprint(record.Attrs["status"]) != "400" {
		t.Fatalf("status %v", record.Attrs["status"])
	}
}

func TestSpanshErrorTextIsBoundedPlainText(t *testing.T) {
	long := strings.Repeat("x", 400)
	if got := spanshErrorText([]byte(`{"error":"` + long + `"}`)); len([]rune(got)) != 161 {
		t.Fatalf("length %d", len([]rune(got)))
	}
	for _, raw := range []string{`{"error":{"code":1}}`, `not json`, `{}`} {
		if got := spanshErrorText([]byte(raw)); got != "" {
			t.Fatalf("%s -> %q", raw, got)
		}
	}
}

// Spansh published its planner contract in API 3.5.0 (reviewed 10 December
// 2026): the range starts at 10 LY, a distance limit must be more than 0 and
// an end is left out when there is none.
func TestSpanshPlannerFollowsThePublishedContract(t *testing.T) {
	if _, _, err := (SpanshPlanRequest{Mode: "neutron", Origin: "Sol", Destination: "Beta", Range: 9.9, SuperchargeMultiplier: 4}).submission(); err == nil {
		t.Fatal("a range below 10 LY was accepted")
	}
	riches := SpanshPlanRequest{Mode: "riches", Origin: "Sol", Range: 30, Radius: 25, MaxResults: 20}
	_, values, err := riches.submission()
	if err != nil || values.Has("max_distance") || values.Has("to") {
		t.Fatalf("no limit: %v %v", values, err)
	}
	riches.MaxArrivalLS = 5000
	if _, values, err = riches.submission(); err != nil || values.Get("max_distance") != "5000" {
		t.Fatalf("limit: %v %v", values, err)
	}
	_, values, err = (SpanshPlanRequest{Mode: "tourist", Origin: "Sol", Range: 30, Vias: []string{"Beta"}, Loop: true}).submission()
	if err != nil || values.Has("final_destination") || values.Get("loop") != "1" {
		t.Fatalf("tour without an end: %v %v", values, err)
	}
}
