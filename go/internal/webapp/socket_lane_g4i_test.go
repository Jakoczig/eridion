package webapp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type laneClient struct {
	conn    *websocket.Conn
	mu      sync.Mutex
	replies map[string]map[string]json.RawMessage
	arrived map[string]time.Time
	closed  chan struct{}
}

func dialLane(t *testing.T, s *Server, client *http.Client) *laneClient {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(s.URL(), "http")+"/?compat=g4a", &websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Origin": {s.URL()}}})
	if err != nil {
		t.Fatal(err)
	}
	return laneFrom(t, conn)
}

// laneFrom reads replies from an open terminal connection.
func laneFrom(t *testing.T, conn *websocket.Conn) *laneClient {
	t.Cleanup(func() { conn.CloseNow() })
	c := &laneClient{conn: conn, replies: map[string]map[string]json.RawMessage{}, arrived: map[string]time.Time{}, closed: make(chan struct{})}
	go func() {
		// A browser keeps reading, which answers the server's pings.
		defer close(c.closed)
		for {
			_, raw, err := conn.Read(context.Background())
			if err != nil {
				return
			}
			var m map[string]json.RawMessage
			if json.Unmarshal(raw, &m) != nil {
				continue
			}
			var id string
			if json.Unmarshal(m["requestId"], &id) == nil && id != "" {
				c.mu.Lock()
				c.replies[id], c.arrived[id] = m, time.Now()
				c.mu.Unlock()
			}
		}
	}()
	return c
}

func (c *laneClient) send(t *testing.T, id, name string) {
	t.Helper()
	data, _ := json.Marshal(map[string]any{"requestId": id, "name": name, "message": map[string]any{}})
	if err := c.conn.Write(context.Background(), websocket.MessageText, data); err != nil {
		t.Fatal(err)
	}
}

func (c *laneClient) wait(t *testing.T, id string, within time.Duration) (map[string]json.RawMessage, time.Time) {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		m, at := c.replies[id], c.arrived[id]
		c.mu.Unlock()
		if m != nil {
			return m, at
		}
		select {
		case <-c.closed:
			t.Fatalf("connection closed while waiting for %s", id)
		case <-time.After(5 * time.Millisecond):
		}
	}
	t.Fatalf("no reply to %s within %s", id, within)
	return nil, time.Time{}
}

// G4I P0-01: a request that runs longer than the pong timeout no longer
// closes the terminal connection; a slow read does not hold up an
// unrelated request; an overloaded lane answers with a bounded error.
func TestSlowRequestsDoNotCloseOrBlockTheTerminalConnection(t *testing.T) {
	s, owner, _, _, _ := g2eFixture(t)
	s.legacyTrial = true
	s.pingInterval, s.pongTimeout = 50*time.Millisecond, 250*time.Millisecond
	release := make(chan struct{})
	var once sync.Once
	rpcTestDelay = func(name string) {
		switch name {
		case "getExplorationInventory":
			<-release
		case "getMaterials": // an ordinary inline request, made slow
			time.Sleep(time.Second)
		}
	}
	t.Cleanup(func() { once.Do(func() { close(release) }); rpcTestDelay = nil })
	c := dialLane(t, s, owner)

	// A slow inline request: on G4H the read loop stopped reading pongs and
	// the server closed the connection after 250 ms here.
	c.send(t, "inline-slow", "getMaterials")
	if m, _ := c.wait(t, "inline-slow", 3*time.Second); m["message"] == nil {
		t.Fatalf("inline request failed: %s", m["error"])
	}

	// A slow lane read does not delay an unrelated request.
	c.send(t, "slow-1", "getExplorationInventory")
	time.Sleep(20 * time.Millisecond)
	c.send(t, "fast-1", "getShipStatus")
	if _, at := c.wait(t, "fast-1", time.Second); at.IsZero() {
		t.Fatal("fast request not answered")
	}

	// Saturate the lane: running and waiting reads are bounded.
	for i := 2; i <= readLaneQueue+3; i++ {
		c.send(t, fmt.Sprintf("slow-%d", i), "getExplorationInventory")
	}
	busy := 0
	for i := readLaneQueue + 1; i <= readLaneQueue+3; i++ {
		m, _ := c.wait(t, fmt.Sprintf("slow-%d", i), time.Second)
		var e string
		_ = json.Unmarshal(m["error"], &e)
		if e == readLaneBusyError {
			busy++
		}
	}
	if busy != 3 {
		t.Fatalf("%d of 3 excess reads refused, want 3", busy)
	}
	time.Sleep(600 * time.Millisecond) // several ping intervals while reads wait
	once.Do(func() { close(release) })
	for i := 1; i <= readLaneQueue; i++ {
		m, _ := c.wait(t, fmt.Sprintf("slow-%d", i), 5*time.Second)
		if m["message"] == nil {
			t.Fatalf("queued read slow-%d failed: %s", i, m["error"])
		}
	}
	c.send(t, "after", "getShipStatus")
	c.wait(t, "after", time.Second)
}
