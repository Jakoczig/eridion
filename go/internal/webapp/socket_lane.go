package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"
	"sort"
	"sync"
	"time"
	"unicode"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/coder/websocket"
)

// rpcRequest is one terminal request frame.
type rpcRequest struct {
	RequestID string          `json:"requestId"`
	Name      string          `json:"name"`
	Message   json.RawMessage `json:"message"`
	Epoch     *uint64         `json:"epoch"`
}

// G4I P0-01: the WebSocket read loop used to run every request inline. A
// read that took longer than the pong timeout (10 s) stopped the loop from
// reading the pong, so the server closed the terminal connection; the
// display reconnected and repeated the same slow reads. Slow, read-only
// compatibility reads now run on a small bounded lane per connection. Every
// other request (writes, game input, settings, consent) stays inline and
// ordered, exactly as before.
var parallelRPC = setOf(
	"getExplorationInventory", "getExplorationRoute", "getExplorationSystem", "getExplorationBiologicals",
	"getSystem", "getLegacyGameplayLog", "getPowerplay", "getPowerplayNearbySources",
	"getMiningRings", "getMiningStatus", "galnetGetArticles", "galnetRefresh", "refreshGoCommunity",
	"getG4DExplorationLog", "getG4DLocalActivity", "getG4DMarketQuotes", "getG4DSessionEvidence",
)

const (
	readLaneWorkers   = 2
	readLaneQueue     = 8
	readLaneBusyError = "The host is busy with other reads for this display. Retry shortly."
	slowRPC           = 2 * time.Second
	// socketInbox bounds requests read but not yet started on one
	// connection; beyond it the reader waits (back-pressure).
	socketInbox = 64
	// inventoryReadTimeout bounds one Data Inventory history read.
	inventoryReadTimeout = 20 * time.Second
)

// rpcTestDelay lets tests make a request slow; nil in production.
var rpcTestDelay func(name string)

// socketReaderClosed lets tests observe that a connection's reader saw the
// disconnect; nil in production.
var socketReaderClosed func()

type readLane struct {
	sem     chan struct{}
	mu      sync.Mutex
	queued  int
	closed  bool
	broken  bool
	display string
	closeFn func()
}

func newReadLane(display string, closeFn func()) *readLane {
	return &readLane{sem: make(chan struct{}, readLaneWorkers), display: display, closeFn: closeFn}
}

// submit queues run, or refuses it when the lane already holds
// readLaneQueue requests (running or waiting).
func (l *readLane) submit(name string, run func()) bool {
	l.mu.Lock()
	if l.closed || l.queued >= readLaneQueue {
		l.mu.Unlock()
		return false
	}
	l.queued++
	l.mu.Unlock()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				// A handler panic must not end the whole host.
				diaglog.Error("socket.rpc", "Read request failed unexpectedly; connection closed", "rpc", name, "panic", fmt.Sprint(r), "stack", string(debug.Stack()))
				l.finish(false)
			}
			l.mu.Lock()
			l.queued--
			l.mu.Unlock()
		}()
		l.sem <- struct{}{}
		defer func() { <-l.sem }()
		run()
	}()
	return true
}

// finish records a handler outcome; false closes the connection.
func (l *readLane) finish(ok bool) {
	if ok {
		return
	}
	l.mu.Lock()
	l.broken = true
	l.mu.Unlock()
	if l.closeFn != nil {
		l.closeFn()
	}
}

func (l *readLane) failed() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.broken
}

func (l *readLane) depth() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.queued
}

func (l *readLane) close() {
	l.mu.Lock()
	l.closed = true
	l.mu.Unlock()
}

// RPC statistics for the local diagnostics (no payloads, no identities).
type rpcStat struct {
	Count   int64 `json:"count"`
	Slow    int64 `json:"slow"`
	Errors  int64 `json:"errors"`
	MaxMs   int64 `json:"maxMs"`
	TotalMs int64 `json:"totalMs"`
	// LastError (19 December, prerelease diagnostics): the latest error
	// message, redacted and at most 160 characters, with its time.
	LastError   string `json:"lastError,omitempty"`
	LastErrorAt string `json:"lastErrorAt,omitempty"`
}

