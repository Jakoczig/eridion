package atlas

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// Spatial Atlas settings of 19 December (maintainer request):
//
//   - the regional cache limit is the owner's choice (64 MiB to 1 GiB);
//   - checking for an update never installs it;
//   - the old network-blocking Offline mode becomes the metered pause;
//   - the full offline atlas keeps every published index and block of the
//     installed release in a separate, permanent store that the regional
//     cache never evicts. It starts only after the owner confirmed the signed
//     download size and the free disk space was checked; it downloads with
//     the regional limits (two requests at a time, the shared spacing), can
//     be cancelled and resumes where it stopped, verifies every file against
//     the signed hashes, and activates only when the release is complete.
//     After that the map makes no regional request. A new release downloads
//     only the files it does not share with the stored one. Indexes are read
//     one root at a time, so the galaxy is never held in memory.

var spatialCacheChoices = map[int]bool{0: true, 64: true, 128: true, 256: true, 512: true, 1024: true}

func validCacheMiB(n int) bool { return spatialCacheChoices[n] }

// cacheBudgetLocked is the regional cache limit (caller holds mu).
func (m *SpatialManager) cacheBudgetLocked() int64 {
	if n := m.state.CacheMiB; n > 0 {
		return int64(n) << 20
	}
	return spatialCacheBudget
}

// freeDisk and offlineRetryDelay are replaceable in tests.
var freeDisk = freeDiskBytes
var offlineRetryDelay = time.Second

// offlineMargin: free space kept beyond the download itself.
func offlineMargin(need int64) int64 { return need/10 + 256<<20 }

type offlineJob struct {
	cancel           context.CancelFunc
	running          bool
	release          string
	roots, rootsDone int
	bytes            int64
	err              string
	diskBytes        int64
	diskKnown        bool
}

// migrateLegacyOffline: the old Offline mode blocked every spatial request.
// Its owners keep a blocked network (the metered pause) and nothing is
// downloaded because of the migration.
func (m *SpatialManager) migrateLegacyOffline() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.state.Offline {
		return
	}
	s := m.state
	s.Offline = false
	s.Metered = true
	if m.save(s) == nil {
		m.state = s
	}
}

func offlinePath(assetPath string) string {
	return "offline/" + strings.TrimPrefix(assetPath, "assets/")
}

// offlineAsset reads a verified file of the full offline atlas. A damaged
// file is removed and the atlas is marked incomplete, so it is downloaded
// again (caller holds ioMu).
func (m *SpatialManager) offlineAsset(need spatialNeed) ([]byte, bool) {
	p := offlinePath(need.path)
	b, e := readFile(m.root, p, need.bytes)
	if e != nil {
		return nil, false
	}
	if int64(len(b)) == need.bytes && digest(b) == need.hash {
		return b, true
	}
	_ = os.Remove(filepath.Join(m.root, filepath.FromSlash(p)))
	m.mu.Lock()
	if m.state.OfflineRelease != "" {
		s := m.state
		s.OfflineRelease = ""
		if m.save(s) == nil {
			m.state = s
		}
		m.offline.err = "Offline data damaged; the damaged part is downloaded again"
	}
	m.offline.diskKnown = false
	m.mu.Unlock()
	m.wg.Add(1)
	go func() { defer m.wg.Done(); m.resumeOffline() }()
	return nil, false
}

// offlineDiskBytesLocked: bytes in the offline store (cached between
// changes; the store can hold tens of thousands of files).
func (m *SpatialManager) offlineDiskBytesLocked() int64 {
	if m.offline.running {
		return m.offline.bytes
	}
	if !m.offline.diskKnown {
		var total int64
		for _, g := range []string{"indexes", "blocks"} {
			es, _ := os.ReadDir(filepath.Join(m.root, "offline", g))
			for _, e := range es {
				if st, err := e.Info(); err == nil && st.Mode().IsRegular() {
					total += st.Size()
				}
			}
		}
		m.offline.diskBytes, m.offline.diskKnown = total, true
	}
	return m.offline.diskBytes
}

