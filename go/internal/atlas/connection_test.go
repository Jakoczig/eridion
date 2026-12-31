package atlas

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/netcost"
)

func TestMeteredPauseFollowsTheConnection(t *testing.T) {
	for _, c := range []struct {
		cost         netcost.State
		pause, allow bool
		paused       bool
	}{
		{netcost.Unmetered, true, false, false},
		{netcost.Metered, true, false, true},
		{netcost.Metered, true, true, true}, // the override is for "unknown" only
		{netcost.Unknown, true, false, true},
		{netcost.Unknown, true, true, false},
		{"", true, false, true}, // before the first reading
		{netcost.Metered, false, false, false},
		{netcost.Unknown, false, false, false},
	} {
		if got := (connection{c.cost, c.allow}).paused(c.pause); got != c.paused {
			t.Errorf("%q pause=%v allow=%v: %v", c.cost, c.pause, c.allow, got)
		}
	}
}

// 22 December: a transfer running when the connection becomes metered stops;
// back on an unmetered one the installation completes. Nothing is requested
// while paused.
func TestAtlasTransferStopsAndContinuesWithTheConnection(t *testing.T) {
	f, key := testFixture(t)
	var calls atomic.Int32
	held := make(chan struct{}, 1)
	var hold atomic.Bool
	hold.Store(true)
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		data := un64(f.Pointer)
		if strings.HasSuffix(r.URL.Path, "index.json") {
			data = un64(f.Index)
		}
		if strings.HasSuffix(r.URL.Path, "overview.zip") {
			data = un64(f.Overview)
			if hold.Load() {
				held <- struct{}{}
				<-r.Context().Done()
				return nil, r.Context().Err()
			}
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(data))), ContentLength: int64(len(data))}, nil
	})}
	now := func() time.Time { return time.Date(2026, 11, 20, 1, 0, 0, 0, time.UTC) }
	m := newManager(context.Background(), t.TempDir(), client, key, now)
	defer m.Close()
	if e := m.Configure(Preferences{Details: true, Metered: true}); e != nil {
		t.Fatal(e)
	}
	if s := m.Status(); !s.Paused || s.Connection != netcost.Unknown {
		t.Fatalf("before the first reading: %+v", s)
	}
	m.SetConnection(netcost.Unmetered, false)
	if e := m.StartUpdateNow(); e != nil {
		t.Fatal(e)
	}
	select {
	case <-held:
	case <-time.After(5 * time.Second):
		t.Fatal("no transfer")
	}
	m.SetConnection(netcost.Metered, false)
	deadline := time.Now().Add(5 * time.Second)
	for m.Status().Busy {
		if time.Now().After(deadline) {
			t.Fatal("the transfer continued on a metered connection")
		}
		time.Sleep(time.Millisecond)
	}
	if s := m.Status(); s.Installed != "" || !s.Paused {
		t.Fatalf("%+v", s)
	}
	before := calls.Load()
	if e := m.Check(context.Background(), true); e != nil || calls.Load() != before {
		t.Fatal("an automatic check on a metered connection")
	}
	hold.Store(false)
	m.SetConnection(netcost.Unmetered, false)
	if e := m.StartUpdateNow(); e != nil {
		t.Fatal(e)
	}
	for m.Status().Installed == "" {
		if time.Now().After(deadline.Add(5 * time.Second)) {
			t.Fatalf("not installed after the resume: %+v", m.Status())
		}
		time.Sleep(time.Millisecond)
	}
}

// The startup check waits for the connection and runs when it is unmetered.
func TestAutomaticCheckWaitsForAnUnmeteredConnection(t *testing.T) {
	f, key := testFixture(t)
	calls := make(chan string, 8)
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		calls <- r.URL.Path
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(un64(f.Pointer))))}, nil
	})}
	now := func() time.Time { return time.Date(2026, 11, 20, 1, 0, 0, 0, time.UTC) }
	dir := t.TempDir()
	m := newManager(context.Background(), dir, client, key, now)
	if e := m.Configure(Preferences{Automatic: true, Details: true, Metered: true}); e != nil {
		t.Fatal(e)
	}
	m.Close()
	m = newManager(context.Background(), dir, client, key, now)
	defer m.Close()
	m.SetConnection(netcost.Unknown, false)
	m.SetConnection(netcost.Metered, false)
	select {
	case p := <-calls:
		t.Fatal("requested while paused: " + p)
	case <-time.After(30 * time.Millisecond):
	}
	m.SetConnection(netcost.Unmetered, false)
	select {
	case <-calls:
	case <-time.After(5 * time.Second):
		t.Fatal("no check on the unmetered connection")
	}
}

// The spatial atlas: no request while paused, and the full offline atlas
// continues by itself when the connection allows it.
func TestSpatialPausesAndResumesWithTheConnection(t *testing.T) {
	previous := freeDisk
	t.Cleanup(func() { freeDisk = previous })
	freeDisk = func(string) (int64, error) { return 1 << 40, nil }
	files, key := spatialRelease(t, strings.Repeat("a", 24), time.Now().UTC().Add(-time.Hour), 10000)
	server := &spatialServer{files: files}
	m := newSpatial(context.Background(), t.TempDir(), server.client(), key, time.Now)
	defer m.Close()
	if e := m.Configure(SpatialPreferences{Downloads: true, Metered: true}); e != nil {
		t.Fatal(e)
	}
	if e := m.Update(context.Background(), true); e == nil {
		t.Fatal("installed before the connection was known")
	}
	m.SetConnection(netcost.Unmetered, false)
	if e := m.Update(context.Background(), true); e != nil {
		t.Fatal(e)
	}
	waitSpatial(t, m, "plan", func(s SpatialStatus) bool { return s.OfflinePlanReady })
	m.SetConnection(netcost.Metered, false)
	if s := m.Status(); !s.Paused || s.Connection != netcost.Metered {
		t.Fatalf("%+v", s)
	}
	if startOffline(m, 10000) == nil {
		t.Fatal("offline download on a metered connection")
	}
	m.SetConnection(netcost.Unmetered, false)
	if e := startOffline(m, 10000); e != nil {
		t.Fatal(e)
	}
	waitSpatial(t, m, "offline", func(s SpatialStatus) bool { return s.OfflineComplete && !s.OfflineRunning })
}
