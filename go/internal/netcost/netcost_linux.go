package netcost

import (
	"context"
	"time"

	"github.com/godbus/dbus/v5"
)

// Current asks NetworkManager on the system bus. Systems without it (for
// example systemd-networkd) report Unknown.
func Current() State {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
	if err != nil {
		return Unknown
	}
	defer conn.Close()
	var value dbus.Variant
	call := conn.Object("org.freedesktop.NetworkManager", "/org/freedesktop/NetworkManager").
		CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", dbus.FlagNoAutoStart, "org.freedesktop.NetworkManager", "Metered")
	if call.Err != nil || call.Store(&value) != nil {
		return Unknown
	}
	metered, ok := value.Value().(uint32)
	if !ok {
		return Unknown
	}
	return fromNetworkManager(metered)
}