func (m *SpatialManager) offlineStatusLocked(s *SpatialStatus) {
	s.OfflineWanted = m.state.OfflineWanted
	s.OfflineComplete = m.state.OfflineRelease != "" && m.state.OfflineRelease == m.state.Installed
	s.OfflineRunning = m.offline.running
	s.OfflineBytes = m.offlineDiskBytesLocked()
	s.OfflineTotal = m.distributionData.Total
	s.OfflineRoots, s.OfflineRootsDone = m.offline.roots, m.offline.rootsDone
	s.OfflineError = m.offline.err
	if m.available != nil {
		s.Available = m.available.ID
		s.UpdateAvailable = m.available.ID != m.state.Installed || (m.bubble != nil && m.available.Bubble.SHA256+".zip" != filepath.Base(m.bubble.file.Name()))
	}
	if m.current != nil {
		s.MetadataBytes = m.distributionData.Spatial.Bytes
	}
	if m.bubble != nil {
		if st, e := m.bubble.file.Stat(); e == nil {
			s.BubbleDiskBytes = st.Size()
		}
	}
	if free, e := freeDisk(m.root); e == nil {
		s.DiskFree = free
	}
	if need := s.OfflineTotal - s.OfflineBytes; need > 0 {
		s.OfflineNeeded = need
	}
}

// StartCheck looks for a newer signed release without installing it.
func (m *SpatialManager) StartCheck(automatic bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.allowed() {
		return errors.New("Spatial downloads are paused")
	}
	if m.busy {
		return errors.New("Spatial update already running")
	}
	if automatic && m.now().Sub(m.state.LastCheck) < 24*time.Hour {
		return nil
	}
	m.busy = true
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		e := m.Check(m.ctx)
		m.mu.Lock()
		m.busy = false
		if e != nil {
			m.lastError = e.Error()
		}
		m.mu.Unlock()
	}()
	return nil
}

