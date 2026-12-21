package webapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/providers"
	"github.com/coder/websocket"
)

func searchServer(t *testing.T, starPos bool, id64 string) (*Server, *atomic.Int32) {
	t.Helper()
	dir := t.TempDir()
	writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"2026-01-01T00:00:01Z","FID":"SYNTHETIC-A"}`)
	location := `{"event":"Location","timestamp":"2026-01-01T00:00:02Z","StarSystem":"Fixture Coordless","SystemAddress":9007199254740993`
	if starPos {
		location += `,"StarPos":[7,8,9]`
	}
	writeGameEvent(t, dir, location+`}`)
	var calls atomic.Int32
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		raw := `{"id":77,"id64":` + id64 + `,"name":"Fixture Coordless","bodies":[],"stations":[]}`
		if r.URL.Path == "/api-v1/system" {
			raw = `{"id":77,"id64":` + id64 + `,"name":"Fixture Coordless","coords":{"x":3,"y":4,"z":5}}`
		}
		if r.URL.Path == "/api-system-v1/stations" {
			raw = `{"id":77,"name":"Fixture Coordless","stations":[]}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})}
	s, e := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: t.TempDir(), JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true, CommunityClient: client, ProviderOptions: providers.Options{Vault: &accountTestVault{}, Manual: true}})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close(context.Background()) })
	deadline := time.Now().Add(5 * time.Second)
	for v := s.game.Snapshot(); v.ImportInProgress || v.EventsRead != 2; v = s.game.Snapshot() {
		if time.Now().After(deadline) {
			t.Fatal("journal replay not ready")
		}
		time.Sleep(time.Millisecond)
	}
	grantEDSMLookups(t, s) // 21 December: EDSM public reference's Read permission (previously only SetEnabled)
	return s, &calls
}

