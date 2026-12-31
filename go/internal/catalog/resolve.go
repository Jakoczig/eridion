package catalog

import (
	"strconv"
	"strings"
	"time"
)

// Module identity outcomes (Task 16 / F20).
const (
	StatusExactID              = "exact_id"              // numeric ID and symbol agree
	StatusUniqueSymbol         = "unique_symbol"         // only one module uses the symbol
	StatusStandardUnengineered = "standard_unengineered" // shared symbol, no engineering: the standard module
	StatusAmbiguous            = "ambiguous_variant"     // shared symbol, engineered: variant not reported
	StatusUnknown              = "unknown"               // not in the bundled catalogue (or ID/symbol mismatch)
)

// Resolution is the outcome of identifying one observed module.
type Resolution struct {
	Status     string
	ID         string
	Module     Module
	Candidates []string // candidate names when ambiguous
}

// ResolveModule identifies a module from its symbol, an optional numeric ID
// (CAPI, or one carried over after a verified slot match) and whether the
// observation reports engineering. It never guesses: an ID that names another
// module or an unknown identifier is unknown; a shared symbol with
// engineering stays ambiguous. Reference statistics attach only to an exact
// or standard identification; pre-built variants get name/class/rating only,
// because the bundled stock statistics describe standard modules.
func ResolveModule(symbol, id string, engineered bool) Resolution {
	return ResolveModuleAt(symbol, id, engineered, time.Time{})
}

// ResolveModuleAt is ResolveModule for an observation made at a known time.
// A variant released later cannot be the observed module, so a loadout from
// before game update 4.5 keeps its exact identification. A zero time means
// the observation time is unknown.
func ResolveModuleAt(symbol, id string, engineered bool, at time.Time) Resolution {
	once.Do(initData)
	key := moduleKey(symbol)
	ids := candidates[key]
	if !at.IsZero() && at.Before(update45) && sharedWithSupplementOnly(symbol) {
		ids = ids[:1]
	}
	if id != "" {
		e, ok := entries[id]
		if !ok || moduleKey(e.Symbol) != key {
			return Resolution{Status: StatusUnknown}
		}
		r := Resolution{Status: StatusExactID, ID: id, Module: Module{Source: "bundled_edcd_fdevids", Name: e.Name, Rating: e.Rating, Class: copyPtr(e.Class)}}
		if candidates[key][0] == id {
			r.Module = modules[key]
		} else if e.Category == "mercgear" {
			r.Module.Description = "Merc Gear: pre-built, not conventional engineering."
		}
		r.Module = withStock(id, r.Module)
		return r
	}
	switch {
	case len(ids) == 0:
		if m, ok := ModuleBySymbol(symbol); ok { // display-only special cases
			return Resolution{Status: StatusUniqueSymbol, Module: m}
		}
		return Resolution{Status: StatusUnknown}
	case len(ids) == 1:
		return Resolution{Status: StatusUniqueSymbol, ID: ids[0], Module: withStock(ids[0], modules[key])}
	case !engineered:
		// Every reviewed collision is a standard module plus pre-built
		// variants, which are always engineered; an unengineered
		// observation is therefore the standard module.
		return Resolution{Status: StatusStandardUnengineered, ID: ids[0], Module: withStock(ids[0], modules[key])}
	default:
		r := Resolution{Status: StatusAmbiguous, Candidates: candidateNames(symbol)}
		if sharedWithSupplementOnly(symbol) {
			// The symbol itself states what the variants share: the kind of
			// module, its size and its rating. Nothing else is claimed.
			e := entries[ids[0]]
			r.Module = Module{Source: "shared_symbol", Name: e.Name, Rating: e.Rating, Class: copyPtr(e.Class)}
		}
		return r
	}
}

// ModuleByID returns the outfitting entry for an exact numeric ID.
func ModuleByID(id string) (Entry, bool) {
	once.Do(initData)
	e, ok := entries[id]
	e.Class = copyPtr(e.Class)
	return e, ok
}

func referenceCopy(m Module) Module {
	m.Class = copyPtr(m.Class)
	m.MassT = copyPtr(m.MassT)
	m.PowerMW = copyPtr(m.PowerMW)
	m.RefineryBins = copyPtr(m.RefineryBins)
	m.LimpetLimit = copyPtr(m.LimpetLimit)
	return m
}

func candidateNames(symbol string) []string {
	once.Do(initData)
	var names []string
	seen := map[string]bool{}
	for _, id := range candidates[moduleKey(symbol)] {
		if n := entries[id].Name; !seen[n] {
			names = append(names, n)
			seen[n] = true
		}
	}
	return names
}

func numericLess(a, b string) bool {
	x, e1 := strconv.ParseUint(a, 10, 64)
	y, e2 := strconv.ParseUint(b, 10, 64)
	if e1 != nil || e2 != nil {
		return strings.Compare(a, b) < 0
	}
	return x < y
}
