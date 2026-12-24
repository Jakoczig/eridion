package atlas

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// signedSpatialRelease publishes a release built from manifest and its
// index and block files with the fixture's signing key (bounded synthetic
// data; the production dataset is never downloaded in tests). The total is
// the exact size of the indexes and blocks.
func signedSpatialRelease(t testing.TB, id string, issued time.Time, manifest []byte, assets map[string][]byte, systems int64) map[string][]byte {
	t.Helper()
	key := ed25519.NewKeyFromSeed(make([]byte, 32))
	pub := key.Public().(ed25519.PublicKey)
	sign := func(x any) []byte {
		b, _ := json.Marshal(x)
		v, _ := parseJSON(b, 16<<20)
		c, _ := canonical(v)
		b, _ = json.Marshal(map[string]any{"payload": x, "signature": map[string]any{"algorithm": "Ed25519", "key_id": digest(pub)[:16], "value": base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, c))}})
		return b
	}
	bubble, _ := os.ReadFile("testdata/spatial-v1/bubble-350.zip")
	m, err := parseSpatial(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	blocks := 0
	for name, b := range assets {
		total += int64(len(b))
		if strings.HasPrefix(name, "assets/blocks/") {
			blocks++
		}
	}
	d := spatialDistribution{Protocol: spatialProtocol, ID: id, Format: spatialFormat, Frozen: frozenSpatial, RootLY: 800, Systems: systems, Roots: len(m.Roots), Indexes: len(m.Roots), Blocks: blocks, Prefix: "assets/", Total: total}
	d.Source.URL = sourceURL
	d.Source.SHA256 = m.Source.SHA256
	d.Source.Bytes = 100
	d.Source.Fresh = true
	d.Spatial = Asset{Path: "releases/" + id + "/spatial.json", Bytes: int64(len(manifest)), SHA256: digest(manifest)}
	d.Bubble = spatialBubbleAsset{Path: "assets/bubbles/" + digest(bubble) + ".zip", Bytes: int64(len(bubble)), SHA256: digest(bubble), Radius: 350, Systems: 5}
	descriptor := sign(d)
	p := spatialPointer{Protocol: spatialProtocol, ID: id, Path: "releases/" + id + "/distribution.json", Hash: digest(descriptor), Issued: issued, Expires: issued.Add(48 * time.Hour)}
	files := map[string][]byte{"latest.json": sign(p), p.Path: descriptor, d.Spatial.Path: manifest, d.Bubble.Path: bubble}
	for k, v := range assets {
		files[k] = v
	}
	return files
}

// fixtureAssets reads the fixture's indexes and blocks.
func fixtureAssets(t testing.TB) (map[string]any, map[string][]byte) {
	t.Helper()
	raw, _ := os.ReadFile("testdata/spatial-v1/spatial.json")
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	m, _ := parseSpatial(raw)
	assets := map[string][]byte{}
	for _, r := range m.Roots {
		b, _ := os.ReadFile("testdata/spatial-v1/indexes/" + r.SHA256 + ".json")
		assets["assets/indexes/"+r.SHA256+".json"] = b
		ds, _ := parseSpatialIndex(b, r, m.RootLY)
		for _, d := range ds {
			b, _ = os.ReadFile("testdata/spatial-v1/blocks/" + d.SHA256 + ".z")
			assets["assets/blocks/"+d.SHA256+".z"] = b
		}
	}
	return manifest, assets
}

// releaseA is the fixture as published; releaseB genuinely changes the root
// at cell [1,0,0] (800–1600 LY along x, outside the Bubble): a new index and
// a new block with two systems instead of one. The other roots, their
// blocks and the Bubble are shared.
func releaseA(t testing.TB, issued time.Time) map[string][]byte {
	manifest, assets := fixtureAssets(t)
	raw, _ := json.Marshal(manifest)
	return signedSpatialRelease(t, strings.Repeat("a", 24), issued, raw, assets, 8)
}

