package catalog

import (
	"testing"
	"time"
)

// Government, security level and history stay separate facts. The tokens are
// the ones observed in 4.5.0.0 journal records.
func TestUpdate45SystemTerms(t *testing.T) {
	now := time.Date(2026, 12, 10, 19, 0, 0, 0, time.UTC)
	old := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		value, localised, government string
		at                           time.Time
		class, label                 string
	}{
		{"$SYSTEM_SECURITY_high;", "High Security", "$government_Democracy;", now, "high", "High Security"},
		{"$GALAXY_MAP_SECURITY_low_criminal;", "", "$government_Anarchy;", now, "low_criminal", "Low Criminal"},
		{"$GALAXY_MAP_SECURITY_medium_criminal;", "", "$government_Anarchy;", now, "medium_criminal", "Medium Criminal"},
		{"$GALAXY_MAP_SECURITY_high_criminal;", "", "$government_Anarchy;", now, "high_criminal", "High Criminal"},
		{"$GAlAXY_MAP_INFO_state_anarchy;", "Anarchy", "$government_None;", now, "unpoliced", "Un-policed"},
		// Before 4.5 the word also covered inhabited systems: kept as written.
		{"$GAlAXY_MAP_INFO_state_anarchy;", "Anarchy", "$government_Anarchy;", old, "anarchy", "Anarchy"},
		{"$GAlAXY_MAP_INFO_state_anarchy;", "Anarchy", "$government_None;", old, "anarchy", "Anarchy"},
		// A provider word without a government is not upgraded to a level.
		{"Anarchy", "", "Anarchy", now, "anarchy", "Anarchy"},
		{"Anarchy", "", "", now, "anarchy", "Anarchy"},
		{"$SYSTEM_SECURITY_future;", "Future", "", now, "", "Future"},
		{"", "", "", now, "", ""},
	} {
		if class, label := SystemSecurity(c.value, c.localised, c.government, c.at); class != c.class || label != c.label {
			t.Errorf("%+v: %q %q", c, class, label)
		}
	}
	for _, c := range []struct {
		value, localised string
		at               time.Time
		want             string
	}{
		{"$government_Anarchy;", "Anarchy", now, "Criminal"}, {"$government_Anarchy;", "Anarchy", old, "Anarchy"},
		{"Anarchy", "", time.Time{}, "Criminal"}, {"$government_PrisonColony;", "", now, "Prison Colony"},
		{"$government_Corporate;", "Corporate", now, "Corporate"}, {"$government_Future;", "", now, "Future"}, {"", "", now, ""},
	} {
		if got := SystemGovernment(c.value, c.localised, c.at); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}