func searchPoint(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(v)
	var out struct {
		Point map[string]any `json:"point"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out.Point
}

// Task 4 / F05: an explicit lookup for a journal-witnessed system without
// StarPos resolves its coordinates through the existing consented EDSM path,
// bound to the witnessed address; a different ID never merges; witnessed
// coordinates are never replaced and need no lookup.
func TestAuditSearchMissingCoordinates(t *testing.T) {
	s, calls := searchServer(t, false, "9007199254740993")
	ctx := context.Background()
	if p := searchPoint(t, s.systemView("Fixture Coordless")); p["coordinates"] != nil || calls.Load() != 0 {
		t.Fatalf("passive read resolved or requested: %v (%d calls)", p, calls.Load())
	}
	p := searchPoint(t, lookupFixtureSystem(ctx, s, "Fixture Coordless"))
	coords, _ := p["coordinates"].([]any)
	if len(coords) != 3 || coords[0] != 3.0 || p["address"] != "9007199254740993" || p["coordinatesSource"] != "EDSM" {
		t.Fatalf("missing coordinates not resolved for the witnessed identity: %v", p)
	}

	s, _ = searchServer(t, false, "123456")
	if p := searchPoint(t, lookupFixtureSystem(ctx, s, "Fixture Coordless")); p["coordinates"] != nil || p["address"] != "9007199254740993" {
		t.Fatalf("identity mismatch merged: %v", p)
	}

	s, calls = searchServer(t, true, "9007199254740993")
	p = searchPoint(t, s.systemView("Fixture Coordless"))
	coords, _ = p["coordinates"].([]any)
	if len(coords) != 3 || coords[0] != 7.0 || calls.Load() != 0 {
		t.Fatalf("witnessed coordinates missing or a lookup was made: %v (%d calls)", p, calls.Load())
	}
	p = searchPoint(t, lookupFixtureSystem(ctx, s, "Fixture Coordless"))
	coords, _ = p["coordinates"].([]any)
	if len(coords) != 3 || coords[0] != 7.0 || p["coordinatesSource"] == "EDSM" {
		t.Fatalf("witnessed coordinates replaced: %v", p)
	}
}

func lookupFixtureSystem(ctx context.Context, server *Server, name string) any {
	point, _ := server.game.KnownSystem(name)
	<-server.community.Schedule(ctx, "main", point.Name, point.Address, point.Coordinates == nil, nil).Done
	return server.systemView(name)
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Audit F8 / G2E: an already-open gameplay display learns of an EDSM consent
// change made in the launcher without waiting for its 15-second poll, so it
// can drop community data immediately.
func TestAuditCommunityConsentChangeReachesOpenDisplays(t *testing.T) {
	s, _ := searchServer(t, true, "9007199254740993")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	main := dialScoped(t, s, "")
	// Mark the connection as a community consumer, as the map does.
	if r := rpcWithMessage(t, ctx, main, "getGoCommunity", map[string]any{}); len(r["error"]) != 0 {
		t.Fatal(string(r["error"]))
	}
	// 21 December (review finding 6): the consent is EDSM public
	// reference's Read permission; withdrawing it (as the launcher does)
	// turns the lookups off at once. This previously switched the map flag
	// directly, which the host now restores to match the permission. A
	// notice from granting it earlier may still arrive first.
	if err := s.providers.SetReadConsent(providers.EDSMReferenceID, false); err != nil {
		t.Fatal(err)
	}
	type frameView struct {
		Name    string `json:"name"`
		Message struct {
			Enabled bool `json:"enabled"`
		} `json:"message"`
	}
	read := func(ctx context.Context) (frameView, error) {
		_, raw, err := main.Read(ctx)
		var frame frameView
		if err == nil {
			_ = json.Unmarshal(raw, &frame)
		}
		return frame, err
	}
	for {
		frame, err := read(ctx)
		if err != nil {
			t.Fatal("no goCommunityChanged after the consent change:", err)
		}
		if frame.Name == "goCommunityChanged" && !frame.Message.Enabled {
			break
		}
	}
	// It stays off: no later notice turns the lookups on again.
	quiet, stop := context.WithTimeout(ctx, 400*time.Millisecond)
	defer stop()
	for {
		frame, err := read(quiet)
		if err != nil {
			return
		}
		if frame.Name == "goCommunityChanged" && frame.Message.Enabled {
			t.Fatal("change reported as enabled")
		}
	}
}

// G3K: the consent change also reaches a display that declared itself hidden
// (view updates are held for hidden displays; privacy invalidations are not).
func TestPerfConsentChangeReachesHiddenDisplays(t *testing.T) {
	s, _ := searchServer(t, true, "9007199254740993")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	main := dialScoped(t, s, "")
	if r := rpcWithMessage(t, ctx, main, "getGoCommunity", map[string]any{}); len(r["error"]) != 0 {
		t.Fatal(string(r["error"]))
	}
	if r := rpcWithMessage(t, ctx, main, "setGoDemand", map[string]any{"generation": "1", "visible": false, "topics": []string{}}); len(r["error"]) != 0 {
		t.Fatal(string(r["error"]))
	}
	if err := s.community.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	for {
		_, raw, err := main.Read(ctx)
		if err != nil {
			t.Fatal("a hidden display missed the consent change:", err)
		}
		var frame struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &frame) == nil && frame.Name == "goCommunityChanged" {
			return
		}
	}
}

// A paired canonical display can initiate a named lookup, a main display can
// join it, and the paired socket keeps serving reads while EDSM is pending.
func TestG4ECanonicalSystemSearchSharesScheduledLookup(t *testing.T) {
	const name = "Fixture Uncharted"
	const id = "9007199254742999"
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		n := calls.Add(1)
		if r.URL.Scheme != "https" || r.URL.Host != "www.edsm.net" || r.URL.Query().Get("systemName") != name || r.Header.Get("Authorization") != "" || r.URL.Query().Get("commander") != "" {
			t.Errorf("unexpected provider request %s", r.URL)
		}
		if n == 1 && r.URL.Path == "/api-v1/system" {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		raw := `{"name":"` + name + `","id64":` + id + `,"id":77,"coords":{"x":3,"y":4,"z":5},"bodies":[],"stations":[]}`
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})}
	server, owner, paired, remoteURL, _ := g2eFixture(t, client)
	server.legacyTrial = true
	dial := func(client *http.Client, origin string) *websocket.Conn {
		t.Helper()
		conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(origin, "http")+"/?compat=g4a", &websocket.DialOptions{
			HTTPClient: client, HTTPHeader: http.Header{"Origin": {origin}},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.CloseNow() })
		return conn
	}
	send := func(c *websocket.Conn, id, rpc string, args map[string]any) {
		t.Helper()
		payload, err := json.Marshal(map[string]any{"requestId": id, "name": rpc, "message": args})
		if err != nil {
			t.Fatal(err)
		}
		if err = c.Write(ctx, websocket.MessageText, payload); err != nil {
			t.Fatal(err)
		}
	}
	await := func(c *websocket.Conn, id string) map[string]json.RawMessage {
		t.Helper()
		for {
			_, raw, err := c.Read(ctx)
			if err != nil {
				t.Fatalf("waiting for %s: %v", id, err)
			}
			var r map[string]json.RawMessage
			if json.Unmarshal(raw, &r) == nil && string(r["requestId"]) == `"`+id+`"` {
				return r
			}
		}
	}
	query := map[string]any{"name": name}
	main := dial(owner, server.URL())
	viewer := dial(paired, remoteURL)
	if r := rpcMessage(t, ctx, viewer, "setGoCommunityEnabled", map[string]any{"enabled": true}); !strings.Contains(string(r["error"]), launcherOnlyError) {
		t.Fatalf("paired display changed consent: %s", r["error"])
	}
	if r := rpcMessage(t, ctx, viewer, "lookupGoSystem", query); len(r["error"]) != 0 || calls.Load() != 0 {
		t.Fatalf("looked up without consent: %s (%d requests)", r["error"], calls.Load())
	}
	grantEDSMLookups(t, server) // 21 December: EDSM public reference's Read permission (previously only SetEnabled)
	if r := rpcMessage(t, ctx, viewer, "getGoSystem", query); len(r["error"]) != 0 || calls.Load() != 0 {
		t.Fatalf("passive cache read requested provider data: %s (%d requests)", r["error"], calls.Load())
	}
	send(viewer, "paired-lookup", "lookupGoSystem", query)
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("paired search did not start in the shared scheduler")
	}
	send(main, "main-lookup", "lookupGoSystem", query)
	send(main, "cache-while-main-pending", "getGoSystem", query)
	send(viewer, "cache-while-paired-pending", "getGoSystem", query)
	for _, r := range []map[string]json.RawMessage{await(main, "cache-while-main-pending"), await(viewer, "cache-while-paired-pending")} {
		if len(r["error"]) != 0 || calls.Load() != 1 {
			t.Fatalf("pending provider work blocked gameplay reads: %s (%d requests)", r["error"], calls.Load())
		}
	}
	close(release)
	for _, r := range []map[string]json.RawMessage{await(main, "main-lookup"), await(viewer, "paired-lookup")} {
		var v systemLookupView
		if err := json.Unmarshal(r["message"], &v); err != nil || len(r["error"]) != 0 || v.Point.Address != id || v.Point.Coordinates == nil || *v.Point.Coordinates != [3]float64{3, 4, 5} {
			t.Fatalf("missing verified named result: %s %s", r["message"], r["error"])
		}
	}
	if calls.Load() != 3 {
		t.Fatalf("shared fallback made %d outbound requests", calls.Load())
	}
	if r := rpcMessage(t, ctx, main, "lookupGoSystem", query); !strings.Contains(string(r["message"]), id) || calls.Load() != 3 {
		t.Fatalf("main failed to reuse shared cache: %s (%d requests)", r["message"], calls.Load())
	}
}