func releaseB(t testing.TB, issued time.Time) (map[string][]byte, []string) {
	manifest, assets := fixtureAssets(t)
	points := [][3]int32{{25700, 100, 100}, {25800, 200, 150}}
	frame := make([]byte, 8+12*len(points))
	copy(frame, "ESP1")
	binary.LittleEndian.PutUint32(frame[4:], uint32(len(points)))
	for i, p := range points {
		for a := range 3 {
			binary.LittleEndian.PutUint32(frame[8+i*12+a*4:], uint32(p[a]))
		}
	}
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(frame)
	w.Close()
	block := z.Bytes()
	index, _ := json.Marshal([]map[string]any{{"bytes": len(block), "count": 2, "hi": []int{25801, 201, 151}, "lo": []int{25700, 100, 100}, "sha256": digest(block)}})
	roots := manifest["roots"].([]any)
	var removed []string
	for i, r := range roots {
		root := r.(map[string]any)
		cell := root["cell"].([]any)
		if cell[0].(float64) == 1 && cell[1].(float64) == 0 && cell[2].(float64) == 0 {
			old := root["sha256"].(string)
			oldIndex := assets["assets/indexes/"+old+".json"]
			var oldBlocks []spatialBlock
			_ = json.Unmarshal(oldIndex, &oldBlocks)
			delete(assets, "assets/indexes/"+old+".json")
			removed = append(removed, "indexes/"+old+".json")
			for _, b := range oldBlocks {
				delete(assets, "assets/blocks/"+b.SHA256+".z")
				removed = append(removed, "blocks/"+b.SHA256+".z")
			}
			roots[i] = map[string]any{"bytes": len(index), "cell": []int{1, 0, 0}, "count": 2, "sha256": digest(index)}
		}
	}
	manifest["systems"] = 9
	assets["assets/indexes/"+digest(index)+".json"] = index
	assets["assets/blocks/"+digest(block)+".z"] = block
	raw, _ := json.Marshal(manifest)
	return signedSpatialRelease(t, strings.Repeat("b", 24), issued, raw, assets, 9), removed
}

// far is the volume of the changed root, outside the Bubble.
var far = SpatialQuery{Low: [3]float64{790, -10, -10}, High: [3]float64{1610, 10, 10}}

func offlineTestSetup(t *testing.T) (*spatialServer, string, []byte, *int64) {
	t.Helper()
	previous, delay := freeDisk, offlineRetryDelay
	free := int64(1 << 40)
	freeDisk = func(string) (int64, error) { return atomic.LoadInt64(&free), nil }
	offlineRetryDelay = time.Millisecond
	t.Cleanup(func() { freeDisk, offlineRetryDelay = previous, delay })
	_, key := spatialRelease(t, strings.Repeat("a", 24), time.Now(), 1)
	return &spatialServer{files: releaseA(t, time.Now().UTC().Add(-time.Hour))}, t.TempDir(), key, &free
}

func completeOffline(t *testing.T, m *SpatialManager) {
	t.Helper()
	if e := m.Configure(SpatialPreferences{Downloads: true}); e != nil {
		t.Fatal(e)
	}
	if e := m.Update(context.Background(), true); e != nil {
		t.Fatal(e)
	}
	if e := startOffline(m, m.Status().OfflineTotal); e != nil {
		t.Fatal(e)
	}
	waitSpatial(t, m, "offline complete", func(s SpatialStatus) bool { return s.OfflineComplete && !s.OfflineRunning })
}

func farPoints(t *testing.T, m *SpatialManager) int {
	t.Helper()
	m.ioMu.Lock()
	m.cachedKey = ""
	m.ioMu.Unlock()
	v, e := m.View(far, false)
	if e != nil || !v.Complete {
		t.Fatalf("far view: %+v %v", v, e)
	}
	return len(v.Points)
}

func publish(s *spatialServer, files map[string][]byte) {
	s.mu.Lock()
	for k, v := range files {
		s.files[k] = v
	}
	s.mu.Unlock()
}

