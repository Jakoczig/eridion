package providers

import (
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/Jakoczig/eridion/go/internal/fieldops"
)

const spanshPlannerHost = "https://spansh.co.uk"
const spanshPlannerMaxStops = 256

type SpanshPlanRequest struct {
	Mode        string  `json:"mode"`
	Origin      string  `json:"origin"`
	Destination string  `json:"destination,omitempty"`
	Range       float64 `json:"range,omitempty"`
	// Efficiency is accepted for compatibility and ignored: Spansh's current
	// neutron plotter has no efficiency parameter (G4I).
	Efficiency            int      `json:"efficiency,omitempty"`
	Vias                  []string `json:"vias,omitempty"`
	SuperchargeMultiplier int      `json:"superchargeMultiplier,omitempty"`
	Radius                float64  `json:"radius,omitempty"`
	MaxResults            int      `json:"maxResults,omitempty"`
	MaxArrivalLS          float64  `json:"maxArrivalLS,omitempty"`
	MinValue              int64    `json:"minValue,omitempty"`
	Loop                  bool     `json:"loop,omitempty"`
	AvoidThargoids        bool     `json:"avoidThargoids,omitempty"`
	UseMappingValue       bool     `json:"useMappingValue,omitempty"`
	// IntendedDestination is plan metadata, never sent to Spansh (14
	// December): Spansh did not know the player's destination, and the
	// player chose Destination, the known system nearest it. It tells where
	// to continue after the final known waypoint.
	IntendedDestination string `json:"intendedDestination,omitempty"`
}

var discoveryWorldTypes = map[string][]string{
	"riches": nil, "exobiology": nil,
	"ammonia": {"Ammonia world"}, "earth": {"Earth-like world"}, "rocky-metal": {"Rocky body", "High metal content world"},
}

func boundedNumber(n, min, max float64) bool {
	return !math.IsNaN(n) && !math.IsInf(n, 0) && n >= min && n <= max
}

func (q SpanshPlanRequest) submission() (string, url.Values, error) {
	invalid := errors.New("Invalid options for this Spansh planner mode")
	if !fieldops.SafeName(q.Origin) || (q.Destination != "" && !fieldops.SafeName(q.Destination)) || len(q.Origin) > 128 || len(q.Destination) > 128 || len(q.Vias) > 8 {
		return "", nil, invalid
	}
	for _, name := range q.Vias {
		if len(name) > 128 || !fieldops.SafeName(name) {
			return "", nil, invalid
		}
	}
	if q.IntendedDestination != "" && (q.Destination == "" || len(q.IntendedDestination) > 128 || !fieldops.SafeName(q.IntendedDestination) || strings.EqualFold(q.IntendedDestination, q.Destination)) {
		return "", nil, invalid
	}
	values := url.Values{}
	put := func(key string, n float64) { values.Set(key, strconv.FormatFloat(n, 'f', -1, 64)) }
	flag := func(key string, f bool) {
		if f {
			values.Set(key, "1")
		} else {
			values.Set(key, "0")
		}
	}
	worlds, discovery := discoveryWorldTypes[q.Mode]
	if q.Mode != "colonisation" {
		// Spansh's published contract (API 3.5.0) starts at 10 LY.
		if !boundedNumber(q.Range, 10, 500) {
			return "", nil, invalid
		}
		put("range", q.Range)
	}
	if !discovery && (q.Radius != 0 || q.MaxResults != 0 || q.MaxArrivalLS != 0 || q.MinValue != 0 || q.UseMappingValue || q.AvoidThargoids) {
		return "", nil, invalid
	}
	if q.Mode != "neutron" && (q.Efficiency != 0 || q.SuperchargeMultiplier != 0) {
		return "", nil, invalid
	}
	switch q.Mode {
	case "neutron":
		if q.Destination == "" || q.Efficiency < 0 || q.Efficiency > 100 || q.Loop || (q.SuperchargeMultiplier != 4 && q.SuperchargeMultiplier != 6) {
			return "", nil, invalid
		}
		values.Set("from", q.Origin)
		values.Set("to", q.Destination)
		// G4I P1-01: Spansh's current first-party plotter sends range, from,
		// to, repeated via and supercharge_multiplier, and no efficiency
		// (docs/api-reference/spansh). Efficiency is still accepted from
		// older displays but no longer sent.
		values.Set("supercharge_multiplier", strconv.Itoa(q.SuperchargeMultiplier))
		for _, via := range q.Vias {
			values.Add("via", via)
		}
		return "/api/route", values, nil
	case "tourist":
		if len(q.Vias) == 0 {
			return "", nil, invalid
		}
		values.Set("source", q.Origin)
		if q.Destination != "" {
			values.Set("final_destination", q.Destination)
		}
		for _, via := range q.Vias {
			values.Add("destination", via)
		}
		flag("loop", q.Loop)
		return "/api/tourist/route", values, nil
	case "colonisation":
		if q.Destination == "" || q.Range != 0 || q.Loop || len(q.Vias) != 0 {
			return "", nil, invalid
		}
		values.Set("source_system", q.Origin)
		values.Set("destination_system", q.Destination)
		return "/api/colonisation/route", values, nil
	}
	if !discovery || len(q.Vias) != 0 || !boundedNumber(q.Radius, 1, 250) || q.MaxResults < 1 || q.MaxResults > 40 ||
		!boundedNumber(q.MaxArrivalLS, 0, 1e6) || q.MinValue < 0 || q.MinValue > 1e9 || (len(worlds) > 0 && q.MinValue != 0) || (q.Mode != "riches" && q.UseMappingValue) {
		return "", nil, invalid
	}
	values.Set("from", q.Origin)
	if q.Destination != "" {
		values.Set("to", q.Destination)
	}
	put("radius", q.Radius)
	values.Set("max_results", strconv.Itoa(q.MaxResults))
	// "More than 0. No limit when not sent" (API 3.5.0).
	if q.MaxArrivalLS > 0 {
		put("max_distance", q.MaxArrivalLS)
	}
	minValue := q.MinValue
	if len(worlds) > 0 {
		minValue = 1
	}
	values.Set("min_value", strconv.FormatInt(minValue, 10))
	flag("loop", q.Loop)
	flag("avoid_thargoids", q.AvoidThargoids)
	if q.Mode == "riches" {
		flag("use_mapping_value", q.UseMappingValue)
	}
	if q.Mode == "exobiology" {
		return "/api/exobiology/route", values, nil
	}
	for _, world := range worlds {
		values.Add("body_types", world)
	}
	return "/api/riches/route", values, nil
}

