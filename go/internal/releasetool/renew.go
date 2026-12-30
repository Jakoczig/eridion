package releasetool

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/theupdateframework/go-tuf/v2/metadata"
)

// published is what a repository offers now, read from its files and
// verified from a trust root that is kept elsewhere. Dates are not judged
// here: a repository that has expired must stay renewable.
type published struct {
	roots     []*metadata.Metadata[metadata.RootType] // the chain; the last one counts
	timestamp *metadata.Metadata[metadata.TimestampType]
	snapshot  *metadata.Metadata[metadata.SnapshotType]
	targets   *metadata.Metadata[metadata.TargetsType]
	// stale: the list was signed with a release key that is no longer valid.
	// It is still what is published, but only a new list may follow it.
	stale error
}

func (p published) root() *metadata.Metadata[metadata.RootType] { return p.roots[len(p.roots)-1] }

// signedByAny: a list that an earlier root's key signed still says what is
// published, until the first renewal after a change of keys.
func (p published) signedByAny(role string, m any) error {
	var err error
	for _, root := range slices.Backward(p.roots) {
		if err = root.VerifyDelegate(role, m); err == nil {
			return nil
		}
	}
	return err
}

func (r Repository) chain(trusted []byte) (published, error) {
	first, err := metadata.Root().FromBytes(trusted)
	if err != nil {
		return published{}, fmt.Errorf("the trust root: %w", err)
	}
	if err = first.VerifyDelegate(metadata.ROOT, first); err != nil {
		return published{}, fmt.Errorf("the trust root: %w", err)
	}
	p := published{roots: []*metadata.Metadata[metadata.RootType]{first}}
	for n := first.Signed.Version + 1; ; n++ {
		raw, err := os.ReadFile(r.file(versioned(n, metadata.ROOT)))
		if errors.Is(err, os.ErrNotExist) {
			return p, nil
		}
		if err != nil {
			return p, err
		}
		next, err := metadata.Root().FromBytes(raw)
		if err == nil {
			err = errors.Join(p.root().VerifyDelegate(metadata.ROOT, next), next.VerifyDelegate(metadata.ROOT, next))
		}
		if err == nil && next.Signed.Version != n {
			err = errors.New("wrong version")
		}
		if err != nil {
			return p, fmt.Errorf("%s: %w", versioned(n, metadata.ROOT), err)
		}
		p.roots = append(p.roots, next)
	}
}

func (r Repository) targetsFile(version int64, verify func(role string, m any) error) (*metadata.Metadata[metadata.TargetsType], []byte, error) {
	name := versioned(version, metadata.TARGETS)
	raw, err := os.ReadFile(r.file(name))
	if err != nil {
		return nil, nil, err
	}
	m, err := metadata.Targets().FromBytes(raw)
	if err == nil && m.Signed.Version != version {
		err = errors.New("wrong version")
	}
	if err == nil {
		err = verify(metadata.TARGETS, m)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%s is not signed with the release key: %w", name, err)
	}
	return m, raw, nil
}

// read verifies what is published. Without a timestamp nothing is yet.
func (r Repository) read(trusted []byte) (published, error) {
	p, err := r.chain(trusted)
	if err != nil {
		return p, err
	}
	raw, err := os.ReadFile(r.file("timestamp.json"))
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if p.timestamp, err = metadata.Timestamp().FromBytes(raw); err == nil {
		err = p.signedByAny(metadata.TIMESTAMP, p.timestamp)
	}
	if err != nil {
		return p, fmt.Errorf("timestamp.json: %w", err)
	}
	named := p.timestamp.Signed.Meta["snapshot.json"]
	if named == nil {
		return p, errors.New("timestamp.json names no snapshot")
	}
	name := versioned(named.Version, metadata.SNAPSHOT)
	if raw, err = os.ReadFile(r.file(name)); err == nil {
		err = named.VerifyLengthHashes(raw)
	}
	if err == nil {
		if p.snapshot, err = metadata.Snapshot().FromBytes(raw); err == nil {
			err = p.signedByAny(metadata.SNAPSHOT, p.snapshot)
		}
	}
	if err != nil {
		return p, fmt.Errorf("%s: %w", name, err)
	}
	if named = p.snapshot.Signed.Meta["targets.json"]; named == nil || len(p.snapshot.Signed.Meta) != 1 {
		return p, errors.New("the snapshot does not name exactly one list of releases")
	}
	if p.targets, raw, err = r.targetsFile(named.Version, p.signedByAny); err == nil {
		err = named.VerifyLengthHashes(raw)
	}
	if err != nil {
		return p, err
	}
	p.stale = p.root().VerifyDelegate(metadata.TARGETS, p.targets)
	return p, nil
}

