package history

import (
	"context"
	"testing"
	"time"
)

func TestMiningEstimateRequiresFreshFullDemandAtOneExactMarket(t *testing.T) {
	s := operationFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	station := StationReference{Provider: "edsm-reference", MarketID: "10001", SystemAddress: "101", SystemName: "Fixture", Name: "Port", Type: "Coriolis Starport", Fetched: now.Format(time.RFC3339), Expires: now.Add(time.Hour).Format(time.RFC3339)}
	if err := s.SaveStation(station); err != nil {
		t.Fatal(err)
	}
	observed := now.Add(-30 * time.Minute)
	data := object([]byte(`{"commodities":[{"id":"gold","name":"Gold","sellPrice":120,"demand":2},{"id":"praseodymium","name":"Praseodymium","sellPrice":30,"demand":1}]}`))
	if err := s.SaveExternalMarket("SYNTHETIC", station, data, observed, now); err != nil {
		t.Fatal(err)
	}
	if value, err := s.MiningMarket(ctx, "SYNTHETIC", "101", map[string]uint64{"gold": 2, "praseodymium": 1}, now); err != nil || value == nil || value.Credits != 270 || value.Station != station.Name {
		t.Fatalf("missing estimate: %+v %v", value, err)
	}
	for _, tc := range []struct {
		fid, address string
		units        uint64
		at           time.Time
	}{
		{"OTHER", "101", 1, now},
		{"SYNTHETIC", "102", 1, now},
		{"SYNTHETIC", "101", 3, now},
		{"SYNTHETIC", "101", 1, now.Add(31 * time.Minute)},
	} {
		if value, err := s.MiningMarket(ctx, tc.fid, tc.address, map[string]uint64{"gold": tc.units}, tc.at); err != nil || value != nil {
			t.Fatalf("unqualified market estimate: %+v %v", value, err)
		}
	}
}
