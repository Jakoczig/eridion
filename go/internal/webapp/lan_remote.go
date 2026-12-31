package webapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/lannet"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

type lanRemoteSettings struct {
	Version int    `json:"version"`
	Enabled bool   `json:"enabled"`
	Active  bool   `json:"active"`
	Address string `json:"address"`
	Port    int    `json:"port"`
	// Version 3 (G4I, 12 December): paired displays. Each device is paired
	// once with a code from the launcher and is bound to the selected
	// commander like an HTTPS display grant.
	Account string   `json:"account,omitempty"`
	Devices []device `json:"devices,omitempty"`
	// 21 December (clean-installation physical test): the adapter's friendly name, so
	// the choice follows a DHCP address change and an older saved address
	// of a virtual adapter is not reused silently. Optional in version 3.
	Interface string `json:"interface,omitempty"`
}

// lanDeviceCookie holds a paired display's token. The LAN listener is plain
// HTTP, so the cookie cannot carry the Secure attribute; it is HttpOnly and
// same-site only.
const lanDeviceCookie = "eridion_display"

// lanDeviceLifetime keeps a paired display paired across ordinary restarts
// until the player revokes it.
const lanDeviceLifetime = 180 * 24 * time.Hour

// LAN uses its own settings record and leaves previous trust material intact.
func (m *remoteManager) loadLAN() error {
	raw, err := privatefs.Read(m.dir, "lan-remote.json")
	if errors.Is(err, fs.ErrNotExist) {
		m.state = remoteState{Version: 1}
		return nil
	}
	if err != nil {
		return err
	}
	// Versions 1 and 2 had no paired devices (version 2 an account hash and
	// an empty list); version 3 has them.
	var saved lanRemoteSettings
	if json.Unmarshal(raw, &saved) != nil || (saved.Version < 1 || saved.Version > 3) ||
		(saved.Version < 3 && len(saved.Devices) != 0) || len(saved.Devices) > 32 ||
		(saved.Account != "" && len(saved.Account) != 64) || !validInterfaceName(saved.Interface) ||
		(saved.Enabled && (saved.Port < 1024 || saved.Port > 65535 || !validAddress(saved.Address))) {
		return errors.New("invalid LAN settings")
	}
	seen := map[string]bool{}
	for _, d := range saved.Devices {
		if len(d.Hash) != 64 || len(d.ID) != 32 || !validName(d.Name) || seen[d.ID] || (d.Account != "" && len(d.Account) != 64) {
			return errors.New("invalid LAN device")
		}
		seen[d.ID] = true
	}
	m.state = remoteState{Enabled: saved.Enabled, Active: saved.Active, Address: saved.Address, Port: saved.Port, Account: saved.Account, Devices: saved.Devices, Interface: saved.Interface}
	if m.state.Active {
		m.state.Active, m.state.Enabled = false, false
		m.notice = "The previous LAN session ended unexpectedly. Enable the remote display server to resume."
		return m.saveLocked()
	}
	return nil
}

func (m *remoteManager) saveLANLocked() error {
	raw, err := json.Marshal(lanRemoteSettings{Version: 3, Enabled: m.state.Enabled, Active: m.state.Active, Address: m.state.Address, Port: m.state.Port, Account: m.state.Account, Devices: m.state.Devices, Interface: m.state.Interface})
	if err != nil {
		return err
	}
	return privatefs.Write(m.dir, "lan-remote.json", raw)
}

func privateLAN(address string) (*net.IPNet, error) {
	want := net.ParseIP(address)
	if want == nil || want.To4() == nil || !want.IsPrivate() {
		return nil, errors.New("select an assigned private IPv4 interface")
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			ip, subnet, err := net.ParseCIDR(addr.String())
			if err == nil && ip.Equal(want) {
				return subnet, nil
			}
		}
	}
	return nil, errors.New("private IPv4 address is not assigned")
}

