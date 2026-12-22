//go:build !windows

package lannet

import (
	"bufio"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// platform (Linux and others): net.Interfaces with the default
// route's interface from /proc/net/route and the kind from sysfs.
func platform() []Interface {
	gateway := map[string]bool{}
	if f, err := os.Open("/proc/net/route"); err == nil {
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			fields := strings.Fields(scanner.Text())
			if len(fields) > 2 && fields[1] == "00000000" && fields[2] != "00000000" {
				gateway[fields[0]] = true
			}
		}
		f.Close()
	}
	out := []Interface{}
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		platform := ""
		sys := filepath.Join("/sys/class/net", iface.Name)
		if _, err := os.Stat(filepath.Join(sys, "wireless")); err == nil {
			platform = "wifi"
		} else if _, err := os.Stat(filepath.Join(sys, "device")); err == nil {
			platform = "ethernet"
		} else if _, err := os.Stat(sys); err == nil {
			platform = "virtual" // no backing device
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			ip, subnet, err := net.ParseCIDR(addr.String())
			if err != nil || ip.To4() == nil {
				continue
			}
			prefix, _ := subnet.Mask.Size()
			out = append(out, Interface{Name: iface.Name, Address: ip.String(), Prefix: prefix, Gateway: gateway[iface.Name], Kind: adapterKind(iface.Name, "", platform)})
		}
	}
	return out
}