// 21 December (review finding 1): an offline update keeps the previous
// complete release active until the new one, with every index, block and
// its Bubble, is verified. A failed, interrupted or cancelled update keeps
// complete offline operation with the previous release; the update resumes
// from the files already stored and then switches in one step.
func TestSpatialOfflineUpdateIsAtomic(t *testing.T) {
	server, dir, key, _ := offlineTestSetup(t)
	m := newSpatial(context.Background(), dir, server.client(), key, time.Now)
	defer func() { m.Close() }()
	completeOffline(t, m)
	a := strings.Repeat("a", 24)
	b := strings.Repeat("b", 24)
	if n := farPoints(t, m); n != 1 {
		t.Fatalf("release A far points: %d", n)
	}
	filesB, removed := releaseB(t, time.Now().UTC().Add(-time.Minute))
	newBlock := ""
	for k := range filesB {
		if strings.HasPrefix(k, "assets/blocks/") && server.files[k] == nil {
			newBlock = k
		}
	}
	publish(server, filesB)
	// The new release's changed block fails: the update stops, A stays.
	server.mu.Lock()
	server.fail = func(p string) bool { return p == newBlock }
	server.mu.Unlock()
	if e := m.Update(context.Background(), true); e != nil {
		t.Fatal(e)
	}
	s := waitSpatial(t, m, "failed update", func(s SpatialStatus) bool { return !s.OfflineRunning && s.OfflineError != "" })
	if s.Installed != a || !s.OfflineComplete || s.OfflinePending != b {
		t.Fatalf("after a failed update: %+v", s)
	}
	before := server.assetCalls()
	if n := farPoints(t, m); n != 1 || server.assetCalls() != before {
		t.Fatal("release A not served offline during a failed update")
	}
	// An interrupted update (the service stops while the job waits on the
	// changed block): after a restart A is still complete and active.
	release := make(chan struct{})
	var once sync.Once
	server.mu.Lock()
	server.fail = nil
	server.hold = func(p string) {
		if p == newBlock {
			<-release
		}
	}
	server.mu.Unlock()
	m.resumeOffline()
	waitSpatial(t, m, "update running", func(s SpatialStatus) bool { return s.OfflineRunning })
	go func() { time.Sleep(100 * time.Millisecond); once.Do(func() { close(release) }) }()
	m.Close()
	once.Do(func() { close(release) })
	server.mu.Lock()
	server.hold = nil
	server.mu.Unlock()
	m = newSpatial(context.Background(), dir, server.client(), key, time.Now)
	if s = m.Status(); s.Installed != a || s.OfflinePending != b {
		t.Fatalf("after an interrupted update: %+v", s)
	}
	// It resumes by itself after the restart and switches in one step.
	s = waitSpatial(t, m, "update complete", func(s SpatialStatus) bool { return s.Installed == b && s.OfflineComplete && !s.OfflineRunning })
	if s.OfflinePending != "" || s.Previous != a || !s.BubbleInstalled {
		t.Fatalf("after the switch: %+v", s)
	}
	before = server.assetCalls()
	if n := farPoints(t, m); n != 2 || server.assetCalls() != before {
		t.Fatalf("release B not served offline: %d points", n)
	}
	for _, p := range removed {
		if _, e := os.Stat(filepath.Join(dir, "offline", filepath.FromSlash(p))); e == nil {
			t.Fatalf("release A's replaced file kept: %s", p)
		}
	}
}

// 21 December (review findings 2 and 7): an update without enough free
// space does not start, leaves the previous release complete and active,
// and continues once space is available. Cancelling an update keeps A.
func TestSpatialOfflineUpdateWithoutSpaceKeepsThePreviousRelease(t *testing.T) {
	server, dir, key, free := offlineTestSetup(t)
	m := newSpatial(context.Background(), dir, server.client(), key, time.Now)
	defer m.Close()
	completeOffline(t, m)
	a := strings.Repeat("a", 24)
	filesB, _ := releaseB(t, time.Now().UTC().Add(-time.Minute))
	publish(server, filesB)
	atomic.StoreInt64(free, 1<<20)
	before := server.assetCalls()
	if e := m.Update(context.Background(), true); e != nil {
		t.Fatal(e)
	}
	s := waitSpatial(t, m, "update refused", func(s SpatialStatus) bool {
		return !s.OfflineRunning && strings.Contains(s.OfflineError, "free disk space")
	})
	if s.Installed != a || !s.OfflineComplete || server.assetCalls() != before {
		t.Fatalf("an update without space changed A or downloaded: %+v", s)
	}
	if n := farPoints(t, m); n != 1 {
		t.Fatal("A not served")
	}
	// Cancelling the update keeps A complete and active.
	if e := m.StopOffline(false); e != nil {
		t.Fatal(e)
	}
	if s = m.Status(); s.Installed != a || !s.OfflineComplete || s.OfflinePending != "" {
		t.Fatalf("after cancelling: %+v", s)
	}
	// With space and offline mode on again, a new update completes.
	atomic.StoreInt64(free, 1<<40)
	if e := startOffline(m, m.Status().OfflineTotal); e != nil {
		t.Fatal(e)
	}
	if e := m.Update(context.Background(), true); e != nil {
		t.Fatal(e)
	}
	waitSpatial(t, m, "update complete", func(s SpatialStatus) bool {
		return s.Installed == strings.Repeat("b", 24) && s.OfflineComplete && !s.OfflineRunning
	})
}

