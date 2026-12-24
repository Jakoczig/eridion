package atlas

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diskspace"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// Spatial Atlas settings of 19 December (maintainer request), with the
// review corrections of 21 December:
//
//   - the regional cache limit is the owner's choice (64 MiB to 1 GiB);
//   - checking for an update never installs it;
//   - the old network-blocking Offline mode becomes the metered pause;
//   - the full offline atlas keeps every published index and block, and the
//     350 LY Bubble, of one release in a separate, permanent,
//     content-addressed store that the regional cache never evicts.
//
// Atomic offline updates (21 December). While a complete offline release is
// active, a newer release becomes pending: its metadata, Bubble, indexes and
// blocks are stored beside the active ones (shared files are kept, nothing
// of the active release is removed), and only when every file of the new
// release has been verified does one state save switch the installed
// release, the Bubble and the offline release together. A failed, cancelled
// or interrupted update, or a restart, leaves the previous release active
// and complete; the pending update continues from the files already stored.
//
// Storage (21 December). The requirement counts the target release's own
// files that are already stored (verified writes are the only writes to the
// store, and the installer re-verifies each hash before relying on it);
// blocks of indexes not stored yet count as needed (the signed total minus
// everything known). It adds one allocation unit per new file, two files in
// staging and a margin, and nothing is assumed freed before the switch.
// Free space is checked when starting, resuming and updating, and again
// during the download.
//
// Missing files (21 December). A missing or damaged file of the active
// release ends its completion when it is read, and a presence check after a
// restart finds deleted or truncated files; the owner's offline authorization
// then repairs them (on a metered pause it waits).
//
// Downloads go through the same request path as the regional cache: two at
// a time, ERIDION's request spacing, Retry-After and a service-wide backoff
// (spatial_backoff.go), and cancellation. Indexes are read one root at a time.

var spatialCacheChoices = map[int]bool{0: true, 64: true, 128: true, 256: true, 512: true, 1024: true}

func validCacheMiB(n int) bool { return spatialCacheChoices[n] }

// cacheBudgetLocked is the regional cache limit (caller holds mu).
func (m *SpatialManager) cacheBudgetLocked() int64 {
	if n := m.state.CacheMiB; n > 0 {
		return int64(n) << 20
	}
	return spatialCacheBudget
}

// freeDisk, offlineRetryDelay and offlineLongWait are replaceable in tests.
var freeDisk = diskspace.Free
var offlineRetryDelay = time.Second

// offlineLongWait: a longer service wait stops the job; it continues after.
var offlineLongWait = 15 * time.Minute

// offlineAllocation is the space one new file can take beyond its bytes
// (one filesystem allocation unit).
const offlineAllocation = 4096

// offlineMargin: free space kept beyond the download itself.
func offlineMargin(need int64) int64 { return need/10 + 256<<20 }

// offlinePlan is the storage requirement of one target release.
type offlinePlan struct {
	Release  string
	Total    int64 // signed assets_total_bytes of the release
	Reusable int64 // the release's own files already stored and verified
	Needed   int64 // bytes still to download (known missing + not yet known)
	Files    int   // files still to download (estimate)
	Required int64 // free space needed: bytes, allocation, staging, margin
}

