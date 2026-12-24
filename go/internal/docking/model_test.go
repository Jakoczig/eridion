package docking

import (
	"fmt"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

func grant(t time.Time, station, stationType, market string, pad int) journal.Event {
	return journal.Event{Type: "DockingGranted", Timestamp: t, MarketID: market, Raw: []byte(fmt.Sprintf(`{"StationName":%q,"StationType":%q,"LandingPad":%d}`, station, stationType, pad))}
}

func TestLandingPadUsesOnlySupportedLayouts(t *testing.T) {
	now := time.Now()
	for _, tt := range []struct {
		name, station, typ, market string
		input, pad                 int
		layout                     string
	}{
		{"coriolis", "Fixture Starport", "Coriolis", "", 45, 45, "starport"},
		{"orbis", "Fixture Ring", "Orbis", "", 32, 32, "starport"},
		{"asteroid", "Fixture Base", "AsteroidBase", "", 1, 1, "starport"},
		{"starport out of range", "Fixture Starport", "Ocellus", "", 46, 46, "unknown"},
		{"fleet carrier", "XYZ-XYZ", "FleetCarrier", "", 16, 16, "fleet-carrier"},
		{"fleet carrier out of range", "XYZ-XYZ", "FleetCarrier", "", 17, 17, "unknown"},
		{"squadron callsign", "A23Z", "FleetCarrier", "", 25, 25, "squadron-carrier"},
		{"explicit squadron", "Fixture Squadron", "SquadronCarrier", "", 32, 32, "squadron-carrier"},
		{"squadron out of range", "A23Z", "FleetCarrier", "", 33, 33, "unknown"},
		{"colonisation market", "Fixture Colony Ship", "SurfaceStation", "129032183", 13, 13, "colonisation-ship"},
		{"colonisation symbol", "$EXT_PANEL_ColonisationShip;", "Unknown", "", 16, 16, "colonisation-ship"},
		{"ordinary outpost", "Fixture Outpost", "Outpost", "", 4, 4, "unknown"},
		{"ordinary surface port", "Fixture Surface Port", "CraterPort", "", 3, 3, "unknown"},
		{"odyssey settlement", "Fixture Colony", "OnFootSettlement", "", 2, 2, "unknown"},
		{"external pad missing", "Fixture Port", "Coriolis", "", 0, 0, "unknown"},
		{"external pad nonsensical", "Fixture Port", "Coriolis", "", 100000, 0, "unknown"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var m Model
			m.Observe(grant(now, tt.station, tt.typ, tt.market, tt.input), journal.Live, "A")
			view, _ := m.View("A")
			if view.GrantID == "" || view.Pad != tt.pad || view.Layout != tt.layout || view.StationName != tt.station {
				t.Fatalf("unexpected assignment: %+v", view)
			}
		})
	}
}

// 13 December (physical acceptance mandate): the module switch and the
// two-minute lifetime are removed, so the former "disabled module" and
// "expired grant" checks are replaced by TestLandingPadHasNoLifetime.
func TestLandingPadVisibilityIsEphemeralAndAccountBound(t *testing.T) {
	now := time.Now()
	initial := grant(now, "Fixture Port", "Orbis", "", 13)
	invalidators := []journal.Event{
		{Type: "Docked"}, {Type: "DockingCancelled"}, {Type: "DockingDenied"}, {Type: "DockingTimeout"},
		{Type: "StartJump"}, {Type: "FSDJump"}, {Type: "Location"}, {Type: "Shutdown"},
		{Type: "LoadGame"}, {Type: "Fileheader"}, {Type: "Undocked"},
		{Type: "Music", Raw: []byte(`{"MusicTrack":"MainMenu"}`)},
		{Type: "DockingGranted", Timestamp: now, Raw: []byte(`{"StationName":"Bad\nStation","LandingPad":5}`)},
	}
	for _, e := range invalidators {
		var m Model
		m.Observe(initial, journal.Live, "A")
		before, _ := m.View("A")
		m.Observe(journal.Event{Type: "Rank"}, journal.Live, "A")
		if view, _ := m.View("A"); view != before || view.GrantID == "" {
			t.Fatalf("routine event changed live grant: %+v", view)
		}
		if o := m.Observe(e, journal.Live, "A"); o.Action == "" {
			t.Fatalf("%s: no diagnostic outcome", e.Type)
		}
		if view, _ := m.View("A"); view.GrantID != "" {
			t.Fatalf("%s left prior grant visible: %+v", e.Type, view)
		}
	}
	var model Model
	model.Observe(initial, journal.Replay, "A")
	if view, _ := model.View("A"); view.GrantID != "" {
		t.Fatal("replayed grant shown")
	}
	if o := model.Observe(initial, journal.Live, ""); o.Action != "rejected" || o.Reason != "no_verified_commander" {
		t.Fatalf("unverified commander: %+v", o)
	}
	model.Observe(initial, journal.Live, "A")
	if view, o := model.View("B"); view.GrantID != "" || o.Reason != "commander_changed" {
		t.Fatal("selection change did not clear grant")
	}
	if view, _ := model.View("A"); view.GrantID != "" {
		t.Fatal("grant restored after a selection change")
	}
}