// 21 December (review finding 2): the requirement counts only the target
// release's own stored files; unrelated files in the store do not lower it,
// and allocation, staging and the margin are added.
func TestSpatialOfflinePlanCountsTheTargetsOwnFiles(t *testing.T) {
	server, dir, key, _ := offlineTestSetup(t)
	m := newSpatial(context.Background(), dir, server.client(), key, time.Now)
	defer m.Close()
	completeOffline(t, m)
	filesB, _ := releaseB(t, time.Now().UTC().Add(-time.Minute))
	publish(server, filesB)
	// Stage B's metadata without switching (offline mode keeps A active).
	server.mu.Lock()
	server.fail = func(p string) bool { return strings.HasPrefix(p, "assets/") }
	server.mu.Unlock()
	if e := m.Update(context.Background(), true); e != nil {
		t.Fatal(e)
	}
	waitSpatial(t, m, "update stopped", func(s SpatialStatus) bool { return !s.OfflineRunning && s.OfflinePending != "" })
	// An unrelated large file in the store must not count as reusable.
	stray := filepath.Join(dir, "offline", "blocks", strings.Repeat("c", 64)+".z")
	if e := os.WriteFile(stray, make([]byte, 1<<20), 0600); e != nil {
		t.Fatal(e)
	}
	p, e := m.planOffline(strings.Repeat("b", 24))
	if e != nil {
		t.Fatal(e)
	}
	var changed int64
	for k, v := range filesB {
		if (strings.HasPrefix(k, "assets/indexes/") || strings.HasPrefix(k, "assets/blocks/")) && !m.storedSize(spatialNeed{k, int64(len(v)), digest(v)}) {
			changed += int64(len(v))
		}
	}
	_, d, _, _ := m.readRelease(strings.Repeat("b", 24))
	if changed == 0 || p.Needed != changed || p.Reusable != d.Total-changed {
		t.Fatalf("plan %+v, changed %d, total %d", p, changed, d.Total)
	}
	if p.Files != 2 || p.Required != p.Needed+2*offlineAllocation+2*(1<<20)+offlineMargin(p.Needed) {
		t.Fatalf("requirement %+v", p)
	}
}

