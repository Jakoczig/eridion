package webapp

import (
	"sort"

	"github.com/Jakoczig/eridion/go/internal/fieldops"
)

// legacyBioPotential is a body's estimated biological value for the System
// page (G4I consolidated item 2): what the original Value sort and row miss
// before sampling. It is built from the species rows the page already shows
// (the existing prediction and first-logged models), keeps observed,
// identified, predicted and conditional parts apart, and never adds two
// species of one genus: each biological signal is one genus.
type legacyBioPotential struct {
	// Signals is the body's biological signal count, when known.
	Signals *int `json:"signals,omitempty"`
	// Observed is the base value of species sampled on the body (the
	// original bioValue); Identified adds species a Codex entry identified.
	Observed   float64 `json:"observed"`
	Identified float64 `json:"identified"`
	// Low and High bound the predicted base value of the remaining signals:
	// Low counts only genera the commander's Detailed Surface Scan confirmed
	// (their cheapest plausible species); High takes the most valuable
	// plausible species of each of the most valuable genera, one per signal.
	Low  float64 `json:"low"`
	High float64 `json:"high"`
	// FirstLogged is the conditional first-logged extra (4× base) for the
	// species counted in Observed, Identified and High, where the existing
	// eligibility model says it is possible. Never confirmed credit.
	FirstLogged float64 `json:"firstLogged"`
	// Unknown counts signals the model cannot predict (missing inputs or no
	// plausible species): shown as unknown, never as zero.
	Unknown int `json:"unknown"`
	// Conditional marks an estimate for a body whose signal count is not
	// known: the single most valuable plausible species, if there is any
	// biology at all. No count is invented.
	Conditional bool `json:"conditional,omitempty"`
	// SortValue orders the Value column: Observed + Identified + High +
	// FirstLogged (an optimistic estimate, labelled as such).
	SortValue float64 `json:"sortValue"`
}

type genusOption struct {
	key                  string
	low, high, highBonus float64
	confirmed            bool
}

func rowFloat(row map[string]any, key string) float64 {
	switch v := row[key].(type) {
	case float64:
		return v
	case *float64:
		if v != nil {
			return *v
		}
	}
	return 0
}

// addLegacyBioPotential sets bioPotential on each System body row that has
// biological signals or species rows. It runs after first-logged marking.
func addLegacyBioPotential(view map[string]any) {
	rows, _ := view["bodies"].([]map[string]any)
	for _, row := range rows {
		if p := bodyBioPotential(row); p != nil {
			row["bioPotential"] = p
		}
	}
}

func bodyBioPotential(row map[string]any) *legacyBioPotential {
	signals, _ := row["bioSignals"].(*int)
	detail, _ := row["speciesDetail"].([]map[string]any)
	if (signals == nil || *signals <= 0) && len(detail) == 0 {
		return nil
	}
	p := &legacyBioPotential{Signals: signals}
	occupied := map[string]bool{}
	counted := map[string]bool{}
	genusKey := func(d map[string]any) string {
		if id, _ := d["genusId"].(string); id != "" {
			return id
		}
		name, _ := d["genus"].(string)
		return "name:" + name
	}
	// Observed and identified species occupy their genus.
	for _, d := range detail {
		id, _ := d["speciesId"].(string)
		confirmed, _ := d["isConfirmed"].(bool)
		identified, _ := d["codexIdentified"].(bool)
		if id == "" || counted[id] || !(confirmed || identified) {
			continue
		}
		counted[id] = true
		occupied[genusKey(d)] = true
		if confirmed {
			p.Observed += rowFloat(d, "reward")
		} else {
			p.Identified += rowFloat(d, "reward")
		}
		p.FirstLogged += rowFloat(d, "firstLoggedBonus")
	}
	// Plausible species of other genera: one option per genus.
	options := map[string]*genusOption{}
	for _, d := range detail {
		id, _ := d["speciesId"].(string)
		state, _ := d["evidenceState"].(string)
		key := genusKey(d)
		if id == "" || counted[id] || occupied[key] || state != fieldops.Possible {
			continue
		}
		value := rowFloat(d, "reward")
		if value <= 0 {
			continue
		}
		genusConfirmed, _ := d["genusConfirmed"].(bool)
		o := options[key]
		if o == nil {
			o = &genusOption{key: key, low: value, high: value, highBonus: rowFloat(d, "firstLoggedBonus")}
			options[key] = o
		}
		o.confirmed = o.confirmed || genusConfirmed
		if value < o.low {
			o.low = value
		}
		if value > o.high {
			o.high, o.highBonus = value, rowFloat(d, "firstLoggedBonus")
		}
	}
	list := make([]*genusOption, 0, len(options))
	for _, o := range options {
		list = append(list, o)
	}
	// Confirmed genera first (they are present), then by value.
	sort.Slice(list, func(i, j int) bool {
		if list[i].confirmed != list[j].confirmed {
			return list[i].confirmed
		}
		if list[i].high != list[j].high {
			return list[i].high > list[j].high
		}
		return list[i].key < list[j].key
	})
	slots := 0
	switch {
	case signals == nil && len(occupied) == 0 && len(list) > 0 && !list[0].confirmed:
		slots, p.Conditional = 1, true
	case signals != nil && *signals == 0:
		// Known to have no biology: what was witnessed stays as evidence,
		// nothing is predicted.
		list = nil
	case signals != nil:
		slots = *signals - len(occupied)
	}
	// A genus the Detailed Surface Scan confirmed but with no plausible
	// species on record takes its signal as unknown.
	missing := map[string]bool{}
	for _, d := range detail {
		if confirmed, _ := d["genusConfirmed"].(bool); confirmed && !occupied[genusKey(d)] && options[genusKey(d)] == nil {
			missing[genusKey(d)] = true
		}
	}
	p.Unknown = len(missing)
	slots -= len(missing)
	for _, o := range list {
		if o.confirmed && slots <= 0 {
			// A confirmed genus beyond the signal count still exists.
			slots = 1
		}
		if slots <= 0 {
			break
		}
		slots--
		p.High += o.high
		p.FirstLogged += o.highBonus
		if o.confirmed {
			p.Low += o.low
		}
	}
	if slots > 0 {
		p.Unknown += slots
	}
	p.SortValue = p.Observed + p.Identified + p.High + p.FirstLogged
	if signals != nil && *signals == 0 && p.SortValue == 0 {
		return nil
	}
	return p
}
