package history

import (
	"context"
	"testing"
)

func TestLegacyExplorationInventoryAndRingEvidence(t *testing.T) {
	s := operationFixture(t,
		`{"event":"Location","StarSystem":"Fixture Gamma","SystemAddress":9007199254740993}`,
		`{"event":"Scan","SystemAddress":9007199254740993,"BodyID":7,"BodyName":"Fixture Gamma 1","PlanetClass":"Rocky body","MassEM":1,"TerraformState":"","Rings":[{"Name":"Fixture Gamma 1 A Ring","RingClass":"eRingClass_Rocky"}]}`,
		`{"event":"SAASignalsFound","SystemAddress":9007199254740993,"BodyID":8,"BodyName":"Fixture Gamma 1 A Ring","Signals":[{"Type":"Platinum","Count":2}]}`,
		`{"event":"SAASignalsFound","SystemAddress":9007199254740993,"BodyID":7,"BodyName":"Fixture Gamma 1","Signals":[{"Type":"$SAA_SignalType_Biological;","Count":3}]}`,
		`{"event":"ScanOrganic","SystemAddress":9007199254740993,"Body":7,"Genus":"FixtureGenus","Species":"FixtureSpecies","ScanType":"Analyse"}`,
		`{"event":"SellExplorationData","Systems":["Fixture Gamma"],"TotalEarnings":1800}`,
		`{"event":"SellOrganicData","BioData":[{"Genus":"FixtureGenus","Species":"FixtureSpecies","Value":1000}]}`,
	)
	ctx := context.Background()
	rings, err := s.MiningRings(ctx, "SYNTHETIC", "9007199254740993")
	if err != nil || len(rings) != 1 || len(rings[0].Hotspots) != 1 || rings[0].Hotspots[0].Count != 2 || rings[0].Hotspots[0].Key != "platinum" {
		t.Fatalf("ring survey: %+v, %v", rings, err)
	}
	bodies, err := s.ExplorationInventory(ctx, "SYNTHETIC")
	if err != nil || len(bodies) != 1 || !bodies[0].IsSold || len(bodies[0].Organics) != 1 ||
		bodies[0].Organics[0].IsSold || bodies[0].Organics[0].Reward != "Unknown" {
		t.Fatalf("inventory or sale attribution: %+v, %v", bodies, err)
	}
	if foreign, err := s.ExplorationInventory(ctx, "OTHER"); err != nil || len(foreign) != 0 {
		t.Fatalf("foreign inventory: %+v, %v", foreign, err)
	}
	if foreign, err := s.MiningRings(ctx, "OTHER", "9007199254740993"); err != nil || len(foreign) != 0 {
		t.Fatalf("foreign mining rings: %+v, %v", foreign, err)
	}
}

func TestLegacyPledgeNeverUsesAnotherPowerOrMeritDelta(t *testing.T) {
	s := operationFixture(t,
		`{"event":"Powerplay","Power":"Old Power","Rank":10,"Merits":9000}`,
		`{"event":"PowerplayDefect","FromPower":"Old Power","ToPower":"New Power"}`,
		`{"event":"PowerplayRank","Power":"New Power","Rank":2}`,
		`{"event":"PowerplayMerits","Power":"New Power","MeritsGained":700}`,
	)
	p, err := s.LegacyPledge(context.Background(), "SYNTHETIC")
	if err != nil || !p.Pledged || p.Power != "New Power" || p.Rank == nil || *p.Rank != 2 || p.Merits != nil {
		t.Fatalf("wrong pledge continuity: %+v, %v", p, err)
	}
}