// 21 December (review finding 3): files deleted or truncated while ERIDION
// was closed end the completion after a restart and are repaired with the
// owner's authorization; on a metered pause the repair waits.
func TestSpatialOfflineMissingFilesAfterRestart(t *testing.T) {
	server, dir, key, _ := offlineTestSetup(t)
	m := newSpatial(context.Background(), dir, server.client(), key, time.Now)
	completeOffline(t, m)
	m.Close()
	blocks, _ := os.ReadDir(filepath.Join(dir, "offline", "blocks"))
	indexes, _ := os.ReadDir(filepath.Join(dir, "offline", "indexes"))
	deleted := filepath.Join(dir, "offline", "blocks", blocks[0].Name())
	truncated := filepath.Join(dir, "offline", "indexes", indexes[0].Name())
	if e := os.Remove(deleted); e != nil {
		t.Fatal(e)
	}
	if e := os.Truncate(truncated, 3); e != nil {
		t.Fatal(e)
	}
	// First with the metered pause: incomplete, nothing downloaded.
	raw, _ := os.ReadFile(filepath.Join(dir, "state.json"))
	var state map[string]any
	_ = json.Unmarshal(raw, &state)
	state["metered"] = true
	raw, _ = json.Marshal(state)
	_ = os.WriteFile(filepath.Join(dir, "state.json"), raw, 0600)
	before := server.assetCalls()
	m = newSpatial(context.Background(), dir, server.client(), key, time.Now)
	defer func() { m.Close() }()
	waitSpatial(t, m, "incomplete after restart", func(s SpatialStatus) bool { return !s.OfflineComplete && s.OfflineWanted })
	time.Sleep(50 * time.Millisecond)
	if server.assetCalls() != before {
		t.Fatal("repaired during the metered pause")
	}
	if e := m.Configure(SpatialPreferences{Downloads: true}); e != nil {
		t.Fatal(e)
	}
	waitSpatial(t, m, "repaired", func(s SpatialStatus) bool { return s.OfflineComplete && !s.OfflineRunning })
	for _, p := range []string{deleted, truncated} {
		if st, e := os.Stat(p); e != nil || st.Size() <= 3 {
			t.Fatalf("not repaired: %s", p)
		}
	}
	// A file deleted while running is found when it is read.
	far, _ := os.ReadDir(filepath.Join(dir, "offline", "blocks"))
	for _, f := range far {
		_ = os.Remove(filepath.Join(dir, "offline", "blocks", f.Name()))
	}
	m.ioMu.Lock()
	m.cachedKey = ""
	if m.cache != nil {
		m.cache.reset()
	}
	m.ioMu.Unlock()
	_, _ = m.View(SpatialQuery{Low: [3]float64{790, -10, -10}, High: [3]float64{1610, 10, 10}}, false)
	waitSpatial(t, m, "repaired again", func(s SpatialStatus) bool {
		return s.OfflineComplete && !s.OfflineRunning && len(must(os.ReadDir(filepath.Join(dir, "offline", "blocks")))) == len(far)
	})
}

func must[T any](v T, _ error) T { return v }

