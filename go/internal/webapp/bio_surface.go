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
}

func bioSurfacePayload(v gamestate.BioSurface) bioSurfaceFrame {
	out := bioSurfaceFrame{Revision: v.Revision, Cycle: v.Cycle, System: v.System, Body: v.Body}
	if radar := v.Radar; radar != nil {
		out.Player = &bioSurfacePlayer{radar.Player.Latitude, radar.Player.Longitude, radar.Heading}
		out.At, out.Radius = radar.Player.At, &radar.Player.Radius
		if v.Spacing.AllLocationsKnown {
			out.Distance, out.Remaining = v.Spacing.DistanceM, v.Spacing.RemainingM
			out.Species, out.Variant = v.Species, v.Variant
		}
	}
	return out
}