type spanshResponse struct {
	Job    string          `json:"job"`
	Status string          `json:"status"`
	State  string          `json:"state"`
	Result json.RawMessage `json:"result"`
}

type spanshPlot struct {
	Incomplete  bool           `json:"incomplete"`
	SystemJumps []spanshSystem `json:"system_jumps"`
	Jumps       []spanshSystem `json:"jumps"`
}

type spanshSystem struct {
	Name                  string       `json:"name"`
	System                string       `json:"system"`
	ID                    json.Number  `json:"id64"`
	X                     *float64     `json:"x"`
	Y                     *float64     `json:"y"`
	Z                     *float64     `json:"z"`
	Neutron               bool         `json:"neutron_star"`
	Refuel                bool         `json:"must_refuel"`
	Jumps                 *int         `json:"jumps"`
	Distance              *float64     `json:"distance"`
	DistanceJumped        *float64     `json:"distance_jumped"`
	DistanceLeft          *float64     `json:"distance_left"`
	DistanceToDestination *float64     `json:"distance_to_destination"`
	BodyCount             *int         `json:"body_count"`
	EstimatedScanValue    *float64     `json:"estimated_scan_value"`
	LandmarkValue         *float64     `json:"landmark_value"`
	Bodies                []spanshBody `json:"bodies"`
}

type spanshBody struct {
	Name          string           `json:"name"`
	ID            json.Number      `json:"id64"`
	Subtype       string           `json:"subtype"`
	Distance      *float64         `json:"distance_to_arrival"`
	Scan          *float64         `json:"estimated_scan_value"`
	Mapping       *float64         `json:"estimated_mapping_value"`
	Terraformable *bool            `json:"is_terraformable"`
	Landmarks     []spanshLandmark `json:"landmarks"`
}

type spanshLandmark struct {
	Subtype string   `json:"subtype"`
	Codex   string   `json:"codex"`
	Value   *float64 `json:"value"`
	Count   *int     `json:"count"`
}

func (r spanshSystem) stop() fieldops.Stop {
	s := fieldops.Stop{Kind: fieldops.StopTravel, System: r.System, Address: string(r.ID), Refuel: r.Refuel, Neutron: r.Neutron}
	if s.System == "" {
		s.System = r.Name
	}
	if r.X != nil && r.Y != nil && r.Z != nil {
		s.Coordinates = &[3]float64{*r.X, *r.Y, *r.Z}
	}
	s.Objective = fieldops.Objective{Jumps: r.Jumps, DistanceLY: r.DistanceJumped, RemainingLY: r.DistanceLeft}
	if s.Objective.DistanceLY == nil {
		s.Objective.DistanceLY = r.Distance
	}
	if s.Objective.RemainingLY == nil {
		s.Objective.RemainingLY = r.DistanceToDestination
	}
	return s
}

func matchesSpanshSystem(s fieldops.Stop, ref string) bool {
	return s.Address == ref || strings.EqualFold(s.System, ref)
}

