// Package shipstate projects only explicit journal ship facts. No status positions,
// custom identifiers, modules, credits, file IO or game commands are exposed.
package shipstate

import (
	"bytes"
	"encoding/json"
	"github.com/Jakoczig/eridion/go/internal/catalog"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type View struct {
	ShipName            string   `json:"-"`
	// ShipIdent is the player's ship identifier (Loadout ShipIdent,
	// SetUserShipName UserShipId), for this ship only (17 December).
	ShipIdent string `json:"-"`
	LoadoutAt           string   `json:"loadoutAt"`
	RebuyCredits        *float64 `json:"rebuyCredits"`
	HullValueCredits    *float64 `json:"hullValueCredits"`
	ModulesValueCredits *float64 `json:"modulesValueCredits"`
	ShipType            string   `json:"shipType"`
	Evidence            string   `json:"evidence"`
	HullHealth          *float64 `json:"hullHealth"`
	FuelMainT           *float64 `json:"fuelMainT"`
	FuelCapacityT       *float64 `json:"fuelCapacityT"`
	CargoCapacityT      *float64 `json:"cargoCapacityT"`
	MaxJumpRangeLY      *float64 `json:"maxJumpRangeLY"`
	UnladenMassT        *float64 `json:"unladenMassT"`
	Docked              *bool    `json:"docked"`
	Landed              *bool    `json:"landed"`
	// Controlled is the entity the commander currently controls according to
	// the journal: "ship", "suit", "srv", "fighter", "taxi" or "vessel"
	// ("" = unknown). The ship fields above always describe the real main
	// ship.
	Controlled string `json:"controlled"`
	// Vessel describes the piloted ship-launched vessel (the Nomad) while
	// Controlled is "vessel", from its own journal records only (G4I item
	// 9). It never replaces the main ship's facts above.
	Vessel *VesselView `json:"vessel,omitempty"`
}

// VesselView holds only what the journal reported about the vessel; absent
// values stay unknown.
type VesselView struct {
	Type           string   `json:"type"`
	Name           string   `json:"name"`
	ID             string   `json:"id,omitempty"`
	LoadoutAt      string   `json:"loadoutAt,omitempty"`
	HullHealth     *float64 `json:"hullHealth"`
	FuelCapacityT  *float64 `json:"fuelCapacityT"`
	CargoCapacityT *float64 `json:"cargoCapacityT"`
	UnladenMassT   *float64 `json:"unladenMassT"`
	MaxJumpRangeLY *float64 `json:"maxJumpRangeLY"`
}
type state struct {
	v        View
	verified bool
	file, id string
	offset   int64
	sequence uint64
	// memo/memoID keep the last verified real main ship of this commander so
	// an on-foot or vehicle LoadGame can show it as last-known instead of
	// treating the suit or vehicle as the ship.
	memo   View
	memoID string
	// vessel keeps the last reported vessel facts across a return to the
	// ship; deployed is the ID of a launched vessel not yet docked.
	vessel   *VesselView
	deployed string
}
type Model struct {
	states map[string]*state
	order  []string
}

func NewModel() *Model        { return &Model{states: map[string]*state{}} }
func (m *Model) ResetSource() { m.states = map[string]*state{}; m.order = nil }

func copyPtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
func Clone(v View) View {
	v.RebuyCredits = copyPtr(v.RebuyCredits)
	v.HullValueCredits = copyPtr(v.HullValueCredits)
	v.ModulesValueCredits = copyPtr(v.ModulesValueCredits)
	v.HullHealth = copyPtr(v.HullHealth)
	v.FuelMainT = copyPtr(v.FuelMainT)
	v.FuelCapacityT = copyPtr(v.FuelCapacityT)
	v.CargoCapacityT = copyPtr(v.CargoCapacityT)
	v.MaxJumpRangeLY = copyPtr(v.MaxJumpRangeLY)
	v.UnladenMassT = copyPtr(v.UnladenMassT)
	v.Docked = copyPtr(v.Docked)
	v.Landed = copyPtr(v.Landed)
	v.Vessel = cloneVessel(v.Vessel)
	return v
}

func cloneVessel(v *VesselView) *VesselView {
	if v == nil {
		return nil
	}
	c := *v
	c.HullHealth = copyPtr(v.HullHealth)
	c.FuelCapacityT = copyPtr(v.FuelCapacityT)
	c.CargoCapacityT = copyPtr(v.CargoCapacityT)
	c.UnladenMassT = copyPtr(v.UnladenMassT)
	c.MaxJumpRangeLY = copyPtr(v.MaxJumpRangeLY)
	return &c
}
func (m *Model) View(key string) View {
	if s := m.states[key]; s != nil {
		return Clone(s.v)
	}
	return View{Evidence: "unknown"}
}

// Identity is internal cache context; it is never a public projection field.
func (m *Model) Identity(key string) string {
	if s := m.states[key]; s != nil && s.verified && (s.v.Controlled == "" || s.v.Controlled == "ship") {
		return s.id
	}
	return ""
}

// LastKnownIdentity is owner-only display lookup context. Shutdown retains the
// witnessed ship ID; gaps and unverified states cannot authorize this lookup.
// Live telemetry/calculations must continue to use Identity instead.
func (m *Model) LastKnownIdentity(key string) string {
	if s := m.states[key]; s != nil && (s.verified || s.v.Evidence == "waiting_game") {
		return s.id
	}
	return ""
}
func shipType(value any) string {
	s, ok := value.(string)
	if !ok || len(s) > 64 {
		return ""
	}
	s = strings.ToLower(s)
	for _, c := range s {
		if c != '_' && (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return ""
		}
	}
	return s
}
func shipID(value any) string {
	n, ok := value.(json.Number)
	if !ok || strings.ContainsAny(string(n), "+-.eE") {
		return ""
	}
	v, err := strconv.ParseUint(string(n), 10, 64)
	if err != nil {
		return ""
	}
	return strconv.FormatUint(v, 10)
}
func (m *Model) ApplyEvent(key string, e journal.Event) {
	s := m.states[key]
	if s == nil {
		if len(m.order) >= 64 {
			delete(m.states, m.order[0])
			m.order = m.order[1:]
		}
		s = &state{v: View{Evidence: "unknown"}}
		m.states[key] = s
		m.order = append(m.order, key)
	}
	if s.file != "" && (e.Position.FileID != s.file || e.Position.Offset <= s.offset || (s.sequence != 0 && e.Position.Sequence != 0 && e.Position.Sequence != s.sequence+1)) {
		s.verified = false
		s.v = View{Evidence: "unverified"}
	}
	defer func() {
		s.file = e.Position.FileID
		s.offset = e.Position.Offset
		s.sequence = e.Position.Sequence
		if s.verified && s.id != "" && s.v.ShipType != "" && (s.v.Controlled == "" || s.v.Controlled == "ship") {
			s.memo, s.memoID = Clone(s.v), s.id
		}
	}()
	if e.Type == "LoadGame" || e.Type == "Fileheader" {
		*s = state{v: View{Evidence: "unknown"}, verified: e.Type == "LoadGame" && key != "" && e.FID != "", memo: s.memo, memoID: s.memoID, vessel: s.vessel}
	}
	if !s.verified {
		return
	}
	switch e.Type {
	case "LoadGame", "Loadout", "SetUserShipName", "FSDJump", "FuelScoop", "HullDamage", "RefuelAll", "RefuelPartial", "Docked", "Undocked", "Touchdown", "Liftoff", "Location", "ShipyardSwap", "ShipyardBuy", "Shutdown", "Embark", "Disembark", "LaunchSRV", "DockSRV",
		"LaunchVessel", "LaunchFighter", "VehicleSwitch", "DockFighter", "FighterDestroyed", "SRVDestroyed":
	default:
		return
	}
	if len(e.Raw) > journal.MaxRecordBytes {
		s.v.Evidence = "partial"
		return
	}
	var data map[string]any
	d := json.NewDecoder(bytes.NewReader(e.Raw))
	d.UseNumber()
	if d.Decode(&data) != nil {
		s.v.Evidence = "partial"
		return
	}
	s.v.Evidence = "journal_last_known"
	numeric := func(obj map[string]any, name string, min, max float64, out **float64) {
		value, present := obj[name]
		if !present {
			return
		}
		n, ok := value.(json.Number)
		v, err := n.Float64()
		if !ok || err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < min || v > max {
			*out = nil
			s.v.Evidence = "partial"
			return
		}
		*out = &v
	}
	switch e.Type {
	case "LoadGame":
		symbol := shipType(data["Ship"])
		if kind := catalog.VehicleKind(symbol); kind != "" && kind != "ship" {
			// On foot, in an SRV, fighter or taxi: the real ship stays
			// last-known (or unknown); vehicle fuel never becomes ship fuel.
			if s.memoID != "" {
				s.v, s.id = Clone(s.memo), s.memoID
				s.v.Evidence, s.v.FuelMainT = "journal_last_known", nil
			}
			s.v.Controlled = kind
			if kind == "vessel" {
				// A game loaded while piloting the Nomad (G4I item 9).
				s.pilotVessel(symbol, shipID(data["ShipID"]))
				numeric(data, "FuelCapacity", 0, 1e6, &s.v.Vessel.FuelCapacityT)
				s.vessel = cloneVessel(s.v.Vessel)
			}
			return
		}
		s.v.Controlled = "ship"
		s.v.ShipType = symbol
		s.id = shipID(data["ShipID"])
		numeric(data, "FuelLevel", 0, 1e6, &s.v.FuelMainT)
		numeric(data, "FuelCapacity", 0, 1e6, &s.v.FuelCapacityT)
	case "SetUserShipName":
		if shipID(data["ShipID"]) == s.id && s.id != "" {
			if name, ok := data["UserShipName"].(string); ok && len(name) <= 80 && strings.IndexFunc(name, unicode.IsControl) < 0 {
				s.v.ShipName = name
			}
			if ident, ok := data["UserShipId"].(string); ok && len(ident) <= 16 && strings.IndexFunc(ident, unicode.IsControl) < 0 {
				s.v.ShipIdent = ident
			}
		}
	case "Loadout":
		kind, id := shipType(data["Ship"]), shipID(data["ShipID"])
		if vehicle := catalog.VehicleKind(kind); vehicle != "" && vehicle != "ship" {
			if vehicle == "vessel" {
				// The Nomad's own loadout: its facts, never the main ship's.
				s.pilotVessel(kind, id)
				vv := s.v.Vessel
				vv.HullHealth, vv.CargoCapacityT, vv.UnladenMassT, vv.MaxJumpRangeLY, vv.FuelCapacityT = nil, nil, nil, nil, nil
				if !e.Timestamp.IsZero() {
					vv.LoadoutAt = e.Timestamp.UTC().Format(time.RFC3339)
				}
				numeric(data, "HullHealth", 0, 1, &vv.HullHealth)
				numeric(data, "CargoCapacity", 0, 1e6, &vv.CargoCapacityT)
				numeric(data, "UnladenMass", 0, 1e9, &vv.UnladenMassT)
				numeric(data, "MaxJumpRange", 0, 1e6, &vv.MaxJumpRangeLY)
				if capacity, ok := data["FuelCapacity"].(map[string]any); ok {
					numeric(capacity, "Main", 0, 1e6, &vv.FuelCapacityT)
				}
				s.vessel = cloneVessel(vv)
			}
			return
		}
		fuel, name, ident := s.v.FuelMainT, s.v.ShipName, s.v.ShipIdent
		if kind == "" || id == "" || kind != s.v.ShipType || id != s.id {
			fuel, name, ident = nil, "", ""
		}
		s.v = View{ShipType: kind, Evidence: "journal_last_known", FuelMainT: fuel, Controlled: "ship"}
		s.id = id
		if !e.Timestamp.IsZero() {
			s.v.LoadoutAt = e.Timestamp.UTC().Format(time.RFC3339)
		}
		// A Loadout that omits ShipName keeps the same ship's known name; an
		// explicitly reported (even empty) name replaces it.
		s.v.ShipName = name
		if raw, present := data["ShipName"]; present {
			if reported, ok := raw.(string); ok && len(reported) <= 80 && strings.IndexFunc(reported, unicode.IsControl) < 0 {
				s.v.ShipName = reported
			}
		}
		s.v.ShipIdent = ident
		if raw, present := data["ShipIdent"]; present {
			if reported, ok := raw.(string); ok && len(reported) <= 16 && strings.IndexFunc(reported, unicode.IsControl) < 0 {
				s.v.ShipIdent = reported
			}
		}
		numeric(data, "Rebuy", 0, 9e15, &s.v.RebuyCredits)
		numeric(data, "HullValue", 0, 9e15, &s.v.HullValueCredits)
		numeric(data, "ModulesValue", 0, 9e15, &s.v.ModulesValueCredits)
		numeric(data, "HullHealth", 0, 1, &s.v.HullHealth)
		numeric(data, "CargoCapacity", 0, 1e6, &s.v.CargoCapacityT)
		numeric(data, "UnladenMass", 0, 1e9, &s.v.UnladenMassT)
		numeric(data, "MaxJumpRange", 0, 1e6, &s.v.MaxJumpRangeLY)
		if raw, exists := data["FuelCapacity"]; exists {
			if cap, ok := raw.(map[string]any); ok {
				numeric(cap, "Main", 0, 1e6, &s.v.FuelCapacityT)
			} else {
				s.v.Evidence = "partial"
			}
		}
	case "FSDJump":
		numeric(data, "FuelLevel", 0, 1e6, &s.v.FuelMainT)
	case "FuelScoop":
		numeric(data, "Total", 0, 1e6, &s.v.FuelMainT)
	case "HullDamage":
		fighter, _ := data["Fighter"].(bool)
		srv, _ := data["SRV"].(bool)
		if s.v.Controlled == "vessel" && s.v.Vessel != nil {
			// While piloting the Nomad the record is never the main ship's;
			// it is the vessel's only when the player piloted the damaged
			// vehicle.
			if pilot, _ := data["PlayerPilot"].(bool); pilot && !srv {
				numeric(data, "Health", 0, 1, &s.v.Vessel.HullHealth)
				s.vessel = cloneVessel(s.v.Vessel)
			}
		} else if !fighter && !srv {
			numeric(data, "Health", 0, 1, &s.v.HullHealth)
		}
	case "RefuelAll", "RefuelPartial":
		s.v.FuelMainT = nil
	case "ShipyardSwap", "ShipyardBuy":
		s.v = View{ShipType: shipType(data["ShipType"]), Evidence: "unknown"}
		s.id = ""
	case "Docked":
		v := true
		s.v.Docked = &v
	case "Undocked":
		v := false
		s.v.Docked = &v
	case "Touchdown":
		v := true
		s.v.Landed = &v
	case "Liftoff":
		v := false
		s.v.Landed = &v
	case "Location":
		if v, ok := data["Docked"].(bool); ok {
			s.v.Docked = &v
		}
	case "Embark":
		s.v.Vessel = nil
		srv, _ := data["SRV"].(bool)
		taxi, _ := data["Taxi"].(bool)
		crew, _ := data["Multicrew"].(bool)
		switch {
		case srv:
			s.v.Controlled = "srv"
		case taxi:
			s.v.Controlled = "taxi"
		case crew:
			s.v.Controlled = "multicrew"
		default:
			s.v.Controlled = "ship"
		}
	case "Disembark":
		s.v.Vessel = nil
		s.v.Controlled = "suit"
	case "LaunchSRV":
		s.v.Controlled = "srv"
	case "DockSRV":
		s.returnFromVessel(shipID(data["ID"]), shipType(data["SRVType"]))
		s.v.Controlled = "ship"
	case "LaunchVessel", "LaunchFighter":
		// LaunchVessel names the vessel in VesselType; LaunchFighter carries
		// the same pair in FighterType (community schema, Rhino update).
		symbol := shipType(data["VesselType"])
		if symbol == "" {
			symbol = shipType(data["FighterType"])
		}
		if catalog.VehicleKind(symbol) != "vessel" {
			return // ordinary fighters keep their earlier handling
		}
		id := shipID(data["ID"])
		s.deployed = id
		if controlled, _ := data["PlayerControlled"].(bool); controlled {
			s.pilotVessel(symbol, id)
		}
	case "VehicleSwitch":
		// Only vessel piloting changes here; fighter switching is unchanged.
		switch to, _ := data["To"].(string); {
		case to == "Mothership" && s.v.Controlled == "vessel":
			s.v.Controlled, s.v.Vessel = "ship", nil
		case to == "Fighter" && s.deployed != "" && s.vessel != nil && s.vessel.ID == s.deployed:
			s.pilotVessel(s.vessel.Type, s.deployed)
		}
	case "DockFighter", "FighterDestroyed":
		s.returnFromVessel(shipID(data["ID"]), "")
	case "SRVDestroyed":
		// Only a destroyed vessel changes control; SRV handling is unchanged.
		s.returnFromVessel(shipID(data["ID"]), shipType(data["SRVType"]))
	case "Shutdown":
		s.v.Evidence = "waiting_game"
		s.verified = false
	}
}

// pilotVessel makes the vessel the controlled entity, keeping facts already
// reported for the same vessel.
func (s *state) pilotVessel(symbol, id string) {
	v := &VesselView{Type: symbol, Name: catalog.VesselDisplayName(symbol), ID: id}
	if s.vessel != nil && s.vessel.Type == symbol && (id == "" || s.vessel.ID == "" || s.vessel.ID == id) {
		v = cloneVessel(s.vessel)
		if id != "" {
			v.ID = id
		}
	}
	s.v.Controlled, s.v.Vessel = "vessel", v
}

// returnFromVessel ends piloting when a dock or destruction names the
// deployed vessel (by ID, or by type for SRV-style records).
func (s *state) returnFromVessel(id, symbol string) bool {
	matches := (id != "" && (id == s.deployed || (s.v.Vessel != nil && id == s.v.Vessel.ID))) || catalog.VehicleKind(symbol) == "vessel"
	if !matches {
		return false
	}
	s.deployed = ""
	s.v.Controlled, s.v.Vessel = "ship", nil
	return true
}
