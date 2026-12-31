package lannet

import (
	"errors"
	"net"
	"os"
	"strings"
	"syscall"
	"testing"
)

// win builds an adapter as the Windows enumerator reports it.
func win(name, description, platform, address string, gateway bool) Interface {
	return Interface{Name: name, Description: description, Address: address, Prefix: 24, Gateway: gateway, Kind: adapterKind(name, description, platform)}
}

// 21 December (clean-installation physical test): Get-NetIPConfiguration on the
// maintainer's gaming PC listed vEthernet (Default Switch) 172.28.64.1 first,
// Wi-Fi 192.168.1.203 with the default gateway, and a Bluetooth network at
// 169.254.61.122. The Wi-Fi adapter is recommended; the Hyper-V switch is
// listed but never chosen automatically; the link-local address is left out.
func TestTheGamingPCsWiFiIsRecommendedOverHyperV(t *testing.T) {
	ranked := Rank([]Interface{
		win("vEthernet (Default Switch)", "Hyper-V Virtual Ethernet Adapter", "ethernet", "172.28.64.1", false),
		win("Wi-Fi", "Intel(R) Wi-Fi 6 AX201 160MHz", "wifi", "192.168.1.203", true),
		win("Bluetooth hálózati kapcsolat", "Bluetooth Device (Personal Area Network)", "ethernet", "169.254.61.122", false),
	})
	if len(ranked) != 2 || ranked[0].Name != "Wi-Fi" || !ranked[0].Recommended || ranked[1].Kind != "virtual" || ranked[1].Recommended {
		t.Fatalf("%+v", ranked)
	}
	chosen, notice, ok := Choose(ranked, "", "")
	if !ok || chosen.Address != "192.168.1.203" || notice != "" {
		t.Fatalf("chosen %+v %q %v", chosen, notice, ok)
	}
}

func TestAdapterRankingAcrossWindowsLayouts(t *testing.T) {
	for _, c := range []struct {
		name        string
		adapters    []Interface
		recommended string // "" for none
		first       string
	}{
		{"wired before wireless", []Interface{
			win("Wi-Fi", "Intel Wi-Fi", "wifi", "192.168.1.20", true),
			win("Ethernet", "Realtek PCIe GbE Family Controller", "ethernet", "192.168.1.10", true),
		}, "Ethernet", "Ethernet"},
		{"a VPN with the default route is not chosen", []Interface{
			win("WireGuard Tunnel", "WireGuard Tunnel", "", "10.6.0.2", true),
			win("Ethernet", "Intel(R) Ethernet Connection", "ethernet", "192.168.0.5", true),
			win("Tailscale", "Tailscale Tunnel", "", "100.64.1.2", true),
		}, "Ethernet", "Ethernet"},
		{"VMware and VirtualBox host-only networks are not chosen", []Interface{
			win("VMware Network Adapter VMnet8", "VMware Virtual Ethernet Adapter for VMnet8", "ethernet", "192.168.159.1", false),
			win("VirtualBox Host-Only Network", "VirtualBox Host-Only Ethernet Adapter", "ethernet", "192.168.56.1", false),
			win("Ethernet 2", "Killer E3100G 2.5 Gigabit Ethernet Controller", "ethernet", "10.0.0.15", true),
		}, "Ethernet 2", "Ethernet 2"},
		{"WSL and Docker switches are not chosen", []Interface{
			win("vEthernet (WSL)", "Hyper-V Virtual Ethernet Adapter #2", "ethernet", "172.20.16.1", false),
			win("vEthernet (Default Switch)", "Hyper-V Virtual Ethernet Adapter", "ethernet", "172.28.64.1", false),
			win("Wi-Fi", "MediaTek Wi-Fi 6 MT7921", "wifi", "192.168.178.40", true),
		}, "Wi-Fi", "Wi-Fi"},
		{"a physical adapter without a gateway beats virtual ones", []Interface{
			win("vEthernet (Default Switch)", "Hyper-V Virtual Ethernet Adapter", "ethernet", "172.28.64.1", false),
			win("Ethernet", "Realtek USB GbE", "ethernet", "192.168.2.2", false),
		}, "", "Ethernet"},
		{"only a Hyper-V external switch carries the LAN: listed first, chosen by the owner", []Interface{
			win("vEthernet (External)", "Hyper-V Virtual Ethernet Adapter #3", "ethernet", "192.168.1.30", true),
			win("vEthernet (Default Switch)", "Hyper-V Virtual Ethernet Adapter", "ethernet", "172.28.64.1", false),
		}, "", "vEthernet (External)"},
		{"no private address", []Interface{
			win("Ethernet", "Intel Ethernet", "ethernet", "203.0.113.4", true),
		}, "", ""},
	} {
		ranked := Rank(c.adapters)
		first, recommended := "", ""
		if len(ranked) > 0 {
			first = ranked[0].Name
		}
		for _, it := range ranked {
			if it.Recommended {
				if recommended != "" {
					t.Fatalf("%s: two recommended", c.name)
				}
				recommended = it.Name
			}
		}
		if first != c.first || recommended != c.recommended {
			t.Fatalf("%s: first %q recommended %q (%+v)", c.name, first, recommended, ranked)
		}
		if _, _, ok := Choose(ranked, "", ""); ok != (c.recommended != "") {
			t.Fatalf("%s: chosen without a recommendation", c.name)
		}
	}
}

