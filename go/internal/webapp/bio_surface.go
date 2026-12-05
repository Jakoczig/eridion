package webapp

import (
	"github.com/Jakoczig/eridion/go/internal/gamestate"
)

type bioSurfacePlayer struct {
	Latitude  float64  `json:"lat"`
	Longitude float64  `json:"lon"`
	Heading   *float64 `json:"heading,omitempty"`
}

type bioSurfaceFrame struct {
	System    string            `json:"systemAddress,omitempty"`
	Body      string            `json:"bodyId,omitempty"`
	At        string            `json:"observedAt,omitempty"`
	Revision  uint64            `json:"revision"`
	Cycle     uint64            `json:"cycle"`
	Player    *bioSurfacePlayer `json:"player"`
	Radius    *float64          `json:"planetRadius"`
	Distance  *float64          `json:"distanceM"`
	Remaining *float64          `json:"remainingM"`
	Species   string            `json:"speciesId,omitempty"`
	Variant   string            `json:"variantId,omitempty"`
	// G4I: located samples of the active cycle (markers), whether every
	// sample of the cycle is located (exclusion zones may be drawn), and how
	// many positions are unknown. Markers never imply an exclusion zone.
	Samples           []bioSurfaceSample `json:"samples,omitempty"`
	ExclusionComplete bool               `json:"exclusionComplete"`
	Unknown           int                `json:"unknownSamples,omitempty"`
	// Estimated positions of unknown samples (G4I P1-02): shown distinctly,
	// never exclusion evidence and never clearance.
	Estimated []bioSurfaceSample `json:"estimatedSamples,omitempty"`
}

type bioSurfaceSample struct {
	Latitude  float64 `json:"lat"`
	Longitude float64 `json:"lon"`
}

func bioSurfacePayload(v gamestate.BioSurface) bioSurfaceFrame {
	out := bioSurfaceFrame{Revision: v.Revision, Cycle: v.Cycle, System: v.System, Body: v.Body}
	if radar := v.Radar; radar != nil {
		out.Player = &bioSurfacePlayer{radar.Player.Latitude, radar.Player.Longitude, radar.Heading}
		out.At, out.Radius = radar.Player.At, &radar.Player.Radius
		out.Species, out.Variant = v.Species, v.Variant
		out.Unknown = v.Spacing.Unknown
		for _, p := range radar.Markers {
			out.Samples = append(out.Samples, bioSurfaceSample{p.Latitude, p.Longitude})
		}
		for _, p := range radar.Estimated {
			out.Estimated = append(out.Estimated, bioSurfaceSample{p.Latitude, p.Longitude})
		}
		if v.Spacing.AllLocationsKnown && len(radar.Points) > 0 {
			out.ExclusionComplete = true
			out.Distance, out.Remaining = v.Spacing.DistanceM, v.Spacing.RemainingM
		}
	}
	return out
}
