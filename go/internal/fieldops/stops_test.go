package fieldops

import (
	"strings"
	"testing"
)

// G3M: typed stops — repeated visits, several bodies in one system, stable
// stop IDs and exact identifiers.
func TestG3MRouteCSVRepeatedVisitsAndBodies(t *testing.T) {
	stops, err := ParseRouteCSV([]byte("System Name,SystemAddress,Body Name,x,y,z\nAlpha,9007199254740993,,1,2,3\nBeta,,,,,\nAlpha,9007199254740993,,1,2,3\nAlpha,9007199254740993,Alpha 1,1,2,3\nAlpha,9007199254740993,Alpha 2,1,2,3\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(stops) != 5 || stops[0].StopID != "s0001" || stops[4].StopID != "s0005" || stops[4].Ordinal != 4 {
		t.Fatalf("%+v", stops)
	}
	if stops[2].Kind != StopTravel || stops[3].Kind != StopBody || stops[4].Body != "Alpha 2" || stops[0].Address != "9007199254740993" {
		t.Fatalf("A→B→A and two bodies in A not represented: %+v", stops)
	}
	for _, bad := range []string{
		"system\nA\nA\n",                                 // exact consecutive duplicate: ambiguous
		"system,body name\nA,A 1\nA,A 1\n",               // same body twice in a row
		"system,systemaddress\nA,1.5\n",                  // not an exact id
		"system,systemaddress\nA,18446744073709551616\n", // overflows uint64
		"system\n=cmd\n",
	} {
		if _, err := ParseRouteCSV([]byte(bad)); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	max := "system\n"
	for i := 0; i < MaxStops; i++ {
		max += "S" + strings.Repeat("x", i%7) + string(rune(0x1000+i)) + "\n"
	}
	if _, err := ParseRouteCSV([]byte(max)); err != nil {
		t.Fatal(err)
	}
}

func TestG3MTravelNeverSkipsOrFreezes(t *testing.T) {
	stops, _ := Canonical([]Stop{
		{Kind: StopTravel, System: "Alpha", Address: "9007199254740993"},
		{Kind: StopTravel, System: "Beta"},
		{Kind: StopTravel, System: "Alpha", Address: "9007199254740993"},
	})
	if i, s := TravelMatch(stops, "FSDTarget", "Alpha", "9007199254740993"); i != -1 || s != "unchanged" {
		t.Fatal("target completed a stop", i, s)
	}
	if i, s := TravelMatch(stops, "FSDJump", "Alpha", "9007199254740992"); i != -1 || s != "off_route" {
		t.Fatal("near-identical address accepted", i, s)
	}
	i, s := TravelMatch(stops, "Location", "Alpha", "9007199254740993")
	if i != 0 || s != "address_verified" {
		t.Fatal(i, s)
	}
	stops[0].Completed = true
	// An intermediate jump elsewhere is not a freeze: Beta still matches next.
	if i, _ := TravelMatch(stops, "FSDJump", "Intermediate", "77"); i != -1 {
		t.Fatal("intermediate jump completed a stop")
	}
	if i, _ := TravelMatch(stops, "FSDJump", "Beta", ""); i != 1 {
		t.Fatal("route frozen after an off-route arrival", i)
	}
	stops[1].Completed = true
	// The repeated visit to Alpha is its own stop.
	if i, _ := TravelMatch(stops, "FSDJump", "Alpha", "9007199254740993"); i != 2 {
		t.Fatal("second visit to Alpha not matched", i)
	}
}

func TestG3MObjectivesNeedEvidenceInTheirOwnSystem(t *testing.T) {
	count := 2
	stops, err := Canonical([]Stop{
		{Kind: StopTravel, System: "Alpha", Address: "11"},
		{Kind: StopBiology, System: "Alpha", Address: "11", Body: "Alpha 1", Objective: Objective{Species: "Bacterium Aurasus", Count: &count}},
		{Kind: StopBiology, System: "Alpha", Address: "11", Body: "Alpha 1", Objective: Objective{Species: "Stratum Tectonicas"}},
		{Kind: StopBody, System: "Alpha", Address: "11", Body: "Alpha 2"},
		{Kind: StopTrade, System: "Beta", Station: "Port", MarketID: "3223343616", Objective: Objective{Action: "sell", Commodity: "Low Temperature Diamonds"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Arrival completes travel only; objectives do not block the next system.
	if i, _ := TravelMatch(stops, "FSDJump", "Alpha", "11"); i != 0 {
		t.Fatal(i)
	}
	sym := ""
	for _, s := range pack.Species {
		if s.Name == "Bacterium Aurasus" {
			sym = s.Symbol
		}
	}
	if sym == "" {
		t.Skip("species not in pinned pack")
	}
	ev := ObjectiveEvidence{Type: "ScanOrganic", ScanType: "Sample", Address: "11", BodyName: "Alpha 1", Species: sym}
	if got := ObjectiveMatch(stops, ev); len(got) != 0 {
		t.Fatal("a sample is not an analysis", got)
	}
	ev.ScanType = "Analyse"
	ev.SpeciesLocalised = "Bacteria Aurasus (localised)"
	if got := ObjectiveMatch(stops, ev); len(got) != 1 || got[0] != 1 {
		t.Fatal("analysis did not complete exactly the matching organism", got)
	}
	ev.Address = "12"
	if got := ObjectiveMatch(stops, ev); len(got) != 0 {
		t.Fatal("same body name in another system matched", got)
	}
	if got := ObjectiveMatch(stops, ObjectiveEvidence{Type: "Scan", Address: "11", BodyName: "alpha 2"}); len(got) != 1 || got[0] != 3 {
		t.Fatal(got)
	}
	if got := ObjectiveMatch(stops, ObjectiveEvidence{Type: "MarketSell", SystemName: "Beta", MarketID: "3223343616", Commodity: "lowtemperaturediamond"}); len(got) != 1 || got[0] != 4 {
		t.Fatal("trade sale not matched by journal symbol", got)
	}
	if got := ObjectiveMatch(stops, ObjectiveEvidence{Type: "MarketBuy", SystemName: "Beta", MarketID: "3223343616", Commodity: "lowtemperaturediamond"}); len(got) != 0 {
		t.Fatal("a purchase completed a sale objective", got)
	}
}