// Check verifies the published pointer and distribution and remembers them
// as available; nothing is installed.
func (m *SpatialManager) Check(ctx context.Context) error {
	m.operation.Lock()
	defer m.operation.Unlock()
	pb, _, _, e := m.fetch(ctx, "latest.json", 64<<10, "")
	if e != nil {
		return e
	}
	p, e := m.pointer(pb, true)
	if e != nil {
		return e
	}
	m.mu.Lock()
	issued := m.state.Issued
	m.mu.Unlock()
	if p.Issued.Before(issued) {
		return errors.New("Older spatial pointer rejected")
	}
	db, _, _, e := m.fetch(ctx, p.Path, 1<<20, "")
	if e != nil {
		return e
	}
	d, e := m.distribution(db, p)
	if e != nil {
		return e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.state
	s.LastCheck = m.now()
	if e = m.save(s); e != nil {
		return e
	}
	m.state = s
	m.available = &d
	m.lastError = ""
	return nil
}

// StartOffline starts the full offline atlas after the owner confirmed the
// signed download size (total) of the installed release.
func (m *SpatialManager) StartOffline(total int64) error {
	m.mu.Lock()
	if m.current == nil {
		m.mu.Unlock()
		return errors.New("Install the spatial atlas first")
	}
	d := m.distributionData
	if d.Total <= 0 || total != d.Total {
		m.mu.Unlock()
		return errors.New("The full download size changed; check again and confirm the new size")
	}
	if !m.allowed() {
		m.mu.Unlock()
		return errors.New("Spatial downloads are paused")
	}
	need := d.Total - m.offlineDiskBytesLocked()
	if need < 0 {
		need = 0
	}
	free, e := freeDisk(m.root)
	if e != nil {
		m.mu.Unlock()
		return errors.New("Free disk space could not be checked")
	}
	if required := need + offlineMargin(need); free < required {
		m.mu.Unlock()
		return fmt.Errorf("Not enough free disk space: %s needed, %s available", mib(required), mib(free))
	}
	s := m.state
	s.OfflineWanted = true
	if e = m.save(s); e != nil {
		m.mu.Unlock()
		return e
	}
	m.state = s
	m.offline.err = ""
	m.mu.Unlock()
	m.resumeOffline()
	return nil
}

// StopOffline cancels the full offline atlas. With remove the stored files
// are deleted; otherwise they stay and are used while they match the
// installed release.
func (m *SpatialManager) StopOffline(remove bool) error {
	m.mu.Lock()
	if m.offline.cancel != nil {
		m.offline.cancel()
	}
	s := m.state
	s.OfflineWanted = false
	if remove {
		s.OfflineRelease = ""
	}
	e := m.save(s)
	if e == nil {
		m.state = s
	}
	m.mu.Unlock()
	if e != nil || !remove {
		return e
	}
	m.waitOffline()
	m.ioMu.Lock()
	defer m.ioMu.Unlock()
	e = removeSpatialFiles(filepath.Join(m.root, "offline"))
	m.mu.Lock()
	m.offline = offlineJob{}
	m.cachedKey = ""
	if m.cache != nil {
		m.cache.reset()
	}
	m.mu.Unlock()
	m.revision.Add(1)
	return e
}

// waitOffline waits (bounded) until a cancelled offline job has stopped.
func (m *SpatialManager) waitOffline() {
	for range 200 {
		m.mu.Lock()
		running := m.offline.running
		m.mu.Unlock()
		if !running {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// resumeOffline (re)starts the offline download when it is wanted, allowed
// and the installed release is not complete.
func (m *SpatialManager) resumeOffline() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || !m.state.OfflineWanted || m.current == nil || !m.allowed() || m.offline.running || m.state.OfflineRelease == m.state.Installed {
		return
	}
	ctx, cancel := context.WithCancel(m.network)
	release, manifest := m.state.Installed, m.current
	m.offline = offlineJob{cancel: cancel, running: true, release: release, roots: len(manifest.Roots), err: m.offline.err}
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		defer cancel()
		e := m.runOffline(ctx, release, manifest)
		m.mu.Lock()
		m.offline.running = false
		m.offline.diskKnown = false
		switch {
		case e == nil:
			m.offline.err = ""
		case ctx.Err() != nil:
			// Cancelled, paused or superseded: no error to show.
		default:
			m.offline.err = "Offline download stopped: " + e.Error() + ". It continues from here on the next attempt."
		}
		m.mu.Unlock()
	}()
}

func (m *SpatialManager) runOffline(ctx context.Context, release string, manifest *spatialManifest) error {
	keep := make(map[string]bool, len(manifest.Roots)*2)
	for i, r := range manifest.Roots {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		index := spatialNeed{spatialPath("indexes", r.SHA256), r.Bytes, r.SHA256}
		raw, e := m.offlineEnsure(ctx, index)
		if e != nil {
			return e
		}
		keep[index.path] = true
		blocks, e := parseSpatialIndex(raw, r, manifest.RootLY)
		if e != nil {
			return e
		}
		raw = nil
		needs := make(chan spatialNeed)
		failed := make(chan error, 2)
		done := make(chan struct{})
		for range 2 {
			go func() {
				for n := range needs {
					if _, e := m.offlineEnsure(ctx, n); e != nil {
						select {
						case failed <- e:
						default:
						}
					}
				}
				done <- struct{}{}
			}()
		}
		var err error
	feed:
		for _, b := range blocks {
			n := spatialNeed{spatialPath("blocks", b.SHA256), b.Bytes, b.SHA256}
			keep[n.path] = true
			select {
			case needs <- n:
			case err = <-failed:
				break feed
			case <-ctx.Done():
				err = ctx.Err()
				break feed
			}
		}
		close(needs)
		<-done
		<-done
		if err == nil {
			select {
			case err = <-failed:
			default:
			}
		}
		if err != nil {
			return err
		}
		m.mu.Lock()
		m.offline.rootsDone = i + 1
		m.mu.Unlock()
	}
	// Activation: only a complete release of the one still installed.
	m.ioMu.Lock()
	m.mu.Lock()
	if m.state.Installed != release || ctx.Err() != nil {
		m.mu.Unlock()
		m.ioMu.Unlock()
		return context.Canceled
	}
	s := m.state
	s.OfflineRelease = release
	if e := m.save(s); e != nil {
		m.mu.Unlock()
		m.ioMu.Unlock()
		return e
	}
	m.state = s
	if m.queueCancel != nil {
		m.queueCancel()
	}
	m.queueKey = ""
	m.pending = false
	m.mu.Unlock()
	m.revision.Add(1)
	pruneOffline(filepath.Join(m.root, "offline"), keep)
	m.ioMu.Unlock()
	return nil
}

// offlineEnsure stores one verified asset in the offline store: kept if
// already there, copied from the Bubble or the regional cache, otherwise
// downloaded (with retries and backoff).
func (m *SpatialManager) offlineEnsure(ctx context.Context, n spatialNeed) ([]byte, error) {
	target := offlinePath(n.path)
	if b, e := readFile(m.root, target, n.bytes); e == nil {
		if int64(len(b)) == n.bytes && digest(b) == n.hash {
			m.addOffline(n.bytes)
			return b, nil
		}
		_ = os.Remove(filepath.Join(m.root, filepath.FromSlash(target))) // damaged: replaced below
	}
	m.ioMu.Lock()
	b, e := m.asset(n)
	m.ioMu.Unlock()
	if e != nil {
		b, e = m.offlineFetch(ctx, n)
		if e != nil {
			return nil, e
		}
	}
	if e = writeFile(m.root, target, b); e != nil {
		return nil, e
	}
	m.addOffline(n.bytes)
	return b, nil
}

func (m *SpatialManager) addOffline(n int64) {
	m.mu.Lock()
	m.offline.bytes += n
	m.mu.Unlock()
}

func (m *SpatialManager) offlineFetch(ctx context.Context, n spatialNeed) ([]byte, error) {
	var last error
	for attempt := range 4 {
		if attempt > 0 {
			select {
			case <-time.After(time.Duration(1<<attempt) * offlineRetryDelay):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		b, _, _, e := m.fetch(ctx, n.path, n.bytes, "")
		if e == nil && int64(len(b)) == n.bytes && digest(b) == n.hash {
			return b, nil
		}
		if e == nil {
			e = errors.New("a file did not match its signed hash")
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		last = e
	}
	return nil, last
}

// pruneOffline removes stored files the complete release no longer uses.
func pruneOffline(dir string, keep map[string]bool) {
	for _, g := range []string{"indexes", "blocks"} {
		es, _ := os.ReadDir(filepath.Join(dir, g))
		for _, e := range es {
			if !validAssetName(g, e.Name()) || keep["assets/"+g+"/"+e.Name()] || !e.Type().IsRegular() {
				continue
			}
			_ = os.Remove(filepath.Join(dir, g, e.Name()))
		}
	}
}

func validAssetName(group, name string) bool {
	suffix := ".z"
	if group == "indexes" {
		suffix = ".json"
	}
	return strings.HasSuffix(name, suffix) && hashPattern.MatchString(strings.TrimSuffix(name, suffix))
}

// removeSpatialFiles deletes the content-addressed files of one store
// (indexes and blocks) and nothing else.
func removeSpatialFiles(dir string) error {
	var first error
	for _, g := range []string{"indexes", "blocks"} {
		es, _ := os.ReadDir(filepath.Join(dir, g))
		for _, e := range es {
			if !validAssetName(g, e.Name()) || !e.Type().IsRegular() {
				continue
			}
			p := filepath.Join(dir, g, e.Name())
			if e := os.Remove(p); e != nil && first == nil {
				first = e
			}
		}
		_ = os.Remove(filepath.Join(dir, g))
	}
	_ = os.Remove(dir)
	return first
}

// Clear deletes every downloaded spatial file (the 350 LY Bubble, the
// regional cache, the full offline atlas and the release metadata) after
// the owner confirmed it while turning the map off. Settings are kept; the
// map installs again only when it is turned on.
func (m *SpatialManager) Clear() error {
	m.mu.Lock()
	if m.offline.cancel != nil {
		m.offline.cancel()
	}
	if m.queueCancel != nil {
		m.queueCancel()
	}
	m.networkCancel()
	m.network, m.networkCancel = context.WithCancel(m.ctx)
	m.mu.Unlock()
	m.waitOffline()
	m.operation.Lock()
	defer m.operation.Unlock()
	m.ioMu.Lock()
	defer m.ioMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.state
	s.Installed, s.Previous, s.BubbleRelease, s.OfflineRelease, s.OfflineWanted, s.ETag, s.Issued = "", "", "", "", false, "", time.Time{}
	if e := m.save(s); e != nil {
		return e
	}
	m.state = s
	if m.bubble != nil {
		m.bubble.Close()
		m.bubble = nil
	}
	m.current, m.available = nil, nil
	m.distributionData = spatialDistribution{}
	m.offline = offlineJob{}
	m.cachedKey = ""
	if m.cache != nil {
		m.cache.reset()
	}
	first := removeSpatialFiles(filepath.Join(m.root, "offline"))
	if e := removeSpatialFiles(filepath.Join(m.root, "assets")); e != nil && first == nil {
		first = e
	}
	for _, dir := range []string{"bubbles", "releases"} {
		es, _ := os.ReadDir(filepath.Join(m.root, dir))
		for _, e := range es {
			p := filepath.Join(m.root, dir, e.Name())
			switch {
			case dir == "bubbles" && e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".zip") && hashPattern.MatchString(strings.TrimSuffix(e.Name(), ".zip")):
				if e := os.Remove(p); e != nil && first == nil {
					first = e
				}
			case dir == "releases" && e.IsDir() && idPattern.MatchString(e.Name()) && privatefs.CheckPrivate(p) == nil:
				for _, name := range []string{"pointer.json", "distribution.json", "spatial.json"} {
					_ = os.Remove(filepath.Join(p, name))
				}
				_ = os.Remove(p)
			}
		}
	}
	_ = os.Remove(filepath.Join(m.root, "latest.json"))
	m.lastError = ""
	m.revision.Add(1)
	return first
}

func mib(n int64) string { return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20)) }
