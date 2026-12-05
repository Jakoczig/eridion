package fieldops

import (
	"math"
	"strings"
)

// Cartographic estimates ported from the original DAEDALUS
// src/service/lib/exploration-value.js (MattG's exploration value formulae,
// as used by SrvSurvey). Route rows use them with community body records.
// No first-discovery multiplier is applied unless the caller has journal
// evidence; a provider record proves the body is known, so a community body
// is never assumed undiscovered (G4I).

var starK = map[string]float64{"N": 22628, "H": 22628}

var bodyK = map[string][2]float64{
	"metal rich body":              {21790, 0},
	"ammonia world":                {96932, 0},
	"sudarsky class i gas giant":   {1656, 0},
	"sudarsky class ii gas giant":  {9654, 0},
	"sudarsky class iii gas giant": {300, 0},
	"sudarsky class iv gas giant":  {300, 0},
	"sudarsky class v gas giant":   {300, 0},
	"high metal content body":      {9654, 100677},
	"water world":                  {64831, 116295},
	"earthlike body":               {181126, 0},
	"rocky body":                   {300, 93328},
	"rocky ice body":               {300, 0},
	"icy body":                     {300, 0},
	"helium rich gas giant":        {300, 0},
}

// Provider (EDSM/Spansh) and journal spellings map to the journal class.
var bodyAlias = map[string]string{
	"metal-rich body":                   "metal rich body",
	"high metal content world":          "high metal content body",
	"earth-like world":                  "earthlike body",
	"rocky ice world":                   "rocky ice body",
	"class i gas giant":                 "sudarsky class i gas giant",
	"class ii gas giant":                "sudarsky class ii gas giant",
	"class iii gas giant":               "sudarsky class iii gas giant",
	"class iv gas giant":                "sudarsky class iv gas giant",
	"class v gas giant":                 "sudarsky class v gas giant",
	"water giant":                       "water world",
	"ice world":                         "icy body",
	"gas giant with water based life":   "sudarsky class ii gas giant",
	"gas giant with ammonia based life": "sudarsky class i gas giant",
	"water giant with life":             "water world",
	"helium-rich gas giant":             "helium rich gas giant",
}

// IsStarClass reports whether a body type names a star, following the
// original isStarClass.
func IsStarClass(kind string) bool {
	if kind == "" {
		return false
	}
	if strings.HasSuffix(kind, " Star") || strings.HasSuffix(kind, " star") || kind == "Black Hole" || kind == "SupermassiveBlackHole" || strings.Contains(kind, "White Dwarf") {
		return true
	}
	return len(kind) < 8 && !strings.Contains(kind, " ")
}

func starKValue(kind string) float64 {
	switch {
	case strings.Contains(kind, "Neutron"), strings.Contains(kind, "Black Hole"), kind == "SupermassiveBlackHole", kind == "NS", kind == "BH":
		return 22628
	case strings.Contains(kind, "White Dwarf"), strings.HasPrefix(kind, "D") && len(kind) <= 3:
		return 14057
	}
	if k, ok := starK[kind]; ok {
		return k
	}
	return 1200
}

func bodyKValue(kind string, terraformable bool) float64 {
	name := strings.ToLower(kind)
	if alias, ok := bodyAlias[name]; ok {
		name = alias
	}
	k, ok := bodyK[name]
	if !ok {
		return 300
	}
	if terraformable {
		return k[0] + k[1]
	}
	return k[0]
}

// CartographicInput describes one body for BodyValue.
type CartographicInput struct {
	Kind            string
	Terraformable   bool
	Mass            float64 // Earth masses (planets) or solar masses (stars); 0 = unknown (1)
	FirstDiscoverer bool
	Mapped          bool
	FirstMapped     bool
	Efficiency      bool
}

// BodyValue is the original getBodyValue.
func BodyValue(in CartographicInput) float64 {
	if in.Kind == "" {
		return 0
	}
	mass := in.Mass
	if mass <= 0 {
		mass = 1
	}
	if IsStarClass(in.Kind) {
		k := starKValue(in.Kind)
		v := k + mass*k/66.25
		if in.FirstDiscoverer {
			v *= 2.6
		}
		return math.Round(v)
	}
	const q = 0.56591828
	k := bodyKValue(in.Kind, in.Terraformable)
	multiplier := 1.0
	if in.Mapped {
		switch {
		case in.FirstDiscoverer && in.FirstMapped:
			multiplier = 3.699622554
		case in.FirstMapped:
			multiplier = 8.0956
		default:
			multiplier = 3.3333333333
		}
	}
	v := (k + k*q*math.Pow(mass, 0.2)) * multiplier
	if in.Mapped {
		v += max(555, v*0.3)
		if in.Efficiency {
			v *= 1.25
		}
	}
	v = max(500, v)
	if in.FirstDiscoverer {
		v *= 2.6
	}
	return math.Round(v)
}

// SystemBody is one body for SystemCartographic.
type SystemBody struct {
	Kind          string
	Terraformable bool
	Mass          float64
	MainStar      bool
}

// SystemCartographicValue is the body part of the original getSystemValue
// with includeNonValuable on and no discovery bonuses: the value of
// scanning every known star and mapping every known planet, the main star
// bonus, 500 Cr for each reported but unrecorded body, and the full scan and
// map bonuses when every body is known and valuable.
type SystemCartographicValue struct {
	Value          float64 `json:"value"`
	ValuableBodies int     `json:"valuableBodies"`
}

const MinValuableBody = 1000000

func SystemCartographic(bodies []SystemBody, reported int) SystemCartographicValue {
	var out SystemCartographicValue
	var mainBonus float64
	nonStars := 0
	allValuable := true
	for _, b := range bodies {
		star := IsStarClass(b.Kind)
		v := BodyValue(CartographicInput{Kind: b.Kind, Terraformable: b.Terraformable, Mass: b.Mass, Mapped: !star, Efficiency: true})
		if !star {
			nonStars++
		}
		if !b.MainStar {
			if star {
				mainBonus += math.Round(v / 3)
			} else {
				mainBonus += max(500, math.Round(v/3))
			}
		}
		if v >= MinValuableBody {
			out.ValuableBodies++
		} else {
			allValuable = false
		}
		out.Value += v
	}
	total := max(reported, len(bodies))
	if unknown := total - len(bodies); unknown > 0 {
		mainBonus += float64(unknown) * 500
	}
	out.Value += mainBonus
	if allValuable && total > 0 && len(bodies) >= total {
		out.Value += float64(total)*1000 + float64(nonStars)*10000
	}
	out.Value = math.Round(out.Value)
	return out
}
