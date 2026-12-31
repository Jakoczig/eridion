package fieldops

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Route stop kinds (G3M typed route model). A route is an ordered list of
// stops; a system may appear more than once (A → B → A) and one system may
// hold several stops (several bodies, several organisms on one body).
const (
	StopTravel  = "travel"  // arrive in a system
	StopBody    = "body"    // scan a body (Road to Riches / world-type routes)
	StopBiology = "biology" // analyse one organism on a body (exobiology)
	StopTrade   = "trade"   // buy or sell a commodity at a station
	StopCarrier = "carrier" // fleet-carrier jump destination
	StopTourist = "tourist" // visit a tourist destination system
)

// MaxStops bounds every stored route (imports and planner results alike).
const MaxStops = 4096

// Stop is one typed route stop. StopID is stable for the life of the route
// and Ordinal is its position. System addresses, body IDs and market IDs are
// exact 64-bit identifiers kept as decimal strings end to end.
type Stop struct {
	StopID      string      `json:"stopId"`
	Ordinal     int         `json:"ordinal"`
	Kind        string      `json:"kind"`
	System      string      `json:"system"`
	Address     string      `json:"systemAddress,omitempty"`
	Coordinates *[3]float64 `json:"coordinates,omitempty"`
	Body        string      `json:"body,omitempty"`
	BodyID      string      `json:"bodyId,omitempty"`
	Station     string      `json:"station,omitempty"`
	MarketID    string      `json:"marketId,omitempty"`
	Refuel      bool        `json:"refuel"`
	Neutron     bool        `json:"neutron"`
	// Objective holds the kind-specific target (species, commodity, values…).
	Objective   Objective `json:"objective"`
	Completed   bool      `json:"completed"`
	CompletedAt string    `json:"completedAt,omitempty"`
	// Completion names the evidence: address_verified, name_match_weaker,
	// objective_observed, manual, migrated_cursor.
	Completion string `json:"completion,omitempty"`
}

// Objective is the bounded, typed part of a stop. Unknown values stay nil.
type Objective struct {
	ProviderBodyID string `json:"providerBodyId,omitempty"` // Spansh composite body ID
	Mapped         bool   `json:"mapped,omitempty"`         // requires a surface-mapping event

	Codex         string   `json:"codex,omitempty"`         // provider's codex identifier
	LandmarkValue *float64 `json:"landmarkValue,omitempty"` // provider estimate

	Species       string   `json:"species,omitempty"`       // English species name (biology)
	Subtype       string   `json:"subtype,omitempty"`       // body subtype or organism subtype as given
	Count         *int     `json:"count,omitempty"`         // organisms reported on the body
	Value         *float64 `json:"value,omitempty"`         // credits (landmark / scan value)
	MappingValue  *float64 `json:"mappingValue,omitempty"`  // credits
	DistanceLS    *float64 `json:"distanceLS,omitempty"`    // arrival distance
	Terraformable *bool    `json:"terraformable,omitempty"` // as reported
	Action        string   `json:"action,omitempty"`        // trade: buy | sell
	Commodity     string   `json:"commodity,omitempty"`     // trade commodity name as given
	Amount        *int     `json:"amount,omitempty"`        // trade tonnes
	Profit        *float64 `json:"profit,omitempty"`        // per unit
	Jumps         *int     `json:"jumps,omitempty"`         // jumps from the previous stop
	DistanceLY    *float64 `json:"distanceLY,omitempty"`    // from the previous stop
	RemainingLY   *float64 `json:"remainingLY,omitempty"`   // to the destination
	FuelUsed      *float64 `json:"fuelUsed,omitempty"`      // tonnes (galaxy / carrier)
	FuelInTank    *float64 `json:"fuelInTank,omitempty"`    // tonnes
	Restock       *float64 `json:"restock,omitempty"`       // carrier tritium restock amount
	Scoopable     *bool    `json:"scoopable,omitempty"`     // as reported by the planner
	Waypoint      bool     `json:"waypoint,omitempty"`      // a requested destination, not an intermediate jump
}

func (o Objective) bytes() []byte { b, _ := json.Marshal(o); return b }

// ObjectiveJSON / ParseObjective are the storage encoding of Objective.
func ObjectiveJSON(o Objective) string { return string(o.bytes()) }
func ParseObjective(raw string) Objective {
	var o Objective
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &o)
	}
	return o
}

// IsObjective reports whether a stop needs evidence beyond arrival.
func (s Stop) IsObjective() bool {
	return s.Kind == StopBody || s.Kind == StopBiology || s.Kind == StopTrade
}