// Physical sequences of 13 December (Coriolis starports). Requested alone
// shows nothing; the grant shows the layout and pad at once and stays
// through the approach (Status snapshots, DockingComputer music, unrelated
// events); Docked removes it.
func TestLandingPadPhysicalApproaches(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, seq := range []struct {
		station                    string
		requested, granted, docked string
		pad                        int
	}{
		{"Ray Gateway", "2026-12-13T16:08:24Z", "2026-12-13T16:08:24Z", "2026-12-13T16:09:28Z", 10},
		{"Kolmogorov City", "2026-12-13T16:26:13Z", "2026-12-13T16:26:14Z", "2026-12-13T16:27:38Z", 40},
	} {
		t.Run(seq.station, func(t *testing.T) {
			var m Model
			raw := func(s string) []byte { return []byte(s) }
			m.Observe(journal.Event{Type: "DockingRequested", Timestamp: at(seq.requested), Raw: raw(fmt.Sprintf(`{"StationName":%q,"StationType":"Coriolis"}`, seq.station))}, journal.Live, "A")
			if view, _ := m.View("A"); view.GrantID != "" {
				t.Fatalf("request alone showed %+v", view)
			}
			o := m.Observe(grant(at(seq.granted), seq.station, "Coriolis", "", seq.pad), journal.Live, "A")
			view, _ := m.View("A")
			if o.Action != "accepted" || view.Layout != "starport" || view.Pad != seq.pad || view.StationName != seq.station {
				t.Fatalf("grant: %+v %+v", o, view)
			}
			for _, e := range []journal.Event{
				{Type: "Status", Raw: raw(`{"Flags":0}`)},
				{Type: "Status", Raw: raw(`{"Flags":16842765}`)},
				{Type: "Music", Raw: raw(`{"MusicTrack":"DockingComputer"}`)},
				{Type: "Music", Raw: raw(`{"MusicTrack":"Starport"}`)},
				{Type: "ReceiveText", Raw: raw(`{"Channel":"npc"}`)},
				{Type: "Cargo"}, {Type: "Loadout"}, {Type: "ShipLocker"},
			} {
				if o := m.Observe(e, journal.Live, "A"); o.Action != "" {
					t.Fatalf("%s changed the assignment: %+v", e.Type, o)
				}
			}
			if still, _ := m.View("A"); still != view {
				t.Fatalf("approach lost the pad: %+v", still)
			}
			if o := m.Observe(journal.Event{Type: "Docked", Timestamp: at(seq.docked)}, journal.Live, "A"); o.Action != "cleared" || o.Reason != "Docked" {
				t.Fatalf("docked: %+v", o)
			}
			if view, _ := m.View("A"); view.GrantID != "" {
				t.Fatalf("docked left %+v", view)
			}
		})
	}
}

// A replacement grant updates the pad; no lifetime ends an assignment, even
// a grant far older than the former two minutes.
func TestLandingPadHasNoLifetime(t *testing.T) {
	var m Model
	old := time.Now().Add(-30 * time.Minute)
	m.Observe(grant(old, "Ray Gateway", "Coriolis", "", 10), journal.Live, "A")
	first, _ := m.View("A")
	if first.Pad != 10 {
		t.Fatalf("old live grant refused: %+v", first)
	}
	m.Observe(grant(old.Add(time.Minute), "Ray Gateway", "Coriolis", "", 12), journal.Live, "A")
	second, _ := m.View("A")
	if second.Pad != 12 || second.GrantID == first.GrantID {
		t.Fatalf("replacement grant: %+v", second)
	}
}
