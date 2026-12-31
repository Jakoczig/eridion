package webapp

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestG4ECanonicalMapReadsOnMainAndPaired(t *testing.T) {
	server, owner, paired, remoteURL, _ := g2eFixture(t)
	server.legacyTrial = true
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dial := func(client *http.Client, origin string) *websocket.Conn {
		t.Helper()
		conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(origin, "http")+"/?compat=g4a", &websocket.DialOptions{
			HTTPClient: client,
			HTTPHeader: http.Header{"Origin": {origin}},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.CloseNow() })
		return conn
	}
	main, viewer := dial(owner, server.URL()), dial(paired, remoteURL)
	frame := map[string]any{"x": []int{-100, 100}, "y": []int{-50, 50}, "z": []int{-100, 100}}
	reads := []struct {
		name string
		body map[string]any
	}{
		{"getGoNavigationContext", nil},
		{"getGoAtlasView", map[string]any{"frame": frame, "pixels": 512}},
		{"getGoSpatialView", map[string]any{"low": []int{-100, -50, -100}, "high": []int{100, 50, 100}}},
	}
	type sample struct {
		bytes int
		time  time.Duration
	}
	var samples [2]sample
	for i := 0; i < 10; i++ {
		for _, r := range reads {
			var payloads [2]json.RawMessage
			for j, display := range []*websocket.Conn{main, viewer} {
				start := time.Now()
				response := rpcMessage(t, ctx, display, r.name, r.body)
				samples[j].time += time.Since(start)
				if len(response["error"]) > 0 || len(response["message"]) == 0 {
					t.Fatalf("display %d could not read %s: %v", j, r.name, response)
				}
				payloads[j] = response["message"]
				samples[j].bytes += len(payloads[j])
				if r.name == "getGoNavigationContext" {
					var value struct{ Navigation json.RawMessage }
					if err := json.Unmarshal(payloads[j], &value); err != nil || !strings.Contains(string(value.Navigation), "galaxyRoute") {
						t.Fatalf("missing verified map route: %s", payloads[j])
					}
					payloads[j] = value.Navigation // Display policy is device-specific.
				}
			}
			if string(payloads[0]) != string(payloads[1]) {
				t.Fatalf("display projections disagree for %s: %s / %s", r.name, payloads[0], payloads[1])
			}
		}
	}
	for _, mutation := range []string{"configureGoAtlas", "configureGoSpatial", "installGoBubble", "setGoCompanion"} {
		if reply := rpcMessage(t, ctx, viewer, mutation, map[string]any{}); !strings.Contains(string(reply["error"]), launcherOnlyError) {
			t.Fatalf("paired display reached %s: %v", mutation, reply)
		}
	}
	t.Logf("30 synthetic serial map reads each; response message bytes and end-to-end loopback RPC time, main %d bytes / %s, paired TLS %d bytes / %s",
		samples[0].bytes, samples[0].time, samples[1].bytes, samples[1].time)
}
