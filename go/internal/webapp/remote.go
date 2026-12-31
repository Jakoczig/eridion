package webapp

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Jakoczig/eridion/go/internal/lannet"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"github.com/Jakoczig/eridion/go/internal/remotetls"
	"github.com/coder/websocket"
)

const viewerCookie = "__Host-daedalus_viewer"

type remoteManager struct {
	mu            sync.Mutex
	server        *Server
	assets        http.Handler
	dir           string
	release       func()
	state         remoteState
	http          *http.Server
	url           string
	bundle        remotetls.Bundle
	pairing       *pairingCode
	now           func() time.Time
	epoch         uint64
	connections   map[*websocket.Conn]string
	closed, fault bool
	legacyGrants  bool
	lan           bool
	notice        string
	bindError     string
	bound         lannet.Interface
	subnet        string
	attempts      int
	attemptStart  time.Time
}

func newRemote(s *Server, assets fs.FS, dir string, lan bool) (*remoteManager, error) {
	release, err := privatefs.Lock(dir)
	if err != nil {
		return nil, err
	}
	m := &remoteManager{server: s, assets: NewStaticHandler(assets), dir: dir, release: release, now: time.Now, lan: lan, connections: map[*websocket.Conn]string{}}
	if lan {
		err = m.loadLAN()
	} else {
		err = m.load()
	}
	if err != nil {
		// The profile lock remains held. Optional remote corruption must not
		// prevent a local owner from reading recovery instructions, and must
		// never be overwritten on shutdown or trusted for viewer recovery.
		m.fault = true
		m.state = remoteState{Version: 1}
		m.notice = "Remote display configuration requires repair. The local dashboard is available and existing files are preserved."
		if !lan {
			m.notice = "Remote displays disabled: configuration or TLS identity is missing, damaged or has unsafe permissions. Local desktop remains available. Close ERIDION, back up the dedicated Go profile, then repair its remote.json/TLS files and permissions from a trusted backup or follow the documented explicit profile-reset procedure. Restart and pair devices again after repair. Damaged files have not been replaced."
		}
	}
	return m, nil
}
func validAddress(address string) bool {
	ip := net.ParseIP(address)
	return ip != nil && ip.To4() != nil && (ip.IsPrivate() || ip.IsLoopback())
}
func (m *remoteManager) enableLocked(name, address string, port int) error {
	if m.closed || m.fault {
		return errors.New("remote service unavailable")
	}
	if m.http != nil {
		return userError("Disable the remote display server before changing the network adapter.")
	}
	if m.lan {
		if (address != "" && !validAddress(address)) || port < 1024 || port > 65535 || !validInterfaceName(name) {
			return userError("Choose a private network adapter and a port from 1024 to 65535.")
		}
		return m.enableLANLocked(name, address, port)
	}
	if !validAddress(address) || port < 0 || port > 65535 || (port < 1024 && !(port == 0 && net.ParseIP(address).IsLoopback())) {
		return errors.New("select a local private IPv4 address and port 1024–65535")
	}
	if m.state.Address != "" || len(m.bundle.CAPEM) > 0 {
		if err := remotetls.ValidateStored(m.dir, m.now()); err != nil {
			m.failLocked()
			return errors.New("trusted display identity requires offline repair")
		}
	}
	bundle, err := remotetls.Load(m.dir, net.ParseIP(address), m.now())
	if err != nil {
		return errors.New("cannot load private display certificate")
	}
	listener, err := net.Listen("tcp4", net.JoinHostPort(address, strconv.Itoa(port)))
	if err != nil {
		return errors.New("cannot bind selected remote address")
	}
	actualPort := listener.Addr().(*net.TCPAddr).Port
	m.state.Enabled = true
	m.state.Active = true
	m.state.Address = address
	m.state.Port = actualPort
	if err = m.saveLocked(); err != nil {
		listener.Close()
		m.failLocked()
		return errors.New("cannot persist remote settings")
	}
	m.epoch++
	epoch := m.epoch
	m.url = "https://" + listener.Addr().String()
	m.bundle = bundle
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { m.serve(epoch, w, r) })
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}, GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.closed || m.fault || m.epoch != epoch {
			return nil, errors.New("remote service unavailable")
		}
		if m.now().Add(7 * 24 * time.Hour).After(m.bundle.Expires) {
			if err := remotetls.ValidateStored(m.dir, m.now()); err != nil {
				m.failLocked()
				return nil, errors.New("trusted display identity requires offline repair")
			}
			renewed, err := remotetls.Load(m.dir, net.ParseIP(address), m.now())
			if err != nil {
				return nil, errors.New("display certificate renewal failed")
			}
			m.bundle = renewed
		}
		return &m.bundle.Certificate, nil
	}}
	m.http = &http.Server{Handler: handler, TLSConfig: tlsConfig, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	remoteHTTP := m.http
	go func() {
		_ = remoteHTTP.Serve(tls.NewListener(&limitedListener{Listener: listener, capacity: make(chan struct{}, 64)}, tlsConfig))
	}()
	return nil
}

