package webapp

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/Jakoczig/eridion/go/internal/lannet"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// realLANAddress returns a private IPv4 address of this machine that the
// LAN listener can bind, or skips.
func realLANAddress(t *testing.T) string {
	t.Helper()
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		items, _ := iface.Addrs()
		for _, item := range items {
			ip, _, _ := net.ParseCIDR(item.String())
			if ip != nil && ip.To4() != nil {
				if _, err := privateLAN(ip.String()); err == nil {
					return ip.String()
				}
			}
		}
	}
	t.Skip("no private IPv4 interface")
	return ""
}

// windowsAdapters models the maintainer's gaming PC (21 December clean-installation physical
// acceptance) around a real address of this machine: Get-NetIPConfiguration
// listed vEthernet (Default Switch) 172.28.64.1 first and Wi-Fi with the
// default gateway second. The Wi-Fi entry carries the real address so the
// listener can bind it.
func windowsAdapters(t *testing.T, wifi string) {
	t.Helper()
	old := lanInterfaces
	lanInterfaces = func() []lannet.Interface {
		return lannet.Rank([]lannet.Interface{
			{Name: "vEthernet (Default Switch)", Description: "Hyper-V Virtual Ethernet Adapter", Address: "172.28.64.1", Prefix: 20, Kind: "virtual"},
			{Name: "Wi-Fi", Description: "Intel(R) Wi-Fi 6 AX201 160MHz", Address: wifi, Prefix: 24, Gateway: true, Kind: "wifi"},
			{Name: "Bluetooth hálózati kapcsolat", Description: "Bluetooth Device (Personal Area Network)", Address: "169.254.61.122", Prefix: 16, Kind: "virtual"},
		})
	}
	t.Cleanup(func() { lanInterfaces = old })
}

func ownerRemoteRaw(t *testing.T, s *Server, client *http.Client, value any) (int, string) {
	t.Helper()
	raw, _ := json.Marshal(value)
	req, _ := http.NewRequest("POST", s.URL()+"/owner/remote", strings.NewReader(string(raw)))
	req.Header.Set("Origin", s.URL())
	req.Header.Set("X-Eridion-Scope", "launcher")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(data)
}

func startLAN(t *testing.T, dir string) *Server {
	t.Helper()
	s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: dir, LANRemote: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	return s
}

func freePort(t *testing.T, address string) int {
	t.Helper()
	probe, err := net.Listen("tcp4", net.JoinHostPort(address, "0"))
	if err != nil {
		t.Fatal(err)
	}
	defer probe.Close()
	return probe.Addr().(*net.TCPAddr).Port
}

// The launcher lists adapters by friendly name, preselects the Wi-Fi with
// the gateway (not the Hyper-V switch listed first), binds only the chosen
// address, and explains bind failures.
func TestLANInterfaceSelectionOnTheGamingPC(t *testing.T) {
	address := realLANAddress(t)
	windowsAdapters(t, address)
	dir := t.TempDir()
	if err := privatefs.Prepare(dir); err != nil {
		t.Fatal(err)
	}
	s := startLAN(t, dir)
	owner := ownerClient(t, s)
	var status struct {
		Interfaces []struct {
			Name, Kind, Address  string
			Gateway, Recommended bool
		}
		Selected        struct{ Name, Address string }
		SelectionNotice string
		Listening       bool
		BindError       string
		Bound           struct {
			Interface, Address, Subnet string
			Port                       int
		}
		URL string
	}
	decode := func(result map[string]json.RawMessage) {
		raw, _ := json.Marshal(result)
		if err := json.Unmarshal(raw, &status); err != nil {
			t.Fatal(err)
		}
	}
	decode(ownerAction(t, s, owner, map[string]any{"action": "status"}))
	if len(status.Interfaces) != 2 || status.Interfaces[0].Name != "Wi-Fi" || !status.Interfaces[0].Recommended || status.Interfaces[1].Kind != "virtual" {
		t.Fatalf("interfaces: %+v", status.Interfaces)
	}
	if status.Selected.Name != "Wi-Fi" || status.Selected.Address != address || status.Listening {
		t.Fatalf("preselection: %+v", status)
	}

	// An adapter that is not connected, and an address that moved.
	if code, body := ownerRemoteRaw(t, s, owner, map[string]any{"action": "enable", "interface": "Ethernet", "port": 3443}); code != 400 || !strings.Contains(body, "Ethernet is not connected") {
		t.Fatalf("missing adapter: %d %s", code, body)
	}
	if code, body := ownerRemoteRaw(t, s, owner, map[string]any{"action": "enable", "interface": "Wi-Fi", "address": "192.168.250.250", "port": 3443}); code != 400 || !strings.Contains(body, "Wi-Fi now has the address "+address) {
		t.Fatalf("moved address: %d %s", code, body)
	}
	// The port is taken by another program.
	busy, err := net.Listen("tcp4", net.JoinHostPort(address, "0"))
	if err != nil {
		t.Fatal(err)
	}
	busyPort := busy.Addr().(*net.TCPAddr).Port
	code, body := ownerRemoteRaw(t, s, owner, map[string]any{"action": "enable", "interface": "Wi-Fi", "address": address, "port": busyPort})
	busy.Close()
	if code != 400 || !strings.Contains(body, "Port "+strconv.Itoa(busyPort)+" is already in use on "+address) {
		t.Fatalf("busy port: %d %s", code, body)
	}
	decode(ownerAction(t, s, owner, map[string]any{"action": "status"}))
	if !strings.Contains(status.BindError, "already in use") || status.Listening {
		t.Fatalf("bind error not reported: %+v", status)
	}

	// The diagnostics name the adapters and the bind error (21 December, clean installation).
	report := s.prereleaseSummary()
	for _, want := range []string{"- LAN display server: off; saved adapter=missing", "bind error: Port " + strconv.Itoa(busyPort) + " is already in use", "adapters: Wi-Fi (wifi, " + address + "/24, gateway=true recommended); vEthernet (Default Switch) (virtual, 172.28.64.1/20, gateway=false)"} {
		if !strings.Contains(report, want) {
			t.Fatalf("diagnostics lack %q:\n%s", want, report)
		}
	}

	port := freePort(t, address)
	decode(ownerAction(t, s, owner, map[string]any{"action": "enable", "interface": "Wi-Fi", "address": address, "port": port}))
	if !status.Listening || status.BindError != "" || status.Bound.Interface != "Wi-Fi" || status.Bound.Address != address || status.Bound.Port != port || status.Bound.Subnet == "" ||
		status.URL != "http://"+net.JoinHostPort(address, strconv.Itoa(port)) {
		t.Fatalf("bound: %+v", status)
	}
	if report := s.prereleaseSummary(); !strings.Contains(report, "- LAN display server: listening on Wi-Fi (wifi) "+address+" port "+strconv.Itoa(port)) || !strings.Contains(report, "bind error: none") {
		t.Fatalf("diagnostics after binding:\n%s", report)
	}
	// Only the chosen address listens: never all interfaces.
	if conn, err := net.Dial("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port))); err == nil {
		conn.Close()
		t.Fatal("the LAN listener accepted a connection on loopback")
	}
	raw, err := privatefs.Read(dir, "lan-remote.json")
	if err != nil || !strings.Contains(string(raw), `"interface":"Wi-Fi"`) || !strings.Contains(string(raw), `"address":"`+address+`"`) {
		t.Fatalf("saved: %s %v", raw, err)
	}
}

