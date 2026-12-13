package webapp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/community"
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// g4iStops is an 8-stop route: the current system, recorded systems, one
// unknown to both providers, one recorded without bodies and one recorded
// with fewer bodies than reported. Spansh consent is off, so EDSM answers.
var g4iStops = []struct{ name, address, kind string }{
	{"Fixture Alpha", "9007199254740993", "complete"},
	{"Fixture R1", "9007199254741001", "complete"},
	{"Fixture R2", "9007199254741002", "complete"},
	{"Fixture R3", "9007199254741003", "absent"},
	{"Fixture R4", "9007199254741004", "empty"},
	{"Fixture R5", "9007199254741005", "complete"},
	{"Fixture R6", "9007199254741006", "complete"},
	{"Fixture R7", "9007199254741007", "short"},
	{"Fixture R8", "9007199254741008", "complete"},
}

type g4iEDSM struct {
	mu    sync.Mutex
	calls map[string]int
}

func (f *g4iEDSM) snapshot() map[string]int {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]int{}
	for k, v := range f.calls {
		out[k] = v
	}
	return out
}

func (f *g4iEDSM) client() *http.Client {
	ok := func(body string) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
	return &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		q := r.URL.Query()
		if r.URL.Path == "/api-v1/systems" {
			f.calls["metadata"]++
			known := []string{}
			for _, name := range q["systemName[]"] {
				for _, s := range g4iStops {
					if s.name == name && s.kind != "absent" {
						known = append(known, fmt.Sprintf(`{"name":%q,"id64":%s}`, s.name, s.address))
					}
				}
			}
			return ok("[" + strings.Join(known, ",") + "]")
		}
		name := q.Get("systemName")
		f.calls[name]++
		for _, s := range g4iStops {
			if s.name != name {
				continue
			}
			switch s.kind {
			case "empty":
				return ok(fmt.Sprintf(`{"name":%q,"id64":%s,"bodies":[]}`, s.name, s.address))
			case "short":
				return ok(fmt.Sprintf(`{"name":%q,"id64":%s,"bodyCount":5,"bodies":[{"bodyId":0,"name":%q,"type":"Star","subType":"M (Red dwarf) Star","isMainStar":true}]}`, s.name, s.address, s.name))
			case "complete":
				return ok(fmt.Sprintf(`{"name":%q,"id64":%s,"bodyCount":2,"bodies":[{"bodyId":0,"name":%q,"type":"Star","subType":"K (Yellow-Orange) Star","solarMasses":0.8,"isMainStar":true,"discovery":{"commander":"Fixture Pilot"}},{"bodyId":1,"name":"%s 1","type":"Planet","subType":"High metal content world","earthMasses":0.5,"terraformingState":"Candidate for terraforming"}]}`, s.name, s.address, s.name, s.name))
			}
		}
		return ok(`{}`)
	})}
}

func g4iNavRoute(stops []int, at time.Time) string {
	parts := make([]string, 0, len(stops))
	for i, n := range stops {
		s := g4iStops[n]
		parts = append(parts, fmt.Sprintf(`{"StarSystem":%q,"SystemAddress":%s,"StarPos":[%d,0,0],"StarClass":"K"}`, s.name, s.address, i*10))
	}
	return `{"timestamp":"` + at.UTC().Format(time.RFC3339) + `","event":"NavRoute","Route":[` + strings.Join(parts, ",") + `]}`
}

func startG4IRouteServer(t *testing.T, dir, profile string, client *http.Client) *Server {
	t.Helper()
	s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: profile, JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true,
		LegacyTrial: true, LANRemote: true, CommunityClient: client, CommunityAstronomySpacing: 20 * time.Millisecond, Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(fixtureReadyTimeout)
	for v := s.game.Snapshot(); v.ImportInProgress || v.CurrentSystem != "Fixture Alpha"; v = s.game.Snapshot() {
		if time.Now().After(deadline) {
			t.Fatal("journal replay not ready")
		}
		time.Sleep(5 * time.Millisecond)
	}
	return s
}

func g4iRouteRows(s *Server) map[string]map[string]any {
	navigation, navContext, survey, _ := s.game.ExplorationRouteSnapshot()
	route := legacyExplorationRoute(navigation, navContext, survey)
	addLegacyRouteCommunity(route, func(systems map[string]string) map[string]community.RouteSummary {
		return s.community.RouteSummaries(context.Background(), systems)
	})
	rows := map[string]map[string]any{}
	for _, row := range route["route"].([]map[string]any) {
		rows[row["system"].(string)] = row
	}
	return rows
}

