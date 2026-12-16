package webapp

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// recordEntries makes the named requests block until release and records
// every request name that starts executing.
func recordEntries(t *testing.T, block ...string) (entered func() []string, release func(), readerClosed <-chan struct{}) {
	t.Helper()
	var mu sync.Mutex
	var names []string
	gate := make(chan struct{})
	closed := make(chan struct{}, 8)
	var once sync.Once
	rpcTestDelay = func(name string) {
		mu.Lock()
		names = append(names, name)
		mu.Unlock()
		if slices.Contains(block, name) {
			<-gate
		}
	}
	socketReaderClosed = func() { closed <- struct{}{} }
	release = func() { once.Do(func() { close(gate) }) }
	t.Cleanup(func() { release(); rpcTestDelay, socketReaderClosed = nil, nil })
	entered = func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(names)
	}
	return entered, release, closed
}

func waitSocketsClosed(t *testing.T, s *Server) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s.socketMu.Lock()
		n := len(s.sockets)
		s.socketMu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("connection handler did not finish")
}

func rawSend(t *testing.T, conn *websocket.Conn, id, name string, message any) {
	t.Helper()
	data, _ := json.Marshal(map[string]any{"requestId": id, "name": name, "message": message})
	if err := conn.Write(context.Background(), websocket.MessageText, data); err != nil {
		t.Fatal(err)
	}
}

// G4I concurrency check 1: requests read before a disconnect but not yet
// started, including a native game action, never execute after the display
// is gone.
func TestDisconnectDropsBufferedRequestsAndGameActions(t *testing.T) {
	s, owner, _, _, _ := g2eFixture(t)
	s.legacyTrial = true
	entered, release, readerClosed := recordEntries(t, "getMaterials")
	c := dialLane(t, s, owner)
	c.send(t, "inline-slow", "getMaterials") // holds the ordered path
	time.Sleep(50 * time.Millisecond)
	rawSend(t, c.conn, "game", "runG4FGameAction", map[string]any{"id": "fixture-disconnect-01", "action": "shipLights.toggle", "ticket": "t", "acknowledge": true})
	rawSend(t, c.conn, "after", "getShipStatus", map[string]any{})
	time.Sleep(50 * time.Millisecond) // both frames are read into the inbox
	c.conn.CloseNow()
	select {
	case <-readerClosed:
	case <-time.After(5 * time.Second):
		t.Fatal("reader did not observe the disconnect")
	}
	release()
	waitSocketsClosed(t, s)
	if got := entered(); !slices.Equal(got, []string{"getMaterials"}) {
		t.Fatalf("requests executed after the disconnect: %v", got)
	}
}

// Queued read-lane work does not start after the display disconnects; only
// the reads already running finish.
func TestDisconnectStopsQueuedLaneWork(t *testing.T) {
	s, owner, _, _, _ := g2eFixture(t)
	s.legacyTrial = true
	entered, release, readerClosed := recordEntries(t, "getExplorationInventory")
	c := dialLane(t, s, owner)
	for i := 0; i < readLaneQueue; i++ {
		c.send(t, fmt.Sprintf("read-%d", i), "getExplorationInventory")
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(entered()) < readLaneWorkers && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	c.conn.CloseNow()
	select {
	case <-readerClosed:
	case <-time.After(5 * time.Second):
		t.Fatal("reader did not observe the disconnect")
	}
	release()
	waitSocketsClosed(t, s)
	time.Sleep(100 * time.Millisecond) // any queued worker would start now
	if got := entered(); len(got) != readLaneWorkers {
		t.Fatalf("%d reads executed, want only the %d already running: %v", len(got), readLaneWorkers, got)
	}
}

// A game action whose connection context has ended is refused before any
// operation starts.
func TestGameActionRefusedAfterConnectionContextEnds(t *testing.T) {
	s, _, _, _, _ := g2eFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	raw, _ := json.Marshal(map[string]any{"id": "fixture-cancelled-01", "action": "shipLights.toggle", "ticket": "t", "acknowledge": true})
	_, err := s.gameControlRPC(ctx, "runG4FGameAction", raw, socketPrincipal{role: "owner", valid: func() bool { return true }}, s.account.current())
	if err == nil || !strings.Contains(err.Error(), "explicitly arm") {
		t.Fatalf("a game action from an ended connection was not refused at authorization: %v", err)
	}
	if v := s.gameControls.View(); v.Operation != nil {
		t.Fatalf("an operation started: %+v", v.Operation)
	}
}
