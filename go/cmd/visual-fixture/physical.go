package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
)

// physicalGame stands in for a running game in the 11 December regressions:
// a key sent by the host flips the matching Status flag at once, stamped in
// whole seconds as Elite does. It proves the software's lifecycle only; it
// is no evidence about the game.
type physicalGame struct {
	mu     sync.Mutex
	dir    string
	flags  uint32
	gui    int
	silent bool // keys are accepted but change nothing
	away   bool // another window has focus
	copied string
	taps   int
	// 13 December, the route-targeting operation: the inputs received in
	// order (named), the text pasted, and the NavRoute the game writes on
	// the third UI Panel Select in the open map (onPlot, set by the test;
	// 16 December: the second now selects the first search result).
	keys    []string
	pasted  string
	selects int
	onPlot  string
}

// inputName names a received key for the report.
func inputName(scan uint16) string {
	// The arrow keys carry UI navigation since the binding repair of
	// 17 December.
	for _, name := range []string{"Key_F8", "Key_W", "Key_S", "Key_D", "Key_E", "Key_Space", "Key_Insert", "Key_N", "Key_L", "Key_Home", "Key_U", "Key_UpArrow", "Key_DownArrow", "Key_LeftArrow", "Key_RightArrow"} {
		if gamecontrol.NavigationScanCode(name) == scan {
			return name
		}
	}
	switch scan {
	case 0xe053:
		return "Delete"
	case 0x1c:
		return "Enter"
	}
	return fmt.Sprintf("0x%x", scan)
}

// Hold: the targeting operation's key press (the same as a tap here).
func (g *physicalGame) Hold(w gamecontrol.Window, scan uint16, _ time.Duration) error {
	return g.Tap(w, scan)
}

// Paste: Ctrl+V into the map's search field.
func (g *physicalGame) Paste(_ gamecontrol.Window, _ time.Duration) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.taps++
	g.keys = append(g.keys, "Ctrl+V")
	if !g.silent {
		g.pasted = g.copied
	}
	return nil
}

func newPhysicalGame(dir string) *physicalGame {
	g := &physicalGame{dir: dir, flags: 1<<24 | 1<<3}
	raw, _ := os.ReadFile(filepath.Join(dir, "Status.json"))
	var status struct {
		Flags    uint32
		GuiFocus int
	}
	if json.Unmarshal(raw, &status) == nil && status.Flags != 0 {
		g.flags, g.gui = status.Flags, status.GuiFocus
	}
	return g
}

func (g *physicalGame) writeStatus() {
	raw, _ := json.Marshal(map[string]any{"timestamp": time.Now().UTC().Format("2006-01-02T15:04:05Z"), "event": "Status", "Flags": g.flags, "Flags2": 0, "Pips": []int{4, 4, 4}, "FireGroup": 0, "GuiFocus": g.gui, "Fuel": map[string]float64{"FuelMain": 30, "FuelReservoir": 0.5}, "Cargo": 0, "LegalState": "Clean"})
	_ = os.WriteFile(filepath.Join(g.dir, "Status.json"), raw, 0o600)
}

func (g *physicalGame) Foreground() gamecontrol.Window {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.away {
		return gamecontrol.Window{}
	}
	return gamecontrol.Window{Handle: 1, Process: 1}
}

func (g *physicalGame) Tap(_ gamecontrol.Window, scan uint16) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.taps++
	g.keys = append(g.keys, inputName(scan))
	if g.silent {
		return nil
	}
	for key, bit := range map[string]uint32{"Key_Insert": 1 << 8, "Key_N": 1 << 28, "Key_L": 1 << 2, "Key_Home": 1 << 9, "Key_U": 1 << 6} {
		if gamecontrol.ScanCode(key) == scan {
			g.flags ^= bit
		}
	}
	if gamecontrol.ScanCode("Key_F8") == scan {
		g.gui = 6 - g.gui
		g.selects = 0
	}
	if g.gui == 6 && gamecontrol.NavigationScanCode("Key_Space") == scan {
		if g.selects++; g.selects == 3 && g.onPlot != "" && g.pasted != "" {
			g.plot(g.onPlot)
		}
	}
	g.writeStatus()
	return nil
}