type offlineJob struct {
	cancel           context.CancelFunc
	running          bool
	target           string
	roots, rootsDone int
	bytes            int64 // bytes of the target stored or verified so far
	fetched          int   // files downloaded in this run
	fetchedBytes     int64
	started          time.Time
	err              string
	diskBytes        int64
	diskKnown        bool
	plan             *offlinePlan
	planning         bool
	resume           *time.Timer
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

// offlineCompleteLocked: the active release is complete offline.
func (m *SpatialManager) offlineCompleteLocked() bool {
	return m.state.OfflineRelease != "" && m.state.OfflineRelease == m.state.Installed
}

// offlineTargetLocked is the release the offline store is being filled for:
// a pending update, otherwise the installed release.
func (m *SpatialManager) offlineTargetLocked() string {
	if m.state.OfflinePending != "" {
		return m.state.OfflinePending
	}
	return m.state.Installed
}

// offlineAsset reads a verified file of the active release's offline store
// (caller holds ioMu). A missing, truncated or damaged file of a complete
// release ends that completion and starts the authorized repair.
func (m *SpatialManager) offlineAsset(need spatialNeed) ([]byte, bool) {
	p := offlinePath(need.path)
	b, e := readFile(m.root, p, need.bytes)
	if e == nil && int64(len(b)) == need.bytes && digest(b) == need.hash {
		return b, true
	}
	if e == nil {
		_ = os.Remove(filepath.Join(m.root, filepath.FromSlash(p)))
	}
	m.mu.Lock()
	complete := m.offlineCompleteLocked()
	m.mu.Unlock()
	if complete {
		m.invalidateOffline("Offline data incomplete (a file is missing or damaged); repairing")
	}
	return nil, false
}

// invalidateOffline ends the active release's offline completion and
// restarts the download of the missing files when it is authorized.
func (m *SpatialManager) invalidateOffline(reason string) {
	m.mu.Lock()
	if m.offlineCompleteLocked() {
		s := m.state
		s.OfflineRelease = ""
		if m.save(s) == nil {
			m.state = s
		}
		m.offline.err = reason
		m.offline.diskKnown = false
		m.offline.plan = nil
		m.revision.Add(1)
	}
	closed := m.closed
	if !closed {
		m.wg.Add(1)
	}
	m.mu.Unlock()
	if !closed {
		go func() { defer m.wg.Done(); m.resumeOffline() }()
	}
}

// checkOfflinePresence (after a restart) looks for every file of a complete
// release by size, root by root, and invalidates it when one is missing or
// truncated. Damaged content is found by the hash check on every read.
func (m *SpatialManager) checkOfflinePresence(ctx context.Context) {
	m.mu.Lock()
	if !m.offlineCompleteLocked() || m.current == nil {
		m.mu.Unlock()
		return
	}
	release, manifest := m.state.Installed, m.current
	m.mu.Unlock()
	for _, r := range manifest.Roots {
		if ctx.Err() != nil {
			return
		}
		raw, e := readFile(m.root, offlinePath(spatialPath("indexes", r.SHA256)), r.Bytes)
		var blocks []spatialBlock
		if e == nil {
			blocks, e = parseSpatialIndex(raw, r, manifest.RootLY)
		}
		ok := e == nil
		for _, b := range blocks {
			if !ok {
				break
			}
			ok = m.storedSize(spatialNeed{spatialPath("blocks", b.SHA256), b.Bytes, b.SHA256})
		}
		if !ok {
			m.mu.Lock()
			same := m.state.Installed == release
			m.mu.Unlock()
			if same {
				m.invalidateOffline("Offline data incomplete after a restart (a file is missing or damaged); repairing")
			}
			return
		}
	}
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

// offlineEstimateLocked is the expected remaining download time in seconds:
// the measured rate of this run, or the nominal rate (OfflineEstimate).
func (m *SpatialManager) offlineEstimateLocked() int64 {
	p := m.offline.plan
	if p == nil {
		return 0
	}
	files := max(0, p.Files-m.offline.fetched)
	bytes := max(0, p.Needed-m.offline.fetchedBytes)
	elapsed := time.Since(m.offline.started).Seconds()
	if m.offline.running && elapsed >= 30 && m.offline.fetched > 0 {
		return int64(float64(files) / (float64(m.offline.fetched) / elapsed))
	}
	return OfflineEstimate(files, bytes)
}

// OfflineEstimate is the nominal duration in seconds for a number of file
// requests and bytes: ERIDION spaces spatial requests 50 ms apart and runs
// two at a time (about 12 requests per second with typical latency), and
// about 4 MiB per second of transfer.
func OfflineEstimate(files int, bytes int64) int64 {
	return int64(float64(files)/12 + float64(bytes)/(4<<20))
}

func (m *SpatialManager) offlineStatusLocked(s *SpatialStatus) {
	s.OfflineWanted = m.state.OfflineWanted
	s.OfflineComplete = m.offlineCompleteLocked()
	s.OfflinePending = m.state.OfflinePending
	s.OfflineRunning = m.offline.running
	s.OfflineBytes = m.offlineDiskBytesLocked()
	s.OfflineTotal = m.distributionData.Total
	s.OfflineRoots, s.OfflineRootsDone = m.offline.roots, m.offline.rootsDone
	s.OfflineError = m.offline.err
	if until := m.backoffUntil; until.After(m.now()) {
		s.BackoffUntil = until.UTC().Format(time.RFC3339)
	}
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
	// 22 December (review): the confirmation needs the plan of the exact
	// target release (a pending update, otherwise the installed release);
	// until it is ready nothing about the download is reported.
	s.OfflineTarget = m.offlineTargetLocked()
	s.OfflinePaused = m.state.OfflinePaused
	if p := m.offline.plan; p != nil && p.Release == s.OfflineTarget {
		s.OfflinePlanReady = true
		s.OfflineTargetTotal = p.Total
		s.OfflineNeeded, s.OfflineRequired, s.OfflineFiles = p.Needed, p.Required, p.Files
		s.OfflineEstimateSeconds = m.offlineEstimateLocked()
	} else if !m.offline.planning && !m.closed && m.current != nil && (!s.OfflineComplete || s.OfflinePending != "") {
		// Planned in the background: it reads the stored indexes.
		m.offline.planning = true
		target := m.offlineTargetLocked()
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			p, e := m.planOffline(target)
			m.mu.Lock()
			m.offline.planning = false
			if e == nil && m.offline.plan == nil {
				m.offline.plan = &p
			}
			m.mu.Unlock()
		}()
	}
}

// storedSize reports whether the offline store holds need at its exact size
// (only verified bytes are ever written there).
func (m *SpatialManager) storedSize(need spatialNeed) bool {
	st, e := os.Stat(filepath.Join(m.root, filepath.FromSlash(offlinePath(need.path))))
	return e == nil && st.Mode().IsRegular() && st.Size() == need.bytes
}

// planOffline computes the storage requirement of release id from its own
// files that are already stored. Indexes are hash-verified (they list the
// blocks); blocks of indexes not stored yet are counted as needed.
func (m *SpatialManager) planOffline(id string) (offlinePlan, error) {
	_, d, manifest, e := m.readRelease(id)
	if e != nil {
		return offlinePlan{}, e
	}
	p := offlinePlan{Release: id, Total: d.Total}
	var known, missing int64
	knownBlocks, missingFiles := 0, 0
	largest := int64(1 << 20)
	for _, r := range manifest.Roots {
		known += r.Bytes
		raw, e := readFile(m.root, offlinePath(spatialPath("indexes", r.SHA256)), r.Bytes)
		if e != nil || int64(len(raw)) != r.Bytes || digest(raw) != r.SHA256 {
			missing += r.Bytes
			missingFiles++
			continue
		}
		p.Reusable += r.Bytes
		blocks, e := parseSpatialIndex(raw, r, manifest.RootLY)
		if e != nil {
			continue
		}
		for _, b := range blocks {
			known += b.Bytes
			knownBlocks++
			largest = max(largest, b.Bytes)
			if m.storedSize(spatialNeed{spatialPath("blocks", b.SHA256), b.Bytes, b.SHA256}) {
				p.Reusable += b.Bytes
			} else {
				missing += b.Bytes
				missingFiles++
			}
		}
	}
	unknown := max(0, d.Total-known)
	unknownFiles := max(0, d.Blocks-knownBlocks)
	if privatefs.CheckPrivate(filepath.Join(m.root, "bubbles", d.Bubble.SHA256+".zip")) != nil {
		missing += d.Bubble.Bytes
		missingFiles++
		largest = max(largest, d.Bubble.Bytes)
	}
	p.Needed = missing + unknown
	p.Files = missingFiles + unknownFiles
	p.Required = p.Needed + int64(p.Files)*offlineAllocation + 2*largest + offlineMargin(p.Needed)
	return p, nil
}

// spaceFor checks the free space for plan.
func spaceFor(root string, p offlinePlan) error {
	free, e := freeDisk(root)
	if e != nil {
		return errors.New("free disk space could not be checked")
	}
	if free < p.Required {
		return fmt.Errorf("not enough free disk space: %s needed, %s available", mib(p.Required), mib(free))
	}
	return nil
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
//
// 22 December (review): the confirmation names the release it was given for
// (the target: a pending update, otherwise the installed release), that
// release's signed total and the download size the owner saw. A different
// target, a different signed total or a larger download than confirmed is
// refused, and the owner confirms the new values. It also resumes a paused
// pending update.
func (m *SpatialManager) StartOffline(release string, total, needed int64) error {
	m.mu.Lock()
	if m.current == nil {
		m.mu.Unlock()
		return errors.New("Install the spatial atlas first")
	}
	allowed := m.allowed()
	target := m.offlineTargetLocked()
	m.mu.Unlock()
	if release == "" || release != target {
		return errors.New("The release to download changed; check the new download size and confirm again")
	}
	_, d, _, e := m.readRelease(target)
	if e != nil {
		return e
	}
	if d.Total <= 0 || total != d.Total {
		return errors.New("The full download size changed; check again and confirm the new size")
	}
	if !allowed {
		return errors.New("Spatial downloads are paused")
	}
	p, e := m.planOffline(target)
	if e != nil {
		return e
	}
	if p.Needed > needed {
		m.mu.Lock()
		m.offline.plan = &p
		m.mu.Unlock()
		return errors.New("The download is larger than confirmed; check the new download size and confirm again")
	}
	if e = spaceFor(m.root, p); e != nil {
		return errors.New(strings.ToUpper(e.Error()[:1]) + e.Error()[1:])
	}
	m.mu.Lock()
	if m.offlineTargetLocked() != target {
		m.mu.Unlock()
		return errors.New("The release to download changed; check the new download size and confirm again")
	}
	s := m.state
	s.OfflineWanted = true
	s.OfflinePaused = false
	if e = m.save(s); e != nil {
		m.mu.Unlock()
		return e
	}
	m.state = s
	m.offline.err = ""
	m.offline.plan = &p
	m.mu.Unlock()
	m.resumeOffline()
	return nil
}

// PauseOfflineUpdate (22 December, review) stops the download of a pending
// update and keeps it pending and paused: the installed offline atlas stays
// complete and in use, offline mode stays on, and StartOffline resumes it.
func (m *SpatialManager) PauseOfflineUpdate() error {
	m.mu.Lock()
	if m.state.OfflinePending == "" {
		m.mu.Unlock()
		return errors.New("No offline atlas update is pending")
	}
	s := m.state
	s.OfflinePaused = true
	if e := m.save(s); e != nil {
		m.mu.Unlock()
		return e
	}
	m.state = s
	if m.offline.cancel != nil {
		m.offline.cancel()
	}
	if m.offline.resume != nil {
		m.offline.resume.Stop()
	}
	m.mu.Unlock()
	m.waitOffline()
	return nil
}

// StopOffline cancels the full offline atlas and a pending offline update.
// With remove the stored files are deleted; otherwise they stay and are used
// while they match the installed release.
func (m *SpatialManager) StopOffline(remove bool) error {
	m.mu.Lock()
	if m.offline.cancel != nil {
		m.offline.cancel()
	}
	if m.offline.resume != nil {
		m.offline.resume.Stop()
	}
	s := m.state
	s.OfflineWanted = false
	s.OfflinePending = ""
	s.OfflinePaused = false
	if remove {
		s.OfflineRelease = ""
	}
	e := m.save(s)
	if e == nil {
		m.state = s
		m.offline.plan = nil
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
	for range 500 {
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
// and the target release is not complete.
func (m *SpatialManager) resumeOffline() {
	m.mu.Lock()
	defer m.mu.Unlock()
	target := m.offlineTargetLocked()
	if m.closed || !m.state.OfflineWanted || m.current == nil || !m.allowed() || m.offline.running || target == "" ||
		(m.state.OfflinePending == "" && m.offlineCompleteLocked()) || (m.state.OfflinePending != "" && m.state.OfflinePaused) {
		return
	}
	if m.offline.resume != nil {
		m.offline.resume.Stop()
		m.offline.resume = nil
	}
	ctx, cancel := context.WithCancel(m.network)
	m.offline.cancel, m.offline.running, m.offline.target = cancel, true, target
	m.offline.rootsDone, m.offline.bytes, m.offline.fetched, m.offline.fetchedBytes = 0, 0, 0, 0
	m.offline.started = time.Now()
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		defer cancel()
		e := m.runOffline(ctx, target)
		m.mu.Lock()
		m.offline.running = false
		m.offline.diskKnown = false
		var wait spatialBackoff
		switch {
		case e == nil:
			m.offline.err = ""
		case errors.As(e, &wait):
			// The service asked for a long wait: continue after it.
			m.offline.err = "The spatial server asked ERIDION to wait; the download continues at " + wait.until.Local().Format("15:04")
			if !m.closed {
				m.offline.resume = time.AfterFunc(time.Until(wait.until)+time.Second, m.resumeOffline)
			}
		case ctx.Err() != nil:
			// Cancelled, paused or superseded: no error to show.
		default:
			m.offline.err = "Offline download stopped: " + e.Error() + ". It continues from here on the next attempt."
		}
		m.mu.Unlock()
	}()
}

func (m *SpatialManager) runOffline(ctx context.Context, target string) error {
	_, d, manifest, e := m.readRelease(target)
	if e != nil {
		return e
	}
	// The requirement is checked again on every start, resume and update.
	plan, e := m.planOffline(target)
	if e != nil {
		return e
	}
	m.mu.Lock()
	m.offline.plan = &plan
	m.offline.roots = len(manifest.Roots)
	m.mu.Unlock()
	if e = spaceFor(m.root, plan); e != nil {
		return e
	}
	// The release's Bubble is part of its offline data.
	if e = m.installBubble(ctx, d); e != nil {
		return e
	}
	keep := make(map[string]bool, len(manifest.Roots)*2)
	for i, r := range manifest.Roots {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Free space during the download: what is still needed must fit.
		if i%256 == 255 {
			m.mu.Lock()
			left := max(0, plan.Needed-m.offline.fetchedBytes)
			files := max(0, plan.Files-m.offline.fetched)
			m.mu.Unlock()
			if free, e := freeDisk(m.root); e == nil && free < left+int64(files)*offlineAllocation+256<<20 {
				return fmt.Errorf("not enough free disk space to continue (%s available)", mib(free))
			}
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
	return m.activateOffline(ctx, target, d, manifest, keep)
}

// activateOffline makes a completely stored release the active offline
// release in one state save: the installed release itself, or a pending
// update together with its Bubble.
func (m *SpatialManager) activateOffline(ctx context.Context, target string, d spatialDistribution, manifest *spatialManifest, keep map[string]bool) error {
	var z *spatialBubble
	m.mu.Lock()
	pending := m.state.OfflinePending == target
	m.mu.Unlock()
	if pending {
		var e error
		z, e = openSpatialBubble(filepath.Join(m.root, "bubbles", d.Bubble.SHA256+".zip"), d.Bubble.SHA256)
		if e != nil || !bubbleMatches(z, d) {
			if z != nil {
				z.Close()
			}
			return errors.New("the new release's Bubble could not be verified")
		}
	}
	m.ioMu.Lock()
	defer m.ioMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil || (pending && m.state.OfflinePending != target) || (!pending && m.state.Installed != target) {
		if z != nil {
			z.Close()
		}
		return context.Canceled
	}
	next := m.state
	next.OfflineRelease = target
	if pending {
		next.Previous, next.Installed, next.BubbleRelease, next.OfflinePending, next.OfflinePaused = next.Installed, target, target, "", false
	}
	if e := m.save(next); e != nil {
		if z != nil {
			z.Close()
		}
		return e
	}
	m.state = next
	if pending {
		if m.bubble != nil {
			m.bubble.Close()
		}
		m.bubble = z
		m.current = manifest
		m.distributionData = d
		m.pruneMetadata()
	}
	m.cachedKey = ""
	if m.cache != nil {
		m.cache.reset()
	}
	if m.queueCancel != nil {
		m.queueCancel()
	}
	m.queueKey = ""
	m.pending = false
	m.offline.diskKnown = false
	m.offline.plan = nil
	m.revision.Add(1)
	pruneOffline(filepath.Join(m.root, "offline"), keep)
	return nil
}

// offlineEnsure stores one verified asset in the offline store: kept if
// already there (its hash verified), copied from the Bubble or the regional
// cache, otherwise downloaded.
func (m *SpatialManager) offlineEnsure(ctx context.Context, n spatialNeed) ([]byte, error) {
	target := offlinePath(n.path)
	if b, e := readFile(m.root, target, n.bytes); e == nil {
		if int64(len(b)) == n.bytes && digest(b) == n.hash {
			m.addOffline(n.bytes, false)
			return b, nil
		}
		_ = os.Remove(filepath.Join(m.root, filepath.FromSlash(target))) // damaged: replaced below
	}
	m.ioMu.Lock()
	b, e := m.sourceAsset(n)
	m.ioMu.Unlock()
	fetched := false
	if e != nil {
		b, e = m.offlineFetch(ctx, n)
		if e != nil {
			return nil, e
		}
		fetched = true
	}
	if e = writeFile(m.root, target, b); e != nil {
		return nil, e
	}
	m.addOffline(n.bytes, fetched)
	return b, nil
}

// sourceAsset reads an asset from the Bubble or the regional cache, never
// from the offline store (caller holds ioMu).
func (m *SpatialManager) sourceAsset(need spatialNeed) ([]byte, error) {
	if m.bubble != nil {
		if member := m.bubble.members[need.path[len("assets/"):]]; member != nil {
			b, e := m.bubble.read(member.Name, need.bytes)
			if e == nil && int64(len(b)) == need.bytes && digest(b) == need.hash {
				return b, nil
			}
		}
	}
	b, e := readFile(m.root, need.path, need.bytes)
	if e != nil || int64(len(b)) != need.bytes || digest(b) != need.hash {
		return nil, errors.New("not cached")
	}
	return b, nil
}

func (m *SpatialManager) addOffline(n int64, fetched bool) {
	m.mu.Lock()
	m.offline.bytes += n
	if fetched {
		m.offline.fetched++
		m.offline.fetchedBytes += n
	}
	m.mu.Unlock()
}

// offlineFetch downloads one asset: a wait the service asked for is waited
// out (up to offlineLongWait, otherwise the job stops and continues later);
// other failures are retried four times with backoff.
func (m *SpatialManager) offlineFetch(ctx context.Context, n spatialNeed) ([]byte, error) {
	var last error
	for attempt := 0; attempt < 4; {
		b, _, _, e := m.fetch(ctx, n.path, n.bytes, "")
		if e == nil && int64(len(b)) == n.bytes && digest(b) == n.hash {
			return b, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var wait spatialBackoff
		if errors.As(e, &wait) {
			if time.Until(wait.until) > offlineLongWait {
				return nil, wait
			}
			select {
			case <-time.After(time.Until(wait.until)):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			continue
		}
		if e == nil {
			e = errors.New("a file did not match its signed hash")
		}
		last = e
		attempt++
		if attempt < 4 {
			select {
			case <-time.After(time.Duration(1<<attempt) * offlineRetryDelay):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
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
	if m.offline.resume != nil {
		m.offline.resume.Stop()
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
	s.Installed, s.Previous, s.BubbleRelease, s.OfflineRelease, s.OfflinePending, s.OfflineWanted, s.ETag, s.Issued = "", "", "", "", "", false, "", time.Time{}
	s.OfflinePaused = false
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
