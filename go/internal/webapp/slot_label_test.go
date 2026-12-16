package webapp

import "testing"

func TestSlotLabelIsReadable(t *testing.T) {
	for slot, want := range map[string]string{
		"slot02_size6": "Slot02 Size 6", "Slot02_Size6": "Slot02 Size 6", "Slot13_Size1": "Slot13 Size 1",
		"TinyHardpoint1": "Tiny Hardpoint 1", "LargeHardpoint2": "Large Hardpoint 2", "MainEngines": "Main Engines",
		"PowerPlant": "Power Plant", "FrameShiftDrive": "Frame Shift Drive", "PlanetaryApproachSuite": "Planetary Approach Suite",
		"Armour": "Armour", "CargoHatch": "Cargo Hatch", "": "",
	} {
		if got := SlotLabel(slot); got != want {
			t.Errorf("%q: %q, want %q", slot, got, want)
		}
	}
}
