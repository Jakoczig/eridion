package webapp

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestLANDisplaysConnectWithoutPairingAndStopImmediately(t *testing.T) {
	var address string
	ifaces, _ := net.Interfaces()
findAddress:
	for _, iface := range ifaces {
		items, _ := iface.Addrs()
		for _, item := range items {
			ip, _, _ := net.ParseCIDR(item.String())
			if _, err := privateLAN(ip.String()); err == nil {
				address = ip.String()
				break findAddress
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
	legacyFiles := map[string][]byte{
		"remote.json":     []byte(`{"legacyDevices":"retained"}`),
		"tls.json":        []byte(`{"legacyCertificate":"retained"}`),
		"tls.initialized": []byte("retained"),
	}
	for name, data := range legacyFiles {
		if err := privatefs.Write(dir, name, data); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	s, err := StartLocalWithOptions(ctx, fixtureFS(), Options{StorageDir: dir, LANRemote: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	owner := ownerClient(t, s)
	if result := ownerAction(t, s, owner, map[string]any{"action": "status"}); string(result["enabled"]) != "false" {
		t.Fatal("LAN enabled by default")
	}
	probe, err := net.Listen("tcp4", net.JoinHostPort(address, "0"))
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	probe.Close()
	result := ownerAction(t, s, owner, map[string]any{"action": "enable", "address": address, "port": port})
	origin := "http://" + net.JoinHostPort(address, strconv.Itoa(port))
	if string(result["url"]) != strconv.Quote(origin) || string(result["lan"]) != "true" {
		t.Fatalf("expected LAN bound exactly to %s, got %s", origin, result["url"])
	}
	dialer := &net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(address)}}
	client := &http.Client{Transport: &http.Transport{DialContext: dialer.DialContext}, Timeout: time.Second}
	t.Cleanup(client.CloseIdleConnections)
	for _, check := range []struct{ name, method, path, host, header, value string }{
		{"host", "GET", "/", "localhost", "", ""},
		{"origin on static file", "GET", "/", "", "Origin", "http://other.invalid"},
		{"origin on session", "POST", "/auth/session", "", "Origin", "http://other.invalid"},
		{"fetch site", "GET", "/", "", "Sec-Fetch-Site", "cross-site"},
		{"forwarded", "GET", "/", "", "Forwarded", "for=192.168.10.2"},
		{"pair", "POST", "/auth/pair", "", "Origin", origin},
		{"launcher", "GET", "/launcher", "", "", ""},
		{"control", "POST", "/owner/remote", "", "Origin", origin},
	} {
		t.Run(check.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(ctx, check.method, origin+check.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			if check.host != "" {
				req.Host = check.host
			}
			if check.header != "" {
				req.Header.Set(check.header, check.value)
			}
			res, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != http.StatusForbidden {
				t.Fatalf("status %d, want forbidden", res.StatusCode)
			}
		})
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+"/auth/session", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", origin)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var session map[string]any
	err = json.NewDecoder(res.Body).Decode(&session)
	res.Body.Close()
	if err != nil || res.StatusCode != 200 || session["role"] != "viewer" || len(res.Cookies()) != 0 {
		t.Fatalf("unexpected session %v %v", res.StatusCode, session)
	}
	wsURL := "ws:" + strings.TrimPrefix(origin, "http:") + "/?scope=launcher"
	c, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Origin": {origin}}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	// runG4FGameAction and copyGoItineraryNext left this list with the G4I
	// paired-parity mandate (item 8); TestPairedDisplayGameplayParity covers them.
	for _, name := range []string{"getGoProviders", "setGoProviderCredential", "queryGoHistory", "getG4FAstronomyCache", "exportGoItinerary"} {
		if err := wsjson.Write(ctx, c, map[string]any{"name": name, "requestId": name, "message": map[string]any{}}); err != nil {
			t.Fatal(err)
		}
		for {
			var response map[string]any
			if err := wsjson.Read(ctx, c, &response); err != nil {
				t.Fatal(err)
			}
			if response["requestId"] != name {
				continue
			}
			if response["error"] == nil {
				t.Fatalf("LAN accessed %s", name)
			}
			break
		}
	}
	s.accountSwitched("SYNTHETIC-LAN-A")
	s.accountSwitched("SYNTHETIC-LAN-B")
	switched, afterSwitch := context.WithTimeout(ctx, time.Second)
	_, _, readErr := c.Read(switched)
	withinDeadline := switched.Err() == nil
	afterSwitch()
	if readErr == nil || !withinDeadline {
		t.Fatalf("LAN socket survived a commander switch: %v", readErr)
	}
	c, _, err = websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Origin": {origin}}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	if reply := rpcWithMessage(t, ctx, c, "hostInfo", nil); len(reply["error"]) != 0 {
		t.Fatalf("LAN could not reconnect after commander switch: %s", reply["error"])
	}
	// AUD-07: LAN reads only the operation histories behind canonical pages.
	for kind, local := range map[string]bool{"trades": true, "mining-sales": true, "markets": true, "commodities": true, "powerplay": true, "module-events": true, "goals": false, "carrier-history": false, "fleet": false} {
		reply := rpcWithMessage(t, ctx, c, "getGoOperations", map[string]any{"kind": kind, "limit": 100})
		if denied := strings.Contains(string(reply["error"]), "main display"); denied != local {
			t.Fatalf("LAN %s history: denied=%v reply=%s", kind, denied, reply["error"])
		}
	}
	for range 3 {
		peer, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Origin": {origin}}})
		if err != nil {
			t.Fatal(err)
		}
		defer peer.CloseNow()
		if reply := rpcWithMessage(t, ctx, peer, "hostInfo", map[string]any{}); len(reply["error"]) != 0 {
			t.Fatalf("allowed LAN display: %s", reply["error"])
		}
	}
	if excess, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Origin": {origin}}}); err == nil {
		defer excess.CloseNow()
		wait, stop := context.WithTimeout(ctx, time.Second)
		defer stop()
		if _, _, err := excess.Read(wait); err == nil || wait.Err() != nil {
			t.Fatalf("fifth display from one peer was not closed: %v", err)
		}
	}
	if result := ownerAction(t, s, owner, map[string]any{"action": "disable"}); string(result["enabled"]) != "false" {
		t.Fatal("launcher did not disable LAN")
	}
	wait, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	if _, _, err := c.Read(wait); err == nil || wait.Err() != nil {
		t.Fatalf("LAN socket did not disconnect: %v", err)
	}
	for name, original := range legacyFiles {
		saved, err := privatefs.Read(dir, name)
		if err != nil || !bytes.Equal(saved, original) {
			t.Fatalf("legacy file %s changed", name)
		}
	}
	if response, err := client.Get(origin + "/"); err == nil {
		response.Body.Close()
		t.Fatal("disabled LAN listener accepted HTTP")
	}
}

func TestLANReadsG4FSettingsAndRequiresReenableAfterInterruptedRun(t *testing.T) {
	dir := t.TempDir()
	if err := privatefs.Prepare(dir); err != nil {
		t.Fatal(err)
	}
	old := `{"version":2,"enabled":true,"active":true,"address":"192.168.10.2","port":7000,"devices":null,"account":"` + strings.Repeat("d", 64) + `"}`
	if err := privatefs.Write(dir, "lan-remote.json", []byte(old)); err != nil {
		t.Fatal(err)
	}
	s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: dir, LANRemote: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	status := ownerAction(t, s, ownerClient(t, s), map[string]any{"action": "status"})
	if string(status["recoveryRequired"]) != "false" || string(status["enabled"]) != "false" || string(status["address"]) != `"192.168.10.2"` || string(status["port"]) != "7000" || !strings.Contains(string(status["notice"]), "ended unexpectedly") {
		t.Fatalf("failed to migrate interrupted LAN settings: %v", status)
	}
	raw, err := privatefs.Read(dir, "lan-remote.json")
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]json.RawMessage
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if string(saved["active"]) != "false" || string(saved["enabled"]) != "false" || saved["account"] != nil || saved["devices"] != nil {
		t.Fatalf("unexpected persisted LAN endpoint: %s", raw)
	}
}

// G4I consolidated item 8 (maintainer mandate on PR #43): authenticated LAN
// displays have the main display's gameplay controls, host playback
// included. This test previously asserted the opposite; it now pins the
// authorized parity, and that files written on the gaming PC (exports) and
// launcher administration stay off LAN displays.
func TestLANControlsHostPlaybackLikeTheMainDisplay(t *testing.T) {
	lan := socketPrincipal{role: "viewer", scope: scopeViewer, lan: true}
	for _, name := range []string{"systemMediaTransport", "runG4FGameAction", "getG4FGameControls", "copyGoSystem", "copyGoItineraryNext",
		"importGoItinerary", "editGoItinerary", "deleteGoItinerary", "setGoRouteLifecycle", "startGoSpanshPlan", "activateGoSpanshPlan",
		"confirmGoOrganicSale", "saveEngineeringWishlist", "getGoSaleLinks"} {
		if !rpcAllowed(lan, name) {
			t.Fatalf("LAN display denied gameplay control %s", name)
		}
	}
	for _, name := range []string{"exportGoItinerary", "exportGoOperations", "exportGoBGSTally", "exportG4FLocalActivity", "getGoBGSTally",
		"setG4FGameSettings", "cancelG4FGameAction", "getGoDiagnostics", "setGoProviderCredential", "setGoCompanion"} {
		if rpcAllowed(lan, name) {
			t.Fatalf("LAN display reached %s", name)
		}
	}
	if !rpcAllowed(socketPrincipal{role: "viewer", scope: scopeViewer}, "systemMediaTransport") {
		t.Fatal("legacy paired playback control changed")
	}
}

func TestLANPeerBoundary(t *testing.T) {
	_, subnet, _ := net.ParseCIDR("192.168.10.0/24")
	for _, peer := range []string{"192.168.11.3:8000", "127.0.0.1:8000", "[::1]:8000", "1.1.1.1:8000"} {
		if allowedLANClient(peer, subnet) != "" {
			t.Fatal(peer)
		}
	}
	if allowedLANClient("192.168.10.4:8000", subnet) != "192.168.10.4" {
		t.Fatal("same subnet declined")
	}
}