// plot writes a NavRoute as the game does (g.mu held).
func (g *physicalGame) plot(route string) {
	at := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	if err := os.WriteFile(filepath.Join(g.dir, "NavRoute.json"), []byte(`{"timestamp":"`+at+`","event":"NavRoute","Route":`+route+`}`), 0o600); err != nil {
		panic(err)
	}
	g.journal(`{"timestamp":"` + at + `","event":"NavRoute"}`)
}

func (g *physicalGame) copy(name string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.copied = name
	return nil
}

func (g *physicalGame) journal(line string) {
	f, err := os.OpenFile(filepath.Join(g.dir, "Journal.20260101.01.log"), os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if _, err := f.WriteString(line + "\n"); err != nil {
		panic(err)
	}
}

// command handles one line from the test: a journal record, a plotted route
// or a change of the simulated game.
func (g *physicalGame) command(line string) bool {
	name, rest, _ := strings.Cut(line, " ")
	at := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	g.mu.Lock()
	defer g.mu.Unlock()
	switch name {
	case "journal":
		g.journal(strings.ReplaceAll(rest, "@now", at))
	case "plot":
		g.plot(rest)
	case "onplot":
		// The route the game will plot when the targeting operation selects
		// "plot route" (13 December).
		g.onPlot = rest
	case "keys":
		g.keys, g.pasted = nil, ""
	case "map":
		// The player closes (or opens) the Galaxy Map in the game.
		g.gui = map[bool]int{true: 6, false: 0}[rest == "open"]
		g.writeStatus()
	case "silent":
		g.silent = rest == "on"
	case "away":
		g.away = rest == "on"
	case "supercruise":
		g.flags ^= 1 << 4
		g.writeStatus()
	case "report":
		raw, _ := json.Marshal(map[string]any{"copied": g.copied, "taps": g.taps, "gui": g.gui, "flags": g.flags, "keys": g.keys, "pasted": g.pasted})
		fmt.Println("PHYSICAL " + string(raw))
	default:
		return false
	}
	return true
}

// physicalBindings serves a copy of the representative preset files in the
// fixture's own folder: the Spansh auto-targeting setup (13 December)
// writes there, never into the repository.
func physicalBindings(fixture, root string) func() (*os.Root, *os.Root) {
	copyDir := filepath.Join(root, "bindings")
	if err := os.MkdirAll(copyDir, 0o700); err != nil {
		panic(err)
	}
	entries, err := os.ReadDir(filepath.Join(fixture, "..", "bindings"))
	if err != nil {
		panic(err)
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		if _, err := os.Stat(filepath.Join(copyDir, entry.Name())); err == nil {
			continue // a restart keeps what the setup wrote
		}
		raw, err := os.ReadFile(filepath.Join(fixture, "..", "bindings", entry.Name()))
		if err != nil {
			panic(err)
		}
		if err := os.WriteFile(filepath.Join(copyDir, entry.Name()), raw, 0o600); err != nil {
			panic(err)
		}
	}
	return func() (*os.Root, *os.Root) {
		root, err := os.OpenRoot(copyDir)
		if err != nil {
			panic(err)
		}
		return root, nil
	}
}

// physicalSpansh answers one neutron calculation.
type physicalSpansh struct{}

func (physicalSpansh) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "spansh.co.uk" {
		return (legacyFeedTransport{}).RoundTrip(r)
	}
	body := ""
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/api/route":
		body = `{"job":"fixture-physical","status":"queued"}`
	case r.Method == http.MethodGet && r.URL.Path == "/api/results/fixture-physical":
		body = `{"status":"ok","result":{"system_jumps":[{"system":"Fixture Survey","id64":9007199254749001,"x":10,"y":20,"z":30,"jumps":0},{"system":"Fixture Waypoint","id64":9007199254749002,"x":18,"y":25,"z":32,"jumps":1},{"system":"Fixture Goal","id64":9007199254749003,"x":40,"y":35,"z":32,"jumps":1}]}}`
	default:
		return nil, errors.New("unexpected synthetic Spansh request")
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
}
