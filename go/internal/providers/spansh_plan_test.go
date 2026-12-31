package providers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/journal"
)

func TestSpanshNativeModeContracts(t *testing.T) {
	const travel = `{"system_jumps":[{"system":"Sol","id64":9007199254740993},{"system":"Beta","id64":"9007199254740994","neutron_star":true,"distance_jumped":123.4,"jumps":4},{"system":"Sol","id64":9007199254740993}]}`
	const riches = `[{"id64":9007199254740993,"name":"Sol","jumps":3,"bodies":[{"id64":"81064793292668929","name":"Sol 2","subtype":"Earth-like world","estimated_scan_value":200,"estimated_mapping_value":500}]}]`
	const exobiology = `[{"id64":9007199254740993,"name":"Sol","bodies":[{"id64":81064793292668929,"name":"Sol 2","landmarks":[{"subtype":"Bacterium Nebulus","codex":"$Codex_Ent_Bacterium_Name;","count":1},{"subtype":"Bacterium Nebulus","codex":"$Codex_Ent_Bacterium_Name;","count":2,"value":15}]}]}]`
	const colonisation = `{"jumps":[{"name":"Sol","id64":9007199254740993},{"name":"Beta","id64":9007199254740994,"body_count":2,"must_refuel":true}]}`
	for _, tc := range []struct {
		mode, endpoint, raw, kind string
	}{
		{"neutron", "/api/route", travel, fieldops.StopTravel},
		{"tourist", "/api/tourist/route", travel, fieldops.StopTourist},
		{"riches", "/api/riches/route", riches, fieldops.StopBody},
		{"ammonia", "/api/riches/route", strings.ReplaceAll(riches, "Earth-like world", "Ammonia world"), fieldops.StopBody},
		{"earth", "/api/riches/route", riches, fieldops.StopBody},
		{"rocky-metal", "/api/riches/route", strings.ReplaceAll(riches, "Earth-like world", "Rocky body"), fieldops.StopBody},
		{"exobiology", "/api/exobiology/route", exobiology, fieldops.StopBiology},
		{"colonisation", "/api/colonisation/route", colonisation, fieldops.StopTravel},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			q := SpanshPlanRequest{Mode: tc.mode, Origin: "Sol", Range: 50}
			switch tc.mode {
			case "neutron":
				q.Destination, q.SuperchargeMultiplier = "Sol", 4
			case "tourist":
				q.Vias, q.Loop = []string{"Beta"}, true
			case "colonisation":
				q.Destination, q.Range = "Beta", 0
			default:
				q.Radius, q.MaxResults = 60, 20
			}
			path, form, err := q.submission()
			if err != nil || path != tc.endpoint || len(form) == 0 {
				t.Fatalf("submission %s %v %v", path, form, err)
			}
			worlds, discovery := discoveryWorldTypes[q.Mode]
			if len(worlds) != len(form["body_types"]) {
				t.Fatalf("wrong world types: %v", form)
			}
			stops, err := parseSpanshResult(q, json.RawMessage(tc.raw))
			if err != nil || len(stops) < 2 || stops[0].Address != "9007199254740993" || stops[1].Kind != tc.kind || stops[1].StopID != "s0002" {
				t.Fatalf("result %+v %v", stops, err)
			}
			if discovery && (stops[1].BodyID != "2" || stops[1].Objective.ProviderBodyID != "81064793292668929") {
				t.Fatalf("composite identity not preserved: %+v", stops[1])
			}
			if q.Mode == "exobiology" {
				if len(stops) != 2 || stops[1].Objective.Count == nil || *stops[1].Objective.Count != 3 || stops[1].Objective.Value != nil {
					t.Fatalf("unexpected prediction %+v", stops)
				}
				ev := fieldops.ObjectiveEvidence{Type: "ScanOrganic", Address: stops[1].Address, BodyID: "2", Species: "$Codex_Ent_Bacterium_Name;", ScanType: "Analyse"}
				if matches := fieldops.ObjectiveMatch(stops, ev); len(matches) != 1 || matches[0] != 1 {
					t.Fatalf("journal analysis did not match: %v", matches)
				}
			}
			if q.Mode == "neutron" {
				if _, err := parseSpanshResult(q, json.RawMessage(strings.Replace(travel, "{", `{"incomplete":true,`, 1))); err == nil {
					t.Fatal("incomplete route accepted")
				}
				q.Destination = "Not in the result"
				if _, err := parseSpanshResult(q, json.RawMessage(travel)); err == nil {
					t.Fatal("mismatched destination accepted")
				}
			}
		})
	}
}

