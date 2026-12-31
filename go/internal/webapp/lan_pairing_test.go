package webapp

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/coder/websocket"
)

func privateTestAddress(t *testing.T) string {
	t.Helper()
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		items, _ := iface.Addrs()
		for _, item := range items {
			ip, _, _ := net.ParseCIDR(item.String())
			if _, err := privateLAN(ip.String()); err == nil {
				return ip.String()
			}
		}
	}
	t.Skip("no private IPv4 interface")
	return ""
}

// 12 December: a LAN display is paired once and stays paired across a host
// restart, reads the selected commander's exploration history, loses access
// when it is revoked, and never sees another commander's data. Launcher and
// credential operations stay refused.
func TestLANPairingPersistsAndIsRevocable(t *testing.T) {
	address := privateTestAddress(t)
	dir, profile := t.TempDir(), t.TempDir()
	raw, err := os.ReadFile(filepath.Join("../../../tests/testdata/g2e", "replay.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "Journal.20260101.01.log"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	start := func() *Server {
		t.Helper()
		s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: profile, JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true,
			LegacyTrial: true, LANRemote: true, Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(fixtureReadyTimeout)
		for v := s.game.Snapshot(); v.ImportInProgress || v.CurrentSystem == ""; v = s.game.Snapshot() {
			if time.Now().After(deadline) {
				t.Fatal("journal replay not ready")
			}
			time.Sleep(5 * time.Millisecond)
		}
		return s
	}
	s := start()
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
	display := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		c := &http.Client{Jar: jar, Transport: &http.Transport{DialContext: dialer.DialContext}, Timeout: 2 * time.Second}
		t.Cleanup(c.CloseIdleConnections)
		return c
	}
	paired, stranger := display(), display()
	lanPair(t, s, owner, paired, origin)
	dial := func(client *http.Client) (*websocket.Conn, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		c, _, err := websocket.Dial(ctx, "ws:"+strings.TrimPrefix(origin, "http:")+"/?compat=g4a", &websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Origin": {origin}}})
		if err == nil {
			t.Cleanup(func() { c.CloseNow() })
		}
		return c, err
	}
	if _, err := dial(stranger); err == nil {
		t.Fatal("an unpaired device connected")
	}
	c, err := dial(paired)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if reply := rpcWithMessage(t, ctx, c, "getG4DExplorationLog", map[string]any{"view": "survey"}); len(reply["error"]) != 0 {
		t.Fatalf("paired display exploration history: %s", reply["error"])
	}
	for _, name := range []string{"getGoProviders", "setGoProviderCredential", "getGoDiagnostics", "queryGoHistory", "exportGoOperations", "getGoAccounts"} {
		if reply := rpcWithMessage(t, ctx, c, name, map[string]any{}); len(reply["error"]) == 0 {
			t.Fatalf("paired display called %s", name)
		}
	}
	devices := func() []map[string]any {
		var list []map[string]any
		_ = json.Unmarshal(ownerAction(t, s, owner, map[string]any{"action": "status"})["devices"], &list)
		return list
	}
	if list := devices(); len(list) != 1 || list[0]["name"] != "Fixture tablet" || list[0]["active"] != true {
		t.Fatalf("devices %v", list)
	}

	// Another commander: the grant follows the host's selection, and the
	// open socket from the previous commander is closed.
	s.accountSwitched("SYNTHETIC-OTHER")
	if !closes(c) {
		t.Fatal("a socket of the previous commander survived")
	}

	// Restart: still paired, nothing to do on the display.
	ownerAction(t, s, owner, map[string]any{"action": "disable"})
	if err = s.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	s = start()
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	owner = ownerClient(t, s)
	ownerAction(t, s, owner, map[string]any{"action": "enable", "address": address, "port": port})
	if status, _, _ := remotePost(t, paired, origin+"/auth/session", origin, nil); status != http.StatusOK {
		t.Fatalf("pairing lost on restart: %d", status)
	}
	if c, err = dial(paired); err != nil {
		t.Fatal(err)
	}

	// Revoked: the open socket closes and the device is refused.
	list := devices()
	if len(list) != 1 {
		t.Fatalf("devices after restart %v", list)
	}
	ownerAction(t, s, owner, map[string]any{"action": "revoke", "deviceId": list[0]["id"]})
	if !closes(c) {
		t.Fatal("a revoked display stayed connected")
	}
	if status, _, _ := remotePost(t, paired, origin+"/auth/session", origin, nil); status != http.StatusUnauthorized {
		t.Fatalf("a revoked display kept its session: %d", status)
	}
	if _, err := dial(paired); err == nil {
		t.Fatal("a revoked display connected")
	}
}

// closes reports whether the server closes c within two seconds; messages
// it pushes meanwhile are read and ignored.
func closes(c *websocket.Conn) bool {
	wait, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	for {
		if _, _, err := c.Read(wait); err != nil {
			return wait.Err() == nil
		}
	}
}