var rpcStats = struct {
	sync.Mutex
	byName map[string]*rpcStat
	busy   int64
}{byName: map[string]*rpcStat{}}

func observeRPC(name, display string, took time.Duration, response map[string]any, lane bool) {
	ms := took.Milliseconds()
	_, failed := response["error"]
	rpcStats.Lock()
	st := rpcStats.byName[name]
	if st == nil {
		if len(rpcStats.byName) >= 256 {
			rpcStats.Unlock()
			return
		}
		st = &rpcStat{}
		rpcStats.byName[name] = st
	}
	st.Count++
	st.TotalMs += ms
	if ms > st.MaxMs {
		st.MaxMs = ms
	}
	if failed {
		st.Errors++
		message := diaglog.RedactText(fmt.Sprint(response["error"]))
		if len(message) > 160 {
			message = message[:160]
		}
		st.LastError, st.LastErrorAt = message, time.Now().UTC().Format(time.RFC3339)
	}
	if took >= slowRPC {
		st.Slow++
	}
	rpcStats.Unlock()
	if took >= slowRPC {
		diaglog.Warn("socket.rpc", "Slow terminal request", "rpc", name, "ms", ms, "lane", lane, "display", diaglog.Commander(display), "failed", failed)
	}
}

// observeWait logs a request that waited long in the connection's inbox
// before it started (an earlier request held the ordered path).
func observeWait(name, display string, waited time.Duration) {
	if waited >= slowRPC {
		diaglog.Warn("socket.rpc", "Terminal request waited before it started", "rpc", name, "waitedMs", waited.Milliseconds(), "display", diaglog.Commander(display))
	}
}

func countLaneBusy() {
	rpcStats.Lock()
	rpcStats.busy++
	rpcStats.Unlock()
}

// RPCStatistics summarises request timings for the diagnostic export.
func RPCStatistics() map[string]any {
	rpcStats.Lock()
	defer rpcStats.Unlock()
	names := make([]string, 0, len(rpcStats.byName))
	for name := range rpcStats.byName {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make(map[string]rpcStat, len(names))
	for _, name := range names {
		out[name] = *rpcStats.byName[name]
	}
	return map[string]any{"requests": out, "laneBusyRefusals": rpcStats.busy}
}

// logSocketClosed records why a terminal connection ended (G4I P1-04): the
// close code and reason sent by the display, a network failure, or the
// server ending it (ping timeout, session expiry, shutdown).
func logSocketClosed(err error, ctx context.Context, display string, lan bool, lasted time.Duration, requests int64) {
	code := websocket.CloseStatus(err)
	cause := "network"
	switch {
	case ctx.Err() != nil:
		cause = "server"
	case code == websocket.StatusNormalClosure || code == websocket.StatusGoingAway:
		cause = "display"
	case code != -1:
		cause = "display-error"
	case errors.Is(err, context.DeadlineExceeded):
		cause = "timeout"
	}
	level := diaglog.Info
	if cause == "network" || cause == "display-error" {
		level = diaglog.Warn
	}
	level("socket.lifecycle", "Terminal connection closed", "display", diaglog.Commander(display), "lan", lan, "cause", cause, "closeCode", int(code), "seconds", int(lasted.Seconds()), "requests", requests)
}

// rateLimit admits at most n events per window.
type rateLimit struct {
	mu     sync.Mutex
	n      int
	window time.Duration
	times  []time.Time
}

func newRateLimit(n int, window time.Duration) *rateLimit {
	return &rateLimit{n: n, window: window}
}

func (r *rateLimit) allow() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	kept := r.times[:0]
	for _, t := range r.times {
		if now.Sub(t) < r.window {
			kept = append(kept, t)
		}
	}
	r.times = kept
	if len(r.times) >= r.n {
		return false
	}
	r.times = append(r.times, now)
	return true
}

// printable keeps at most n printable characters of s.
func printable(s string, n int) string {
	var b []rune
	for _, r := range s {
		if len(b) >= n {
			break
		}
		if unicode.IsPrint(r) {
			b = append(b, r)
		}
	}
	return string(b)
}
