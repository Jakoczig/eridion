package bioconvert

import (
	"strings"
	"testing"
)

// A reviewed correction replaces one exact upstream value and nothing else.
func TestCorrectionsReplaceOnlyTheReviewedValue(t *testing.T) {
	list := []Correction{{Symbol: "$A;", Upstream: 16777215, Value: 19010800, Reason: "test"}}
	species := []Species{{Symbol: "$A;", Value: 16777215}, {Symbol: "$B;", Value: 16777215}}
	if err := applyCorrections(species, list); err != nil {
		t.Fatal(err)
	}
	if species[0].Value != 19010800 || species[1].Value != 16777215 {
		t.Fatalf("%+v", species)
	}
}

// When upstream changes the value, the correction must be reviewed again
// instead of hiding the new upstream value.
func TestCorrectionsStopWhenUpstreamChanges(t *testing.T) {
	list := []Correction{{Symbol: "$A;", Upstream: 16777215, Value: 19010800, Reason: "test"}}
	for name, species := range map[string][]Species{
		"changed upstream": {{Symbol: "$A;", Value: 19010800}},
		"species missing":  {{Symbol: "$B;", Value: 16777215}},
	} {
		if err := applyCorrections(species, list); err == nil || !strings.Contains(err.Error(), "$A;") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