type limitedListener struct {
	net.Listener
	capacity chan struct{}
}
type countedConnection struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *countedConnection) Close() error { err := c.Conn.Close(); c.once.Do(c.release); return err }
func (l *limitedListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		select {
		case l.capacity <- struct{}{}:
			return &countedConnection{Conn: conn, release: func() { <-l.capacity }}, nil
		default:
			conn.Close()
		}
	}
}

func (m *remoteManager) dropLocked(id string) {
	for conn, deviceID := range m.connections {
		if id == "" || id == deviceID {
			delete(m.connections, conn)
			go conn.CloseNow()
		}
	}
}
func (m *remoteManager) stopLocked() {
	m.epoch++
	m.pairing = nil
	m.dropLocked("")
	if m.http != nil {
		_ = m.http.Close()
		m.http = nil
	}
	m.url = ""
	m.bound, m.subnet = lannet.Interface{}, ""
}
func (m *remoteManager) failLocked() {
	m.fault = true
	m.state.Enabled = false
	if m.lan {
		m.notice = "Private storage failed. Restart and enable remote displays again."
	} else {
		m.notice = "Private storage failed. Restart and explicitly enable/pair again."
	}
	m.stopLocked()
}
func (m *remoteManager) close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	m.closed = true
	m.stopLocked()
	var err error
	if !m.fault {
		m.state.Active = false
		err = m.saveLocked()
	}
	m.release()
	return err
}