// G4I item 1 acceptance (mocked transports, production options, no bulk
// flag, no page open, no selection): every stop of an 8-stop route is queued
// automatically and checked once; recorded, unrecorded and incomplete stops
// are distinguished; a replacement route reuses the cache and asks only for
// its new stop; after a restart the cached and unrecorded answers are shown
// without any request.
func TestRouteEveryWaypointCheckedAutomaticallyAcrossReplacementAndRestart(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	for _, pair := range [][2]string{{"replay.jsonl", "Journal.20260101.01.log"}, {"NavRoute.json", "NavRoute.json"}, {"Status.json", "Status.json"}, {"Cargo.json", "Cargo.json"}} {
		raw, err := os.ReadFile(filepath.Join("../../../tests/testdata/g2e", pair[0]))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, pair[1]), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := privatefs.Write(profile, "community.json", []byte(`{"enabled":true}`)); err != nil {
		t.Fatal(err)
	}
	fake := &g4iEDSM{calls: map[string]int{}}
	routeAt := time.Now()
	setRoute := func(stops []int) {
		t.Helper()
		routeAt = routeAt.Add(2 * time.Second)
		line := g4iNavRoute(stops, routeAt)
		if err := os.WriteFile(filepath.Join(dir, "NavRoute.json"), []byte(line), 0600); err != nil {
			t.Fatal(err)
		}
		writeGameEvent(t, dir, line)
	}
	// 13 December: the 8-stop route is in place before the host starts.
	// It was written after start, so the host, correctly, could first
	// enrich the fixture's earlier Alpha-Beta route (from the copied g2e
	// journal) whenever that write was read late: reproduced under CPU
	// contention as a metadata request for [Alpha Beta] or a first bodies
	// request for Alpha, then the 8-stop route's own requests. The
	// single-request checks then failed intermittently on CI. The
	// assertions are unchanged.
	setRoute([]int{0, 1, 2, 3, 4, 5, 6, 7})
	s := startG4IRouteServer(t, dir, profile, fake.client())
	writeGameEvent(t, dir, `{"event":"Location","timestamp":"`+time.Now().UTC().Format(time.RFC3339)+`","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`)
	states := func(s *Server) (routeEnrichmentView, map[string]string) {
		_, enabled := s.community.Revision()
		view, st, _ := s.routeEnrichment.snapshot(enabled, s.community.ActiveAstronomy())
		return view, st
	}
	waitFor := func(s *Server, what string, ok func(routeEnrichmentView, map[string]string) bool) map[string]string {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for {
			view, st := states(s)
			if ok(view, st) {
				return st
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: %+v %v (calls %v)", what, view, st, fake.snapshot())
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	waitFor(s, "8 stops tracked", func(v routeEnrichmentView, _ map[string]string) bool { return v.Total == 8 })
	for address, status := range func() map[string]string { _, st := states(s); return st }() {
		switch status {
		case "queued", "loading", "cached", "partial", "not_recorded":
		default:
			t.Fatalf("stop %s not eligible automatically: %q", address, status)
		}
	}
	final := waitFor(s, "every stop checked", func(v routeEnrichmentView, _ map[string]string) bool {
		return v.Queued == 0 && v.Loading == 0 && v.Available+v.Partial+v.NotRecorded == 8
	})
	want := map[string]string{"complete": "cached", "absent": "not_recorded", "empty": "partial", "short": "partial"}
	for _, stop := range g4iStops[:8] {
		if final[stop.address] != want[stop.kind] {
			t.Errorf("%s: %q, want %q", stop.name, final[stop.address], want[stop.kind])
		}
	}
	calls := fake.snapshot()
	if calls["metadata"] != 1 || calls["Fixture R3"] != 0 {
		t.Fatalf("route metadata %d requests, unknown system bodies %d: %v", calls["metadata"], calls["Fixture R3"], calls)
	}
	for _, stop := range g4iStops[:8] {
		if stop.kind != "absent" && calls[stop.name] != 1 {
			t.Errorf("%s requested %d times", stop.name, calls[stop.name])
		}
	}
	rows := g4iRouteRows(s)
	r1, r3, r4, r7 := rows["Fixture R1"], rows["Fixture R3"], rows["Fixture R4"], rows["Fixture R7"]
	if r1["bodyStatus"] != "complete" || r1["bodyStatusText"] != "2 bodies" || r1["discoverer"] != "Fixture Pilot" || r1["bodyValue"] == nil || r1["valuableBodies"] == nil {
		t.Errorf("recorded stop row %v", r1)
	}
	if r3["bodyStatus"] != "unrecorded" || r3["bodyValue"] != nil || r3["discoverer"] != nil {
		t.Errorf("unrecorded stop row %v", r3)
	}
	if r4["bodyStatus"] != "partial" || r4["bodyStatusText"] != "No bodies recorded" || r4["bodyValue"] != nil {
		t.Errorf("incomplete (no bodies) row %v", r4)
	}
	if r7["bodyStatus"] != "partial" || r7["bodyStatusText"] != "1/5 recorded" {
		t.Errorf("incomplete (short) row %v", r7)
	}

	// Replacement: the same systems in another order plus one new stop.
	setRoute([]int{0, 8, 7, 6, 5, 4, 3, 2, 1})
	waitFor(s, "replacement checked", func(v routeEnrichmentView, st map[string]string) bool {
		return v.Total == 9 && st["9007199254741008"] == "cached" && v.Queued == 0 && v.Loading == 0
	})
	after := fake.snapshot()
	for _, stop := range g4iStops[:8] {
		if after[stop.name] != calls[stop.name] {
			t.Errorf("replacement repeated %s", stop.name)
		}
	}
	if after["Fixture R8"] != 1 {
		t.Errorf("new stop requested %d times", after["Fixture R8"])
	}
	if err := s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}

	// Restart: cached and unrecorded answers come from the durable cache.
	before := fake.snapshot()
	s = startG4IRouteServer(t, dir, profile, fake.client())
	t.Cleanup(func() { s.Close(context.Background()) })
	// Before the game confirms a live session the route rows already show
	// the durable community evidence.
	deadline := time.Now().Add(10 * time.Second)
	for rows = g4iRouteRows(s); rows["Fixture R1"]["bodyStatus"] != "complete" && time.Now().Before(deadline); rows = g4iRouteRows(s) {
		time.Sleep(10 * time.Millisecond) // the history store attaches after start
	}
	if rows["Fixture R3"]["bodyStatus"] != "unrecorded" || rows["Fixture R1"]["bodyStatus"] != "complete" || rows["Fixture R8"]["bodyValue"] == nil {
		t.Fatalf("restarted rows before live session: R1 %v R3 %v R8 %v", rows["Fixture R1"], rows["Fixture R3"], rows["Fixture R8"])
	}
	at := routeAt.Add(time.Second).UTC().Format(time.RFC3339)
	writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"`+at+`","FID":"SYNTHETIC-G2B","Commander":"Fixture"}`)
	writeGameEvent(t, dir, `{"event":"Location","timestamp":"`+at+`","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`)
	// A new game session verifies routes afresh; the same route is plotted.
	setRoute([]int{0, 8, 7, 6, 5, 4, 3, 2, 1})
	restarted := waitFor(s, "restart shows cached evidence", func(v routeEnrichmentView, _ map[string]string) bool { return v.Total == 9 })
	if restarted["9007199254741003"] != "not_recorded" || restarted["9007199254741001"] != "cached" {
		t.Fatalf("after restart %v", restarted)
	}
	time.Sleep(200 * time.Millisecond)
	if now := fake.snapshot(); fmt.Sprint(now) != fmt.Sprint(before) {
		t.Fatalf("restart repeated requests: %v -> %v", before, now)
	}
	if row := g4iRouteRows(s)["Fixture R1"]; row["bodyValue"] == nil || row["discoverer"] != "Fixture Pilot" {
		t.Fatalf("restarted route row %v", row)
	}
}

// G4I P0-02: jumping along a 200-stop route is progress, not a
// replacement. The route is replaced once; the lookup in flight is not
// cancelled by a jump; completed results are kept.
func TestRouteProgressAlong200StopsKeepsWorkAndResults(t *testing.T) {
	if err := diaglog.Init(t.TempDir(), true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(diaglog.Close)
	dir, profile := t.TempDir(), t.TempDir()
	for _, pair := range [][2]string{{"replay.jsonl", "Journal.20260101.01.log"}, {"NavRoute.json", "NavRoute.json"}, {"Status.json", "Status.json"}, {"Cargo.json", "Cargo.json"}} {
		raw, err := os.ReadFile(filepath.Join("../../../tests/testdata/g2e", pair[0]))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, pair[1]), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := privatefs.Write(profile, "community.json", []byte(`{"enabled":true}`)); err != nil {
		t.Fatal(err)
	}
	const stops = 200
	name := func(i int) string { return fmt.Sprintf("Fixture W%03d", i) }
	address := func(i int) string { return fmt.Sprint(9007199254742000 + i) }
	var mu sync.Mutex
	calls, cancelled := map[string]int{}, 0
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if r.URL.Path == "/api-v1/systems" {
			known := []string{}
			for _, n := range q["systemName[]"] {
				for i := 0; i < stops; i++ {
					if name(i) == n {
						known = append(known, fmt.Sprintf(`{"name":%q,"id64":%s}`, n, address(i)))
					}
				}
			}
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("[" + strings.Join(known, ",") + "]"))}, nil
		}
		n := q.Get("systemName")
		mu.Lock()
		calls[n]++
		mu.Unlock()
		select { // every lookup is slow: jumps happen while it is in flight
		case <-time.After(300 * time.Millisecond):
		case <-r.Context().Done():
			mu.Lock()
			cancelled++
			mu.Unlock()
			return nil, r.Context().Err()
		}
		for i := 0; i < stops; i++ {
			if name(i) == n {
				body := fmt.Sprintf(`{"name":%q,"id64":%s,"bodyCount":1,"bodies":[{"bodyId":0,"name":%q,"type":"Star","subType":"K (Yellow-Orange) Star","isMainStar":true}]}`, n, address(i), n)
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
			}
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})}
	s := startG4IRouteServer(t, dir, profile, client)
	t.Cleanup(func() { s.Close(context.Background()) })
	at := time.Now()
	stamp := func() string { at = at.Add(time.Second); return at.UTC().Format(time.RFC3339) }
	hops := make([]string, stops)
	for i := range hops {
		hops[i] = fmt.Sprintf(`{"StarSystem":%q,"SystemAddress":%s,"StarPos":[%d,0,0],"StarClass":"K"}`, name(i), address(i), i*10)
	}
	writeGameEvent(t, dir, `{"event":"Location","timestamp":"`+stamp()+`","StarSystem":"`+name(0)+`","SystemAddress":`+address(0)+`,"StarPos":[0,0,0]}`)
	route := `{"timestamp":"` + stamp() + `","event":"NavRoute","Route":[` + strings.Join(hops, ",") + `]}`
	if err := os.WriteFile(filepath.Join(dir, "NavRoute.json"), []byte(route), 0600); err != nil {
		t.Fatal(err)
	}
	writeGameEvent(t, dir, route)
	waitTotal := func(what string, ok func(routeEnrichmentView, map[string]string) bool) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for {
			_, enabled := s.community.Revision()
			view, st, _ := s.routeEnrichment.snapshot(enabled, s.community.ActiveAstronomy())
			if ok(view, st) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: %+v", what, view)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	waitTotal("route tracked", func(v routeEnrichmentView, _ map[string]string) bool { return v.Total == stops })
	// Jump along the route ten times, each while a lookup is in flight.
	for i := 1; i <= 10; i++ {
		writeGameEvent(t, dir, fmt.Sprintf(`{"event":"FSDJump","timestamp":%q,"StarSystem":%q,"SystemAddress":%s,"StarPos":[%d,0,0],"JumpDist":10}`, stamp(), name(i), address(i), i*10))
		time.Sleep(120 * time.Millisecond)
	}
	waitTotal("lookups continue after the jumps", func(v routeEnrichmentView, _ map[string]string) bool { return v.Available >= 12 })
	// Before the NavRoute arrives the current system alone is a (one-stop)
	// route; count replacements of the 200-stop route only.
	replacements := 0
	for _, r := range diaglog.Recent(0) {
		if r.Message == "Route stops replaced; every stop is checked automatically" && fmt.Sprint(r.Attrs["stops"]) == fmt.Sprint(stops) {
			replacements++
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if replacements != 1 {
		t.Errorf("%d route replacements for one route and ten jumps, want 1", replacements)
	}
	if cancelled != 0 {
		t.Errorf("%d in-flight lookups cancelled by progress along the route", cancelled)
	}
	for n, c := range calls {
		if c > 1 {
			t.Errorf("%s requested %d times", n, c)
		}
	}
}
