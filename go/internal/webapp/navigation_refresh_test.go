package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/coder/websocket"
)

// 1.0.1, findings 4 and 5: the canonical Navigation Map and List on the main
// and a paired display. They re-read the system when the host tells them that
// it changed, always from local data.

// orbitalEDSM stands in for EDSM and counts what it is asked.
type orbitalEDSM struct {
	mu    sync.Mutex
	mode  string
	calls map[string]int
}

// count: the requests of one kind about one system.
func (e *orbitalEDSM) count(path, system string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.calls[path+" "+system]
}

func (e *orbitalEDSM) RoundTrip(r *http.Request) (*http.Response, error) {
	e.mu.Lock()
	e.calls[r.URL.Path+" "+r.URL.Query().Get("systemName")]++
	mode := e.mode
	e.mu.Unlock()
	if r.URL.Host != "www.edsm.net" || r.Method != http.MethodGet {
		return nil, fmt.Errorf("unexpected request to %s", r.URL.Host)
	}
	status, body := http.StatusOK, "{}"
	switch mode {
	case "down":
		return nil, errors.New("synthetic EDSM is down")
	case "slow":
		<-r.Context().Done()
		return nil, r.Context().Err()
	case "missing":
		status = http.StatusNotFound
	case "recorded":
		name, address := r.URL.Query().Get("systemName"), "9007199254750002"
		if name != "Fixture Harbour" {
			break
		}
		switch r.URL.Path {
		case "/api-v1/system":
			body = `{"name":"Fixture Harbour","id64":` + address + `,"coords":{"x":12,"y":20,"z":30}}`
		case edsmBodies:
			body = `{"name":"Fixture Harbour","id64":` + address + `,"bodyCount":1,"bodies":[{"bodyId":1,"name":"Fixture Harbour A","type":"Star","subType":"G (White-Yellow) Star"}]}`
		case edsmStations:
			body = `{"name":"Fixture Harbour","id64":` + address + `,"stations":[{"name":"Fixture Coriolis","type":"Coriolis Starport","distanceToArrival":501.5}]}`
		}
	}
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// navDisplay behaves as a navigation page does: it reads the system from
// local data, and again only when the host says that something changed.
type navDisplay struct {
	name string
	conn *websocket.Conn
	ctx  context.Context
}

type navSystem struct {
	Name          string `json:"name"`
	CurrentSystem *bool  `json:"currentSystem"`
	Scanned       *int   `json:"scanPercentComplete"`
	Bodies        []struct {
		Name    string              `json:"name"`
		Mapped  bool                `json:"mapped"`
		Parents []map[string]string `json:"parents"`
	} `json:"bodies"`
	Stations []map[string]any `json:"stations"`
}

func (v navSystem) bodies() string {
	names := make([]string, 0, len(v.Bodies))
	for _, body := range v.Bodies {
		name := strings.TrimPrefix(body.Name, v.Name+" ")
		if body.Mapped {
			name += " (mapped)"
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

func (d *navDisplay) frame(t *testing.T) (id, notice string, message json.RawMessage) {
	t.Helper()
	ctx, cancel := context.WithTimeout(d.ctx, 5*time.Second)
	defer cancel()
	_, raw, err := d.conn.Read(ctx)
	if err != nil {
		t.Fatalf("%s: %v", d.name, err)
	}
	var frame struct {
		RequestID string          `json:"requestId"`
		Name      string          `json:"name"`
		Message   json.RawMessage `json:"message"`
	}
	if err := json.Unmarshal(raw, &frame); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"g4aSurveyChanged", "g4cRouteEnriched"} {
		if frame.Name == "syncMessage" && strings.Contains(string(frame.Message), name) {
			notice = name
		}
	}
	return frame.RequestID, notice, frame.Message
}

func (d *navDisplay) read(t *testing.T, query map[string]any) (system navSystem, noticed bool) {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"requestId": "read", "name": "getSystem", "message": query})
	if err := d.conn.Write(d.ctx, websocket.MessageText, raw); err != nil {
		t.Fatal(err)
	}
	for {
		id, notice, message := d.frame(t)
		noticed = noticed || notice != ""
		if id == "read" {
			if err := json.Unmarshal(message, &system); err != nil {
				t.Fatalf("%s: %s: %v", d.name, message, err)
			}
			return system, noticed
		}
	}
}

func (d *navDisplay) notice(t *testing.T, names ...string) {
	t.Helper()
	for {
		if _, name, _ := d.frame(t); slices.Contains(names, name) {
			return
		}
	}
}

// until follows the current system until it is as expected.
func (d *navDisplay) until(t *testing.T, name, bodies string, scanned int) {
	t.Helper()
	for {
		system, noticed := d.read(t, map[string]any{"useCache": true})
		percent := 0
		if system.Scanned != nil {
			percent = *system.Scanned
		}
		if system.Name == name && system.bodies() == bodies && percent == scanned && system.CurrentSystem != nil && *system.CurrentSystem {
			return
		}
		// A failure reports what was shown before the wait that ended it.
		t.Logf("%s shows %s [%s], %d%% scanned; expected %s [%s], %d%%", d.name, system.Name, system.bodies(), percent, name, bodies, scanned)
		if !noticed {
			d.notice(t, "g4aSurveyChanged", "g4cRouteEnriched")
		}
	}
}

type navFixture struct {
	server   *Server
	edsm     *orbitalEDSM
	dir      string
	displays []*navDisplay
	ctx      context.Context
}

const edsmBodies, edsmStations = "/api-system-v1/bodies", "/api-system-v1/stations"

// startNavigation: the synthetic journal of the orbital fixture, a temporary
// profile, the main display and a paired one.
func startNavigation(t *testing.T, mode string) *navFixture {
	t.Helper()
	dir, profile := t.TempDir(), t.TempDir()
	raw, err := os.ReadFile("../../../tests/testdata/orbital/replay.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Journal.20260101.01.log"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if mode != "disabled" {
		seedEDSMLookups(t, profile)
	}
	f := &navFixture{edsm: &orbitalEDSM{mode: mode, calls: map[string]int{}}, dir: dir}
	s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: profile, JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true,
		LegacyTrial: true, FixtureWholeRoute: true, CommunityClient: &http.Client{Transport: f.edsm}, CommunityAstronomySpacing: 20 * time.Millisecond, Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	deadline := time.Now().Add(fixtureReadyTimeout)
	for v := s.game.Snapshot(); v.ImportInProgress || v.CurrentSystem != "Fixture Orbit"; v = s.game.Snapshot() {
		if time.Now().After(deadline) {
			t.Fatal("journal replay not ready")
		}
		time.Sleep(5 * time.Millisecond)
	}
	activateFixtureCommander(t, s)
	f.server = s
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	f.ctx = ctx
	owner, viewer, remoteURL := pairFixtureDisplay(t, s)
	f.displays = []*navDisplay{f.dial(t, "main display", owner, s.URL()), f.dial(t, "paired display", viewer, remoteURL)}
	return f
}

func (f *navFixture) dial(t *testing.T, name string, client *http.Client, origin string) *navDisplay {
	t.Helper()
	conn, _, err := websocket.Dial(f.ctx, "ws"+strings.TrimPrefix(origin, "http")+"/?compat=g4a", &websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Origin": {origin}}})
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadLimit(4 << 20)
	t.Cleanup(func() { _ = conn.CloseNow() })
	return &navDisplay{name, conn, f.ctx}
}

func (f *navFixture) journal(t *testing.T, event, place, fields string) {
	t.Helper()
	address := map[string]string{"Fixture Orbit": "9007199254750001", "Fixture Harbour": "9007199254750002", "Fixture Berth 1": "9007199254750101", "Fixture Berth 2": "9007199254750102"}[place]
	writeGameEvent(t, f.dir, fmt.Sprintf(`{"timestamp":%q,"event":%q,"StarSystem":%q,"SystemAddress":%s,%s}`, time.Now().UTC().Format(time.RFC3339), event, place, address, fields))
}

// The journal is enough for the map and the list, whatever EDSM does: also for
// a system nobody has recorded, on both displays, without a manual refresh,
// and without asking anybody.
func TestNavigationFollowsTheJournalWhateverEDSMDoes(t *testing.T) {
	for _, mode := range []string{"disabled", "empty", "missing", "down", "slow"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			f := startNavigation(t, mode)
			shows := func(name, bodies string, scanned int) {
				t.Helper()
				for _, display := range f.displays {
					display.until(t, name, bodies, scanned)
				}
			}
			shows("Fixture Orbit", "A, A 1", 0)

			// The player arrives with a carrier. With permission the host itself
			// asks EDSM about the new system, once for all displays.
			f.journal(t, "CarrierJump", "Fixture Berth 1", `"StarPos":[1,0,0],"Docked":true,"StationType":"FleetCarrier","Body":"Fixture Berth 1 A","BodyID":1,"BodyType":"Star"`)
			shows("Fixture Berth 1", "", 0)
			for mode != "disabled" && f.edsm.count(edsmBodies, "Fixture Berth 1") == 0 && f.ctx.Err() == nil {
				time.Sleep(5 * time.Millisecond)
			}

			// FSS and DSS, one observation at a time.
			f.journal(t, "FSSDiscoveryScan", "Fixture Berth 1", `"Progress":0.2,"BodyCount":3,"NonBodyCount":4,"SystemName":"Fixture Berth 1"`)
			f.journal(t, "Scan", "Fixture Berth 1", `"ScanType":"AutoScan","BodyName":"Fixture Berth 1 A","BodyID":1,"StarType":"K","StellarMass":0.7,"Radius":520000000,"DistanceFromArrivalLS":0`)
			shows("Fixture Berth 1", "A", 33)
			f.journal(t, "Scan", "Fixture Berth 1", `"ScanType":"Detailed","BodyName":"Fixture Berth 1 A 2 a","BodyID":4,"Parents":[{"Planet":3},{"Star":1}],"PlanetClass":"Icy body","Radius":900000,"DistanceFromArrivalLS":60`)
			shows("Fixture Berth 1", "A, A 2 a", 66)
			f.journal(t, "SAAScanComplete", "Fixture Berth 1", `"BodyName":"Fixture Berth 1 A 2 a","BodyID":4,"ProbesUsed":4,"EfficiencyTarget":6`)
			shows("Fixture Berth 1", "A, A 2 a (mapped)", 66)
			f.journal(t, "FSSAllBodiesFound", "Fixture Berth 1", `"Count":3,"SystemName":"Fixture Berth 1"`)
			shows("Fixture Berth 1", "A, A 2 a (mapped)", 100)

			// Another arrival; then the carrier alone moves, or only plans to.
			f.journal(t, "CarrierJump", "Fixture Berth 2", `"StarPos":[2,0,0],"Docked":true`)
			shows("Fixture Berth 2", "", 0)
			f.journal(t, "CarrierJumpRequest", "Fixture Orbit", `"CarrierID":3700000000,"SystemName":"Fixture Orbit"`)
			f.journal(t, "CarrierLocation", "Fixture Orbit", `"CarrierID":3700000000,"BodyID":1`)
			f.journal(t, "Scan", "Fixture Berth 2", `"ScanType":"AutoScan","BodyName":"Fixture Berth 2 A","BodyID":1,"StarType":"K","DistanceFromArrivalLS":0`)
			shows("Fixture Berth 2", "A", 0)

			// A system the player looks at is named as another one.
			for _, display := range f.displays {
				system, _ := display.read(t, map[string]any{"name": "Fixture Berth 1", "useCache": true})
				if system.bodies() != "A, A 2 a (mapped)" || system.CurrentSystem == nil || *system.CurrentSystem {
					t.Errorf("%s: inspected system %+v", display.name, system)
				}
			}
			// The host's own lookups, and none for a scan or a display.
			allowed := 1
			if mode == "disabled" {
				allowed = 0
			}
			f.edsm.mu.Lock()
			defer f.edsm.mu.Unlock()
			for request, calls := range f.edsm.calls {
				if calls > allowed {
					t.Errorf("%d EDSM requests: %s", calls, request)
				}
			}
		})
	}
}

// A populated system: one display searches for a system of an earlier visit,
// which asks EDSM. Its stations are then shown on every display, also after the
// player arrives there, and no display asks again.
func TestNavigationSharesAPopulatedSystem(t *testing.T) {
	f := startNavigation(t, "recorded")
	populated := func(display *navDisplay, query map[string]any, current bool) {
		t.Helper()
		system, _ := display.read(t, query)
		if system.Name != "Fixture Harbour" || system.bodies() != "A" || len(system.Stations) != 1 || system.CurrentSystem == nil || *system.CurrentSystem != current {
			t.Fatalf("%s: %+v", display.name, system)
		}
		// Exactly what the map and list are given: no list of services.
		want := map[string]any{"id64": "station:Fixture Coriolis", "bodyId": "station:Fixture Coriolis", "name": "Fixture Coriolis", "type": "Coriolis Starport", "distanceToArrival": 501.5}
		if !reflect.DeepEqual(system.Stations[0], want) {
			t.Fatalf("%s: station %v", display.name, system.Stations[0])
		}
	}
	populated(f.displays[0], map[string]any{"name": "Fixture Harbour"}, false)
	populated(f.displays[1], map[string]any{"name": "Fixture Harbour", "useCache": true}, false)
	f.journal(t, "FSDJump", "Fixture Harbour", `"StarPos":[12,20,30]`)
	for _, display := range f.displays {
		display.until(t, "Fixture Harbour", "A", 0)
		populated(display, map[string]any{"useCache": true}, true)
	}
	if bodies, stations := f.edsm.count(edsmBodies, "Fixture Harbour"), f.edsm.count(edsmStations, "Fixture Harbour"); bodies != 1 || stations != 1 {
		t.Errorf("%d requests for bodies and %d for stations", bodies, stations)
	}
}
