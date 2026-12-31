package fieldops

import (
	"slices"
	"sort"
	"strings"
)

// Biological credit model (G4H), shared by Route, System and Biologicals so
// all three pages agree.
//
// Only witnessed species are valued; predictions are never summed. Each
// witnessed organism has a base value. Its potential first-logged bonus (four
// times base, five times base in total) is shown only when evidence suggests
// that nobody recorded it before:
//
//  1. The game's own Scan flag (WasDiscovered) for its body: a body nobody
//     had discovered before the commander's own scan. It predates any upload
//     by the commander, so it wins over later provider records.
//  2. Otherwise the first conclusive community provider answer for its
//     system: no system record, or a system record without this body.
//
// A recorded body, a timeout, a disabled service, a policy restriction, an
// incomplete reply or an empty cache is not evidence of anything: the bonus
// stays unknown. Community absence is never proof of first discovery.
// Confirmed payouts come only from journal sale receipts.

// Eligibility of an organism for the potential first-logged bonus.
const (
	FirstLoggedPossible = "possible"
	FirstLoggedUnknown  = "unknown"
	FirstLoggedUnlikely = "unlikely"
)

// WitnessedOrganism is one species the commander observed on one body.
type WitnessedOrganism struct {
	SpeciesID string
	BodyID    string
	Analysed  bool
	// PreviouslyDiscovered is the game's WasDiscovered for the body.
	PreviouslyDiscovered *bool
	// PreviouslyFootfalled is the game's WasFootfalled for the body. Organic
	// samples are taken on foot, so a body nobody had set foot on has no
	// logged species, even when someone else discovered it (G4I: biological
	// and astronomical first discovery are separate).
	PreviouslyFootfalled *bool
}

// ProviderEvidence is the first conclusive community answer for a system.
type ProviderEvidence struct {
	// Status is "recorded", "not_recorded" or "" when nothing conclusive is
	// known.
	Status string
	// Checked maps provider to "record" or "no_record".
	Checked map[string]string
	// Bodies are provider body IDs present in the first record.
	Bodies []string
}

// ConfirmedSales are owner-confirmed sale receipt lines for one system.
type ConfirmedSales struct {
	Value, Bonus float64
	// Species lists sold species symbols.
	Species []string
}

// BioValuation is the compact credit summary for one system or body.
type BioValuation struct {
	// Base is the base value of witnessed organisms with a known value.
	Base float64 `json:"base"`
	// AnalysedUnsold is the base value of analysed organisms not yet sold.
	AnalysedUnsold float64 `json:"analysedUnsold"`
	// FirstLoggedBonus is 4× the base of eligible, unsold organisms;
	// PotentialTotal is base plus that bonus (5× for those organisms).
	FirstLoggedBonus float64 `json:"firstLoggedBonus,omitempty"`
	PotentialTotal   float64 `json:"potentialTotal,omitempty"`
	ConfirmedSale    float64 `json:"confirmedSale,omitempty"`
	ConfirmedBonus   float64 `json:"confirmedBonus,omitempty"`
	// FirstLogged summarises eligibility across the organisms.
	FirstLogged string `json:"firstLogged"`
	// Basis explains the eligibility in one line.
	Basis string `json:"basis,omitempty"`
}

// OrganismEligibility decides one organism's first-logged eligibility.
func OrganismEligibility(o WitnessedOrganism, e ProviderEvidence) (string, string) {
	if o.PreviouslyFootfalled != nil && !*o.PreviouslyFootfalled && (o.PreviouslyDiscovered == nil || *o.PreviouslyDiscovered) {
		return FirstLoggedPossible, "Nobody had set foot on this body before you (game journal)"
	}
	if o.PreviouslyDiscovered != nil {
		if !*o.PreviouslyDiscovered {
			return FirstLoggedPossible, "Body undiscovered before your scan (game journal)"
		}
		return FirstLoggedUnlikely, "Body discovered before your scan (game journal)"
	}
	switch e.Status {
	case "not_recorded":
		return FirstLoggedPossible, "No system record in " + providerList(e.Checked, "no_record") + uncheckedNote(e.Checked)
	case "recorded":
		if o.BodyID != "" && len(e.Bodies) > 0 && !slices.Contains(e.Bodies, o.BodyID) {
			return FirstLoggedPossible, "System recorded by " + providerList(e.Checked, "record") + "; this body has no record"
		}
		return FirstLoggedUnknown, "System recorded by " + providerList(e.Checked, "record") + "; species records unknown"
	}
	return FirstLoggedUnknown, "No conclusive community answer for this system"
}

// Valuate combines witnessed organisms, discovery evidence and confirmed
// sales into one summary.
func Valuate(organisms []WitnessedOrganism, evidence ProviderEvidence, sales ConfirmedSales) BioValuation {
	v := BioValuation{FirstLogged: FirstLoggedUnknown, ConfirmedSale: sales.Value, ConfirmedBonus: sales.Bonus}
	sold := map[string]int{}
	for _, s := range sales.Species {
		sold[s]++
	}
	seen := map[string]bool{}
	possible, unknown := 0, 0
	basis := ""
	for _, o := range organisms {
		k := o.BodyID + "/" + o.SpeciesID
		if o.SpeciesID == "" || seen[k] {
			continue
		}
		seen[k] = true
		value := BioBaseValue(o.SpeciesID)
		if value == nil {
			continue
		}
		v.Base += *value
		isSold := sold[o.SpeciesID] > 0
		if isSold {
			sold[o.SpeciesID]--
		}
		if o.Analysed && !isSold {
			v.AnalysedUnsold += *value
		}
		state, why := OrganismEligibility(o, evidence)
		switch state {
		case FirstLoggedPossible:
			possible++
			if !isSold {
				v.FirstLoggedBonus += 4 * *value
			}
			if basis == "" {
				basis = why
			}
		case FirstLoggedUnknown:
			unknown++
			if basis == "" || possible == 0 {
				basis = why
			}
		default:
			if basis == "" {
				basis = why
			}
		}
	}
	switch {
	case possible > 0:
		v.FirstLogged = FirstLoggedPossible
		if unknown > 0 {
			basis += "; other organisms unknown"
		}
	case unknown > 0 || len(seen) == 0:
		v.FirstLogged = FirstLoggedUnknown
	default:
		v.FirstLogged = FirstLoggedUnlikely
	}
	if v.FirstLoggedBonus > 0 {
		// Five times the base of eligible organisms, once for the others.
		v.PotentialTotal = v.Base + v.FirstLoggedBonus
	}
	v.Basis = basis
	return v
}

func providerList(checked map[string]string, state string) string {
	names := []string{}
	for provider, s := range checked {
		if s == state {
			names = append(names, providerName(provider))
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return "the checked providers"
	}
	return strings.Join(names, " and ")
}

func uncheckedNote(checked map[string]string) string {
	missing := []string{}
	for _, p := range []string{"edsm", "spansh"} {
		if _, ok := checked[p]; !ok {
			missing = append(missing, providerName(p))
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return " (" + strings.Join(missing, " and ") + " not checked)"
}

func providerName(id string) string {
	switch id {
	case "edsm":
		return "EDSM"
	case "spansh":
		return "Spansh"
	}
	return id
}
