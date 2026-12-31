package providers

import (
	"context"
	"testing"
	"time"
)

// The setup shows how a Frontier sign-in ended: pending, declined, failed,
// expired or connected. A callback that does not belong to it changes nothing.
func TestFrontierAuthorizationOutcome(t *testing.T) {
	const base = "http://127.0.0.1:43210"
	r := newFrontierRig(t)
	outcome := func() string {
		for _, s := range r.m.Status() {
			if s.Capability.ID == "frontier" {
				return s.Authorization
			}
			if s.Authorization != "" {
				t.Fatalf("%s reports a sign-in", s.Capability.ID)
			}
		}
		return "missing"
	}
	begin := func() string {
		t.Helper()
		if _, err := r.m.BeginAuthorization(base); err != nil {
			t.Fatal(err)
		}
		if outcome() != AuthorizationPending {
			t.Fatalf("started: %s", outcome())
		}
		r.m.mu.Lock()
		defer r.m.mu.Unlock()
		return r.m.oauth.state
	}
	if outcome() != "" {
		t.Fatalf("before any sign-in: %q", outcome())
	}
	state := begin()
	if r.m.CancelAuthorization(base+"/owner/frontier-callback", "forged") == nil || r.m.CompleteAuthorization(context.Background(), base+"/owner/frontier-callback", "forged", "code") == nil || outcome() != AuthorizationPending {
		t.Fatalf("a forged return ended the sign-in: %s", outcome())
	}
	if err := r.m.CancelAuthorization(base+"/owner/frontier-callback", state); err != nil || outcome() != AuthorizationDeclined {
		t.Fatalf("declined: %v %s", err, outcome())
	}
	begin()
	r.now = r.now.Add(6 * time.Minute)
	if outcome() != AuthorizationExpired {
		t.Fatalf("expired: %s", outcome())
	}
	begin()
	if err := r.m.Configure("frontier", Config{}); err != nil || outcome() != AuthorizationFailed {
		t.Fatalf("permission withdrawn meanwhile: %v %s", err, outcome())
	}
	if err := r.m.Configure("frontier", Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	r.authorize()
	if outcome() != AuthorizationConnected || r.cred().RefreshToken == "" {
		t.Fatalf("connected: %s", outcome())
	}
}

// Every upload category offered in the setup and the settings has an
// adapter: a journal event type, or for EDDN a station file (station.go).
func TestEveryOfferedCategoryIsSent(t *testing.T) {
	m := &Manager{}
	for _, c := range capabilities() {
		sent := map[string]bool{}
		for _, kind := range recipientEvents[c.ID] {
			sent[category(c.ID, kind)] = true
		}
		if c.ID == "eddn" {
			for kind, v := range map[string]string{"Market": "commodities", "Shipyard": "shipyard", "Outfitting": "outfitting"} {
				items := map[string]string{
					"Market":     `"Items":[{"Name":"gold","MeanPrice":1,"BuyPrice":2,"Stock":3,"StockBracket":1,"SellPrice":4,"Demand":5,"DemandBracket":1}]`,
					"Shipyard":   `"PriceList":[{"ShipType":"SideWinder"}]`,
					"Outfitting": `"Items":[{"Name":"int_hyperdrive_size5_class5"}]`,
				}[kind]
				s := &Manager{uploader: "fixture", gameVersion: "4.1", gameBuild: "fixture"}
				if _, err := s.stationPayload(kind, object([]byte(`{"timestamp":"2026-11-15T12:00:00Z","StarSystem":"Fixture","StationName":"Fixture Port","MarketID":1,`+items+`}`))); err != nil {
					t.Errorf("%s: %v", kind, err)
				}
				sent[v] = true
			}
		}
		for _, offered := range m.cap(c.ID).Upload {
			if !sent[offered] {
				t.Errorf("%s offers %q, which nothing sends", c.ID, offered)
			}
		}
	}
}
