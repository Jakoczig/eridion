// Package update finds, verifies, downloads and installs ERIDION releases.
//
// Trust comes from TUF (The Update Framework, theupdateframework.io) through
// the go-tuf client: signed, versioned and expiring metadata names every
// release file with its length and hash. This package adds what is specific
// to ERIDION: which release suits this computer (release.go), the layout of a
// release package (archive.go), the installation folder with its transaction
// (install.go, apply.go) and the launcher's state (manager.go).
//
// The application only downloads. The small launcher program, which runs
// while the application does not, verifies the package again from its own
// trust root, installs it and restores the previous version if the new one
// does not start. See docs/release/update-architecture.md.
package update

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/trustedmetadata"
)

// store keeps accepted metadata, so that older metadata is refused after a
// restart too. The trust root is never taken from the disk on its word: every
// stored root must continue the chain of signatures from the embedded one.
type store struct {
	dir      string
	embedded []byte
}

const maxStoredRoots = 256

func (s store) path(name string) string { return filepath.Join(s.dir, name+".json") }

// chain returns the newest root reachable from the embedded one.
func (s store) chain() ([]byte, error) {
	trusted, err := trustedmetadata.New(s.embedded)
	if err != nil {
		return nil, fmt.Errorf("embedded trust root: %w", err)
	}
	newest := s.embedded
	for i := 0; i < maxStoredRoots; i++ {
		raw, err := os.ReadFile(s.path(fmt.Sprintf("%d.root", trusted.Root.Signed.Version+1)))
		if err != nil {
			break
		}
		if _, err = trusted.UpdateRoot(raw); err != nil {
			break // not a continuation: fetched again from the repository
		}
		newest = raw
	}
	return newest, nil
}

// Load implements config.MetadataStore.
func (s store) Load(_ context.Context, role string) ([]byte, error) {
	if role == metadata.ROOT {
		return s.chain()
	}
	return os.ReadFile(s.path(url.PathEscape(role)))
}

// Persist implements config.MetadataStore.
func (s store) Persist(_ context.Context, role string, data []byte) error {
	name := url.PathEscape(role)
	if role == metadata.ROOT {
		root, err := metadata.Root().FromBytes(data)
		if err != nil {
			return err
		}
		name = fmt.Sprintf("%d.root", root.Signed.Version)
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	return writeFile(s.path(name), data)
}

// writeFile replaces path in one step, after its content is on the disk.
func writeFile(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".write-")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	err = errors.Join(err, temp.Sync(), temp.Close())
	if err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}

func missing(err error) bool { return errors.Is(err, fs.ErrNotExist) }