// The saved adapter is followed by name through an address change; a
// missing adapter or address is reported and nothing else is chosen.
func TestSavedInterfaceIsFollowedOrReported(t *testing.T) {
	ranked := Rank([]Interface{
		win("Wi-Fi", "Intel Wi-Fi", "wifi", "192.168.1.204", true),
		win("vEthernet (Default Switch)", "Hyper-V Virtual Ethernet Adapter", "ethernet", "172.28.64.1", false),
	})
	if it, notice, ok := Choose(ranked, "Wi-Fi", "192.168.1.203"); !ok || it.Address != "192.168.1.204" || !strings.Contains(notice, "changed from 192.168.1.203 to 192.168.1.204") {
		t.Fatalf("address change: %+v %q", it, notice)
	}
	if it, _, ok := Choose(ranked, "vEthernet (Default Switch)", "172.28.64.1"); !ok || it.Name != "vEthernet (Default Switch)" {
		t.Fatal("an explicit choice of a virtual adapter is kept")
	}
	if _, notice, ok := Choose(ranked, "Ethernet", "192.168.1.10"); ok || !strings.Contains(notice, "Ethernet is not available") {
		t.Fatalf("missing adapter: %q", notice)
	}
	// The maintainer's upgraded profile: the previous version saved the
	// Hyper-V address it had preselected. Wi-Fi is preselected instead.
	if it, notice, ok := Choose(ranked, "", "172.28.64.1"); !ok || it.Name != "Wi-Fi" || !strings.Contains(notice, "last used 172.28.64.1 on vEthernet (Default Switch)") {
		t.Fatalf("legacy virtual address: %+v %q", it, notice)
	}
	if it, notice, ok := Choose(ranked, "", "192.168.1.204"); !ok || it.Name != "Wi-Fi" || notice != "" {
		t.Fatal("a saved physical address from an older version is kept")
	}
	// Two addresses on one adapter: the saved one is kept.
	two := Rank([]Interface{
		win("Ethernet", "Intel Ethernet", "ethernet", "192.168.1.10", true),
		win("Ethernet", "Intel Ethernet", "ethernet", "192.168.1.11", true),
	})
	if it, notice, ok := Choose(two, "Ethernet", "192.168.1.11"); !ok || it.Address != "192.168.1.11" || notice != "" {
		t.Fatalf("second address: %+v %q", it, notice)
	}
	if _, notice, ok := Choose(ranked, "", "192.168.1.203"); ok || !strings.Contains(notice, "not assigned") {
		t.Fatalf("missing address: %q", notice)
	}
}

func TestAdapterKindWordMatching(t *testing.T) {
	for name, want := range map[string]string{"Ethernet": "ethernet", "Tuning Adapter": "ethernet", "OpenVPN TAP-Windows6": "vpn", "br-1a2b3c": "virtual", "docker0": "virtual", "enp3s0": "ethernet"} {
		if got := adapterKind(name, "", "ethernet"); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestBindAdvice(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{syscall.Errno(wsaEADDRINUSE), "already in use"},
		{syscall.EADDRINUSE, "already in use"},
		{errors.New("listen tcp4 192.168.1.203:3443: bind: Only one usage of each socket address (protocol/network address/port) is normally permitted."), "already in use"},
		{syscall.Errno(wsaEADDRNOTAVAIL), "no longer assigned"},
		{errors.New("bind: The requested address is not valid in its context."), "no longer assigned"},
		{syscall.Errno(wsaEACCES), "excludedportrange"},
		{errors.New("bind: An attempt was made to access a socket in a way forbidden by its access permissions."), "excludedportrange"},
		{errors.New("something else"), "Cannot listen on 192.168.1.203 port 3443: listen tcp4: bind: something else"},
	} {
		wrapped := &net.OpError{Op: "listen", Net: "tcp4", Err: &os.SyscallError{Syscall: "bind", Err: c.err}}
		if got := BindAdvice(wrapped, "192.168.1.203", 3443); !strings.Contains(got, c.want) {
			t.Errorf("%v: %s", c.err, got)
		}
	}
}
