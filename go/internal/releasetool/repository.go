// Package releasetool builds and signs ERIDION's update repository. It is
// used by the maintainer's release program (cmd/eridion-release) and by
// tests, never by the application: TestApplicationCannotSign checks that.
//
// The repository is a folder of static files:
//
//	metadata/<n>.root.json, <n>.targets.json, <n>.snapshot.json, timestamp.json
//	targets/releases/<version>/<sha256>.<package>
//
// Everything but timestamp.json has a name that is used once. Publishing
// timestamp.json last therefore publishes a release in one step.
package releasetool

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/secure-systems-lab/go-securesystemslib/encrypted"
	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"

	"github.com/Jakoczig/eridion/go/internal/update"
)

// How long each role's signature is valid. The timestamp is what limits how
// long an attacker could hide a new release from players.
var Validity = map[string]time.Duration{
	metadata.ROOT:      365 * 24 * time.Hour,
	metadata.TARGETS:   180 * 24 * time.Hour,
	metadata.SNAPSHOT:  35 * 24 * time.Hour,
	metadata.TIMESTAMP: 14 * 24 * time.Hour,
}

// Key signs for one role.
type Key struct {
	private ed25519.PrivateKey
	signer  signature.Signer
}

type keyFile struct {
	Schema    string          `json:"schema"`
	Role      string          `json:"role"`
	Public    string          `json:"public"`
	Encrypted json.RawMessage `json:"encrypted"`
}

const keySchema = "eridion-release-key/1"

func NewKey() (*Key, error) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return fromPrivate(private)
}

func fromPrivate(private ed25519.PrivateKey) (*Key, error) {
	signer, err := signature.LoadSigner(private, crypto.Hash(0))
	return &Key{private, signer}, err
}

func (k *Key) Public() ed25519.PublicKey { return k.private.Public().(ed25519.PublicKey) }

// Save writes the key encrypted with the passphrase (scrypt and
// XSalsa20-Poly1305, as other TUF tools do). It never overwrites a file.
func (k *Key) Save(file, role string, passphrase []byte) error {
	if len(passphrase) < 12 {
		return errors.New("use a passphrase of at least 12 characters")
	}
	sealed, err := encrypted.Encrypt(k.private.Seed(), passphrase)
	if err != nil {
		return err
	}
	raw, _ := json.MarshalIndent(keyFile{keySchema, role, hex.EncodeToString(k.Public()), sealed}, "", "  ")
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(raw, '\n'))
	return errors.Join(err, f.Sync(), f.Close())
}

func LoadKey(file string, passphrase []byte) (*Key, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var k keyFile
	if json.Unmarshal(raw, &k) != nil || k.Schema != keySchema {
		return nil, errors.New("not an ERIDION release key")
	}
	seed, err := encrypted.Decrypt(k.Encrypted, passphrase)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("wrong passphrase, or the key file is damaged")
	}
	return fromPrivate(ed25519.NewKeyFromSeed(seed))
}

// Role names the public keys of a role and how many must sign.
type Role struct {
	Keys      []ed25519.PublicKey
	Threshold int
}

// Repository is the folder being prepared.
type Repository struct {
	Dir string
	Now func() time.Time
}

func (r Repository) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r Repository) file(name string) string { return filepath.Join(r.Dir, "metadata", name) }

func (r Repository) expires(role string) time.Time { return r.now().Add(Validity[role]).UTC() }

