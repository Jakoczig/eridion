package community

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/fieldops"
)

// BioPotential is the most valuable plausible species predicted for a
// recorded route system (G4I P1-03). It is a prediction from community body
// data with the existing biological model; never observed, never part of a
// credit total. Inputs the record lacks stay unknown, so their predicates
// cannot make a species plausible.
type BioPotential struct {
	// SignalBodies counts bodies the record lists with biological signals.
	SignalBodies int `json:"signalBodies"`
	// MaxBase is the base value of the most valuable plausible species on
	// any of those bodies; 0 when no species is plausible on the record.
	MaxBase float64 `json:"maxBase"`
	Species string  `json:"species,omitempty"`
	Body    string  `json:"body,omitempty"`
}

// journalPlanetClass maps provider body types to the journal's PlanetClass.
var journalPlanetClass = map[string]string{
	"earth-like world":         "Earthlike body",
	"high metal content world": "High metal content body",
	"rocky ice world":          "Rocky ice body",
	"metal-rich body":          "Metal rich body",
	"class i gas giant":        "Sudarsky class I gas giant",
	"class ii gas giant":       "Sudarsky class II gas giant",
	"class iii gas giant":      "Sudarsky class III gas giant",
	"class iv gas giant":       "Sudarsky class IV gas giant",
	"class v gas giant":        "Sudarsky class V gas giant",
	"helium-rich gas giant":    "Helium rich gas giant",
}

func planetClass(kind string) string {
	if c, ok := journalPlanetClass[strings.ToLower(kind)]; ok {
		return c
	}
	return kind
}

// journalName turns a provider name ("Carbon dioxide", "Water-rich") into
// the journal's compact form ("CarbonDioxide", "WaterRich").
func journalName(s string) string {
	var b strings.Builder
	upper := true
	for _, r := range s {
		if r == ' ' || r == '-' {
			upper = true
			continue
		}
		if upper {
			b.WriteRune(unicode.ToUpper(r))
			upper = false
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// journalAtmosphere maps a provider atmosphere ("Thin Carbon dioxide",
// "No atmosphere") to the journal's AtmosphereType; ok is false when the
// record has no atmosphere information.
func journalAtmosphere(s string) (string, bool) {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return "", false
	case strings.EqualFold(s, "No atmosphere"), strings.EqualFold(s, "None"):
		return "None", true
	}
	for _, prefix := range []string{"Thin ", "Thick ", "Hot thick ", "Hot thin ", "Hot "} {
		if len(s) > len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
			s = s[len(prefix):]
			break
		}
	}
	s = strings.TrimSuffix(strings.TrimSuffix(s, " atmosphere"), " Atmosphere")
	return journalName(s), true
}

// journalStarType maps a provider star subtype ("K (Yellow-Orange) Star",
// "White Dwarf (DA) Star", "Neutron Star") to the journal's StarType.
func journalStarType(kind string) string {
	switch {
	case strings.Contains(kind, "Neutron"):
		return "N"
	case strings.Contains(kind, "Black Hole"):
		return "H"
	case strings.HasPrefix(kind, "White Dwarf ("):
		if end := strings.Index(kind, ")"); end > len("White Dwarf (") {
			return kind[len("White Dwarf ("):end]
		}
	}
	if i := strings.IndexAny(kind, " ("); i > 0 && i <= 3 {
		return kind[:i]
	}
	return kind
}

// scanFields expresses a community body in the journal Scan fields the
// biological model reads. Absent values are left out (unknown).
func scanFields(b explorestate.BodyView) map[string]any {
	m := map[string]any{"BodyName": b.Name}
	if b.Kind != "" {
		m["PlanetClass"] = planetClass(b.Kind)
	}
	if atm, ok := journalAtmosphere(b.Atmosphere); ok {
		m["AtmosphereType"] = atm
	}
	if b.Volcanism != "" {
		v := strings.ToLower(b.Volcanism)
		if v == "no volcanism" {
			v = ""
		} else if !strings.HasSuffix(v, "volcanism") {
			v += " volcanism"
		}
		m["Volcanism"] = v
	}
	if b.GravityG != nil {
		m["SurfaceGravity"] = *b.GravityG * 9.80665
	}
	if d := b.Details; d != nil {
		if d.TemperatureK != nil {
			m["SurfaceTemperature"] = *d.TemperatureK
		}
		if d.PressureATM != nil {
			m["SurfacePressure"] = *d.PressureATM * 101325
		}
		if d.OrbitalDays != nil {
			m["OrbitalPeriod"] = *d.OrbitalDays * 86400
		}
		if d.MassEarths != nil {
			m["MassEM"] = *d.MassEarths
		}
		if len(d.AtmosphereComposition) > 0 {
			comp := make([]any, 0, len(d.AtmosphereComposition))
			for _, f := range d.AtmosphereComposition {
				comp = append(comp, map[string]any{"Name": journalName(f.Name), "Percent": f.Percent})
			}
			m["AtmosphereComposition"] = comp
		}
		if len(d.Materials) > 0 {
			mats := make([]any, 0, len(d.Materials))
			for _, f := range d.Materials {
				mats = append(mats, map[string]any{"Name": strings.ToLower(f.Name), "Percent": f.Percent})
			}
			m["Materials"] = mats
		}
		if len(d.Parents) > 0 {
			parents := make([]any, 0, len(d.Parents))
			for _, p := range d.Parents {
				if id, err := strconv.Atoi(p.BodyID); err == nil {
					parents = append(parents, map[string]any{p.Kind: float64(id)})
				}
			}
			m["Parents"] = parents
		}
	}
	return m
}

func bioPotential(v View) *BioPotential {
	var signal []explorestate.BodyView
	env := fieldops.Environment{SystemName: v.SystemName, Coords: v.Coordinates, AllBodiesFound: completeView(v)}
	for _, b := range v.Bodies {
		if b.Details != nil && b.Details.IsStar {
			env.Stars = append(env.Stars, fieldops.StarEvidence{BodyName: b.Name, Type: journalStarType(b.Kind), DistanceLS: b.DistanceLS})
			continue
		}
		env.Planets = append(env.Planets, fieldops.PlanetEvidence{BodyName: b.Name, Class: planetClass(b.Kind)})
		if b.BioSignals != nil && *b.BioSignals > 0 {
			signal = append(signal, b)
		}
	}
	if len(signal) == 0 {
		return nil
	}
	out := &BioPotential{SignalBodies: len(signal)}
	for _, b := range signal {
		env.Body = scanFields(b)
		for _, c := range fieldops.InferEnvironment(env, nil) {
			if c.Inference == fieldops.Possible && c.BaseValue != nil && *c.BaseValue > out.MaxBase {
				out.MaxBase, out.Species, out.Body = *c.BaseValue, c.Name, b.Name
			}
		}
	}
	return out
}
