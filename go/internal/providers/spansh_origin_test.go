package providers

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/fieldops"
)

// Physical finding of 11 December: Spansh answered HTTP 400 "Could not find
// starting system" for a system it has no record of. The rejection leaves
// the followed itinerary alone, and the known system nearest the journal
// position is found with the coordinates only.
func TestUnknownStartingSystemOffersANearbyKnownOne(t *testing.T) {
	var calls atomic.Int32
	m, db := setupSpanshManager(t, func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/route":
			return spanshMock(400, `{"error":"Could not find starting system"}`), nil
		case r.Method == "GET" && r.URL.Path == "/api/nearest":
			q := r.URL.Query()
			if len(q) != 3 || q.Get("x") != "-594.56250" || q.Get("y") != "405.28125" || q.Get("z") != "9400.40625" {
				t.Errorf("nearest query %v", q)
			}
			return spanshMock(200, `{"system":{"id64":9007199254740995,"name":"Fixture Known","x":-590,"y":405,"z":9401,"distance":4.6}}`), nil
		}
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
		return spanshMock(500, `{}`), nil
	})
	if err := m.Configure("spansh", Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	route, err := db.SavePlannedRoute("SYNTHETIC-A", "followed", "neutron", []fieldops.Stop{{Kind: "travel", System: "A", Address: "100"}, {Kind: "travel", System: "B", Address: "200"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.StartSpanshPlan("SYNTHETIC-A", SpanshPlanRequest{Origin: "Fixture Unknown", Destination: "Sol", Range: 45}); err != nil {
		t.Fatal(err)
	}
	rejected := waitSpanshState(t, m, "rejected")
	if !strings.Contains(rejected.Error, "Could not find starting system") || rejected.Origin != "Fixture Unknown" {
		t.Fatalf("%+v", rejected)
	}
	if active, err := db.Itinerary("SYNTHETIC-A", ""); err != nil || active.ID != route.ID || active.Revision != route.Revision {
		t.Fatalf("the followed itinerary changed: %+v %v", active, err)
	}
	near, err := m.NearestSpanshSystem(context.Background(), -594.5625, 405.28125, 9400.40625)
	if err != nil || near.Name != "Fixture Known" || near.Address != "9007199254740995" || near.Distance != 4.6 {
		t.Fatalf("%+v %v", near, err)
	}
	// Changed on 16 December by maintainer requirement (no hidden
	// restriction on the recalculation of a second unknown endpoint): an
	// immediate second lookup was refused. It now waits out its own spacing
	// and is then sent, never earlier.
	first := time.Now()
	if _, err := m.NearestSpanshSystem(context.Background(), -594.5625, 405.28125, 9400.40625); err != nil || calls.Load() != 3 || time.Since(first) < SpanshNearestSpacing-100*time.Millisecond {
		t.Fatalf("spacing not kept: %v, %d requests after %v", err, calls.Load(), time.Since(first))
	}
}

// 16 December: an HTTP 429 from the nearest-system lookup is honoured by
// every Spansh budget: the next lookup and the next calculation are refused
// with Spansh's wait, and nothing is sent until it has passed.
func TestNearestSystemHonoursSpanshBackoff(t *testing.T) {
	var calls atomic.Int32
	m, db := setupSpanshManager(t, func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		res := spanshMock(429, `{}`)
		res.Header.Set("Retry-After", "300")
		return res, nil
	})
	if err := m.Configure("spansh", Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.NearestSpanshSystem(context.Background(), 1, 2, 3); err == nil || !strings.Contains(err.Error(), "Spansh asked ERIDION to wait") {
		t.Fatalf("429: %v", err)
	}
	if _, err := m.NearestSpanshSystem(context.Background(), 1, 2, 3); err == nil || !strings.Contains(err.Error(), "Spansh asked ERIDION to wait") {
		t.Fatalf("during the backoff: %v", err)
	}
	if _, err := m.StartSpanshPlan("SYNTHETIC-A", SpanshPlanRequest{Origin: "Sol", Destination: "Beta", Range: 45}); err == nil || !strings.Contains(err.Error(), "Spansh asked ERIDION to wait") {
		t.Fatalf("calculation during the backoff: %v", err)
	}
	if at, reason, err := db.ReadAvailability("spansh", time.Now()); err != nil || reason != "provider_backoff" || time.Until(at) < 290*time.Second {
		t.Fatalf("durable backoff %v %q %v", at, reason, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("%d requests during the backoff", calls.Load())
	}
}

func TestNearestReplyIsValidated(t *testing.T) {
	for name, raw := range map[string]string{
		"no system":        `{}`,
		"no id64":          `{"system":{"name":"A","x":0,"y":0,"z":0,"distance":1}}`,
		"zero id64":        `{"system":{"id64":0,"name":"A","x":0,"y":0,"z":0,"distance":1}}`,
		"empty name":       `{"system":{"id64":1,"name":" ","x":0,"y":0,"z":0,"distance":1}}`,
		"control name":     `{"system":{"id64":1,"name":"A\u0007","x":0,"y":0,"z":0,"distance":1}}`,
		"no coordinate":    `{"system":{"id64":1,"name":"A","x":0,"y":0,"distance":1}}`,
		"negative":         `{"system":{"id64":1,"name":"A","x":0,"y":0,"z":0,"distance":-1}}`,
		"not json":         `<html>`,
		"distance as text": `{"system":{"id64":1,"name":"A","x":0,"y":0,"z":0,"distance":"1"}}`,
	} {
		if got, err := parseSpanshNearest([]byte(raw)); err == nil {
			t.Errorf("%s accepted: %+v", name, got)
		}
	}
}

// 12 December: both multipliers reach Spansh as supercharge_multiplier
// (API 3.5.0); nothing else is accepted.
func TestSuperchargeMultiplierIsTransmitted(t *testing.T) {
	for _, multiplier := range []int{4, 6} {
		q := SpanshPlanRequest{Mode: "neutron", Origin: "Sol", Destination: "Colonia", Range: 50, SuperchargeMultiplier: multiplier}
		path, form, err := q.submission()
		if err != nil || path != "/api/route" || form.Get("supercharge_multiplier") != strconv.Itoa(multiplier) {
			t.Fatalf("%d: %s %v %v", multiplier, path, form, err)
		}
	}
	for _, multiplier := range []int{5, 8} {
		if _, _, err := (SpanshPlanRequest{Mode: "neutron", Origin: "Sol", Destination: "Colonia", Range: 50, SuperchargeMultiplier: multiplier}).submission(); err == nil {
			t.Fatalf("%d accepted", multiplier)
		}
	}
}
