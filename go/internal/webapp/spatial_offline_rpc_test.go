package webapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/atlas"
	"github.com/Jakoczig/eridion/go/internal/atlas/atlastest"
)

// 22 December (review): the owner's offline atlas RPCs end to end. An
// update whose signed total differs from the installed release is confirmed
// against its own release, total and plan; stale confirmations are refused;
// the pending update is paused and resumed (also after a restart) while the
// installed offline atlas stays complete; the switch happens when complete.
func TestOfflineAtlasUpdateThroughTheOwnerRPC(t *testing.T) {
	var mu sync.Mutex
	files, totalA := atlastest.Release("../atlas/testdata", strings.Repeat("a", 24), time.Now().Add(-time.Hour), false)
	var hold chan struct{}
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		path := strings.TrimPrefix(r.URL.Path, "/atlas/spatial/")
		mu.Lock()
		b, ok := files[path]
		h := hold
		mu.Unlock()
		if h != nil && strings.HasPrefix(path, "assets/blocks/") {
			select {
			case <-h:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
		}
		if !ok {
			return &http.Response{StatusCode: 404, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		return &http.Response{StatusCode: 200, ContentLength: int64(len(b)), Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	})}
	root := t.TempDir()
	s := &Server{spatial: atlas.NewSpatialWith(context.Background(), root, client, atlastest.PublicKey(), time.Now)}
	defer func() { s.spatial.Close() }()
	ctx := context.Background()
	rpc := func(name string, message any) (atlas.SpatialStatus, error) {
		t.Helper()
		raw, _ := json.Marshal(message)
		v, err := s.spatialRPC(ctx, name, raw, true)
		if err != nil {
			return atlas.SpatialStatus{}, err
		}
		return v.(atlas.SpatialStatus), nil
	}
	must := func(name string, message any) atlas.SpatialStatus {
		t.Helper()
		v, err := rpc(name, message)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return v
	}
	wait := func(what string, ok func(atlas.SpatialStatus) bool) atlas.SpatialStatus {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for {
			v := must("getGoSpatialStatus", map[string]any{})
			if ok(v) {
				return v
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: %+v", what, v)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	a, b := strings.Repeat("a", 24), strings.Repeat("b", 24)
	must("configureGoSpatial", map[string]any{"downloads": true})
	must("updateGoSpatial", map[string]any{})
	v := wait("installed with a ready plan", func(v atlas.SpatialStatus) bool { return v.Installed == a && !v.Busy && v.OfflinePlanReady })
	if v.OfflineTarget != a || v.OfflineTargetTotal != totalA {
		t.Fatalf("plan for A: %+v", v)
	}
	must("startGoSpatialOffline", map[string]any{"release": v.OfflineTarget, "bytes": v.OfflineTargetTotal, "needed": v.OfflineNeeded})
	wait("A complete", func(v atlas.SpatialStatus) bool { return v.OfflineComplete && !v.OfflineRunning })
	// Release B changes a root, so its signed total differs from A's.
	filesB, totalB := atlastest.Release("../atlas/testdata", b, time.Now().Add(-time.Minute), true)
	if totalB == totalA {
		t.Fatal("the fixture's totals do not differ")
	}
	mu.Lock()
	for k, x := range filesB {
		files[k] = x
	}
	hold = make(chan struct{})
	mu.Unlock()
	must("updateGoSpatial", map[string]any{})
	v = wait("B pending and running with its plan", func(v atlas.SpatialStatus) bool {
		return v.OfflinePending == b && v.OfflineRunning && v.OfflinePlanReady && v.OfflineTarget == b
	})
	if v.OfflineTargetTotal != totalB || v.Installed != a || !v.OfflineComplete {
		t.Fatalf("pending B: %+v", v)
	}
	// Cancel the pending update: A stays installed, complete and offline.
	must("pauseGoSpatialOffline", map[string]any{})
	mu.Lock()
	close(hold)
	hold = nil
	mu.Unlock()
	v = wait("paused", func(v atlas.SpatialStatus) bool { return !v.OfflineRunning })
	if !v.OfflinePaused || !v.OfflineWanted || v.Installed != a || !v.OfflineComplete || v.OfflinePending != b {
		t.Fatalf("after cancelling the update: %+v", v)
	}
	// A restart keeps it paused.
	s.spatial.Close()
	s.spatial = atlas.NewSpatialWith(context.Background(), root, client, atlastest.PublicKey(), time.Now)
	v = wait("plan for B after the restart", func(v atlas.SpatialStatus) bool { return v.OfflinePlanReady && v.OfflineTarget == b })
	if v.OfflineRunning || !v.OfflinePaused || v.Installed != a || !v.OfflineComplete {
		t.Fatalf("after a restart: %+v", v)
	}
	// Stale confirmations: A's release, A's total, a smaller download.
	for _, c := range []map[string]any{
		{"release": a, "bytes": totalA, "needed": v.OfflineNeeded},
		{"release": b, "bytes": totalA, "needed": v.OfflineNeeded},
		{"release": b, "bytes": totalB, "needed": v.OfflineNeeded - 1},
		{"bytes": totalB, "needed": v.OfflineNeeded},
	} {
		if _, err := rpc("startGoSpatialOffline", c); err == nil {
			t.Fatalf("stale confirmation accepted: %v", c)
		}
	}
	if v = must("getGoSpatialStatus", map[string]any{}); v.OfflineRunning || v.Installed != a {
		t.Fatalf("a refused confirmation started a download: %+v", v)
	}
	// Resume with the right confirmation: the switch happens when complete.
	must("startGoSpatialOffline", map[string]any{"release": b, "bytes": totalB, "needed": v.OfflineNeeded})
	wait("switched to B", func(v atlas.SpatialStatus) bool {
		return v.Installed == b && v.OfflineComplete && !v.OfflineRunning && v.OfflinePending == "" && !v.OfflinePaused
	})
}