// writeLAN saves enabled LAN settings as a cleanly closed earlier run left
// them.
func writeLAN(t *testing.T, dir, name, address string, port int) {
	t.Helper()
	if err := privatefs.Prepare(dir); err != nil {
		t.Fatal(err)
	}
	settings := map[string]any{"version": 3, "enabled": true, "active": false, "address": address, "port": port}
	if name != "" {
		settings["interface"] = name
	}
	raw, _ := json.Marshal(settings)
	if err := privatefs.Write(dir, "lan-remote.json", raw); err != nil {
		t.Fatal(err)
	}
}

func TestLANRestartFollowsTheSavedAdapter(t *testing.T) {
	address := realLANAddress(t)
	windowsAdapters(t, address)

	t.Run("the address changed", func(t *testing.T) {
		dir := t.TempDir()
		port := freePort(t, address)
		writeLAN(t, dir, "Wi-Fi", "192.168.250.250", port)
		s := startLAN(t, dir)
		status := ownerAction(t, s, ownerClient(t, s), map[string]any{"action": "status"})
		if string(status["listening"]) != "true" || !strings.Contains(string(status["url"]), address) || !strings.Contains(string(status["notice"]), "changed from 192.168.250.250 to "+address) {
			t.Fatalf("%s", mustJSON(status))
		}
	})
	t.Run("the adapter is gone", func(t *testing.T) {
		dir := t.TempDir()
		writeLAN(t, dir, "Ethernet", "192.168.250.250", 3443)
		s := startLAN(t, dir)
		status := ownerAction(t, s, ownerClient(t, s), map[string]any{"action": "status"})
		if string(status["listening"]) != "false" || !strings.Contains(string(status["notice"]), "Ethernet is not available") || string(status["selected"]) != "null" && status["selected"] != nil {
			t.Fatalf("%s", mustJSON(status))
		}
	})
	// The maintainer's upgraded profile: the previous version saved the
	// Hyper-V address it had preselected. It is not started again; Wi-Fi is
	// preselected and the owner enables explicitly.
	t.Run("a saved Hyper-V address from an older version", func(t *testing.T) {
		dir := t.TempDir()
		writeLAN(t, dir, "", "172.28.64.1", 3443)
		s := startLAN(t, dir)
		status := ownerAction(t, s, ownerClient(t, s), map[string]any{"action": "status"})
		if string(status["listening"]) != "false" || !strings.Contains(string(status["notice"]), "last used 172.28.64.1 on vEthernet (Default Switch)") ||
			!strings.Contains(string(status["selected"]), `"name":"Wi-Fi"`) {
			t.Fatalf("%s", mustJSON(status))
		}
	})
}

func mustJSON(v any) string { raw, _ := json.Marshal(v); return string(raw) }