// write stores one metadata file; a file that has a version is never changed
// except to add signatures.
func (r Repository) write(name string, raw []byte) error {
	if err := os.MkdirAll(filepath.Join(r.Dir, "metadata"), 0o755); err != nil {
		return err
	}
	temp := r.file("." + name)
	if err := os.WriteFile(temp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(temp, r.file(name))
}

// Latest returns the newest version of a versioned role (0 for none).
func (r Repository) Latest(role string) int64 {
	entries, _ := os.ReadDir(filepath.Join(r.Dir, "metadata"))
	var newest int64
	for _, e := range entries {
		number, found := strings.CutSuffix(e.Name(), "."+role+".json")
		if v, err := strconv.ParseInt(number, 10, 64); found && err == nil && v > newest {
			newest = v
		}
	}
	return newest
}

func versioned(version int64, role string) string { return fmt.Sprintf("%d.%s.json", version, role) }

// NewRoot writes the next root, unsigned. Without roles it keeps those of
// the current one, with a new date.
func (r Repository) NewRoot(roles map[string]Role) (string, error) {
	root := metadata.Root(r.expires(metadata.ROOT))
	last := r.Latest(metadata.ROOT)
	if last > 0 {
		if _, err := root.FromFile(r.file(versioned(last, metadata.ROOT))); err != nil {
			return "", err
		}
		root.ClearSignatures()
		root.Signed.Expires = r.expires(metadata.ROOT).Truncate(time.Second)
	}
	root.Signed.Version = last + 1
	root.Signed.ConsistentSnapshot = true
	if roles != nil {
		root.Signed.Keys = map[string]*metadata.Key{}
		for _, name := range metadata.TOP_LEVEL_ROLE_NAMES {
			role, ok := roles[name]
			if !ok || role.Threshold < 1 || role.Threshold > len(role.Keys) {
				return "", fmt.Errorf("role %s needs keys and a threshold they can reach", name)
			}
			root.Signed.Roles[name] = &metadata.Role{KeyIDs: []string{}, Threshold: role.Threshold}
			for _, public := range role.Keys {
				key, err := metadata.KeyFromPublicKey(public)
				if err != nil {
					return "", err
				}
				if err = root.Signed.AddKey(key, name); err != nil {
					return "", err
				}
			}
		}
	}
	if len(root.Signed.Keys) == 0 {
		return "", errors.New("the first root needs its roles")
	}
	raw, err := root.ToBytes(true)
	if err != nil {
		return "", err
	}
	name := versioned(root.Signed.Version, metadata.ROOT)
	return name, r.write(name, raw)
}

// Sign adds key's signature to a metadata file (for a role with a threshold
// each holder signs on their own computer).
func (r Repository) Sign(name string, key *Key) error {
	raw, err := os.ReadFile(r.file(name))
	if err != nil {
		return err
	}
	role := strings.TrimSuffix(name[strings.Index(name, ".")+1:], ".json")
	if name == metadata.TIMESTAMP+".json" {
		role = metadata.TIMESTAMP
	}
	switch role {
	case metadata.ROOT:
		raw, err = signed(metadata.Root(), raw, key)
	case metadata.TARGETS:
		raw, err = signed(metadata.Targets(), raw, key)
	case metadata.SNAPSHOT:
		raw, err = signed(metadata.Snapshot(), raw, key)
	case metadata.TIMESTAMP:
		raw, err = signed(metadata.Timestamp(), raw, key)
	default:
		err = errors.New("unknown metadata file")
	}
	if err != nil {
		return err
	}
	return r.write(name, raw)
}

func signed[T metadata.Roles](m *metadata.Metadata[T], raw []byte, key *Key) ([]byte, error) {
	if _, err := m.FromBytes(raw); err != nil {
		return nil, err
	}
	if _, err := m.Sign(key.signer); err != nil {
		return nil, err
	}
	return m.ToBytes(true)
}

// Change edits the list of releases; the result is the next, unsigned
// targets file.
type Change struct {
	Add    []Package // new release packages
	Remove []string  // versions that are withdrawn
}

type Package struct {
	Info update.ReleaseInfo
	File string
}

// NewTargets checks and copies the packages and writes the next targets
// file, unsigned. A published version is never replaced by other content.
func (r Repository) NewTargets(change Change) (string, error) {
	targets := metadata.Targets(r.expires(metadata.TARGETS))
	last := r.Latest(metadata.TARGETS)
	if last > 0 {
		if _, err := targets.FromFile(r.file(versioned(last, metadata.TARGETS))); err != nil {
			return "", err
		}
		targets.ClearSignatures()
		targets.Signed.Expires = r.expires(metadata.TARGETS).Truncate(time.Second)
	}
	targets.Signed.Version = last + 1
	for _, version := range change.Remove {
		found := false
		for name := range targets.Signed.Targets {
			if strings.HasPrefix(name, "releases/"+version+"/") {
				delete(targets.Signed.Targets, name)
				found = true
			}
		}
		if !found {
			return "", fmt.Errorf("version %s is not published", version)
		}
	}
	for _, p := range change.Add {
		if err := p.Info.Validate(); err != nil {
			return "", fmt.Errorf("%s: %w", p.File, err)
		}
		data, err := os.ReadFile(p.File)
		if err != nil {
			return "", err
		}
		if err = update.CheckPackage(data, p.Info); err != nil {
			return "", fmt.Errorf("%s: %w", p.File, err)
		}
		name := p.Info.TargetPath()
		sum := sha256.Sum256(data)
		if old, ok := targets.Signed.Targets[name]; ok && !slices.Equal(old.Hashes["sha256"], sum[:]) {
			return "", fmt.Errorf("version %s is already published with other content", p.Info.Version)
		}
		file, err := metadata.TargetFile().FromBytes(name, data, "sha256")
		if err != nil {
			return "", err
		}
		custom, _ := json.Marshal(p.Info)
		file.Custom = (*json.RawMessage)(&custom)
		targets.Signed.Targets[name] = file
		stored := filepath.Join(r.Dir, "targets", filepath.FromSlash(path.Dir(name)), hex.EncodeToString(sum[:])+"."+path.Base(name))
		if err = os.MkdirAll(filepath.Dir(stored), 0o755); err != nil {
			return "", err
		}
		if err = os.WriteFile(stored, data, 0o644); err != nil {
			return "", err
		}
	}
	raw, err := targets.ToBytes(true)
	if err != nil {
		return "", err
	}
	name := versioned(targets.Signed.Version, metadata.TARGETS)
	return name, r.write(name, raw)
}

// Refresh writes and signs the next snapshot and timestamp for the newest
// targets file. It is also what keeps an unchanged repository from expiring.
// Keys that the newest root does not name for these roles write nothing.
func (r Repository) Refresh(snapshotKey, timestampKey *Key) error {
	root, err := metadata.Root().FromFile(r.file(versioned(r.Latest(metadata.ROOT), metadata.ROOT)))
	if err != nil {
		return fmt.Errorf("the root: %w", err)
	}
	if err = rightKeys(root, snapshotKey, timestampKey); err != nil {
		return err
	}
	target := r.Latest(metadata.TARGETS)
	if target == 0 {
		return errors.New("there is no targets file")
	}
	raw, err := os.ReadFile(r.file(versioned(target, metadata.TARGETS)))
	if err != nil {
		return err
	}
	snapshot := metadata.Snapshot(r.expires(metadata.SNAPSHOT))
	snapshot.Signed.Version = r.Latest(metadata.SNAPSHOT) + 1
	snapshot.Signed.Meta = map[string]*metadata.MetaFiles{"targets.json": meta(target, raw)}
	if _, err = snapshot.Sign(snapshotKey.signer); err != nil {
		return err
	}
	if raw, err = snapshot.ToBytes(true); err != nil {
		return err
	}
	if err = r.write(versioned(snapshot.Signed.Version, metadata.SNAPSHOT), raw); err != nil {
		return err
	}
	timestamp := metadata.Timestamp(r.expires(metadata.TIMESTAMP))
	if old, err := metadata.Timestamp().FromFile(r.file("timestamp.json")); err == nil {
		timestamp.Signed.Version = old.Signed.Version + 1
	}
	timestamp.Signed.Meta = map[string]*metadata.MetaFiles{"snapshot.json": meta(snapshot.Signed.Version, raw)}
	if _, err = timestamp.Sign(timestampKey.signer); err != nil {
		return err
	}
	if raw, err = timestamp.ToBytes(true); err != nil {
		return err
	}
	return r.write("timestamp.json", raw)
}

func meta(version int64, raw []byte) *metadata.MetaFiles {
	sum := sha256.Sum256(raw)
	return &metadata.MetaFiles{Version: version, Length: int64(len(raw)), Hashes: metadata.Hashes{"sha256": sum[:]}}
}