// Canonical assigns stable stop IDs and ordinals and validates every stop.
// Stop IDs are derived from the ordinal ("s0001") because stops are
// immutable once a route is stored; a changed plan is a new route.
func Canonical(stops []Stop) ([]Stop, error) {
	if len(stops) == 0 || len(stops) > MaxStops {
		return nil, fmt.Errorf("A route needs 1 to %d stops", MaxStops)
	}
	out := make([]Stop, len(stops))
	for i, s := range stops {
		s.Ordinal = i
		s.StopID = fmt.Sprintf("s%04d", i+1)
		s.System = strings.TrimSpace(s.System)
		switch s.Kind {
		case StopTravel, StopBody, StopBiology, StopTrade, StopCarrier, StopTourist:
		default:
			return nil, errors.New("Unknown stop kind")
		}
		if !SafeName(s.System) || (s.Body != "" && !SafeName(s.Body)) || (s.Station != "" && !SafeName(s.Station)) {
			return nil, errors.New("Unsafe or empty system, body or station name")
		}
		for _, id := range []string{s.Address, s.BodyID, s.MarketID} {
			if id != "" && !decimalID(id) {
				return nil, errors.New("Identifiers must be exact unsigned 64-bit decimals")
			}
		}
		if s.Coordinates != nil {
			for _, v := range s.Coordinates {
				if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e6 {
					return nil, errors.New("Invalid coordinates")
				}
			}
		}
		if (s.Kind == StopBody || s.Kind == StopBiology) && s.Body == "" {
			return nil, errors.New("Body objectives need a body name")
		}
		if s.Kind == StopBiology && s.Objective.Species == "" {
			return nil, errors.New("Biology objectives need a species")
		}
		if s.Kind == StopTrade && (s.Station == "" || s.Objective.Commodity == "" || (s.Objective.Action != "buy" && s.Objective.Action != "sell")) {
			return nil, errors.New("Trade objectives need a station, a commodity and buy/sell")
		}
		for _, t := range []string{s.Objective.Species, s.Objective.Subtype, s.Objective.Commodity, s.Objective.Codex} {
			if t != "" && (len(t) > 128 || !SafeName(t)) {
				return nil, errors.New("Invalid objective text")
			}
		}
		out[i] = s
	}
	return out, nil
}

func decimalID(s string) bool {
	n, err := strconv.ParseUint(s, 10, 64)
	return err == nil && strconv.FormatUint(n, 10) == s
}

// ParseRouteCSV imports a CSV itinerary as typed stops. It accepts the
// System Name/system column (required) and optional SystemAddress, x/y/z,
// Neutron, Refuel and Body Name columns. Repeated systems are allowed (A →
// B → A); rows naming a body become body stops in that system. An exact
// consecutive duplicate row is ambiguous and refused.
func ParseRouteCSV(raw []byte) ([]Stop, error) {
	fail := errors.New("Invalid CSV: choose UTF-8 System Name/system, finite x/y/z, no exact consecutive duplicate rows and at most 4096 stops / 512 KiB")
	if len(raw) == 0 || len(raw) > MaxCSV || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return nil, fail
	}
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(raw), "\ufeff")))
	r.FieldsPerRecord = -1
	hdr, e := r.Read()
	if e != nil || len(hdr) > 32 {
		return nil, fail
	}
	cols := map[string]int{}
	for i, k := range hdr {
		k = strings.ToLower(strings.TrimSpace(k))
		switch k {
		case "system":
			k = "system name"
		case "neutron star":
			k = "neutron"
		case "restock":
			k = "refuel"
		case "body":
			k = "body name"
		}
		if _, ok := cols[k]; ok {
			return nil, fail
		}
		cols[k] = i
	}
	name, ok := cols["system name"]
	if !ok {
		return nil, fail
	}
	out := []Stop{}
	prev := ""
	for {
		row, e := r.Read()
		if e == io.EOF {
			break
		}
		if e != nil || len(row) != len(hdr) || len(out) >= MaxStops {
			return nil, fail
		}
		for _, v := range row {
			if len(v) > 256 {
				return nil, fail
			}
		}
		s := Stop{Kind: StopTravel, System: strings.TrimSpace(row[name])}
		if !SafeName(s.System) {
			return nil, fail
		}
		if i, ok := cols["body name"]; ok && strings.TrimSpace(row[i]) != "" {
			s.Kind, s.Body = StopBody, strings.TrimSpace(row[i])
			if !SafeName(s.Body) {
				return nil, fail
			}
		}
		if i, ok := cols["systemaddress"]; ok && row[i] != "" {
			if !decimalID(row[i]) {
				return nil, fail
			}
			s.Address = row[i]
		}
		for k, p := range map[string]*bool{"neutron": &s.Neutron, "refuel": &s.Refuel} {
			if i, ok := cols[k]; ok && row[i] != "" {
				value := strings.ToLower(strings.TrimSpace(row[i]))
				switch value {
				case "yes":
					value = "true"
				case "no":
					value = "false"
				}
				v, e := strconv.ParseBool(value)
				if e != nil {
					return nil, fail
				}
				*p = v
			}
		}
		var pos [3]float64
		headers, empty, count := 0, 0, 0
		for j, k := range []string{"x", "y", "z"} {
			if i, ok := cols[k]; ok {
				headers++
				if row[i] == "" {
					empty++
					continue
				}
				v, e := strconv.ParseFloat(row[i], 64)
				if e != nil || math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e6 {
					return nil, fail
				}
				pos[j] = v
				count++
			}
		}
		if (headers != 0 && headers != 3) || (empty != 0 && empty != 3) || (count != 0 && count != 3) {
			return nil, fail
		}
		if count == 3 {
			s.Coordinates = &pos
		}
		key := strings.ToLower(s.System + "\x00" + s.Body + "\x00" + s.Address)
		if key == prev {
			return nil, fail
		}
		prev = key
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, fail
	}
	return Canonical(out)
}

