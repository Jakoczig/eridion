package navstate

import (
	"encoding/json"
	"strings"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

// JumpBoost is journal evidence for the current ship's next hyperspace jump.
type JumpBoost struct {
	Kind       string  `json:"kind"`
	Multiplier float64 `json:"multiplier"`
}

func (s *sessionState) observeBoost(e journal.Event) {
	if !s.verified || s.currentAddress == "" || e.Timestamp.IsZero() || e.Timestamp.Before(s.arrival) {
		return
	}
	var record struct {
		Name       string
		BoostValue float64
	}
	if json.Unmarshal(e.Raw, &record) != nil {
		s.boost = JumpBoost{Kind: "unknown"}
		return
	}
	boost := JumpBoost{Kind: "unknown"}
	if e.Type == "JetConeBoost" {
		// 13 December (physical journal): the Mk II SCO drive reports 6 at
		// neutron stars and 3 at white dwarfs; other drives 4 and 1.5.
		switch record.BoostValue {
		case 4, 6:
			boost = JumpBoost{"neutron", record.BoostValue}
		case 1.5, 3:
			boost = JumpBoost{"white_dwarf", record.BoostValue}
		}
	} else {
		name := strings.ToLower(record.Name)
		tier := ""
		for _, prefix := range []string{"fsd injection ", "fsd boost ", "fsd jump boost ", "fsd "} {
			if strings.HasPrefix(name, prefix) {
				tier = strings.TrimPrefix(name, prefix)
				break
			}
		}
		switch tier {
		case "":
			return
		case "basic":
			boost = JumpBoost{"basic", 1.25}
		case "standard":
			boost = JumpBoost{"standard", 1.5}
		case "premium":
			boost = JumpBoost{"premium", 2}
		}
	}
	if s.boost.Kind != "" && s.boost != boost {
		// Overlapping charge evidence is insufficient to assert fuel use.
		boost = JumpBoost{Kind: "unknown"}
	}
	s.boost = boost
}
