package catalog

import (
	"strings"
	"time"
)

// Game update 4.5 renamed and split what "Anarchy" meant. Three facts stay
// separate here: the government type, the security level and the (unused)
// faction state. Evidence: the official 4.5.0.0 patch notes for the names,
// and 4.5.0.0 journal records relayed by EDDN on 10 December 2026 for the
// tokens (docs/compatibility/elite-4.5.0.0.md):
//
//   - the government token is still $government_Anarchy; and is now called
//     Criminal;
//   - the old security token now appears only for systems without a
//     government, where it is called Un-policed;
//   - criminal systems report their own low, medium and high tokens.
//
// Providers still send the old words, so both forms are accepted. A record
// from before 4.5 keeps the word it was written with.

// Security classes.
const (
	SecurityHigh           = "high"
	SecurityMedium         = "medium"
	SecurityLow            = "low"
	SecurityUnpoliced      = "unpoliced"
	SecurityLowCriminal    = "low_criminal"
	SecurityMediumCriminal = "medium_criminal"
	SecurityHighCriminal   = "high_criminal"
	SecurityAnarchy        = "anarchy" // the pre-4.5 level; inhabited or not is not known
)

var securityLabels = map[string]string{
	SecurityHigh: "High Security", SecurityMedium: "Medium Security", SecurityLow: "Low Security",
	SecurityUnpoliced: "Un-policed", SecurityLowCriminal: "Low Criminal", SecurityMediumCriminal: "Medium Criminal",
	SecurityHighCriminal: "High Criminal", SecurityAnarchy: "Anarchy",
}

var securityTokens = map[string]string{
	"$system_security_high;": SecurityHigh, "$system_security_medium;": SecurityMedium, "$system_security_low;": SecurityLow,
	"$galaxy_map_security_low_criminal;": SecurityLowCriminal, "$galaxy_map_security_medium_criminal;": SecurityMediumCriminal,
	"$galaxy_map_security_high_criminal;": SecurityHighCriminal, "$galaxy_map_info_state_anarchy;": SecurityAnarchy,
	"high": SecurityHigh, "medium": SecurityMedium, "low": SecurityLow, "anarchy": SecurityAnarchy,
}

// SystemSecurity classifies a journal token or provider word. An unknown
// value has no class and keeps the game's own text.
func SystemSecurity(value, localised, government string, at time.Time) (class, label string) {
	class = securityTokens[strings.ToLower(strings.TrimSpace(value))]
	if class == SecurityAnarchy && !before45(at) && governmentKey(government) == "none" {
		class = SecurityUnpoliced
	}
	if class != "" {
		return class, securityLabels[class]
	}
	if localised != "" {
		return "", localised
	}
	return "", value
}

// SystemGovernment labels a government token or provider word. The security
// level is never derived from it.
func SystemGovernment(value, localised string, at time.Time) string {
	if governmentKey(value) == "anarchy" {
		if before45(at) {
			return "Anarchy"
		}
		return "Criminal"
	}
	if localised != "" {
		return localised
	}
	name := strings.TrimSuffix(strings.TrimSpace(value), ";")
	if len(name) > 12 && strings.EqualFold(name[:12], "$government_") {
		name = name[12:]
	}
	return wordBreak.ReplaceAllString(name, "$1 $2")
}

func governmentKey(value string) string {
	return strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(value)), ";"), "$government_")
}

func before45(at time.Time) bool { return !at.IsZero() && at.Before(update45) }
