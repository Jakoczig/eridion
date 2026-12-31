package fieldops

import "testing"

// Reference values computed with the original exploration-value.js
// getBodyValue for the same inputs.
func TestBodyValueMatchesOriginalFormulae(t *testing.T) {
	cases := []struct {
		in   CartographicInput
		want float64
	}{
		{CartographicInput{Kind: "K (Yellow-Orange) Star", Mass: 0.8}, 1214},
		{CartographicInput{Kind: "Neutron Star", Mass: 1.2}, 23038},
		{CartographicInput{Kind: "Earth-like world", Mass: 1, Mapped: true, Efficiency: true}, 1536321},
		{CartographicInput{Kind: "Rocky body", Mass: 0.1, Mapped: true, Efficiency: true}, 2390},
		{CartographicInput{Kind: "High metal content world", Terraformable: true, Mass: 0.5, Mapped: true, Efficiency: true}, 892053},
		{CartographicInput{Kind: "Icy body", Mass: 0.01}, 500},
	}
	for _, c := range cases {
		if got := BodyValue(c.in); got != c.want {
			t.Errorf("%+v = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestSystemCartographicCountsUnknownBodiesWithoutBonuses(t *testing.T) {
	v := SystemCartographic([]SystemBody{{Kind: "K (Yellow-Orange) Star", Mass: 0.8, MainStar: true}, {Kind: "Earth-like world", Mass: 1}}, 3)
	// Original getSystemValue for the same bodies and bodyCount 3: ELW, star,
	// main star bonus and 500 Cr for the unrecorded body; no full bonuses.
	if v.Value != 2050142 || v.ValuableBodies != 1 {
		t.Fatalf("%+v", v)
	}
}
