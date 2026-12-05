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