// validInterfaceName accepts an adapter's friendly name as Windows and
// Linux report it (empty for settings saved before the 21 December clean-installation round).
func validInterfaceName(name string) bool {
	if len(name) > 256 || !utf8.ValidString(name) {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// lanInterfaces lists the ranked adapters (replaced in tests to model a
// Windows PC's adapters around a real address).
var lanInterfaces = lannet.Interfaces

// userError carries a message the launcher shows as it is.
type userError string

func (e userError) Error() string { return string(e) }

// resolveLAN finds the adapter to bind: the one the owner chose by name
// (and address), or, from an older launcher, the adapter holding the
// address. Nothing is chosen on the owner's behalf here; the launcher
// preselects and the owner confirms.
func resolveLAN(list []lannet.Interface, name, address string) (lannet.Interface, error) {
	if name == "" && address == "" {
		return lannet.Interface{}, userError("Choose the network adapter your displays are connected to.")
	}
	var named *lannet.Interface
	for i, it := range list {
		if name != "" && it.Name != name {
			continue
		}
		if address == "" || it.Address == address {
			return it, nil
		}
		if named == nil {
			named = &list[i]
		}
	}
	switch {
	case named != nil:
		return lannet.Interface{}, userError(fmt.Sprintf("%s now has the address %s instead of %s. Refresh the network adapters and enable again.", name, named.Address, address))
	case name != "":
		return lannet.Interface{}, userError(fmt.Sprintf("The network adapter %s is not connected or has no private IPv4 address. Refresh the network adapters and choose a connected one.", name))
	}
	return lannet.Interface{}, userError(fmt.Sprintf("%s is not assigned to a connected private network adapter. Refresh the network adapters and choose again.", address))
}

func (m *remoteManager) enableLANLocked(name, address string, port int) error {
	it, err := resolveLAN(lanInterfaces(), name, address)
	if err != nil {
		m.bindError = err.Error()
		diaglog.Warn("remote.lan", "LAN interface unavailable", "reason", err.Error())
		return err
	}
	// The listener is bound to this one private address and only peers in
	// its subnet are served; never all interfaces.
	subnet, err := privateLAN(it.Address)
	if err != nil {
		m.bindError = fmt.Sprintf("%s (%s): %v. Refresh the network adapters and choose again.", it.Name, it.Address, err)
		return userError(m.bindError)
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort(it.Address, strconv.Itoa(port)))
	if err != nil {
		m.bindError = lannet.BindAdvice(err, it.Address, port)
		diaglog.Warn("remote.lan", "LAN listener could not bind", "interface", it.Name, "kind", it.Kind, "address", it.Address, "port", port, "error", err.Error())
		return userError(m.bindError)
	}
	m.bindError = ""
	m.state.Enabled, m.state.Active = true, true
	m.state.Address, m.state.Port, m.state.Interface = it.Address, listener.Addr().(*net.TCPAddr).Port, it.Name
	m.bound, m.subnet = it, subnet.String()
	if err := m.saveLocked(); err != nil {
		listener.Close()
		m.failLocked()
		return err
	}
	diaglog.Info("remote.lan", "LAN listener bound", "interface", it.Name, "kind", it.Kind, "gateway", it.Gateway, "address", it.Address, "port", m.state.Port, "subnet", m.subnet)
	m.epoch++
	epoch := m.epoch
	m.url = "http://" + listener.Addr().String()
	m.http = &http.Server{
		Handler:           http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { m.serveLAN(epoch, subnet, w, r) }),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10,
		ErrorLog: log.New(io.Discard, "", 0),
	}
	httpServer := m.http
	go func() { _ = httpServer.Serve(&limitedListener{Listener: listener, capacity: make(chan struct{}, 64)}) }()
	return nil
}

// restartLANLocked starts the server enabled in the previous run on the
// saved adapter, following its address if DHCP changed it. A saved address
// of a virtual or VPN adapter from a version before the 21 December clean-installation round, or a
// missing adapter, is not started: the owner chooses again.
func (m *remoteManager) restartLANLocked() error {
	it, notice, ok := lannet.Choose(lanInterfaces(), m.state.Interface, m.state.Address)
	if !ok || (m.state.Interface == "" && it.Address != m.state.Address) {
		if notice == "" {
			notice = "The saved network adapter is not available. Choose an adapter and enable the remote display server again."
		}
		m.bindError = notice
		diaglog.Warn("remote.lan", "LAN listener not restarted", "reason", notice)
		return userError(notice)
	}
	if err := m.enableLANLocked(it.Name, it.Address, m.state.Port); err != nil {
		return err
	}
	if notice != "" {
		m.notice = notice
	}
	return nil
}

// lanStatusLocked describes the adapters, the preselection and the
// listener for the launcher and the diagnostics.
func (m *remoteManager) lanStatusLocked() map[string]any {
	list := lanInterfaces()
	interfaces := make([]map[string]any, 0, len(list))
	addresses := []string{}
	for _, it := range list {
		interfaces = append(interfaces, map[string]any{"name": it.Name, "description": it.Description, "address": it.Address, "prefix": it.Prefix, "kind": it.Kind, "gateway": it.Gateway, "recommended": it.Recommended})
		addresses = append(addresses, it.Address)
	}
	out := map[string]any{"interfaces": interfaces, "addresses": addresses, "interface": m.state.Interface, "bindError": m.bindError, "listening": m.http != nil && !m.fault}
	if m.http != nil {
		out["bound"] = map[string]any{"interface": m.bound.Name, "kind": m.bound.Kind, "address": m.bound.Address, "port": m.state.Port, "subnet": m.subnet}
		present := false
		for _, it := range list {
			present = present || it.Address == m.bound.Address
		}
		if !present {
			out["selectionNotice"] = fmt.Sprintf("%s is no longer assigned to %s, so displays cannot reach %s. Disable the remote display server, refresh the network adapters and enable it again.", m.bound.Address, m.bound.Name, m.url)
		}
		return out
	}
	if it, notice, ok := lannet.Choose(list, m.state.Interface, m.state.Address); ok {
		out["selected"] = map[string]any{"name": it.Name, "address": it.Address}
		out["selectionNotice"] = notice
	} else {
		out["selectionNotice"] = notice
		if notice == "" && len(list) > 0 {
			out["selectionNotice"] = "No connected physical network adapter with a default gateway was found. Choose the adapter your displays are connected to."
		} else if len(list) == 0 {
			out["selectionNotice"] = "No connected private IPv4 network was found. Connect this PC to your home network and refresh."
		}
	}
	return out
}

func (m *remoteManager) validLAN(epoch uint64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return !m.closed && !m.fault && m.http != nil && m.epoch == epoch
}

func allowedLANClient(remote string, subnet *net.IPNet) string {
	host, _, err := net.SplitHostPort(remote)
	ip := net.ParseIP(host)
	if err != nil || ip == nil || ip.To4() == nil || !ip.IsPrivate() || !subnet.Contains(ip) {
		return ""
	}
	return ip.String()
}

func (m *remoteManager) serveLAN(epoch uint64, subnet *net.IPNet, w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	origin := m.url
	m.mu.Unlock()
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	peer := allowedLANClient(r.RemoteAddr, subnet)
	if peer == "" || !m.validLAN(epoch) || r.Host != strings.TrimPrefix(origin, "http://") || !noForwarded(r) ||
		(len(r.Header.Values("Origin")) > 0 && !matchingOrigin(r, origin)) ||
		(r.Header.Get("Sec-Fetch-Site") != "" && r.Header.Get("Sec-Fetch-Site") != "same-origin" && r.Header.Get("Sec-Fetch-Site") != "none") {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	token := ""
	if cookie, err := r.Cookie(lanDeviceCookie); err == nil {
		token = cookie.Value
	}
	paired := func() (device, bool) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.closed || m.fault || m.http == nil || m.epoch != epoch {
			return device{}, false
		}
		return m.findLocked(token)
	}
	switch {
	case r.URL.Path == "/auth/session" && r.Method == http.MethodPost && matchingOrigin(r, origin):
		if _, err := io.Copy(io.Discard, http.MaxBytesReader(w, r.Body, 4096)); err != nil {
			http.Error(w, "Invalid request", http.StatusBadRequest)
			return
		}
		if _, ok := paired(); !ok {
			// Public hint only: this display has to be paired first.
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"pairingCodeLength": 6})
			return
		}
		writeJSON(w, map[string]any{"role": "viewer", "prototype": m.server.prototype()})
	case r.URL.Path == "/auth/pair" && r.Method == http.MethodPost && matchingOrigin(r, origin):
		var request struct{ Code, Name string }
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		if decoder.Decode(&request) != nil || decoder.Decode(&struct{}{}) != io.EOF {
			http.Error(w, "Invalid request", http.StatusBadRequest)
			return
		}
		if request.Name == "" {
			request.Name = "Display " + peer
		}
		m.mu.Lock()
		var err error
		if m.closed || m.fault || m.http == nil || m.epoch != epoch {
			err = errors.New("unavailable")
		} else {
			token, err = m.pairLocked(request.Code, request.Name)
		}
		m.mu.Unlock()
		if err != nil {
			diaglog.Info("remote.pairing", "LAN display pairing refused", "reason", err.Error())
			http.Error(w, "Invalid, expired or rate-limited pairing", http.StatusForbidden)
			return
		}
		diaglog.Info("remote.pairing", "LAN display paired")
		http.SetCookie(w, &http.Cookie{Name: lanDeviceCookie, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(lanDeviceLifetime / time.Second)})
		writeJSON(w, map[string]any{"role": "viewer", "prototype": m.server.prototype()})
	case strings.HasPrefix(r.URL.Path, "/auth/"), strings.HasPrefix(r.URL.Path, "/owner"), strings.HasPrefix(r.URL.Path, "/launcher"):
		http.Error(w, "Forbidden", http.StatusForbidden)
	case r.Header.Get("Upgrade") != "":
		d, ok := paired()
		if r.URL.Path != "/" || !matchingOrigin(r, origin) || !ok {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		m.server.serveSocket(w, r, socketPrincipal{role: "viewer", scope: scopeViewer, url: origin, remote: m,
			epoch: epoch, deviceID: d.ID, token: token, lan: true, valid: func() bool {
				_, ok := paired()
				return ok
			}})
	case r.Method != http.MethodGet && r.Method != http.MethodHead:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	case strings.HasPrefix(r.URL.Path, "/atlas/assets/"):
		_, ok := paired()
		m.server.atlasAsset(w, r, ok)
	default:
		m.assets.ServeHTTP(w, r)
	}
}

