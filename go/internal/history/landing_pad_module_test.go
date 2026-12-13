package history

import "testing"

// 13 December (physical acceptance): LandingPad has no host switch. An older
// profile whose stored record disabled it (the former default, with its
// control only in the removed Maintenance tools) is not blocked, and the
// switch cannot be set again.
func TestLandingPadHasNoHostSwitch(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if !s.BuiltinEnabled(LandingPadModule) {
		t.Fatal("new profile: LandingPad blocked")
	}
	if _, e = s.writer.Exec("INSERT INTO builtin_modules VALUES(?,0) ON CONFLICT(id) DO UPDATE SET enabled=0", LandingPadModule); e != nil {
		t.Fatal(e)
	}
	if !s.BuiltinEnabled(LandingPadModule) {
		t.Fatal("older profile's disabled record blocked LandingPad")
	}
	if e = s.SetBuiltinModule(LandingPadModule, false); e == nil {
		t.Fatal("host LandingPad switch accepted")
	}
	for _, m := range s.BuiltinModules() {
		if m.ID == LandingPadModule && !m.Enabled {
			t.Fatal("LandingPad listed as disabled")
		}
	}
}
