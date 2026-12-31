package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/cookiejar"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"github.com/coder/websocket"
)

// lanParityFixture starts a host with a LAN display enabled on a private
// interface and a fake game input; it skips without a private IPv4 address.
func lanParityFixture(t *testing.T) (s *Server, lanDial func() *websocket.Conn, input *noPhysicalInput, disable func()) {
	t.Helper()
	var address string
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		items, _ := iface.Addrs()
		for _, item := range items {
			ip, _, _ := net.ParseCIDR(item.String())
			if _, err := privateLAN(ip.String()); err == nil && address == "" {
				address = ip.String()
			}
		}
	}
	if address == "" {
		t.Skip("no private IPv4 interface")
	}
	dir := t.TempDir()
	if err := privatefs.Prepare(dir); err != nil {
		t.Fatal(err)
	}
	s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: dir, LANRemote: true, LegacyTrial: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	owner := ownerClient(t, s)
	probe, err := net.Listen("tcp4", net.JoinHostPort(address, "0"))
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	probe.Close()
	ownerAction(t, s, owner, map[string]any{"action": "enable", "address": address, "port": port})
	origin := "http://" + net.JoinHostPort(address, strconv.Itoa(port))
	dialer := &net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(address)}}
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Transport: &http.Transport{DialContext: dialer.DialContext}, Timeout: 2 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	lanPair(t, s, owner, client, origin)
	input = &noPhysicalInput{}
	s.gameControls = gamecontrol.New(input, nil, func() gamecontrol.Snapshot {
		return gamecontrol.Snapshot{Epoch: s.account.current(), Commander: "Fixture", Session: "Synthetic", System: "9007199254740993", Ready: true, StatusAt: time.Now()}
	}, gamecontrol.Config{}, gamecontrol.Bindings{}, func(gamecontrol.Config) error { return nil })
	t.Cleanup(s.gameControls.Cancel)
	lanDial = func() *websocket.Conn {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		c, _, err := websocket.Dial(ctx, "ws:"+strings.TrimPrefix(origin, "http:")+"/?compat=g4a", &websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Origin": {origin}}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.CloseNow() })
		return c
	}
	disable = func() { ownerAction(t, s, owner, map[string]any{"action": "disable"}) }
	return s, lanDial, input, disable
}

// call sends one request with its own ID and waits for that reply, without
// failing the test from another goroutine.
func call(ctx context.Context, c *websocket.Conn, id, name string, msg any) (map[string]json.RawMessage, error) {
	raw, _ := json.Marshal(map[string]any{"requestId": id, "name": name, "message": msg})
	if err := c.Write(ctx, websocket.MessageText, raw); err != nil {
		return nil, err
	}
	for {
		_, b, err := c.Read(ctx)
		if err != nil {
			return nil, err
		}
		var v map[string]json.RawMessage
		if json.Unmarshal(b, &v) != nil {
			return nil, errors.New("frame")
		}
		if string(v["requestId"]) == strconv.Quote(id) {
			return v, nil
		}
	}
}

func controlView(t *testing.T, ctx context.Context, c *websocket.Conn, id string) gamecontrol.View {
	t.Helper()
	reply, err := call(ctx, c, id, "getG4FGameControls", nil)
	var v gamecontrol.View
	if err != nil || json.Unmarshal(reply["message"], &v) != nil {
		t.Fatalf("control view: %v %v", err, reply)
	}
	return v
}

