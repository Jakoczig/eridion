package webapp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/Jakoczig/eridion/go/internal/providers"
)

type legacyPowerplayGroup struct {
	Power   string                      `json:"power"`
	Systems []providers.PowerplaySystem `json:"systems"`
}

type legacyPowerplaySources struct {
	Scenario    string                 `json:"scenario"`
	Label       string                 `json:"label"`
	Description string                 `json:"description"`
	Groups      []legacyPowerplayGroup `json:"groups"`
}

func powerName(name string) string {
	if name == "A. Lavigny-Duval" {
		return "Arissa Lavigny-Duval"
	}
	return name
}

func powerplaySources(scenario, power string, large bool, systems []providers.PowerplaySystem) *legacyPowerplaySources {
	out := &legacyPowerplaySources{Scenario: scenario}
	switch scenario {
	case "acquisition":
		out.Label, out.Description = "Nearest friendly acquisition source", "Pick up your power's acquisition commodity at a nearby "+power+" system and deliver it here."
	case "undermining":
		out.Label, out.Description = "Nearest friendly pickup", "Pick up your power's commodity at a nearby "+power+" system and deliver it here to undermine."
	case "reinforcement":
		out.Label, out.Description = "Nearby undermining targets", "Closest enemy power systems you could undermine from here."
	}
	groups := map[string]int{}
	for _, system := range systems {
		for _, p := range system.Power {
			if p == "" || (p == power) == (scenario == "reinforcement") {
				continue
			}
			i, seen := groups[p]
			if !seen {
				groups[p] = len(out.Groups)
				out.Groups = append(out.Groups, legacyPowerplayGroup{p, []providers.PowerplaySystem{system}})
			} else if list := out.Groups[i].Systems; large && len(list) == 1 && !list[0].HasLargePad && system.HasLargePad {
				out.Groups[i].Systems = append(list, system)
			}
		}
	}
	if len(out.Groups) == 0 {
		return nil
	}
	return out
}

func (s *Server) nearbyPowerplay(ctx context.Context, display, power string) (*legacyPowerplaySources, error) {
	name, address := s.game.SystemIdentity()
	current := s.game.NavigationContext().Current
	if s.providers == nil || power == "" || name == "" || address == "" || current == nil || current.Name != name || current.Address != address || current.Powerplay == "" || len(current.Powers) == 0 {
		return nil, nil
	}
	power = powerName(power)
	query := providers.PowerplaySearch{System: name, Power: power}
	scenario := "undermining"
	if current.Powerplay == "Contested" {
		scenario = "acquisition"
	} else {
		// Outside a contested system, only a single journal power establishes control.
		if len(current.Powers) != 1 || current.Powers[0] == "" {
			return nil, nil
		}
		if powerName(current.Powers[0]) == power {
			scenario, query.Power = "reinforcement", ""
		}
	}
	ship := strings.ToLower(s.game.Ship().ShipType)
	large := slices.Contains([]string{"anaconda", "federation_corvette", "cutter", "type7", "type8", "type9", "type9_military", "orca", "belugaliner", "empire_trader"}, ship)
	data, _ := json.Marshal(query)
	snapshot, err := s.providers.ReadGameplay(ctx, display, s.game.FieldCommander(), "spansh", "powerplay-nearby", string(data))
	if err != nil {
		return nil, err
	}
	if now, id := s.game.SystemIdentity(); now != name || id != address {
		return nil, nil
	}
	return powerplaySources(scenario, power, large, snapshot.PowerplaySystems), nil
}