// Renewal says what a renewal may do beyond giving the present list new dates.
type Renewal struct {
	// Accept is the version of a new list of releases, signed with the
	// release key, that becomes the published one (0: the list stays).
	Accept int64
	// Beyond makes the new versions higher than this one: installations
	// refuse versions below those they have seen, which matters after a
	// repository was restored from an older copy.
	Beyond int64
}

// Renewed is what a renewal did.
type Renewed struct {
	Snapshot, Timestamp, Targets int64
	Added                        []string // packages that were not offered before
}

// Renew signs the next snapshot and timestamp. It is what the web server's
// container runs by itself, so its keys can do nothing else: the list of
// releases stays the published one, byte for byte, unless Accept names a
// newer list, and that one must carry the signature of the release key,
// which is not there. Everything is verified before the first file is
// written; the timestamp, which makes the rest visible, is written last.
func (r Repository) Renew(trusted []byte, snapshotKey, timestampKey *Key, o Renewal) (Renewed, error) {
	p, err := r.read(trusted)
	if err != nil {
		return Renewed{}, err
	}
	root := p.root()
	if err = rightKeys(root, snapshotKey, timestampKey); err != nil {
		return Renewed{}, err
	}
	now := r.now()
	if root.Signed.IsExpired(now) {
		return Renewed{}, errors.New("the root has expired; the root key holders must sign a new one")
	}
	out := Renewed{Snapshot: r.Latest(metadata.SNAPSHOT), Targets: o.Accept}
	list := map[string]*metadata.MetaFiles{}
	if p.snapshot != nil {
		out.Timestamp = p.timestamp.Signed.Version
		out.Snapshot = max(out.Snapshot, p.snapshot.Signed.Version)
		list = p.snapshot.Signed.Meta // unchanged
	}
	current := p.targets
	if o.Accept != 0 {
		if current != nil && o.Accept <= current.Signed.Version {
			return Renewed{}, fmt.Errorf("list %d is already published; an older list is never published again", current.Signed.Version)
		}
		// The present release key, never an earlier one.
		next, raw, err := r.targetsFile(o.Accept, func(role string, m any) error { return root.VerifyDelegate(role, m) })
		if err != nil {
			return Renewed{}, err
		}
		if out.Added, err = r.complete(next, current); err != nil {
			return Renewed{}, err
		}
		p.stale = nil
		current, list = next, map[string]*metadata.MetaFiles{"targets.json": meta(o.Accept, raw)}
	}
	if current == nil {
		return Renewed{}, errors.New("nothing is published yet; the first list of releases must be accepted by its number")
	}
	if p.stale != nil {
		return Renewed{}, fmt.Errorf("the published list was signed with an earlier release key; it must be signed again and accepted: %w", p.stale)
	}
	if current.Signed.IsExpired(now) {
		return Renewed{}, errors.New("the list of releases has expired; it must be signed again with the release key")
	}
	out.Targets = current.Signed.Version

	snapshot := metadata.Snapshot(r.expires(metadata.SNAPSHOT))
	snapshot.Signed.Version = max(out.Snapshot, o.Beyond) + 1
	snapshot.Signed.Meta = list
	if _, err = snapshot.Sign(snapshotKey.signer); err != nil {
		return Renewed{}, err
	}
	raw, err := snapshot.ToBytes(true)
	if err != nil {
		return Renewed{}, err
	}
	timestamp := metadata.Timestamp(r.expires(metadata.TIMESTAMP))
	timestamp.Signed.Version = max(out.Timestamp, o.Beyond) + 1
	timestamp.Signed.Meta = map[string]*metadata.MetaFiles{"snapshot.json": meta(snapshot.Signed.Version, raw)}
	if _, err = timestamp.Sign(timestampKey.signer); err != nil {
		return Renewed{}, err
	}
	last, err := timestamp.ToBytes(true)
	if err != nil {
		return Renewed{}, err
	}
	out.Snapshot, out.Timestamp = snapshot.Signed.Version, timestamp.Signed.Version
	if err = r.write(versioned(out.Snapshot, metadata.SNAPSHOT), raw); err != nil {
		return Renewed{}, err
	}
	return out, r.write("timestamp.json", last)
}

