package lannet

import (
	"net"
	"sort"
	"strings"
)

// LAN interface selection (21 December clean-installation physical test: the launcher
// offered the Hyper-V "vEthernet (Default Switch)" address 172.28.64.1
// first, so a secondary display could not connect to the gaming PC on its
// Wi-Fi address).
//
// Adapters are listed by their friendly name with their private IPv4
// address, kind and whether they carry the default gateway. The connected
// physical adapter (Ethernet or Wi-Fi) with the default gateway is
// recommended; virtual, VPN and container adapters are never chosen
// automatically, and nothing is chosen when only those exist. The owner can
// choose any listed adapter explicitly. The server still binds to exactly
// one private address and serves only that address's subnet.

// Interface is one adapter address the server could bind to.
type Interface struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Address     string `json:"address"`
	Prefix      int    `json:"prefix"`
	Gateway     bool   `json:"gateway"`
	Kind        string `json:"kind"` // ethernet, wifi, virtual, vpn, other
	Recommended bool   `json:"recommended"`
}

// adapterKind classifies an adapter from its name and description (and the
// platform's own type, already mapped to ethernet or wifi when known).
func adapterKind(name, description, platform string) string {
	text := strings.ToLower(name + " " + description)
	for _, v := range []string{"vpn", "wireguard", "wintun", "tailscale", "zerotier", "openvpn", "tap-windows", "tap adapter", "nordlynx", "proton", "anyconnect", "fortinet", "globalprotect", "ppp", "tun"} {
		if containsWord(text, v) {
			return "vpn"
		}
	}
	for _, v := range []string{"vethernet", "hyper-v", "virtual", "vmware", "virtualbox", "vbox", "wsl", "docker", "veth", "virbr", "br-", "vmnet", "loopback", "npcap", "bluetooth", "lxc", "podman", "cni", "flannel", "kube"} {
		if containsWord(text, v) {
			return "virtual"
		}
	}
	if platform != "" {
		return platform
	}
	return "other"
}

// containsWord matches v at a word start; a keyword of three letters or
// fewer must also end the word, digits aside (so "tun" matches "tun0" but
// not "tuning").
func containsWord(text, v string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], v)
		if j < 0 {
			return false
		}
		at := i + j
		end := at + len(v)
		if (at == 0 || !isLetter(text[at-1])) && (len(v) > 3 || end == len(text) || text[end] < 'a' || text[end] > 'z') {
			return true
		}
		i = at + 1
	}
}

func isLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' }

func physicalKind(kind string) bool { return kind == "ethernet" || kind == "wifi" || kind == "other" }

// Rank keeps private, non-link-local IPv4 addresses and orders
// them: physical adapters with the default gateway first, then other
// physical adapters, then virtual and VPN adapters; it marks the first
// physical adapter with the gateway as recommended.
func Rank(list []Interface) []Interface {
	out := []Interface{}
	for _, it := range list {
		ip := net.ParseIP(it.Address)
		if ip == nil || ip.To4() == nil || !ip.IsPrivate() || ip.IsLinkLocalUnicast() {
			continue
		}
		it.Recommended = false
		out = append(out, it)
	}
	rank := func(it Interface) int {
		switch {
		case physicalKind(it.Kind) && it.Gateway:
			return 0
		case physicalKind(it.Kind):
			return 1
		case it.Gateway:
			return 2
		}
		return 3
	}
	kindRank := map[string]int{"ethernet": 0, "wifi": 1, "other": 2, "vpn": 3, "virtual": 4}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := rank(out[i]), rank(out[j]); a != b {
			return a < b
		}
		if a, b := kindRank[out[i].Kind], kindRank[out[j].Kind]; a != b {
			return a < b
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > 0 && physicalKind(out[0].Kind) && out[0].Gateway {
		out[0].Recommended = true
	}
	return out
}

// Choose resolves the interface to bind: the saved adapter by
// name (following an address change), otherwise the saved address, and
// only when nothing was saved the recommended adapter. notice explains a
// change; ok is false when the saved adapter is gone or nothing is
// recommended (the owner chooses).
func Choose(list []Interface, savedName, savedAddress string) (Interface, string, bool) {
	if savedName != "" {
		found := -1
		for i, it := range list {
			if it.Name == savedName && (found < 0 || it.Address == savedAddress) {
				found = i
			}
		}
		if found < 0 {
			return Interface{}, "The saved network adapter " + savedName + " is not available. Connect it, or choose another adapter and enable the remote display server again.", false
		}
		it := list[found]
		if savedAddress != "" && it.Address != savedAddress {
			return it, "The address of " + it.Name + " changed from " + savedAddress + " to " + it.Address + "; displays use the new address.", true
		}
		return it, "", true
	}
	if savedAddress != "" {
		for _, it := range list {
			if it.Address != savedAddress {
				continue
			}
			// Versions before the 21 December clean-installation round saved only the address and
			// preselected the first private address, which was often a
			// Hyper-V or WSL switch. A saved virtual or VPN address gives way
			// to the recommended adapter; enabling stays explicit.
			if !physicalKind(it.Kind) {
				for _, best := range list {
					if best.Recommended {
						return best, "The remote display server last used " + savedAddress + " on " + it.Name + ", a " + it.Kind + " adapter that other devices usually cannot reach. " + best.Name + " (" + best.Address + ") is preselected instead; check it before enabling.", true
					}
				}
			}
			return it, "", true
		}
		return Interface{}, "The saved address " + savedAddress + " is not assigned to this PC any more. Choose an adapter and enable the remote display server again.", false
	}
	for _, it := range list {
		if it.Recommended {
			return it, "", true
		}
	}
	return Interface{}, "", false
}

// Interfaces lists and ranks this computer's adapters.
func Interfaces() []Interface { return Rank(platform()) }
