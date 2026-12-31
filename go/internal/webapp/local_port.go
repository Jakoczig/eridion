package webapp

import (
	"encoding/json"
	"errors"
	"io/fs"
	"math/rand/v2"
	"net"
	"slices"
	"strconv"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// The owner service's address (24 December, G5D).
//
// The terminal keeps each display's settings (colours, visible tabs,
// notification switches and the rest of scripts/build/g4j/display-prefs.js)
// in the web view's own storage, which belongs to an origin, and the port is
// part of the origin. Until G5D the system chose another port at every
// start, so every start began with empty settings while the earlier ones
// stayed behind under an address that never came back.
//
// The profile therefore remembers its port. It is chosen at random once per
// profile, outside the ranges from which Windows and Linux hand out ports by
// themselves. If another program has it, the next remembered one is used or
// a further one is chosen and remembered, always in the same order: a
// lasting conflict settles on one replacement, and a passing one returns to
// the first address and its settings.
//
// The port is no secret and protects nothing: the owner service checks the
// peer, Host and Origin of each request (session.go).
const (
	localPortFile  = "local-port.json"
	localPortsKept = 4
	localPortLow   = 20000
	localPortHigh  = 32767 // Linux hands out ports from 32768, Windows from 49152
)

type localPortRecord struct {
	Version int   `json:"version"`
	Ports   []int `json:"ports"`
}

func readLocalPorts(dir string) ([]int, error) {
	raw, err := privatefs.Read(dir, localPortFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var r localPortRecord
	if json.Unmarshal(raw, &r) != nil || r.Version != 1 || len(r.Ports) == 0 || len(r.Ports) > localPortsKept ||
		slices.ContainsFunc(r.Ports, func(p int) bool { return p < localPortLow || p > localPortHigh }) {
		return nil, errors.New("invalid record of the local address")
	}
	return r.Ports, nil
}

// rememberLocalPort adds a port. The first one, which has the settings,
// always stays; the newest replaces the last when the list is full.
func rememberLocalPort(ports []int, port int) []int {
	if len(ports) >= localPortsKept {
		ports = ports[:localPortsKept-1]
	}
	return append(slices.Clone(ports), port)
}

func listenLoopback(port int) (net.Listener, error) {
	return net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

// listenLocal opens the owner service's listener on the profile's port. keep
// records the outcome; it is called once this process holds the profile, so
// that a refused second start changes nothing.
func listenLocal(dir string) (listener net.Listener, keep func(), err error) {
	keep = func() {}
	if dir == "" {
		listener, err = listenLoopback(0)
		return
	}
	known, readErr := readLocalPorts(dir)
	for i, port := range known {
		if listener, err = listenLoopback(port); err == nil {
			if i > 0 {
				keep = func() { warnLocalPort(known[0], port) }
			}
			return
		}
	}
	for range 32 {
		port := localPortLow + rand.IntN(localPortHigh-localPortLow+1)
		if listener, err = listenLoopback(port); err != nil {
			continue
		}
		keep = func() {
			if readErr != nil {
				diaglog.Warn("service.address", "The record of the local address could not be read; display settings kept under the earlier address are not shown", "error", readErr.Error())
			} else if len(known) > 0 {
				warnLocalPort(known[0], port)
			}
			raw, _ := json.Marshal(localPortRecord{1, rememberLocalPort(known, port)})
			if err := privatefs.Write(dir, localPortFile, raw); err != nil {
				diaglog.Warn("service.address", "The local address could not be recorded; display settings will not be found at the next start", "error", err.Error())
			}
		}
		return
	}
	// Nothing in the range can be had: run, and try again at the next start.
	if listener, err = listenLoopback(0); err == nil {
		keep = func() {
			diaglog.Warn("service.address", "No lasting local address is available; display settings made now will not be found at the next start")
		}
	}
	return
}

func warnLocalPort(usual, port int) {
	diaglog.Warn("service.address", "Another program uses ERIDION's local address; the display settings of the address used instead are shown", "usual", usual, "port", port)
}
