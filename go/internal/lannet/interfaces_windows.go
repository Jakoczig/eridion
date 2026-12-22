package lannet

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// platform (Windows): GetAdaptersAddresses gives each adapter's
// friendly name ("Wi-Fi", "vEthernet (Default Switch)"), description, type,
// state and gateways.
func platform() []Interface {
	out := []Interface{}
	size := uint32(16 << 10)
	var buf []byte
	for attempt := 0; attempt < 3; attempt++ {
		buf = make([]byte, size)
		err := windows.GetAdaptersAddresses(windows.AF_INET, windows.GAA_FLAG_INCLUDE_GATEWAYS|windows.GAA_FLAG_INCLUDE_PREFIX, 0, (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])), &size)
		if err == nil {
			break
		}
		if err != windows.ERROR_BUFFER_OVERFLOW {
			return out
		}
		buf = nil
	}
	if buf == nil {
		return out
	}
	for a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); a != nil; a = a.Next {
		if a.OperStatus != windows.IfOperStatusUp || a.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK {
			continue
		}
		name := windows.UTF16PtrToString(a.FriendlyName)
		description := windows.UTF16PtrToString(a.Description)
		platform := ""
		switch a.IfType {
		case windows.IF_TYPE_ETHERNET_CSMACD:
			platform = "ethernet"
		case windows.IF_TYPE_IEEE80211:
			platform = "wifi"
		case windows.IF_TYPE_PPP, windows.IF_TYPE_TUNNEL:
			platform = "vpn"
		}
		gateway := a.FirstGatewayAddress != nil
		for u := a.FirstUnicastAddress; u != nil; u = u.Next {
			ip := u.Address.IP()
			if ip == nil || ip.To4() == nil {
				continue
			}
			out = append(out, Interface{Name: name, Description: description, Address: ip.String(), Prefix: int(u.OnLinkPrefixLength), Gateway: gateway, Kind: adapterKind(name, description, platform)})
		}
	}
	return out
}