func rightKeys(root *metadata.Metadata[metadata.RootType], snapshotKey, timestampKey *Key) error {
	for role, key := range map[string]*Key{metadata.SNAPSHOT: snapshotKey, metadata.TIMESTAMP: timestampKey} {
		if !holds(root, role, key) {
			return fmt.Errorf("this is not the %s key of the present root", role)
		}
	}
	return nil
}

func holds(root *metadata.Metadata[metadata.RootType], role string, key *Key) bool {
	public, err := metadata.KeyFromPublicKey(key.Public())
	if err != nil || root.Signed.Roles[role] == nil {
		return false
	}
	id, err := public.ID()
	return err == nil && slices.Contains(root.Signed.Roles[role].KeyIDs, id)
}

// complete makes sure that every package of a new list is in the folder as
// it was signed, and names those that the present list does not have.
func (r Repository) complete(next, current *metadata.Metadata[metadata.TargetsType]) ([]string, error) {
	var added []string
	for name, file := range next.Signed.Targets {
		if !strings.HasPrefix(name, "releases/") || path.Clean(name) != name {
			return nil, fmt.Errorf("unexpected package name %q", name)
		}
		sum := file.Hashes["sha256"]
		stored := hex.EncodeToString(sum) + "." + path.Base(name)
		data, err := os.ReadFile(filepath.Join(r.Dir, "targets", filepath.FromSlash(path.Dir(name)), stored))
		if err != nil {
			return nil, fmt.Errorf("%s was not uploaded: %w", name, err)
		}
		if got := sha256.Sum256(data); int64(len(data)) != file.Length || !slices.Equal(got[:], sum) {
			return nil, fmt.Errorf("%s is not the signed file", name)
		}
		if current == nil || current.Signed.Targets[name] == nil {
			added = append(added, name)
		}
	}
	sort.Strings(added)
	return added, nil
}

// Expiry is the date of one published role.
type Expiry struct {
	Role    string
	Version int64
	Expires time.Time
}

// Warnings is how many days before its end each role needs attention: enough
// time for whoever must act, and more than one missed renewal.
var Warnings = map[string]int{metadata.ROOT: 60, metadata.TARGETS: 30, metadata.SNAPSHOT: 21, metadata.TIMESTAMP: 7}

// Left is the number of whole days until the end.
func (e Expiry) Left(now time.Time) int { return int(e.Expires.Sub(now).Hours() / 24) }

// Status verifies what is published and returns its dates.
func (r Repository) Status(trusted []byte) ([]Expiry, error) {
	p, err := r.read(trusted)
	if err != nil {
		return nil, err
	}
	if p.targets == nil {
		return nil, errors.New("nothing is published")
	}
	if p.stale != nil {
		return nil, fmt.Errorf("installations refuse the published list, which was signed with an earlier release key: %w", p.stale)
	}
	return []Expiry{
		{metadata.ROOT, p.root().Signed.Version, p.root().Signed.Expires},
		{metadata.TARGETS, p.targets.Signed.Version, p.targets.Signed.Expires},
		{metadata.SNAPSHOT, p.snapshot.Signed.Version, p.snapshot.Signed.Expires},
		{metadata.TIMESTAMP, p.timestamp.Signed.Version, p.timestamp.Signed.Expires},
	}, nil
}