func setupSpanshManager(t *testing.T, call transportFunc) (*Manager, *history.Store) {
	t.Helper()
	db, err := history.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	src := journal.Source{ID: "spansh-planner-fixture", Identity: "synthetic"}
	cp, err := db.Resume(src)
	if err != nil {
		t.Fatal(err)
	}
	var records []journal.Record
	for i, raw := range []string{
		`{"event":"Fileheader","gameversion":"4.1","build":"fixture"}`,
		`{"event":"LoadGame","FID":"SYNTHETIC-A","Commander":"Fixture"}`,
	} {
		e, err := journal.ParseLine([]byte(raw), journal.SourcePosition{FileID: src.ID, Sequence: uint64(i + 1), Offset: int64(i * 100), Length: 100})
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, journal.Record{Event: e, Phase: journal.Live})
	}
	cp.Offset, cp.Sequence = 200, 2
	if err := db.Commit(context.Background(), cp, records, nil); err != nil {
		t.Fatal(err)
	}

	m := New(context.Background(), t.TempDir(), Options{Client: &http.Client{Transport: call}, Vault: &testVault{}, Manual: true, RequireHistory: true})
	t.Cleanup(m.Close)
	if err := m.AttachHistory(db, history.ProviderSeed{FID: "SYNTHETIC-A"}); err != nil {
		t.Fatal(err)
	}
	if err := m.ActivateAccount("SYNTHETIC-A", true); err != nil {
		t.Fatal(err)
	}
	return m, db
}