// lanDiagnostics summarises the LAN display server for the diagnostics
// report (21 December, clean installation): the chosen adapter, the listener and the last bind
// error, and the adapters this PC offers.
func (m *remoteManager) lanDiagnostics() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := lanInterfaces()
	adapters := make([]string, 0, len(list))
	for i, it := range list {
		if i >= 8 {
			adapters = append(adapters, fmt.Sprintf("… %d more", len(list)-i))
			break
		}
		mark := ""
		if it.Recommended {
			mark = " recommended"
		}
		adapters = append(adapters, fmt.Sprintf("%s (%s, %s/%d, gateway=%v%s)", it.Name, it.Kind, it.Address, it.Prefix, it.Gateway, mark))
	}
	out := []string{}
	if m.http != nil && !m.fault {
		out = append(out, fmt.Sprintf("listening on %s (%s) %s port %d, subnet %s", m.bound.Name, m.bound.Kind, m.bound.Address, m.state.Port, m.subnet))
	} else {
		state := "off"
		if m.fault {
			state = "repair required"
		}
		out = append(out, fmt.Sprintf("%s; saved adapter=%s address=%s port=%d enabled=%v", state, orMissing(m.state.Interface), orMissing(m.state.Address), m.state.Port, m.state.Enabled))
	}
	out = append(out, "bind error: "+orNone(m.bindError))
	if m.notice != "" {
		out = append(out, "notice: "+m.notice)
	}
	out = append(out, "adapters: "+orNone(strings.Join(adapters, "; ")))
	return out
}