func parseSpanshResult(q SpanshPlanRequest, raw json.RawMessage) ([]fieldops.Stop, error) {
	bad := errors.New("Spansh result is incomplete or cannot be verified")
	var systems []spanshSystem
	worlds, discovery := discoveryWorldTypes[q.Mode]
	if discovery {
		if json.Unmarshal(raw, &systems) != nil {
			return nil, bad
		}
	} else {
		var route spanshPlot
		if json.Unmarshal(raw, &route) != nil || route.Incomplete {
			return nil, bad
		}
		systems = route.SystemJumps
		if q.Mode == "colonisation" {
			systems = route.Jumps
		}
	}
	if len(systems) == 0 || len(systems) > spanshPlannerMaxStops {
		return nil, bad
	}
	stops := make([]fieldops.Stop, 0, len(systems))
	seen := make(map[string]bool)
	for _, r := range systems {
		s := r.stop()
		if s.Address == "" {
			return nil, bad
		}
		if q.Mode == "tourist" {
			for _, via := range q.Vias {
				if matchesSpanshSystem(s, via) {
					s.Kind = fieldops.StopTourist
					s.Objective.Waypoint = true
					seen[via] = true
				}
			}
		}
		if q.Mode == "colonisation" {
			s.Objective.Value, s.Objective.Count = r.EstimatedScanValue, r.BodyCount
			s.Objective.LandmarkValue = r.LandmarkValue
		}
		stops = append(stops, s)
		for _, body := range r.Bodies {
			if !discovery {
				break
			}
			if len(worlds) > 0 && !slices.Contains(worlds, body.Subtype) {
				return nil, bad
			}
			b := s
			b.Kind, b.Body = fieldops.StopBody, body.Name
			b.BodyID = spanshLocalBodyID(s.Address, string(body.ID))
			if body.ID != "" && b.BodyID == "" {
				return nil, bad
			}
			b.Objective = fieldops.Objective{ProviderBodyID: string(body.ID), Mapped: q.UseMappingValue, Subtype: body.Subtype, DistanceLS: body.Distance, Value: body.Scan, MappingValue: body.Mapping, Terraformable: body.Terraformable}
			if q.Mode != "exobiology" {
				stops = append(stops, b)
			} else {
				biology := make(map[string]int)
				for _, landmark := range body.Landmarks {
					b.Kind = fieldops.StopBiology
					key := landmark.Codex
					if key == "" {
						key = strings.ToLower(landmark.Subtype)
					}
					if i, present := biology[key]; present {
						prior := &stops[i].Objective
						prior.Count = sumSpanshCounts(prior.Count, landmark.Count)
						if prior.Value != nil && (landmark.Value == nil || *prior.Value != *landmark.Value) {
							prior.Value = nil
						}
						continue
					}
					b.Objective = fieldops.Objective{ProviderBodyID: string(body.ID), Subtype: landmark.Subtype, Species: landmark.Subtype, Codex: landmark.Codex, DistanceLS: body.Distance, Value: landmark.Value, Count: landmark.Count}
					biology[key] = len(stops)
					stops = append(stops, b)
					if len(stops) > spanshPlannerMaxStops {
						return nil, bad
					}
				}
			}
			if len(stops) > spanshPlannerMaxStops {
				return nil, bad
			}
		}
	}
	if !discovery && !matchesSpanshSystem(stops[0], q.Origin) {
		return nil, bad
	}
	if q.Mode == "neutron" || q.Mode == "colonisation" || q.Mode == "tourist" {
		end := q.Destination
		if q.Mode == "tourist" && q.Loop {
			end = q.Origin
		}
		if end != "" && !matchesSpanshSystem(stops[len(stops)-1], end) {
			return nil, bad
		}
	}
	if q.Mode == "tourist" && len(seen) != len(uniqueVias(q.Vias)) {
		return nil, bad
	}
	return fieldops.Canonical(stops)
}

func uniqueVias(vias []string) map[string]bool {
	unique := make(map[string]bool, len(vias))
	for _, via := range vias {
		unique[via] = true
	}
	return unique
}

// Spansh's journal-ticks contract composes SystemAddress + (BodyID << 55).
func spanshLocalBodyID(systemAddress, providerBodyID string) string {
	const systemBits = (1 << 55) - 1
	system, err := strconv.ParseUint(systemAddress, 10, 64)
	body, bodyErr := strconv.ParseUint(providerBodyID, 10, 64)
	if err != nil || bodyErr != nil || system != body&systemBits || strconv.FormatUint(body, 10) != providerBodyID {
		return ""
	}
	return strconv.FormatUint(body>>55, 10)
}

func sumSpanshCounts(first, next *int) *int {
	if first == nil || next == nil || *first < 0 || *next < 0 || *first > 1e6 || *next > 1e6 {
		return nil
	}
	total := *first + *next
	return &total
}
