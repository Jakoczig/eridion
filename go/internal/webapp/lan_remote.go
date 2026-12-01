package webapp

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

type lanRemoteSettings struct {
	Version int    `json:"version"`
	Enabled bool   `json:"enabled"`
	Active  bool   `json:"active"`
	Address string `json:"address"`
	Port    int    `json:"port"`
}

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
	// Older LAN settings included an account hash and an empty device list.
	var saved struct {
		lanRemoteSettings
		Account string            `json:"account"`
		Devices []json.RawMessage `json:"devices"`
	}
	if json.Unmarshal(raw, &saved) != nil || len(saved.Devices) != 0 ||
		(saved.Version != 1 && saved.Version != 2) ||
		(saved.Account != "" && len(saved.Account) != 64) ||
		(saved.Enabled && (saved.Port < 1024 || saved.Port > 65535 || !validAddress(saved.Address))) {
		return errors.New("invalid LAN settings")
	}
	m.state = remoteState{Enabled: saved.Enabled, Active: saved.Active, Address: saved.Address, Port: saved.Port}
	if m.state.Active {
		m.state.Active, m.state.Enabled = false, false
		m.notice = "The previous LAN session ended unexpectedly. Enable the remote display server to resume."
		return m.saveLocked()
	}
	return nil
}

func (m *remoteManager) saveLANLocked() error {
	raw, err := json.Marshal(lanRemoteSettings{Version: 1, Enabled: m.state.Enabled, Active: m.state.Active, Address: m.state.Address, Port: m.state.Port})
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

func (m *remoteManager) enableLANLocked(address string, port int) error {
	subnet, err := privateLAN(address)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort(address, strconv.Itoa(port)))
	if err != nil {
		return err
	}
	m.state.Enabled, m.state.Active = true, true
	m.state.Address, m.state.Port = address, listener.Addr().(*net.TCPAddr).Port
	if err := m.saveLocked(); err != nil {
		listener.Close()
		m.failLocked()
		return err
	}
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
	switch {
	case r.URL.Path == "/auth/session" && r.Method == http.MethodPost && matchingOrigin(r, origin):
		if _, err := io.Copy(io.Discard, http.MaxBytesReader(w, r.Body, 4096)); err != nil {
			http.Error(w, "Invalid request", http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"role": "viewer", "prototype": m.server.prototype()})
	case strings.HasPrefix(r.URL.Path, "/auth/"), strings.HasPrefix(r.URL.Path, "/owner"), strings.HasPrefix(r.URL.Path, "/launcher"):
		http.Error(w, "Forbidden", http.StatusForbidden)
	case r.Header.Get("Upgrade") != "":
		if r.URL.Path != "/" || !matchingOrigin(r, origin) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		m.server.serveSocket(w, r, socketPrincipal{role: "viewer", scope: scopeViewer, url: origin, remote: m,
			epoch: epoch, deviceID: "lan:" + peer, lan: true, valid: func() bool { return m.validLAN(epoch) }})
	case r.Method != http.MethodGet && r.Method != http.MethodHead:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	case strings.HasPrefix(r.URL.Path, "/atlas/assets/"):
		m.server.atlasAsset(w, r, true)
	default:
		m.assets.ServeHTTP(w, r)
	}
}
