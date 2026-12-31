package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gameinstall"
	"github.com/Jakoczig/eridion/go/internal/netcost"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

// firstRun steers the first launch of a synthetic profile (22 December):
// every answer the approved pages depend on is set by a "setup …" line from
// the test. Nothing is searched, stored outside the fixture's folder or sent.
type firstRunFixture struct {
	mu      sync.Mutex
	root    string
	game    gameinstall.State
	folder  string
	running bool
	cost    netcost.State
	refuse  map[string]string // host: "refuse" or "offline"
	state   string            // the pending Frontier sign-in
	url     string
	vault   map[string]providers.Credential
}

func newFirstRun(root string) *firstRunFixture {
	return &firstRunFixture{root: root, game: gameinstall.Checking, cost: netcost.Metered, refuse: map[string]string{}}
}

func (f *firstRunFixture) discover(ctx context.Context, _ gameinstall.Result) gameinstall.Result {
	for {
		f.mu.Lock()
		state := f.game
		f.mu.Unlock()
		if state != gameinstall.Checking {
			return gameinstall.Result{State: state, Dir: filepath.Join(f.root, "Elite Dangerous"), Source: "steam"}
		}
		select {
		case <-ctx.Done():
			return gameinstall.Result{State: gameinstall.Failed}
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func (f *firstRunFixture) chooseFolder(string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.folder, nil
}

func (f *firstRunFixture) gameRunning() (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.running, nil
}

// connection never reports "unmetered": the fixture would then contact the
// real map server.
func (f *firstRunFixture) connection() netcost.State {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cost
}

// The credential vault, in memory only.
func (f *firstRunFixture) Load() (map[string]providers.Credential, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.vault, nil
}

func (f *firstRunFixture) Save(v map[string]providers.Credential) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.vault = v
	return nil
}

func (f *firstRunFixture) openAuthorization(address string) error {
	u, err := url.Parse(address)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state = u.Query().Get("state")
	return nil
}

// RoundTrip answers the services the player allowed; each request is named
// on stdout, so the test sees that no other service is contacted.
func (f *firstRunFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	mode := f.refuse[r.URL.Host]
	f.mu.Unlock()
	fmt.Println("SETUP_REQUEST " + r.URL.Host + r.URL.Path)
	if mode == "offline" {
		return nil, errors.New("dial tcp: connection refused")
	}
	body := `{}`
	switch r.URL.Host {
	case "www.edsm.net":
		body = `{"msgnum":100,"msg":"OK","logs":[]}`
		if mode == "refuse" {
			body = `{"msgnum":203,"msg":"Commander name/API Key not found"}`
		}
	case "auth.frontierstore.net":
		body = `{"access_token":"SYNTHETIC-ACCESS","refresh_token":"SYNTHETIC-REFRESH","token_type":"Bearer","expires_in":7200}`
	case "companion.orerve.net":
		body = `{"commander":{"name":"Fixture Pilot","id":1},"ships":{}}`
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader([]byte(body))), Request: r}, nil
}

func (f *firstRunFixture) command(line string) bool {
	rest, ok := strings.CutPrefix(line, "setup ")
	if !ok {
		return false
	}
	name, value, _ := strings.Cut(rest, " ")
	f.mu.Lock()
	defer f.mu.Unlock()
	switch name {
	case "game":
		f.game = gameinstall.State(value)
	case "running":
		f.running = value == "on"
	case "cost":
		if v := netcost.State(value); v != netcost.Unmetered {
			f.cost = v
		}
	case "service": // host mode
		host, mode, _ := strings.Cut(value, " ")
		f.refuse[host] = mode
	case "folder": // a folder of the fixture; "empty" has no journals
		f.folder = filepath.Join(f.root, value)
		if err := os.MkdirAll(f.folder, 0o700); err != nil {
			panic(err)
		}
	case "install": // a folder that holds the game
		product := filepath.Join(f.root, "Located", "Elite Dangerous", "Products", "elite-dangerous-odyssey-64")
		if err := os.MkdirAll(product, 0o700); err != nil {
			panic(err)
		}
		if err := os.WriteFile(filepath.Join(product, "EliteDangerous64.exe"), []byte("synthetic"), 0o600); err != nil {
			panic(err)
		}
		f.folder = filepath.Join(f.root, "Located", "Elite Dangerous")
	case "journal": // one record in the chosen folder's journal
		file, err := os.OpenFile(filepath.Join(f.folder, "Journal.2026-12-16T100000.01.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			panic(err)
		}
		if _, err = file.WriteString(value + "\n"); err != nil {
			panic(err)
		}
		file.Close()
	case "bindings": // the player edits the preset after the preview
		name := filepath.Join(f.root, "bindings", value)
		raw, err := os.ReadFile(name)
		if err != nil {
			panic(err)
		}
		if err = os.WriteFile(name, append(raw, '\n'), 0o600); err != nil {
			panic(err)
		}
	case "signin": // the browser returns: accept or decline
		q := url.Values{"state": {f.state}, "code": {"synthetic-code"}}
		if value == "decline" {
			q = url.Values{"state": {f.state}, "error": {"access_denied"}}
		}
		target := f.url + "/owner/frontier-callback?" + q.Encode()
		go func() {
			if r, err := http.Get(target); err == nil {
				r.Body.Close()
			}
		}()
	default:
		panic("unknown setup command " + name)
	}
	fmt.Println("SETUP_DONE " + rest)
	return true
}
