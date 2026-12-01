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
			m.Observe(grant(now, tt.station, tt.typ, tt.market, tt.input), journal.Live, "A", true, now)
			view := m.View("A", now)
			if view.GrantID == "" || view.Pad != tt.pad || view.Layout != tt.layout || view.StationName != tt.station {
				t.Fatalf("unexpected assignment: %+v", view)
			}
		})
	}
}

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
		m.Observe(initial, journal.Live, "A", true, now)
		before := m.View("A", now)
		m.Observe(journal.Event{Type: "Rank"}, journal.Live, "A", true, now)
		if view := m.View("A", now); view != before || view.GrantID == "" {
			t.Fatalf("routine event changed live grant: %+v", view)
		}
		m.Observe(e, journal.Live, "A", true, now)
		if view := m.View("A", now); view.GrantID != "" {
			t.Fatalf("%s left prior grant visible: %+v", e.Type, view)
		}
	}
	var model Model
	model.Observe(initial, journal.Replay, "A", true, now)
	if model.View("A", now).GrantID != "" {
		t.Fatal("replayed grant shown")
	}
	model.Observe(initial, journal.Live, "A", false, now)
	if model.View("A", now).GrantID != "" {
		t.Fatal("disabled module showed grant")
	}
	model.Observe(initial, journal.Live, "A", true, now)
	if model.View("B", now).GrantID != "" || model.View("A", now).GrantID != "" {
		t.Fatal("selection change did not clear grant")
	}
	model.Observe(initial, journal.Live, "A", true, now)
	if model.View("A", now.Add(grantLifetime)).GrantID != "" {
		t.Fatal("expired grant shown")
	}
	model.Observe(initial, journal.Live, "A", true, now.Add(grantLifetime))
	if model.View("A", now.Add(grantLifetime)).GrantID != "" {
		t.Fatal("old grant restored")
	}
}
