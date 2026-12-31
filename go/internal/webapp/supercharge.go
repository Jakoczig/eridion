package webapp

import (
	"strings"

	"github.com/Jakoczig/eridion/go/internal/navstate"
	"github.com/Jakoczig/eridion/go/internal/paritystate"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

// mkIISupercharge is the only drive with a stronger neutron supercharge:
// FDevIDs outfitting 129038968, "Mk II Supercharge Optimised Frame Shift
// Drive (SCO)", size 8 class A, Caspian Explorer only. Frontier's Caspian
// Explorer update notes: it "enhances the effect of supercharging"; the
// community wiki gives +500% at a neutron star (6x) against +300% (4x).
const mkIISupercharge = "int_hyperdrive_overcharge_size8_class5_overchargebooster_mkii"

// superchargeAdvice is the neutron supercharge multiplier of the frame shift
// drive fitted in the verified loadout of the current ship: 6 for the Mk II
// SCO drive, 4 for any other frame shift drive, including the ordinary SCO
// drives. Without a verified drive it gives nothing, and the planner keeps
// the standard 4x: an unknown drive never produces a 6x route. drive
// identifies the ship and drive the advice belongs to.
func superchargeAdvice(v paritystate.View) (multiplier int, drive string) {
	if v.ModulesState != "journal_last_known" {
		return 0, ""
	}
	for _, m := range v.Modules {
		if !strings.EqualFold(m.Slot, "FrameShiftDrive") {
			continue
		}
		item := strings.ToLower(m.Item)
		drive = v.Ship.ShipType + "/" + item
		switch {
		case item == mkIISupercharge:
			return 6, drive
		case strings.HasPrefix(item, "int_hyperdrive_"):
			return 4, drive
		}
		return 0, ""
	}
	return 0, ""
}

// chargeFitsDrive tells whether the fitted drive can hold the reported jet
// cone charge: a neutron star gives the drive's superchargeAdvice, a white
// dwarf 1.5x, or 3x with the Mk II SCO drive (physical journals of 13
// December). FSD injections do not depend on the drive.
func chargeFitsDrive(v paritystate.View, boost navstate.JumpBoost) bool {
	neutron, _ := superchargeAdvice(v)
	switch boost.Kind {
	case "neutron":
		return neutron > 0 && boost.Multiplier == float64(neutron)
	case "white_dwarf":
		return (neutron == 4 && boost.Multiplier == 1.5) || (neutron == 6 && boost.Multiplier == 3)
	}
	return true
}

// plannerView is the Spansh planner state with the fitted drive's advice.
type plannerView struct {
	providers.SpanshPlanView
	Supercharge      int    `json:"supercharge,omitempty"`
	SuperchargeDrive string `json:"superchargeDrive,omitempty"`
	// CurrentRange is the ship's current unboosted jump range (13
	// December), read again on every view; nil with CurrentRangeNote when
	// it cannot be calculated. Calculate resolves it once more on the host.
	CurrentRange     *float64 `json:"currentRange"`
	CurrentRangeNote string   `json:"currentRangeNote,omitempty"`
}