// G4I consolidated item 8: an authenticated LAN display has the main
// display's gameplay controls: one host ticket, one host-wide operation,
// exactly once per request ID, and immediate cancellation when its
// authorization ends. Launcher administration stays launcher-only.
func TestPairedDisplayGameplayParity(t *testing.T) {
	s, lanDial, input, disable := lanParityFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	main, lan, launcher := dialScoped(t, s, ""), lanDial(), dialScoped(t, s, scopeLauncher)

	// Launcher-only configuration stays out of every gameplay display.
	for _, name := range []string{"setG4FGameSettings", "getG4FGameSettings", "cancelG4FGameAction", "getGoDiagnostics", "setGoProviderCredential", "setGoCompanion"} {
		if reply, err := call(ctx, lan, "deny-"+name, name, map[string]any{}); err != nil || len(reply["error"]) == 0 {
			t.Fatalf("LAN reached launcher method %s: %v %v", name, err, reply)
		}
	}
	if reply, _ := call(ctx, launcher, "configure", "setG4FGameSettings", map[string]any{"enabled": true, "gearKey": "Key_L", "lightsKey": "Key_K", "nightVisionKey": "Key_N"}); len(reply["error"]) != 0 {
		t.Fatalf("launcher opt-in failed: %s", reply["error"])
	}
	mv, lv := controlView(t, ctx, main, "view-main"), controlView(t, ctx, lan, "view-lan")
	if lv.Reason != "" || !lv.Supported || !lv.CanToggleGear || !lv.CanToggleLights || !lv.CanToggleNightVision || lv.Ticket == "" || lv.Ticket != mv.Ticket {
		t.Fatalf("LAN controls differ from the main display: lan %+v main %+v", lv, mv)
	}

	// Simultaneous actions from both displays: exactly one operation runs.
	var wg sync.WaitGroup
	results := make([]map[string]json.RawMessage, 2)
	for i, c := range []*websocket.Conn{main, lan} {
		wg.Add(1)
		go func(i int, c *websocket.Conn) {
			defer wg.Done()
			results[i], _ = call(ctx, c, "arm", "runG4FGameAction", map[string]any{"id": "simultaneous-" + strconv.Itoa(i) + "-action", "action": gamecontrol.Lights, "ticket": lv.Ticket, "acknowledge": true})
		}(i, c)
	}
	wg.Wait()
	armed, refused := 0, 0
	for _, r := range results {
		switch {
		case strings.Contains(string(r["message"]), "waiting_focus"):
			armed++
		case len(r["error"]) != 0:
			refused++
		}
	}
	if armed != 1 || refused != 1 {
		t.Fatalf("simultaneous actions: %d armed, %d refused: %v", armed, refused, results)
	}

	// Revocation during the armed action (the launcher turns LAN off): the
	// LAN connection ends and its action is cancelled without input.
	s.gameControls.Cancel()
	waitOperation(t, ctx, main, "cancelled")
	fresh := controlView(t, ctx, lan, "fresh")
	if reply, _ := call(ctx, lan, "arm-lan", "runG4FGameAction", map[string]any{"id": "lan-night-vision-1", "action": gamecontrol.NightVision, "ticket": fresh.Ticket, "acknowledge": true}); !strings.Contains(string(reply["message"]), "waiting_focus") {
		t.Fatalf("LAN could not arm night vision: %v", reply)
	}
	// A retried request ID returns the same operation, never a second one.
	if reply, _ := call(ctx, lan, "arm-lan-again", "runG4FGameAction", map[string]any{"id": "lan-night-vision-1", "action": gamecontrol.NightVision, "ticket": fresh.Ticket, "acknowledge": true}); !strings.Contains(string(reply["message"]), "waiting_focus") {
		t.Fatalf("retried request was not the same operation: %v", reply)
	}
	revoked := time.Now()
	disable()
	if op := waitOperation(t, ctx, main, "cancelled"); op.ID != "lan-night-vision-1" || time.Since(revoked) > 2*time.Second {
		t.Fatalf("revocation did not cancel the LAN action promptly: %+v after %s", op, time.Since(revoked))
	}
	input.foreground.Store(true)
	time.Sleep(200 * time.Millisecond)
	if input.taps.Load() != 0 {
		t.Fatal("input sent for a display whose authorization ended")
	}
	// A stale ticket is refused.
	stale := controlView(t, ctx, main, "stale-view")
	if reply, _ := call(ctx, main, "stale", "runG4FGameAction", map[string]any{"id": "stale-ticket-action", "action": gamecontrol.Gear, "ticket": stale.Ticket + "x", "acknowledge": true}); !strings.Contains(string(reply["error"]), "changed") {
		t.Fatalf("stale ticket accepted: %v", reply)
	}
}

func waitOperation(t *testing.T, ctx context.Context, c *websocket.Conn, state string) *gamecontrol.Operation {
	t.Helper()
	for i := 0; ; i++ {
		v := controlView(t, ctx, c, "wait-"+strconv.Itoa(i))
		if v.Operation != nil && v.Operation.State == state {
			return v.Operation
		}
		if i > 200 {
			t.Fatalf("operation never reached %s: %+v", state, v.Operation)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// G4I consolidated item 7: every display copies to the gaming PC's native
// clipboard through the host; success only when that clipboard accepted it.
func TestCopySystemUsesTheHostClipboardFromEveryDisplay(t *testing.T) {
	s, lanDial, _, _ := lanParityFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var copied []string
	var fail atomic.Bool
	var mu sync.Mutex
	s.copyWaypoint = func(name string) error {
		if fail.Load() {
			return errors.New("clipboard busy")
		}
		mu.Lock()
		copied = append(copied, name)
		mu.Unlock()
		return nil
	}
	main, lan := dialScoped(t, s, ""), lanDial()
	for name, c := range map[string]*websocket.Conn{"main": main, "lan": lan} {
		reply, err := call(ctx, c, "copy-"+name, "copyGoSystem", map[string]any{"name": "Colonia " + name})
		if err != nil || !strings.Contains(string(reply["message"]), "gaming PC clipboard") {
			t.Fatalf("%s copy failed: %v %v", name, err, reply)
		}
	}
	mu.Lock()
	if len(copied) != 2 || copied[0] == copied[1] {
		t.Fatalf("host clipboard received %v", copied)
	}
	mu.Unlock()
	fail.Store(true)
	if reply, _ := call(ctx, lan, "copy-fail", "copyGoSystem", map[string]any{"name": "Sol"}); len(reply["error"]) == 0 || len(reply["message"]) != 0 {
		t.Fatalf("a failed native copy was reported as success: %v", reply)
	}
	fail.Store(false)
	for _, bad := range []string{"", " Sol", "Sol\n", "Sol\x07", strings.Repeat("A", 129)} {
		if reply, _ := call(ctx, lan, "copy-bad", "copyGoSystem", map[string]any{"name": bad}); len(reply["error"]) == 0 {
			t.Fatalf("invalid name %q copied", bad)
		}
	}
	// The next waypoint is resolved by the host; without an itinerary there is none.
	if reply, _ := call(ctx, lan, "copy-next", "copyGoSystem", map[string]any{"next": true, "name": "Somewhere"}); len(reply["error"]) == 0 {
		t.Fatalf("next waypoint copied without an itinerary: %v", reply)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(copied) != 2 {
		t.Fatalf("unexpected host clipboard writes: %v", copied)
	}
}
