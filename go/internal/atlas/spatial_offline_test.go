package atlas

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// spatialRelease is the bounded synthetic signed fixture (testdata/spatial-v1:
// four roots, four blocks, the 350 LY Bubble) published as release id. The
// production dataset is never downloaded in tests.
func spatialRelease(t testing.TB, id string, issued time.Time, total int64) (map[string][]byte, []byte) {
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
	manifest, _ := os.ReadFile("testdata/spatial-v1/spatial.json")
	bubble, _ := os.ReadFile("testdata/spatial-v1/bubble-350.zip")
	m, _ := parseSpatial(manifest)
	d := spatialDistribution{Protocol: spatialProtocol, ID: id, Format: spatialFormat, Frozen: frozenSpatial, RootLY: 800, Systems: 8, Roots: len(m.Roots), Indexes: len(m.Roots), Blocks: len(m.Roots), Prefix: "assets/", Total: total}
	d.Source.URL = sourceURL
	d.Source.SHA256 = m.Source.SHA256
	d.Source.Bytes = 100
	d.Source.Fresh = true
	d.Spatial = Asset{Path: "releases/" + id + "/spatial.json", Bytes: int64(len(manifest)), SHA256: digest(manifest)}
	d.Bubble = spatialBubbleAsset{Path: "assets/bubbles/" + digest(bubble) + ".zip", Bytes: int64(len(bubble)), SHA256: digest(bubble), Radius: 350, Systems: 5}
	descriptor := sign(d)
	p := spatialPointer{Protocol: spatialProtocol, ID: id, Path: "releases/" + id + "/distribution.json", Hash: digest(descriptor), Issued: issued, Expires: issued.Add(48 * time.Hour)}
	files := map[string][]byte{"latest.json": sign(p), p.Path: descriptor, d.Spatial.Path: manifest, d.Bubble.Path: bubble}
	for _, r := range m.Roots {
		b, _ := os.ReadFile("testdata/spatial-v1/indexes/" + r.SHA256 + ".json")
		files["assets/indexes/"+r.SHA256+".json"] = b
		ds, _ := parseSpatialIndex(b, r, m.RootLY)
		for _, d := range ds {
			b, _ = os.ReadFile("testdata/spatial-v1/blocks/" + d.SHA256 + ".z")
			files["assets/blocks/"+d.SHA256+".z"] = b
		}
	}
	return files, pub
}

type spatialServer struct {
	mu    sync.Mutex
	files map[string][]byte
	calls []string
	fail  func(path string) bool
	// hold delays a reply; around may answer with a status and headers
	// (21 December: waits, concurrency and cancellation).
	hold   func(path string)
	around func(path string) (int, http.Header)
}

func (s *spatialServer) client() *http.Client {
	return &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		path := strings.TrimPrefix(r.URL.Path, "/atlas/spatial/")
		s.mu.Lock()
		s.calls = append(s.calls, path)
		b, ok := s.files[path]
		fail := s.fail != nil && s.fail(path)
		hold, around := s.hold, s.around
		s.mu.Unlock()
		if hold != nil {
			hold(path)
		}
		if around != nil {
			if code, header := around(path); code != 0 {
				return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader("")), Header: header}, nil
			}
		}
		// 21 December: a failure is HTTP 500 (503 and 429 are now waits the
		// server asks for, see spatial_backoff.go; this helper used 503).
		code := 200
		if !ok {
			code, b = 404, nil
		} else if fail {
			code, b = 500, nil
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(string(b))), ContentLength: int64(len(b)), Header: http.Header{}}, nil
	})}
}

func (s *spatialServer) assetCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, c := range s.calls {
		if strings.HasPrefix(c, "assets/indexes/") || strings.HasPrefix(c, "assets/blocks/") {
			n++
		}
	}
	return n
}

