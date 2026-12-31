package webapp

import (
	"math"
	"strings"

	"github.com/Jakoczig/eridion/go/internal/fsdrange"
	"github.com/Jakoczig/eridion/go/internal/paritystate"
)

// rangeEvidence collects the verified evidence for the current jump range
// (13 December): live Status of the main ship (main tank fuel, cargo), the
// game-reported unladen mass, and the journal loadout's frame shift drive
// with its effective engineering and an enabled, working Guardian booster.
// Absent values are unknown, never zero: a shutdown snapshot (Flags 0) or a
// missing field gives no range.
func rangeEvidence(v paritystate.View) (in fsdrange.Input, scoop bool, note string) {
	status, ship := v.Status, v.Ship
	switch {
	case status.State != "known" || status.Flags == nil:
		return in, false, "Waiting for the game's ship status"
	case !status.Flags.InMainShip:
		return in, false, "Only while you fly your ship"
	case status.FuelMainT == nil || status.CargoT == nil:
		return in, false, "The game's Status has no fuel or cargo"
	case ship.UnladenMassT == nil:
		return in, false, "The ship's unladen mass is unknown"
	case v.ModulesState != "journal_last_known":
		return in, false, "The ship's loadout is unknown"
	}
	var drive *paritystate.Module
	for i := range v.Modules {
		m := &v.Modules[i]
		item := strings.ToLower(m.Item)
		if strings.Contains(item, "guardianfsdbooster") {
			if m.On == nil || in.Booster != "" {
				return in, false, "The Guardian FSD booster's state is unknown"
			}
			if *m.On && (m.Health == nil || *m.Health > 0) {
				in.Booster, in.BoosterID = item, m.ModuleID
			}
		}
		if strings.Contains(item, "fuelscoop") && m.On != nil && *m.On {
			scoop = true
		}
		if m.Slot == "FrameShiftDrive" && m.On != nil && *m.On {
			if drive != nil {
				return in, false, "The frame shift drive is ambiguous"
			}
			drive = m
		}
	}
	if drive == nil || drive.Identity == "ambiguous_variant" || drive.Identity == "unknown" || !strings.HasPrefix(strings.ToLower(drive.Item), "int_hyperdrive_") {
		return in, false, "The frame shift drive is unknown"
	}
	in.Drive, in.DriveID = strings.ToLower(drive.Item), drive.ModuleID
	if eng := drive.Engineering; eng != nil {
		if eng.Truncated {
			return in, false, "The frame shift drive's engineering is incomplete"
		}
		for _, mod := range eng.Modifiers {
			if mod.Value == nil {
				continue
			}
			switch mod.Label {
			case "FSDOptimalMass":
				in.OptimalMass = *mod.Value
			case "MaxFuelPerJump", "FSDMaxFuelPerJump":
				in.MaxFuelPerJump = *mod.Value
			}
		}
	}
	in.UnladenMass, in.CargoMass, in.MainFuel = *ship.UnladenMassT, *status.CargoT, *status.FuelMainT
	return in, scoop, ""
}

// currentJumpRange is the ship's current unboosted single-jump range in
// LY, or nil with the reason.
func currentJumpRange(v paritystate.View) (*float64, string) {
	in, _, note := rangeEvidence(v)
	if note != "" {
		return nil, note
	}
	r, err := fsdrange.Current(in)
	if err != nil {
		return nil, strings.ToUpper(err.Error()[:1]) + err.Error()[1:]
	}
	if !(r.RangeLY > 0) {
		return nil, "The main tank holds no fuel for a jump"
	}
	value := r.RangeLY
	return &value, ""
}

// plannerRange is the range sent to Spansh: two decimals, rounded down so
// a planned jump is never longer than the calculation (nil when unknown).
func plannerRange(v *float64) *float64 {
	if v == nil || !(*v > 0) {
		return nil
	}
	r := math.Floor(*v*100) / 100
	return &r
}
