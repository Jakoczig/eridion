package history

import (
	"errors"

	"github.com/Jakoczig/eridion/go/internal/fieldops"
)

const LandingPadModule = "landing-pad"

type BuiltinModule struct {
	BuiltIn      bool   `json:"builtIn"`
	Upstream     string `json:"upstream"`
	LicenseURL   string `json:"licenseURL"`
	ID           string `json:"id"`
	Title        string `json:"title"`
	Version      string `json:"version"`
	Enabled      bool   `json:"enabled"`
	Credit       string `json:"credit"`
	License      string `json:"license"`
	Dependencies string `json:"dependencies"`
	Network      string `json:"network"`
	Platforms    string `json:"platforms"`
	Schema       int    `json:"schema"`
}

// NativeModules are integral ERIDION features (13 December, maintainer):
// BioScan, BGS Tally, itinerary, economy, fleet, carrier, commander
// operations and LandingPad. They have no persisted activation. A stored
// "disabled" record (its only control was in the removed Maintenance
// tools) silently switched a feature off; nativeModulesMigration removes
// those records and backfills what was skipped. Their metadata, provenance
// and licences remain in BuiltinModules. Views are still prepared lazily,
// when a display or a journal event needs them.
var NativeModules = []string{"itinerary", "bgs", "bioscan", LandingPadModule, "fleet", "carrier", "economy", "commander-operations"}

func (s *Store) BuiltinModules() []BuiltinModule {
	out := []BuiltinModule{{ID: "itinerary", Title: "Imported neutron itinerary", Version: "arrival-v1", Credit: "Original Go; Neutron Dancer inspiration (dwomble)", License: "GPL-3.0; MIT reference", Dependencies: "Location/FSDJump; private route tables"}, {ID: "bgs", Title: "Local BGS Tally", Version: "journal-effects-v1", Credit: "Original Go; BGS-Tally inspiration (tezw21/aussig)", License: "GPL-3.0; MIT reference", Dependencies: "MissionCompleted.FactionEffects; trade/combat/colonisation/Powerplay"}, {ID: "bioscan", Title: "BioScan assistance", Version: fieldops.BioRuleVersion(), Credit: "Jeremy Rimpo / Silarn; ERIDION native Go implementation", License: "GPL-2.0-or-later reference, GPL-3.0 selection", Dependencies: "Scan, star/body scans, StarPos, organic signals; correlated Status snapshots"}}
	out = append(out, BuiltinModule{ID: LandingPadModule, Title: "LandingPad docking help", Version: "v2.6.0 reference", Credit: "Bernd Lohmüller and LandingPad contributors; original DAEDALUS overlay", License: "GPL-2.0 reference; GPL-3.0 DAEDALUS", Dependencies: "Live selected-commander DockingGranted"})
	for _, id := range []string{"fleet", "carrier", "economy", "commander-operations"} {
		out = append(out, BuiltinModule{ID: id, Title: "Native " + id, Version: "journal-operations-v1", Credit: "DAEDALUS contributors; Frontier journal contracts", License: "GPL-3.0-or-later", Dependencies: "Single journal pipeline; private SQLite v6"})
	}
	for i := range out {
		out[i].BuiltIn = true
		switch out[i].ID {
		case LandingPadModule:
			out[i].Upstream = "https://github.com/bgol/LandingPad/tree/3029c0a4c9eda80fc32da7aaa56f308463d2e7d6"
			out[i].LicenseURL = out[i].Upstream + "/LICENSE"
		case "itinerary":
			out[i].Upstream = "https://github.com/dwomble/EDMC-NeutronDancer/tree/3b0bfc762b565397b71dc03fa9db1518c2c2c4d8"
			out[i].LicenseURL = out[i].Upstream + "/LICENSE"
		case "bgs":
			out[i].Upstream = "https://github.com/aussig/BGS-Tally/tree/3a15d9738fee2cddcc2bb0ddc0823cf10615ae66"
			out[i].LicenseURL = out[i].Upstream + "/LICENSE"
		case "bioscan":
			out[i].Upstream = "https://github.com/Silarn/EDMC-BioScan/tree/fc6b85c3de48c8fb79fa9e4f79ad780e48f56629"
			out[i].LicenseURL = out[i].Upstream + "/LICENSE.txt"
		}
		out[i].Enabled = true // always available; no activation record
		out[i].Network = "None; optional tick reference uses existing separate consent"
		if out[i].ID == LandingPadModule {
			out[i].Network = "None"
		}
		out[i].Platforms = "Windows/Linux"
		out[i].Schema = schemaVersion
	}
	return out
}

// SetBuiltinModule is kept for older displays and refuses every change:
// native modules have no host setting.
func (s *Store) SetBuiltinModule(id string, _ bool) error {
	for _, m := range s.BuiltinModules() {
		if m.ID == id {
			return errors.New(m.Title + " has no host setting; native ERIDION features are always available")
		}
	}
	return errors.New("Only compiled-in field modules may be controlled")
}
