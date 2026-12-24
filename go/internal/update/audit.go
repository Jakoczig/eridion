package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"github.com/theupdateframework/go-tuf/v2/metadata"
)

// Audit reads a prepared repository folder exactly as an installation with
// this trust root would, and checks every package in it. The release program
// runs it before anything is published.
func Audit(ctx context.Context, root []byte, folder string) ([]ReleaseInfo, error) {
	accepted, err := os.MkdirTemp("", "eridion-audit-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(accepted)
	client := &http.Client{Transport: http.NewFileTransport(http.Dir(folder))}
	s, err := newSource(root, "https://repository.invalid/", accepted, client)
	if err != nil {
		return nil, err
	}
	u, err := s.refresh(ctx, &fetch{client: client}, false)
	if err != nil {
		return nil, fmt.Errorf("%w (%v)", err, errors.Unwrap(err))
	}
	var out []ReleaseInfo
	for _, system := range []string{"linux", "windows"} {
		found, ignored := releases(u, system, "amd64")
		if len(ignored) > 0 {
			return nil, fmt.Errorf("installations would ignore %v", ignored)
		}
		for _, r := range found {
			_, data, err := u.DownloadTargetContext(ctx, r.target, filepath.Join(accepted, "package"), "")
			if err != nil {
				return nil, fmt.Errorf("%s: %w", r.TargetPath(), err)
			}
			if err = CheckPackage(data, r.ReleaseInfo); err != nil {
				return nil, fmt.Errorf("%s: %w", r.TargetPath(), err)
			}
			out = append(out, r.ReleaseInfo)
		}
	}
	return out, nil
}

// CheckProductionRoot holds a trust root to the rules for production: the
// root role is offline and shared, no key serves two roles, and it is
// complete. Its date is not part of the rules: the status command watches it.
func CheckProductionRoot(raw []byte) error {
	root, err := metadata.Root().FromBytes(raw)
	if err != nil {
		return err
	}
	if err = root.VerifyDelegate(metadata.ROOT, root); err != nil {
		return fmt.Errorf("the root is not signed by its own threshold: %w", err)
	}
	if !root.Signed.ConsistentSnapshot {
		return errors.New("consistent snapshots are required")
	}
	owner := map[string]string{}
	for _, name := range metadata.TOP_LEVEL_ROLE_NAMES {
		role := root.Signed.Roles[name]
		if role == nil || role.Threshold < 1 || len(role.KeyIDs) < role.Threshold {
			return fmt.Errorf("role %s is incomplete", name)
		}
		if name == metadata.ROOT && (role.Threshold < 2 || len(role.KeyIDs) < 3) {
			return errors.New("the root role needs at least three keys, two of which must sign")
		}
		ids := slices.Clone(role.KeyIDs)
		slices.Sort(ids)
		if len(slices.Compact(ids)) != len(role.KeyIDs) {
			return fmt.Errorf("role %s lists a key twice", name)
		}
		for _, id := range role.KeyIDs {
			key := root.Signed.Keys[id]
			if key == nil || key.Type != metadata.KeyTypeEd25519 {
				return fmt.Errorf("role %s has an unusable key", name)
			}
			if other := owner[key.Value.PublicKey]; other != "" {
				return fmt.Errorf("one key serves %s and %s", other, name)
			}
			owner[key.Value.PublicKey] = name
		}
	}
	return nil
}

// Fingerprint names a trust root in documents and build output.
func Fingerprint(raw []byte) string { s := sha256.Sum256(raw); return hex.EncodeToString(s[:]) }

// TrustState describes this build's trust root for build output.
func TrustState() string {
	root, repository := trustSource()
	state := map[string]any{"configured": len(root) > 0, "test": testTrust}
	if len(root) > 0 {
		state["root"], state["repository"] = Fingerprint(root), repository
	}
	raw, _ := json.Marshal(state)
	return string(raw)
}
