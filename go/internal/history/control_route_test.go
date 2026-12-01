package history

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/Jakoczig/eridion/go/internal/fieldops"
)

func TestG4FNextControlRouteStop(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	const fid = "SYNTHETIC-OWNER"
	feed := newRouteFeed(t, store, "control-route")
	feed.add(`{"event":"LoadGame","FID":"SYNTHETIC-OWNER","Commander":"Owner"}`)
	plan, err := store.SavePlannedRoute(fid, "Test route", "neutron", []fieldops.Stop{
		{Kind: fieldops.StopTravel, System: "Alpha", Address: "11"},
		{Kind: fieldops.StopTravel, System: "Beta", Address: "22"},
	}, []byte(`{"family":"neutron"}`))
	if err != nil {
		t.Fatal(err)
	}
	stop, err := store.NextControlRouteStop(fid)
	if err != nil || stop.RouteID != plan.RouteID || stop.StopID != plan.Stops[0].StopID ||
		stop.Revision != plan.Revision || stop.Name != "Alpha" || stop.Address != "11" {
		t.Fatalf("first stop: %+v %v", stop, err)
	}
	if _, err = store.NextControlRouteStop("SYNTHETIC-OTHER"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("foreign route: %v", err)
	}
	if _, err = store.CompleteStop(fid, plan.RouteID, stop.StopID, true, true); err != nil {
		t.Fatal(err)
	}
	next, err := store.NextControlRouteStop(fid)
	if err != nil || next.RouteID != stop.RouteID || next.StopID != plan.Stops[1].StopID ||
		next.Revision <= stop.Revision || next.Name != "Beta" || next.Address != "22" {
		t.Fatalf("advanced stop: %+v %v", next, err)
	}
	if _, err = store.SetRouteLifecycle(fid, plan.RouteID, "suspend"); err != nil {
		t.Fatal(err)
	}
	if _, err = store.NextControlRouteStop(fid); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("suspended route: %v", err)
	}
}
