package webapp

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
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
	old := []byte("{\"retained\":true}")
	if err := privatefs.Write(dir, "remote.json", old); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	s, err := StartLocalWithOptions(ctx, fixtureFS(), Options{StorageDir: dir, LANRemote: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	m := s.remote
	m.mu.Lock()
	if m.http != nil {
		t.Fatal("LAN enabled by default")
	}
	err = m.enableLANLocked(address, 0)
	origin := m.url
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	dialer := &net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(address)}}
	client := &http.Client{Transport: &http.Transport{DialContext: dialer.DialContext}, Timeout: time.Second}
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
	c, _, err := websocket.Dial(ctx, "ws:"+strings.TrimPrefix(origin, "http:")+"/?scope=launcher", &websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Origin": {origin}}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	for _, name := range []string{"getGoProviders", "runG4FGameAction", "queryGoHistory", "getG4FAstronomyCache"} {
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
	m.mu.Lock()
	m.stopLocked()
	m.mu.Unlock()
	wait, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	if _, _, err := c.Read(wait); err == nil || wait.Err() != nil {
		t.Fatalf("LAN socket did not disconnect: %v", err)
	}
	saved, err := privatefs.Read(dir, "remote.json")
	if err != nil || !bytes.Equal(saved, old) {
		t.Fatal("legacy settings changed")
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
