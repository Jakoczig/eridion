package webapp

import (
	"encoding/json"
	"testing"
	"time"
)

// 19 December (maintainer request): the launcher's Enable Galaxy Map and
// Enable detailed local atlas switches decide the map data. Off stops the
// atlas downloads and checks; the detailed local atlas needs the map; the
// terminals receive the effective capabilities. Tests never install
// (Options.AutoInstallMaps is off), so no map server is contacted.
func TestGalaxyMapSwitchesDriveTheAtlases(t *testing.T) {
	s, _, _, _, _ := g2eFixture(t)
	if s.atlas == nil || s.spatial == nil {
		t.Fatal("fixture without atlases")
	}
	save := func(galaxy, local bool) {
		t.Helper()
		s.companion.mu.Lock()
		c := s.companion.config
		s.companion.mu.Unlock()
		c.GalaxyMap, c.LocalAtlas = &galaxy, &local
		raw, _ := json.Marshal(c)
		if err := s.saveDisplayConfig(raw); err != nil {
			t.Fatal(err)
		}
	}
	wait := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatalf("%s: atlas %+v spatial %+v", what, s.atlas.Status().Preferences, s.spatial.Status().SpatialPreferences)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	save(true, true)
	wait("map and detailed atlas on", func() bool {
		a, p := s.atlas.Status(), s.spatial.Status()
		return !a.Disabled && a.Details && p.Downloads
	})
	save(true, false)
	wait("density overview only", func() bool {
		a, p := s.atlas.Status(), s.spatial.Status()
		return !a.Disabled && !a.Details && !p.Downloads
	})
	save(false, true)
	wait("map off", func() bool {
		a, p := s.atlas.Status(), s.spatial.Status()
		return a.Disabled && !a.Details && !p.Downloads
	})
	policy := s.displayPolicy(socketPrincipal{role: "owner", canonical: true})
	if policy["galaxyMap"] != false || policy["localAtlas"] != false {
		t.Fatalf("terminal capabilities with the map off: %v", policy)
	}
	if err := s.atlas.StartUpdateNow(); err == nil {
		t.Fatal("an atlas update with the map off")
	}
	// The owner's update settings stay their own.
	if st := s.spatial.Status(); st.Installed != "" || st.Busy {
		t.Fatalf("a test installed map data: %+v", st)
	}
}
