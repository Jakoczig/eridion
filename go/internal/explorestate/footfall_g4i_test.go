package explorestate

import "testing"

// G4I: WasFootfalled is kept separately from WasDiscovered; a missing flag
// (older journals) stays unknown.
func TestExplorationKeepsFootfallSeparateFromDiscovery(t *testing.T) {
	m := start(t)
	apply(t, m, "A", `{"event":"Scan","SystemAddress":9007199254740993,"BodyID":9007199254740997,"BodyName":"Fixture Alpha 1","PlanetClass":"Rocky body","WasDiscovered":true,"WasFootfalled":false}`)
	apply(t, m, "A", `{"event":"Scan","SystemAddress":9007199254740993,"BodyID":9007199254740998,"BodyName":"Fixture Alpha 2","PlanetClass":"Rocky body","WasDiscovered":true}`)
	bodies := m.View("A", "9007199254740993").Bodies
	if len(bodies) != 2 || bodies[0].PreviouslyFootfalled == nil || *bodies[0].PreviouslyFootfalled || bodies[0].PreviouslyDiscovered == nil || !*bodies[0].PreviouslyDiscovered {
		t.Fatalf("footfall evidence lost: %+v", bodies)
	}
	if bodies[1].PreviouslyFootfalled != nil {
		t.Fatalf("missing WasFootfalled invented: %+v", bodies[1])
	}
}

// G4I P1-03: only a biological CodexEntry naming a body of the current
// system identifies a species there; geology, entries without BodyID
// (older journals) and other systems identify nothing.
func TestCodexEntryIdentifiesSpeciesOnItsBodyOnly(t *testing.T) {
	m := start(t)
	apply(t, m, "A", scan)
	apply(t, m, "A", `{"event":"CodexEntry","EntryID":2311300,"Name":"$Codex_Ent_Tubus_01_A_Name;","Name_Localised":"Tubus Conifer - Indigo","SubCategory":"$Codex_SubCategory_Organic_Structures;","Category":"$Codex_Category_Biology;","Region":"$Codex_RegionName_18;","System":"Fixture Alpha","SystemAddress":9007199254740993,"BodyID":9007199254740997,"IsNewEntry":true}`)
	apply(t, m, "A", `{"event":"CodexEntry","EntryID":1400159,"Name":"$Codex_Ent_IceFumarole_CarbonDioxideGeysers_Name;","SubCategory":"$Codex_SubCategory_Geology_and_Anomalies;","Category":"$Codex_Category_Biology;","System":"Fixture Alpha","SystemAddress":9007199254740993,"BodyID":9007199254740997}`)
	apply(t, m, "A", `{"event":"CodexEntry","EntryID":2311301,"Name":"$Codex_Ent_Stratum_02_B_Name;","SubCategory":"$Codex_SubCategory_Organic_Structures;","Category":"$Codex_Category_Biology;","System":"Fixture Alpha","SystemAddress":9007199254740993}`)
	apply(t, m, "A", `{"event":"CodexEntry","EntryID":2311302,"Name":"$Codex_Ent_Bacterial_01_A_Name;","SubCategory":"$Codex_SubCategory_Organic_Structures;","Category":"$Codex_Category_Biology;","System":"Elsewhere","SystemAddress":123,"BodyID":9007199254740997}`)
	b := m.View("A", "9007199254740993").Bodies[0]
	if len(b.CodexSpecies) != 1 || b.CodexSpecies[0] != "$Codex_Ent_Tubus_01_Name;" || b.CodexNames[0] != "Tubus Conifer" {
		t.Fatalf("codex species %v %v", b.CodexSpecies, b.CodexNames)
	}
	if len(b.Organisms) != 0 {
		t.Fatal("a Codex entry became a sample")
	}
	for in, want := range map[string]string{"$Codex_Ent_Tubus_01_A_Name;": "$Codex_Ent_Tubus_01_Name;", "$Codex_Ent_Cactoida_02_AB_Name;": "$Codex_Ent_Cactoida_02_Name;", "$Codex_Ent_Tubus_01_Name;": "", "$Codex_Ent_IceFumarole_Name;": ""} {
		if got := CodexSpeciesSymbol(in); got != want {
			t.Errorf("%s -> %q", in, got)
		}
	}
}