// TravelMatch decides whether an observed arrival completes the next
// incomplete travel-type stop. Only that one stop can match: an arrival at a
// later stop never skips ahead, and an arrival elsewhere (an intermediate
// jump of a neutron leg, a detour) never freezes the route. Body, biology
// and trade stops do not block travel: arriving at the next system completes
// its travel stop while earlier objectives stay outstanding.
func TravelMatch(stops []Stop, eventType, name, address string) (int, string) {
	if eventType != "FSDJump" && eventType != "Location" && eventType != "CarrierJump" {
		return -1, "unchanged"
	}
	for i, s := range stops {
		if s.Completed || s.IsObjective() {
			continue
		}
		if s.Kind == StopCarrier && eventType != "CarrierJump" && eventType != "Location" {
			return -1, "unchanged"
		}
		if s.Address != "" {
			if address == s.Address {
				return i, "address_verified"
			}
		} else if strings.EqualFold(strings.TrimSpace(name), s.System) {
			return i, "name_match_weaker"
		}
		return -1, "off_route"
	}
	return -1, "unchanged"
}

// ObjectiveEvidence is the part of a journal event that can complete an
// objective stop.
type ObjectiveEvidence struct {
	Type, Address, SystemName string
	BodyName, BodyID          string
	Species                   string // Codex species symbol (ScanOrganic)
	SpeciesLocalised          string
	ScanType                  string // ScanOrganic stage
	MarketID, Commodity       string
}

// ObjectiveMatch returns the incomplete objective stops completed by one
// event. Objectives in one system may be done in any order; a stop matches
// only in its own system (exact address when both are known).
func ObjectiveMatch(stops []Stop, ev ObjectiveEvidence) []int {
	var out []int
	for i, s := range stops {
		if s.Completed || !s.IsObjective() {
			continue
		}
		if s.Address != "" && ev.Address != "" {
			if s.Address != ev.Address {
				continue
			}
		} else if ev.SystemName == "" || !strings.EqualFold(ev.SystemName, s.System) {
			continue
		}
		switch s.Kind {
		case StopBody:
			if (ev.Type == "SAAScanComplete" || (ev.Type == "Scan" && !s.Objective.Mapped)) && bodyMatch(s, ev) {
				out = append(out, i)
			}
		case StopBiology:
			if ev.Type == "ScanOrganic" && ev.ScanType == "Analyse" && bodyMatch(s, ev) && speciesMatch(s.Objective, ev) {
				out = append(out, i)
			}
		case StopTrade:
			want := map[string]string{"buy": "MarketBuy", "sell": "MarketSell"}[s.Objective.Action]
			if ev.Type == want && commodityMatch(s.Objective.Commodity, ev.Commodity) && (s.MarketID == "" || s.MarketID == ev.MarketID) {
				out = append(out, i)
			}
		}
	}
	return out
}

func bodyMatch(s Stop, ev ObjectiveEvidence) bool {
	if s.BodyID != "" && ev.BodyID != "" {
		return s.BodyID == ev.BodyID
	}
	return ev.BodyName != "" && strings.EqualFold(strings.TrimSpace(ev.BodyName), s.Body)
}

// speciesMatch compares by the pinned English name for the stable symbol; a
// localized label is used only when the symbol is unknown to the pack.
func speciesMatch(objective Objective, ev ObjectiveEvidence) bool {
	if objective.Codex != "" {
		return ev.Species != "" && strings.EqualFold(objective.Codex, ev.Species)
	}
	want := objective.Species
	if name := SpeciesName(ev.Species); name != "" {
		return strings.EqualFold(name, want)
	}
	return ev.SpeciesLocalised != "" && strings.EqualFold(ev.SpeciesLocalised, want)
}

// commodityMatch accepts the journal's lower-case symbol ("lowtemperaturediamond")
// against a planner's display name ("Low Temperature Diamonds").
func commodityMatch(want, symbol string) bool {
	norm := func(s string) string {
		s = strings.ToLower(s)
		var b strings.Builder
		for _, r := range s {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
				b.WriteRune(r)
			}
		}
		return strings.TrimSuffix(b.String(), "s")
	}
	return symbol != "" && norm(want) == norm(symbol)
}

// NextStop is the first incomplete stop (any kind); -1 when complete.
func NextStop(stops []Stop) int {
	for i, s := range stops {
		if !s.Completed {
			return i
		}
	}
	return -1
}