func waitSpatial(t *testing.T, m *SpatialManager, what string, ok func(SpatialStatus) bool) SpatialStatus {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		s := m.Status()
		if ok(s) {
			return s
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: %+v", what, s)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func offlineFiles(t *testing.T, root string) int {
	t.Helper()
	n := 0
	for _, g := range []string{"indexes", "blocks"} {
		es, _ := os.ReadDir(filepath.Join(root, "offline", g))
		n += len(es)
	}
	return n
}

// 19 December (maintainer request): the full offline atlas starts only with
// the confirmed signed size and enough free disk space, stores every index
// and block of the release, activates atomically, makes no regional request
// afterwards (also after a restart), repairs a damaged file, resumes after a
// failure without repeating stored files, pauses on a metered connection,
// continues incrementally with a new release and is deleted on request.
func TestSpatialFullOfflineAtlas(t *testing.T) {
	previous, delay := freeDisk, offlineRetryDelay
	t.Cleanup(func() { freeDisk, offlineRetryDelay = previous, delay })
	offlineRetryDelay = time.Millisecond
	free := int64(1 << 40)
	freeDisk = func(string) (int64, error) { return free, nil }
	issued := time.Now().UTC().Add(-time.Hour)
	files, key := spatialRelease(t, strings.Repeat("a", 24), issued, 10000)
	server := &spatialServer{files: files}
	dir := t.TempDir()
	m := newSpatial(context.Background(), dir, server.client(), key, time.Now)
	defer func() { m.Close() }()
	if e := startOffline(m, 10000); e == nil {
		t.Fatal("offline atlas before the spatial atlas is installed")
	}
	if e := m.Configure(SpatialPreferences{Downloads: true}); e != nil {
		t.Fatal(e)
	}
	if e := m.Update(context.Background(), true); e != nil {
		t.Fatal(e)
	}
	s := m.Status()
	if s.OfflineTotal != 10000 || s.OfflineComplete || s.OfflineWanted || s.BubbleDiskBytes == 0 || s.MetadataBytes == 0 {
		t.Fatalf("before: %+v", s)
	}
	if e := startOffline(m, 9999); e == nil || !strings.Contains(e.Error(), "size changed") {
		t.Fatalf("unconfirmed size: %v", e)
	}
	free = 1 << 20
	if e := startOffline(m, 10000); e == nil || !strings.Contains(e.Error(), "free disk space") {
		t.Fatalf("disk space: %v", e)
	}
	free = 1 << 40
	// The first attempt fails on one regional block: progress is kept and
	// the error is reported without activation.
	server.fail = func(path string) bool { return strings.HasPrefix(path, "assets/blocks/") }
	if e := startOffline(m, 10000); e != nil {
		t.Fatal(e)
	}
	s = waitSpatial(t, m, "failed attempt", func(s SpatialStatus) bool { return !s.OfflineRunning && s.OfflineError != "" })
	if s.OfflineComplete || !s.OfflineWanted {
		t.Fatalf("after a failure: %+v", s)
	}
	stored := map[string]bool{}
	for _, g := range []string{"indexes", "blocks"} {
		es, _ := os.ReadDir(filepath.Join(dir, "offline", g))
		for _, e := range es {
			stored["assets/"+g+"/"+e.Name()] = true
		}
	}
	if len(stored) == 0 {
		t.Fatal("no progress kept")
	}
	server.mu.Lock()
	server.fail = nil
	server.calls = nil
	server.mu.Unlock()
	if e := startOffline(m, 10000); e != nil {
		t.Fatal(e)
	}
	s = waitSpatial(t, m, "complete", func(s SpatialStatus) bool { return s.OfflineComplete && !s.OfflineRunning })
	if s.OfflineError != "" || s.OfflineRootsDone != s.OfflineRoots || offlineFiles(t, dir) != 8 {
		t.Fatalf("complete: %+v, %d files", s, offlineFiles(t, dir))
	}
	for _, c := range server.calls {
		if stored[c] {
			t.Fatalf("a stored file was downloaded again: %s", c)
		}
	}
	// No regional request after the install, also for owner views outside
	// the Bubble, and after a restart.
	far := SpatialQuery{Low: [3]float64{790, -10, -10}, High: [3]float64{1610, 10, 10}}
	before := server.assetCalls()
	if v, e := m.View(far, true); e != nil || !v.Complete {
		t.Fatalf("offline view: %+v %v", v, e)
	}
	time.Sleep(50 * time.Millisecond)
	if server.assetCalls() != before {
		t.Fatal("regional request with a complete offline atlas")
	}
	m.Close()
	m = newSpatial(context.Background(), dir, server.client(), key, time.Now)
	if s = m.Status(); !s.OfflineComplete || !s.OfflineWanted {
		t.Fatalf("after restart: %+v", s)
	}
	if v, e := m.View(far, true); e != nil || !v.Complete || server.assetCalls() != before {
		t.Fatalf("offline restart: %+v %v", v, e)
	}
	// A damaged file is removed and stored again (the block of the far root
	// is not part of the Bubble, so it is read from the offline store).
	blocks, _ := os.ReadDir(filepath.Join(dir, "offline", "blocks"))
	for _, b := range blocks {
		if e := os.WriteFile(filepath.Join(dir, "offline", "blocks", b.Name()), []byte("damaged"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	m.ioMu.Lock()
	m.cachedKey = ""
	m.cache.reset()
	m.ioMu.Unlock()
	_, _ = m.View(far, false)
	waitSpatial(t, m, "damage noticed", func(s SpatialStatus) bool { return !s.OfflineComplete || s.OfflineRunning })
	waitSpatial(t, m, "repaired", func(s SpatialStatus) bool { return s.OfflineComplete && !s.OfflineRunning })
	for _, b := range blocks {
		if raw, e := os.ReadFile(filepath.Join(dir, "offline", "blocks", b.Name())); e != nil || string(raw) == "damaged" {
			t.Fatal("damaged file not replaced")
		}
	}
	// A metered connection pauses the download; nothing is requested.
	if e := m.Configure(SpatialPreferences{Downloads: true, Metered: true}); e != nil {
		t.Fatal(e)
	}
	if startOffline(m, 10000) == nil {
		t.Fatal("offline download on a metered connection")
	}
	if e := m.Configure(SpatialPreferences{Downloads: true}); e != nil {
		t.Fatal(e)
	}
	// A new release with the same content downloads nothing again.
	files2, _ := spatialRelease(t, strings.Repeat("b", 24), issued.Add(time.Minute), 10000)
	server.mu.Lock()
	for k, v := range files2 {
		server.files[k] = v
	}
	server.mu.Unlock()
	before = server.assetCalls()
	if e := m.Update(context.Background(), true); e != nil {
		t.Fatal(e)
	}
	s = waitSpatial(t, m, "incremental", func(s SpatialStatus) bool {
		return s.Installed == strings.Repeat("b", 24) && s.OfflineComplete && !s.OfflineRunning
	})
	if server.assetCalls() != before {
		t.Fatal("unchanged files downloaded again for a new release")
	}
	// Turning offline mode off keeps the files unless deletion is confirmed.
	if e := m.StopOffline(false); e != nil || offlineFiles(t, dir) != 8 || m.Status().OfflineWanted {
		t.Fatalf("stop without deletion: %v", e)
	}
	if e := m.StopOffline(true); e != nil || offlineFiles(t, dir) != 0 || m.Status().OfflineComplete {
		t.Fatalf("stop with deletion: %v", e)
	}
}

// The regional cache limit is the owner's choice, the old Offline mode is
// migrated to the metered pause without a download, a check does not
// install, and Clear removes every downloaded spatial file but no other.
func TestSpatialSettingsOfDecember19(t *testing.T) {
	files, key := spatialRelease(t, strings.Repeat("a", 24), time.Now().UTC().Add(-time.Hour), 10000)
	server := &spatialServer{files: files}
	dir := t.TempDir()
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(dir, "state.json"), []byte(`{"downloads":true,"automatic":true,"offline":true,"metered":false,"installed":"","previous":"","bubbleRelease":"","lastCheck":"0001-01-01T00:00:00Z","issued":"0001-01-01T00:00:00Z","etag":""}`), 0600); e != nil {
		t.Fatal(e)
	}
	m := newSpatial(context.Background(), dir, server.client(), key, time.Now)
	defer m.Close()
	if s := m.Status(); s.Offline || !s.Metered || !s.Downloads {
		t.Fatalf("legacy offline mode: %+v", s)
	}
	time.Sleep(50 * time.Millisecond)
	if len(server.calls) != 0 {
		t.Fatal("the migration downloaded")
	}
	if m.Configure(SpatialPreferences{Downloads: true, CacheMiB: 100}) == nil {
		t.Fatal("unsupported cache limit")
	}
	if e := m.Configure(SpatialPreferences{Downloads: true, CacheMiB: 256}); e != nil || m.Status().CacheBudget != 256<<20 {
		t.Fatalf("cache limit: %v", e)
	}
	if e := m.Configure(SpatialPreferences{Downloads: true}); e != nil || m.Status().CacheBudget != 64<<20 {
		t.Fatalf("default cache limit: %v", e)
	}
	if e := m.Check(context.Background()); e != nil {
		t.Fatal(e)
	}
	if s := m.Status(); s.Installed != "" || s.Available != strings.Repeat("a", 24) || !s.UpdateAvailable {
		t.Fatalf("check installed or reported nothing: %+v", s)
	}
	if e := m.Update(context.Background(), true); e != nil {
		t.Fatal(e)
	}
	unrelated := filepath.Join(dir, "keep.txt")
	if e := os.WriteFile(unrelated, []byte("x"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := m.Clear(); e != nil {
		t.Fatal(e)
	}
	s := m.Status()
	if s.Installed != "" || s.BubbleInstalled || s.CacheBytes != 0 {
		t.Fatalf("after clear: %+v", s)
	}
	for _, p := range []string{"bubbles", "releases"} {
		if es, _ := os.ReadDir(filepath.Join(dir, p)); len(es) != 0 {
			t.Fatalf("%s kept %d entries", p, len(es))
		}
	}
	if _, e := os.Stat(unrelated); e != nil {
		t.Fatal("unrelated file deleted")
	}
	if _, e := os.Stat(filepath.Join(dir, "state.json")); errors.Is(e, os.ErrNotExist) {
		t.Fatal("settings deleted")
	}
}

// startOffline confirms total for the current target release, accepting any
// download size (22 December; the confirmation rules themselves are tested in
// TestSpatialOfflineConfirmationIsBoundToTheTarget).
func startOffline(m *SpatialManager, total int64) error {
	m.mu.Lock()
	target := m.offlineTargetLocked()
	m.mu.Unlock()
	return m.StartOffline(target, total, 1<<62)
}