func spanshMock(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func waitSpanshState(t *testing.T, m *Manager, state string) SpanshPlanView {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		view, err := m.SpanshPlan("SYNTHETIC-A")
		if err != nil {
			t.Fatal(err)
		}
		if view.State == state {
			return view
		}
		if !planPending(view.State) {
			t.Fatalf("expected %s, got %+v", state, view)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", state)
	return SpanshPlanView{}
}

func TestSpanshNativeJobSharedConsentAndAtomicActivation(t *testing.T) {
	var calls atomic.Int32
	m, db := setupSpanshManager(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "spansh.co.uk" || r.URL.Scheme != "https" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected planner request %s", r.URL)
		}
		switch calls.Add(1) {
		case 1:
			// G4I: four fields (range, from, to, supercharge_multiplier), as
			// Spansh's current first-party plotter sends; the former fifth
			// field, efficiency, is absent from that client entirely.
			if r.Method != "POST" || r.URL.Path != "/api/route" || r.ParseForm() != nil || r.Form.Get("from") != "Sol" || r.Form.Get("to") != "Beta" || r.Form.Get("supercharge_multiplier") != "4" || r.Form.Has("efficiency") || len(r.Form) != 4 {
				t.Errorf("unexpected submitted form %s %v", r.URL, r.Form)
			}
			return spanshMock(202, `{"status":"queued","job":"mock-1"}`), nil
		case 2:
			if r.Method != "GET" || r.URL.Path != "/api/results/mock-1" {
				t.Errorf("unexpected poll %s %s", r.Method, r.URL)
			}
			return spanshMock(200, `{"status":"ok","job":"mock-1","result":{"system_jumps":[{"system":"Sol","id64":9007199254740993},{"system":"Beta","id64":9007199254740994}]}}`), nil
		default:
			t.Errorf("unexpected request %s", r.URL)
			return spanshMock(400, `{}`), nil
		}
	})
	q := SpanshPlanRequest{Origin: "Sol", Destination: "Beta", Range: 56, Efficiency: 60}
	if _, err := m.StartSpanshPlan("SYNTHETIC-A", q); err == nil {
		t.Fatal("consent required")
	}
	if err := m.Configure("spansh", Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.StartSpanshPlan("SYNTHETIC-B", q); err == nil {
		t.Fatal("other account admitted")
	}
	started, err := m.StartSpanshPlan("SYNTHETIC-A", q)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := m.StartSpanshPlan("SYNTHETIC-A", q)
	if err != nil || duplicate.ID != started.ID {
		t.Fatalf("duplicate=%+v err=%v", duplicate, err)
	}
	result := waitSpanshState(t, m, "completed")
	if len(result.Stops) != 2 || result.RouteID != "" || calls.Load() != 2 {
		t.Fatalf("%+v calls=%d", result, calls.Load())
	}
	// Changed on 16 December by maintainer requirement (separate lookup,
	// polling and astronomy budgets, no hidden planner cooldown): this
	// expected a route lookup to be refused because the calculation had
	// used the general Spansh budget. The calculation and its polls are now
	// counted on their own budget, so route lookups keep their spacing
	// without inheriting the planner's; both still share Spansh's backoff
	// and the single in-flight request slot.
	if at, _, err := db.ReadAvailability("spansh", m.opts.Now()); err != nil || at.After(m.opts.Now()) {
		t.Fatalf("the calculation used the route lookup budget: %v %v", at, err)
	}
	if at, reason, err := db.ReadAvailabilityEvery(SpanshPlannerBudget, "spansh", m.opts.Now(), 0); err != nil || reason != "" || at.After(m.opts.Now()) {
		t.Fatalf("planner budget %v %q %v", at, reason, err)
	}
	if _, err := db.Itinerary("SYNTHETIC-A", ""); err == nil {
		t.Fatal("job displaced route before review")
	}
	if err := m.ActivateSpanshPlan("SYNTHETIC-A", result.ID, "Approved"); err != nil {
		t.Fatal(err)
	}
	if err := m.ActivateSpanshPlan("SYNTHETIC-A", result.ID, "Already imported"); err != nil {
		t.Fatal(err)
	}
	active, err := db.Itinerary("SYNTHETIC-A", "")
	if err != nil || active.Name != "Approved" || active.Source != "spansh_planner" || len(active.Stops) != 2 {
		t.Fatalf("%+v %v", active, err)
	}
	if _, err := db.SetRouteLifecycleIfRevision("SYNTHETIC-A", active.ID, "suspend", active.Revision+1); err == nil {
		t.Fatal("stale route revision accepted")
	}
	if _, err := db.SetRouteLifecycleIfRevision("SYNTHETIC-A", active.ID, "suspend", active.Revision); err != nil {
		t.Fatal(err)
	}
	if err := m.ActivateSpanshPlan("SYNTHETIC-A", result.ID, "Again"); err != nil {
		t.Fatal(err)
	}
	// Changed on 11 December 2026 by maintainer requirement: Import and
	// follow on an earlier calculation follows its itinerary again. This
	// expected the click to do nothing, which is what the player reported.
	// It is still the same itinerary, never a copy.
	again, err := db.Itinerary("SYNTHETIC-A", "")
	if err != nil || again.ID != active.ID || again.Name != "Approved" || again.Lifecycle != history.LifecycleInProgress {
		t.Fatalf("%+v %v", again, err)
	}
	if all, err := db.Itineraries("SYNTHETIC-A"); err != nil || len(all) != 1 {
		t.Fatalf("%d itineraries, %v", len(all), err)
	}
}

func TestSpanshNativeJobCancellation(t *testing.T) {
	m, _ := setupSpanshManager(t, func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" {
			t.Errorf("unexpected poll")
		}
		return spanshMock(202, `{"status":"queued","job":"mock-cancelled"}`), nil
	})
	if err := m.Configure("spansh", Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	started, err := m.StartSpanshPlan("SYNTHETIC-A", SpanshPlanRequest{Origin: "Sol", Destination: "Beta", Range: 56})
	if err != nil {
		t.Fatal(err)
	}
	waitSpanshState(t, m, "queued")
	cancelled, err := m.CancelSpanshPlan("SYNTHETIC-A", started.ID)
	if err != nil || cancelled.State != "cancelled" {
		t.Fatalf("%+v %v", cancelled, err)
	}
	if err := m.ActivateSpanshPlan("SYNTHETIC-A", started.ID, "Cancelled"); err == nil {
		t.Fatal("cancelled preview imported")
	}
	private, err := m.SpanshPlan("SYNTHETIC-B")
	if err != nil || private.ID != "" || private.Available {
		t.Fatal("cross-account job exposure")
	}
}