// 21 December (review finding 4): the offline installer honours Retry-After
// and the service-wide wait for every request, never runs more than two
// requests at once, and stops sending when cancelled.
func TestSpatialOfflineDownloadsHonourRetryAfterConcurrencyAndCancel(t *testing.T) {
	server, dir, key, _ := offlineTestSetup(t)
	var inflight, peak atomic.Int32
	var mu sync.Mutex
	var waitEnd time.Time
	var violations []string
	first := true
	server.around = func(p string) (int, http.Header) {
		mu.Lock()
		if time.Now().Before(waitEnd) {
			violations = append(violations, p)
		}
		mu.Unlock()
		n := inflight.Add(1)
		for {
			old := peak.Load()
			if n <= old || peak.CompareAndSwap(old, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		inflight.Add(-1)
		mu.Lock()
		defer mu.Unlock()
		if first && strings.HasPrefix(p, "assets/blocks/") {
			first = false
			waitEnd = time.Now().Add(time.Second)
			return 503, http.Header{"Retry-After": {"1"}}
		}
		return 0, nil
	}
	m := newSpatial(context.Background(), dir, server.client(), key, time.Now)
	defer m.Close()
	completeOffline(t, m)
	mu.Lock()
	defer mu.Unlock()
	if !waitEnd.After(time.Time{}) || len(violations) != 0 {
		t.Fatalf("requests during the requested wait: %v", violations)
	}
	if p := peak.Load(); p > 2 {
		t.Fatalf("%d requests at once", p)
	}
	// Cancellation: no request starts after the offline download stopped.
	if e := m.StopOffline(true); e != nil {
		t.Fatal(e)
	}
	server.mu.Lock()
	server.hold = func(string) { time.Sleep(200 * time.Millisecond) }
	server.mu.Unlock()
	mu.Unlock()
	if e := startOffline(m, m.Status().OfflineTotal); e != nil {
		t.Fatal(e)
	}
	waitSpatial(t, m, "running", func(s SpatialStatus) bool { return s.OfflineRunning })
	if e := m.StopOffline(false); e != nil {
		t.Fatal(e)
	}
	waitSpatial(t, m, "stopped", func(s SpatialStatus) bool { return !s.OfflineRunning })
	stopped := server.assetCalls()
	time.Sleep(400 * time.Millisecond)
	mu.Lock()
	if server.assetCalls() != stopped {
		t.Fatal("requests after cancellation")
	}
}

// 21 December (review finding 4): the nominal estimate for the production
// release (88,660 files, 711,101,231 bytes) is about two hours.
func TestOfflineEstimateForTheProductionRelease(t *testing.T) {
	s := OfflineEstimate(38346+50314, 711101231)
	if s < 6600 || s > 8400 {
		t.Fatalf("estimate %d s", s)
	}
}

// 22 December (review): a confirmation is bound to the target release (a
// pending update), its signed total and the download size the owner saw; a
// pending update pauses and resumes without touching the installed offline
// atlas, also across a restart.
func TestSpatialOfflineConfirmationIsBoundToTheTarget(t *testing.T) {
	server, dir, key, _ := offlineTestSetup(t)
	m := newSpatial(context.Background(), dir, server.client(), key, time.Now)
	defer func() { m.Close() }()
	completeOffline(t, m)
	a, b := strings.Repeat("a", 24), strings.Repeat("b", 24)
	totalA := m.Status().OfflineTotal
	filesB, _ := releaseB(t, time.Now().UTC().Add(-time.Minute))
	publish(server, filesB)
	release := make(chan struct{})
	server.mu.Lock()
	server.hold = func(p string) {
		if strings.HasPrefix(p, "assets/blocks/") {
			<-release
		}
	}
	server.mu.Unlock()
	if e := m.Update(context.Background(), true); e != nil {
		t.Fatal(e)
	}
	s := waitSpatial(t, m, "pending update planned and running", func(s SpatialStatus) bool {
		return s.OfflinePending == b && s.OfflineTarget == b && s.OfflinePlanReady && s.OfflineRunning
	})
	if s.OfflineTargetTotal == totalA || !s.OfflineComplete || s.Installed != a {
		t.Fatalf("pending B: %+v (A total %d)", s, totalA)
	}
	// Pause: the download stops, A stays complete, offline mode stays on.
	if e := m.PauseOfflineUpdate(); e != nil {
		t.Fatal(e)
	}
	close(release)
	s = waitSpatial(t, m, "paused", func(s SpatialStatus) bool { return !s.OfflineRunning })
	if !s.OfflinePaused || !s.OfflineWanted || s.OfflinePending != b || !s.OfflineComplete || s.Installed != a {
		t.Fatalf("after pausing: %+v", s)
	}
	// It stays paused after a restart.
	m.Close()
	server.mu.Lock()
	server.hold = nil
	server.mu.Unlock()
	m = newSpatial(context.Background(), dir, server.client(), key, time.Now)
	time.Sleep(100 * time.Millisecond)
	if s = m.Status(); s.OfflineRunning || !s.OfflinePaused || s.Installed != a || !s.OfflineComplete {
		t.Fatalf("after a restart: %+v", s)
	}
	s = waitSpatial(t, m, "plan for B", func(s SpatialStatus) bool { return s.OfflinePlanReady && s.OfflineTarget == b })
	// Confirmations for the wrong release, its total or a smaller download.
	for _, c := range []struct {
		release       string
		total, needed int64
		want          string
	}{
		{a, totalA, s.OfflineNeeded, "release to download changed"},
		{b, totalA, s.OfflineNeeded, "size changed"},
		{b, s.OfflineTargetTotal, s.OfflineNeeded - 1, "larger than confirmed"},
	} {
		if e := m.StartOffline(c.release, c.total, c.needed); e == nil || !strings.Contains(e.Error(), c.want) {
			t.Fatalf("%+v: %v", c, e)
		}
		if st := m.Status(); st.OfflineRunning || st.Installed != a || !st.OfflineComplete {
			t.Fatalf("a refused confirmation changed the state: %+v", st)
		}
	}
	// The right confirmation resumes it and switches to B when complete.
	if e := m.StartOffline(b, s.OfflineTargetTotal, s.OfflineNeeded); e != nil {
		t.Fatal(e)
	}
	waitSpatial(t, m, "switched to B", func(s SpatialStatus) bool {
		return s.Installed == b && s.OfflineComplete && !s.OfflineRunning && !s.OfflinePaused && s.OfflinePending == ""
	})
}
