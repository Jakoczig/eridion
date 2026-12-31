package history

import (
	"context"
	"testing"
	"time"
)

func TestG4DTradeUsesFreshIdentityMatchedQuotesAndVerifiedPads(t *testing.T) {
	ctx := context.Background()
	s := operationFixture(t)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	fixtures := []struct{ market, address, name, price string }{
		{"101", "201", "Buy Port", `{"id":"gold","buyPrice":40,"stock":6}`},
		{"102", "202", "Sell Port", `{"id":"gold","sellPrice":70,"demand":4}`},
	}
	for _, f := range fixtures {
		ref := StationReference{Provider: "edsm-reference", MarketID: f.market, SystemAddress: f.address, SystemName: "Fixture " + f.address, Name: f.name, Fetched: now.Format(time.RFC3339), Expires: now.Add(time.Hour).Format(time.RFC3339)}
		if err := s.SaveStation(ref); err != nil {
			t.Fatal(err)
		}
		if err := s.SaveExternalMarket("SYNTHETIC", ref, object([]byte(`{"commodities":[`+f.price+`]}`)), now.Add(-20*time.Minute), now); err != nil {
			t.Fatal(err)
		}
		if f.market == "101" {
			ref.Provider = "spansh"
			ref.Services = map[string]bool{"large_pad": true}
			if err := s.SaveStation(ref); err != nil {
				t.Fatal(err)
			}
		}
	}
	quotes, err := s.GameplayMarketQuotes(ctx, "SYNTHETIC", "gold", now, true, true)
	if err != nil || len(quotes) != 2 {
		t.Fatalf("quotes %+v, %v", quotes, err)
	}
	if quotes[0].Market != "101" || quotes[0].LargePad == nil || !*quotes[0].LargePad || quotes[1].LargePad != nil || quotes[0].Stock != "6" || quotes[1].Demand != "4" {
		t.Fatalf("incorrect quote evidence: %+v", quotes)
	}
	for _, tc := range []struct {
		fid     string
		now     time.Time
		consent bool
	}{
		{"OTHER", now, true}, {"SYNTHETIC", now.Add(time.Hour), true}, {"SYNTHETIC", now, false},
	} {
		quotes, err := s.GameplayMarketQuotes(ctx, tc.fid, "gold", tc.now, tc.consent, true)
		if err != nil || len(quotes) != 0 {
			t.Fatalf("unqualified quotes %+v, %v", quotes, err)
		}
	}
}

func TestG4DSessionUsesWitnessedBoundaryAndExactCredits(t *testing.T) {
	s := operationFixture(t,
		`{"event":"Location","StarSystem":"Fixture","SystemAddress":201}`,
		`{"event":"FSDJump","StarSystem":"Fixture","SystemAddress":201,"JumpDist":12.25}`,
		`{"event":"MarketBuy","Type":"gold","Count":2,"BuyPrice":4503599627370497,"TotalCost":9007199254740994}`,
		`{"event":"MarketSell","Type":"gold","Count":2,"SellPrice":4503599627370498,"TotalSale":9007199254740996}`,
		`{"event":"LoadGame","FID":"SYNTHETIC","Credits":9007199254740999,"timestamp":"2026-01-01T00:02:01Z"}`,
		`{"event":"FSDJump","StarSystem":"Other","SystemAddress":202,"timestamp":"2026-01-01T00:02:02Z"}`)
	ctx := context.Background()
	before, err := s.GameplaySessionEvidence(ctx, "SYNTHETIC", "2026-01-01T00:00:01Z")
	if err != nil || before.TradeSpent != "9007199254740994" || before.TradeReceipts != "9007199254740996" || before.SystemsVisited == nil || *before.SystemsVisited != 1 || before.JumpDistance == nil || *before.JumpDistance != 12.25 {
		t.Fatalf("wrong first session: %+v %v", before, err)
	}
	after, err := s.GameplaySessionEvidence(ctx, "SYNTHETIC", "2026-01-01T00:02:01Z")
	if err != nil || after.CreditsAtStart != "9007199254740999" || after.TradeSpent != "0" || after.TradeReceipts != "0" || after.JumpDistance != nil {
		t.Fatalf("wrong next session: %+v %v", after, err)
	}
}