func (m *remoteManager) statusLocked() map[string]any {
	devices := make([]map[string]any, 0, len(m.state.Devices))
	if m.lan {
		for _, d := range m.state.Devices {
			devices = append(devices, map[string]any{"id": d.ID, "name": d.Name, "active": d.Account == m.state.Account})
		}
		out := m.lanStatusLocked()
		for k, v := range map[string]any{"lan": true, "enabled": m.http != nil && !m.fault, "recoveryRequired": m.fault, "url": m.url,
			"address": m.state.Address, "port": m.state.Port, "notice": m.notice, "devices": devices} {
			out[k] = v
		}
		return out
	}
	addresses := []string{}
	if interfaces, err := net.Interfaces(); err == nil {
		for _, iface := range interfaces {
			if iface.Flags&net.FlagUp == 0 {
				continue
			}
			items, _ := iface.Addrs()
			for _, item := range items {
				ip, _, err := net.ParseCIDR(item.String())
				if err == nil && ip.To4() != nil && ip.IsPrivate() {
					addresses = append(addresses, ip.String())
				}
			}
		}
	}
	for _, d := range m.state.Devices {
		devices = append(devices, map[string]any{"id": d.ID, "name": d.Name, "expires": d.Expires, "active": d.Account == m.state.Account && !(m.legacyGrants && m.state.Account == ""), "requiresPairing": d.Account == "" && (m.legacyGrants || m.state.Account != "")})
	}
	return map[string]any{"enabled": m.http != nil && !m.fault, "recoveryRequired": m.fault, "url": m.url, "address": m.state.Address, "addresses": addresses, "port": m.state.Port, "devices": devices, "ca": string(m.bundle.CAPEM), "fingerprint": m.bundle.Fingerprint, "notice": m.notice}
}
func (s *Server) ownerRemote(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || !s.sameOrigin(r) || !s.sessions.valid(s.sessions.token(r)) || !launcherHTTP(r.Header.Get("X-Eridion-Scope")) || s.remote == nil {
		http.Error(w, "Forbidden", 403)
		return
	}
	var request struct {
		Action    string `json:"action"`
		Address   string `json:"address"`
		Interface string `json:"interface"`
		Port      int    `json:"port"`
		DeviceID  string `json:"deviceId"`
		Name      string `json:"name"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		http.Error(w, "Invalid request", 400)
		return
	}
	m := s.remote
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || (m.fault && request.Action != "status") {
		message := "Remote settings unavailable; restart and pair again"
		if m.lan {
			message = "Remote settings unavailable; restart and enable remote displays again"
		}
		http.Error(w, message, http.StatusServiceUnavailable)
		return
	}
	if m.lan && request.Action != "status" && request.Action != "enable" && request.Action != "disable" && request.Action != "pair" && request.Action != "rename" && request.Action != "revoke" {
		http.Error(w, "Remote display operation unavailable", http.StatusBadRequest)
		return
	}
	var err error
	switch request.Action {
	case "status":
	case "enable":
		err = m.enableLocked(request.Interface, request.Address, request.Port)
	case "disable":
		m.state.Enabled = false
		m.state.Active = false
		if m.lan {
			// Close LAN access before persisting the disabled setting. The
			// active-run latch also prevents restart if the write fails.
			m.stopLocked()
		} else {
			m.state.Devices = nil
			m.pairing = nil
		}
		if err = m.saveLocked(); err != nil {
			m.failLocked()
		} else if !m.lan {
			m.stopLocked()
		}
	case "pair":
		if m.http == nil {
			err = errors.New("enable remote displays first")
			break
		}
		code, e := newPairingCode()
		// Even a random collision must not make the replaced code valid again.
		for e == nil && m.pairing != nil && tokenHash(code) == m.pairing.Hash {
			code, e = newPairingCode()
		}
		err = e
		if err == nil {
			expires := m.now().Add(5 * time.Minute)
			m.pairing = &pairingCode{Hash: tokenHash(code), Expires: expires}
			writeJSON(w, map[string]any{"code": code, "expires": expires})
			return
		}
	case "rename", "revoke":
		found := false
		for i, d := range m.state.Devices {
			if d.ID != request.DeviceID {
				continue
			}
			found = true
			if request.Action == "rename" {
				if !validName(request.Name) {
					err = errors.New("invalid device name")
					break
				}
				m.state.Devices[i].Name = request.Name
			} else {
				m.state.Devices = append(m.state.Devices[:i], m.state.Devices[i+1:]...)
			}
			if err = m.saveLocked(); err != nil {
				m.failLocked()
			}
			if request.Action == "revoke" {
				m.dropLocked(d.ID)
			}
			break
		}
		if !found {
			err = errors.New("device not found")
		}
	default:
		err = errors.New("unknown owner operation")
	}
	if err != nil {
		var message userError
		if errors.As(err, &message) {
			// Messages written by ERIDION for the owner (for example bind
			// advice); the launcher shows them only from this JSON shape.
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": string(message)})
			return
		}
		http.Error(w, "Remote settings operation failed", 400)
		return
	}
	writeJSON(w, m.statusLocked())
}
func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
func noForwarded(r *http.Request) bool {
	for _, key := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Real-IP"} {
		if len(r.Header.Values(key)) > 0 {
			return false
		}
	}
	return true
}
func matchingOrigin(r *http.Request, origin string) bool {
	return len(r.Header.Values("Origin")) == 1 && r.Header.Get("Origin") == origin
}
func (m *remoteManager) serve(epoch uint64, w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	m.mu.Lock()
	origin := m.url
	active := !m.closed && !m.fault && m.http != nil && m.epoch == epoch
	m.mu.Unlock()
	if !active || r.TLS == nil || r.Host != strings.TrimPrefix(origin, "https://") || !noForwarded(r) {
		http.Error(w, "Forbidden", 403)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/owner/") {
		http.Error(w, "Forbidden", 403)
		return
	}
	if r.URL.Path == "/auth/session" || r.URL.Path == "/auth/pair" {
		if r.Method != "POST" || !matchingOrigin(r, origin) {
			http.Error(w, "Forbidden", 403)
			return
		}
		// Unauthenticated network reads must never hold the authorization lock.
		var request struct{ Code, Name, Role string }
		if r.URL.Path == "/auth/pair" {
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
			if decoder.Decode(&request) != nil || decoder.Decode(&struct{}{}) != io.EOF {
				http.Error(w, "Invalid request", 400)
				return
			}
		} else if _, err := io.Copy(io.Discard, http.MaxBytesReader(w, r.Body, 4096)); err != nil {
			http.Error(w, "Invalid request", 400)
			return
		}
		m.mu.Lock()
		if m.closed || m.fault || m.epoch != epoch || m.http == nil {
			m.mu.Unlock()
			http.Error(w, "Forbidden", 403)
			return
		}
		var token string
		if r.URL.Path == "/auth/pair" {
			if request.Name == "" {
				request.Name = "Browser display"
			}
			var err error
			token, err = m.pairLocked(request.Code, request.Name)
			if err != nil {
				m.mu.Unlock()
				http.Error(w, "Invalid, expired or rate-limited pairing", 403)
				return
			}
		} else {
			cookie, err := r.Cookie(viewerCookie)
			if err == nil {
				token = cookie.Value
			}
			if _, ok := m.findLocked(token); !ok {
				m.mu.Unlock()
				// Public UI hint only; it confers no session or authority.
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				writeJSON(w, map[string]any{"pairingCodeLength": 6})
				return
			}
		}
		m.mu.Unlock()
		if r.URL.Path == "/auth/pair" {
			http.SetCookie(w, &http.Cookie{Name: viewerCookie, Value: token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 43200})
		}
		writeJSON(w, map[string]any{"role": "viewer", "prototype": m.server.prototype()})
		return
	}
	if strings.HasPrefix(r.URL.Path, "/auth/") {
		http.Error(w, "Forbidden", 403)
		return
	}
	if r.Header.Get("Upgrade") != "" {
		if r.URL.Path != "/" || !matchingOrigin(r, origin) {
			http.Error(w, "Forbidden", 403)
			return
		}
		cookie, err := r.Cookie(viewerCookie)
		if err != nil {
			http.Error(w, "Forbidden", 403)
			return
		}
		m.mu.Lock()
		d, valid := m.findLocked(cookie.Value)
		m.mu.Unlock()
		if !valid {
			http.Error(w, "Forbidden", 403)
			return
		}
		m.server.serveSocket(w, r, socketPrincipal{role: "viewer", scope: scopeViewer, url: origin, remote: m, epoch: epoch, deviceID: d.ID, token: cookie.Value, valid: func() bool {
			m.mu.Lock()
			defer m.mu.Unlock()
			_, ok := m.findLocked(cookie.Value)
			return ok && m.epoch == epoch
		}})
		return
	}
	if strings.HasPrefix(r.URL.Path, "/atlas/assets/") {
		cookie, e := r.Cookie(viewerCookie)
		valid := false
		m.mu.Lock()
		if e == nil {
			_, valid = m.findLocked(cookie.Value)
		}
		m.mu.Unlock()
		m.server.atlasAsset(w, r, valid)
		return
	}
	m.assets.ServeHTTP(w, r)
}
