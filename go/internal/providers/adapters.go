package providers

import (
	"encoding/json"
	"errors"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

func allowedEndpoint(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Fragment != "" {
		return false
	}
	switch u.Host {
	case "cms.zaonce.net":
		return u.String() == galnetEndpoint
	case "elitebgs.app", canonnHost, ravenHost:
		return communityPath(u)
	case "spansh.co.uk":
		return u.RawQuery == "" && (spanshPath(u.Path) || u.Path == "/api/systems/search")
	case "www.edsm.net":
		return u.Path == "/api-journal-v1" || u.Path == "/api-journal-v1/discard" || u.Path == "/api-logs-v1/get-logs" || u.Path == "/api-v1/sphere-systems" || u.Path == "/api-system-v1/stations" || u.Path == "/api-system-v1/stations/market" || u.Path == "/api-system-v1/stations/shipyard" || u.Path == "/api-system-v1/stations/outfitting"
	case "inara.cz":
		return u.Path == "/inapi/v1/"
	case "edastro.com":
		return u.Path == "/api/journal" || u.Path == "/api/starsystem" || u.Path == "/gec/json/rare"
	case "eddn.edcd.io:4430":
		return u.Path == "/upload/"
	case "auth.frontierstore.net":
		return u.Path == "/token"
	case "companion.orerve.net":
		return u.Path == "/profile" || u.Path == "/market" || u.Path == "/shipyard" || u.Path == "/fleetcarrier" || u.Path == "/communitygoals"
	}
	return false
}

// recipientEvents lists the event types each recipient's adapter encodes
// (14 December). Admission consults it before the category consent and
// encoding, so an event a recipient never takes (Docked for EDDN or Inara)
// is reported as unsupported, not as an invalid payload; encode refuses the
// same types with errUnsupportedEvent. One table, so the two cannot differ.
var recipientEvents = map[string][]string{
	"eddn":    {"FSDJump", "Location", "CarrierJump", "Scan", "SAASignalsFound"},
	"edastro": {"ScanOrganic", "CarrierStats", "CarrierJumpRequest"},
	"edsm":    {"FSDJump", "Location", "CarrierJump", "Docked", "Scan", "SAASignalsFound", "FSSDiscoveryScan", "Loadout", "Materials", "Rank", "Progress"},
	"inara":   {"FSDJump", "Materials", "Rank", "Progress", "Loadout", "Statistics"},
}

// publishes: the recipient's adapter encodes this event type, and it has a
// consent category.
func publishes(id, kind string) bool {
	return category(id, kind) != "" && slices.Contains(recipientEvents[id], kind)
}

var (
	errUnsupportedEvent = errors.New("event type not supported by this recipient")
	errIncompleteEvent  = errors.New("event lacks required fields")
)

func category(id, kind string) string {
	switch kind {
	case "FSDJump", "Location", "Docked", "CarrierJump":
		return "travel"
	case "Scan", "SAASignalsFound", "FSSDiscoveryScan":
		return "exploration"
	case "Loadout":
		return "loadout"
	case "Materials":
		return "materials"
	case "Rank", "Progress":
		return "ranks"
	case "Statistics":
		return "credits"
	case "ScanOrganic":
		return "biology"
	case "CarrierStats":
		return "carrier"
	case "CarrierJumpRequest":
		return "carrier_destination"
	}
	return ""
}
func validPosition(v any) bool {
	a, ok := v.([]any)
	if !ok || len(a) != 3 {
		return false
	}
	for _, x := range a {
		n, ok := x.(json.Number)
		if !ok {
			return false
		}
		f, err := n.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || math.Abs(f) > 1e6 {
			return false
		}
	}
	return true
}
func validID(v any) bool {
	n, ok := v.(json.Number)
	if !ok {
		return false
	}
	_, e := strconv.ParseUint(string(n), 10, 64)
	return e == nil
}
func pick(v map[string]any, fields string) map[string]any {
	o := map[string]any{}
	for _, k := range strings.Fields(fields) {
		if x, ok := v[k]; ok {
			o[k] = x
		}
	}
	return o
}
func cleanedJournal(v map[string]any) map[string]any {
	// Build from a public-field allowlist, never remove just a few private keys.
	o := pick(v, "timestamp event StarSystem SystemName SystemAddress StarPos BodyID BodyName BodyType StarType StellarMass Radius SurfaceTemperature AbsoluteMagnitude Age_MY Luminosity Subclass PlanetClass EarthMasses Gravity SurfaceGravity Atmosphere AtmosphereType SurfacePressure Volcanism Landable TerraformState OrbitalPeriod RotationPeriod SemiMajorAxis Eccentricity OrbitalInclination Periapsis AxialTilt TidalLock DistanceFromArrivalLS ScanType WasDiscovered WasMapped BodyCount NonBodyCount Progress StationName StationType StationGovernment StationAllegiance StationEconomy StationEconomy_Localised "+
		// 13 December (production qualification): the public system facts
		// EDDN's journal schema carries for FSDJump, Location and
		// CarrierJump (journal-README: only the listed personal fields and
		// _Localised keys are removed).
		"SystemAllegiance SystemEconomy SystemSecondEconomy SystemGovernment SystemSecurity Population Body Docked MarketID Powers PowerplayState ControllingPower PowerplayConflictProgress PowerplayStateControlProgress PowerplayStateReinforcement PowerplayStateUndermining ThargoidWar")
	if a, ok := v["Factions"].([]any); ok && len(a) <= 64 {
		// Personal fields are removed from every faction (journal-README).
		out := []any{}
		for _, x := range a {
			if f, ok := x.(map[string]any); ok {
				out = append(out, pick(f, "Name FactionState Government Influence Allegiance Happiness PendingStates RecoveringStates ActiveStates"))
			}
		}
		o["Factions"] = out
	}
	if sf, ok := v["SystemFaction"].(map[string]any); ok {
		o["SystemFaction"] = pick(sf, "Name FactionState")
	}
	if c, ok := v["Conflicts"].([]any); ok && len(c) <= 32 {
		o["Conflicts"] = c
	}
	for _, k := range []string{"StationEconomy_Localised"} {
		delete(o, k)
	}
	for _, k := range []string{"Rings", "Materials", "Signals", "Genuses"} {
		if a, ok := v[k].([]any); ok && len(a) <= 256 {
			out := []any{}
			for _, x := range a {
				if obj, ok := x.(map[string]any); ok {
					out = append(out, pick(obj, "Name NameID Count Percent RingClass MassMT InnerRad OuterRad Genus"))
				}
			}
			o[k] = out
		}
	}
	if a, ok := v["Parents"].([]any); ok && len(a) <= 16 {
		parents := []any{}
		for _, x := range a {
			if obj, ok := x.(map[string]any); ok {
				parents = append(parents, pick(obj, "Star Planet Null"))
			}
		}
		o["Parents"] = parents
	}
	return o
}
func (m *Manager) encode(id string, e journal.Event, v map[string]any, cred Credential) ([]byte, string, string, error) {
	if !publishes(id, e.Type) {
		return nil, "", "", errUnsupportedEvent
	}
	fail := func() ([]byte, string, string, error) {
		return nil, "", "", errIncompleteEvent
	}
	endpoint := m.cap(id).Endpoint
	ct := "application/json"
	var payload any
	switch id {
	case "eddn":
		if e.Type != "FSDJump" && e.Type != "Location" && e.Type != "CarrierJump" && e.Type != "Scan" && e.Type != "SAASignalsFound" {
			return fail()
		}
		msg := cleanedJournal(v)
		if text(msg["StarSystem"]) == "" {
			msg["StarSystem"] = m.system
		}
		if msg["StarPos"] == nil {
			msg["StarPos"] = m.position
		}
		if msg["SystemAddress"] == nil {
			msg["SystemAddress"] = m.address
		}
		if text(msg["StarSystem"]) == "" || !validPosition(msg["StarPos"]) || !validID(msg["SystemAddress"]) || (m.address != nil && msg["SystemAddress"] != m.address) {
			return fail()
		}
		m.addGameFlags(msg)
		payload = map[string]any{"$schemaRef": "https://eddn.edcd.io/schemas/journal/1", "header": map[string]any{"uploaderID": m.uploader, "softwareName": software, "softwareVersion": version, "gameversion": m.gameVersion, "gamebuild": m.gameBuild}, "message": msg}
	case "edastro":
		fields := ""
		switch e.Type {
		case "ScanOrganic":
			fields = "timestamp event ScanType Genus Species Variant Body SystemAddress Genus_Localised Species_Localised Variant_Localised"
		case "CarrierStats":
			fields = "timestamp event Callsign Name CarrierID AllowNotorious PendingDecommission DockingAccess FuelLevel"
		case "CarrierJumpRequest":
			fields = "timestamp event SystemName SystemAddress CarrierID Body BodyID DepartureTime"
		default:
			return fail()
		}
		msg := pick(v, fields)
		if e.Type == "ScanOrganic" && (!validID(msg["SystemAddress"]) || text(msg["Species"]) == "") {
			return fail()
		}
		if e.Type != "ScanOrganic" && !validID(msg["CarrierID"]) {
			return fail()
		}
		payload = []any{map[string]any{"appName": software, "odyssey": m.odyssey, "system": m.system}, msg}
	case "edsm":
		// 13 December (production qualification): EDSM's Journal API takes
		// "one unmodified journal line" and, for events sent one by one, the
		// transient game state (_systemAddress, _systemName,
		// _systemCoordinates, _marketId, _stationName, _shipId). It is the
		// commander's own logbook, under their personal key.
		switch e.Type {
		case "FSDJump", "Location", "CarrierJump", "Docked", "Scan", "SAASignalsFound", "FSSDiscoveryScan", "Loadout", "Materials", "Rank", "Progress":
		default:
			return fail()
		}
		msg := map[string]any{}
		for k, value := range v {
			msg[k] = value
		}
		if m.address != nil {
			msg["_systemAddress"] = m.address
		}
		if m.system != "" {
			msg["_systemName"] = m.system
		}
		if m.position != nil {
			msg["_systemCoordinates"] = m.position
		}
		if m.station.Market != "" && m.station.Name != "" {
			msg["_marketId"] = json.Number(m.station.Market)
			msg["_stationName"] = m.station.Name
		}
		if m.shipID != nil {
			msg["_shipId"] = m.shipID
		}
		raw, _ := json.Marshal([]any{msg})
		form := url.Values{"commanderName": {cred.Commander}, "apiKey": {cred.APIKey}, "fromSoftware": {software}, "fromSoftwareVersion": {version}, "fromGameVersion": {m.gameVersion}, "fromGameBuild": {m.gameBuild}, "message": {string(raw)}}
		encoded := []byte(form.Encode())
		if len(encoded) > 256<<10 {
			return fail()
		}
		return encoded, endpoint, "application/x-www-form-urlencoded", nil
	case "inara":
		eventName := ""
		var data any
		switch e.Type {
		case "FSDJump":
			eventName = "addCommanderTravelFSDJump"
			if text(v["StarSystem"]) == "" || !validPosition(v["StarPos"]) {
				return fail()
			}
			d := map[string]any{"starsystemName": v["StarSystem"], "starsystemCoords": v["StarPos"]}
			if n, ok := v["JumpDist"].(json.Number); ok {
				d["jumpDistance"] = n
			}
			data = d
		case "Materials":
			eventName = "setCommanderInventoryMaterials"
			a := []any{}
			seen := map[string]bool{}
			// This replaces the remote inventory. Missing categories, invalid
			// items and duplicate material identities make the snapshot unsafe.
			for _, k := range []string{"Raw", "Manufactured", "Encoded"} {
				items, ok := v[k].([]any)
				if !ok || len(items) > 512 {
					return fail()
				}
				for _, x := range items {
					o, _ := x.(map[string]any)
					name := text(o["Name"])
					key := strings.ToLower(name)
					if name == "" || strings.TrimSpace(name) != name || seen[key] || !validID(o["Count"]) {
						return fail()
					}
					seen[key] = true
					a = append(a, map[string]any{"itemName": name, "itemCount": o["Count"]})
				}
			}
			data = a
		case "Rank", "Progress":
			eventName = "setCommanderRankPilot"
			a := []any{}
			for key, name := range map[string]string{"Combat": "combat", "Trade": "trade", "Explore": "explore", "Empire": "empire", "Federation": "federation", "CQC": "cqc", "Soldier": "soldier", "Exobiologist": "exobiologist"} {
				if n, ok := v[key].(json.Number); ok {
					f, err := n.Float64()
					if err != nil || f < 0 {
						return fail()
					}
					d := map[string]any{"rankName": name}
					if e.Type == "Progress" {
						if f > 100 {
							return fail()
						}
						d["rankProgress"] = f / 100
					} else {
						if f > float64(inaraRankBound(name)) || f != math.Trunc(f) {
							return fail()
						}
						d["rankValue"] = n
					}
					a = append(a, d)
				}
			}
			if len(a) == 0 {
				return fail()
			}
			data = a
		case "Loadout":
			eventName = "setCommanderShipLoadout"
			if !validID(v["ShipID"]) || text(v["Ship"]) == "" {
				return fail()
			}
			items, ok := v["Modules"].([]any)
			if !ok || len(items) > 128 {
				return fail()
			}
			modules := []any{}
			for _, x := range items {
				o, ok := x.(map[string]any)
				if !ok || text(o["Slot"]) == "" || text(o["Item"]) == "" {
					return fail()
				}
				d := map[string]any{"slotName": o["Slot"], "itemName": o["Item"]}
				if v, ok := o["On"].(bool); ok {
					d["isOn"] = v
				}
				if n, ok := o["Priority"].(json.Number); ok {
					d["itemPriority"] = n
				}
				for source, target := range map[string]string{"Health": "itemHealth", "Value": "itemValue", "AmmoInClip": "itemAmmoClip", "AmmoInHopper": "itemAmmoHopper"} {
					if v, ok := o[source].(json.Number); ok {
						d[target] = v
					}
				}
				if eng, ok := o["Engineering"].(map[string]any); ok {
					mapped := map[string]any{}
					for source, target := range map[string]string{"BlueprintName": "blueprintName", "Level": "blueprintLevel", "Quality": "blueprintQuality", "ExperimentalEffect": "experimentalEffect"} {
						if value, ok := eng[source]; ok {
							mapped[target] = value
						}
					}
					mods, ok := eng["Modifiers"].([]any)
					if !ok || len(mods) > 64 {
						return fail()
					}
					out := []any{}
					for _, x := range mods {
						mod, ok := x.(map[string]any)
						if !ok || text(mod["Label"]) == "" {
							return fail()
						}
						r := map[string]any{"name": mod["Label"]}
						for source, target := range map[string]string{"Value": "value", "OriginalValue": "originalValue", "LessIsGood": "lessIsGood"} {
							if value, ok := mod[source]; ok {
								r[target] = value
							}
						}
						out = append(out, r)
					}
					mapped["modifiers"] = out
					d["engineering"] = mapped
				}
				modules = append(modules, d)
			}
			data = map[string]any{"shipType": v["Ship"], "shipGameID": v["ShipID"], "shipLoadout": modules}
		case "Statistics":
			eventName = "setCommanderCredits"
			bank, ok := v["Bank_Account"].(map[string]any)
			// Task 8 / F10: Current_Wealth is total assets, not cash. Send
			// one coherent snapshot: cash and loan witnessed by this
			// session's LoadGame plus assets; suppress it otherwise.
			if !ok || !validID(bank["Current_Wealth"]) || m.sessionCash == "" || m.sessionLoan == "" {
				return fail()
			}
			data = map[string]any{"commanderCredits": m.sessionCash, "commanderAssets": bank["Current_Wealth"], "commanderLoan": m.sessionLoan}
		default:
			return fail()
		}
		payload = map[string]any{"header": m.inaraHeader(cred, m.name), "events": []any{map[string]any{"eventName": eventName, "eventTimestamp": v["timestamp"], "eventData": data}}}
	default:
		return fail()
	}
	if id == "eddn" {
		if err := validateEDDN(payload); err != nil {
			return fail()
		}
	}
	raw, err := json.Marshal(payload)
	if err != nil || len(raw) > 256<<10 {
		return fail()
	}
	return raw, endpoint, ct, nil
}
func publicModules(v map[string]any) []any {
	out := []any{}
	if a, ok := v["Modules"].([]any); ok && len(a) <= 128 {
		for _, x := range a {
			if o, ok := x.(map[string]any); ok {
				mod := pick(o, "Slot Item On Priority Health Value AmmoInClip AmmoInHopper")
				if eng, ok := o["Engineering"].(map[string]any); ok {
					r := pick(eng, "BlueprintName Level Quality ExperimentalEffect")
					if a, ok := eng["Modifiers"].([]any); ok && len(a) <= 64 {
						mods := []any{}
						for _, x := range a {
							if v, ok := x.(map[string]any); ok {
								mods = append(mods, pick(v, "Label Value OriginalValue LessIsGood"))
							}
						}
						r["Modifiers"] = mods
					}
					mod["Engineering"] = r
				}
				out = append(out, mod)
			}
		}
	}
	return out
}
func materialJournal(v map[string]any) map[string]any {
	out := pick(v, "timestamp event")
	for _, key := range []string{"Raw", "Manufactured", "Encoded"} {
		if a, ok := v[key].([]any); ok && len(a) <= 512 {
			b := []any{}
			for _, x := range a {
				if o, ok := x.(map[string]any); ok {
					b = append(b, pick(o, "Name Count"))
				}
			}
			out[key] = b
		}
	}
	return out
}

// addGameFlags adds EDDN's horizons and odyssey flags from LoadGame, only
// those the game reported ("if you cannot determine a value do not include
// that key at all", EDDN Developers.md).
func (m *Manager) addGameFlags(msg map[string]any) {
	for k, b := range m.gameFlags {
		msg[k] = b
	}
}
