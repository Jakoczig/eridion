// Package gameinstall finds and verifies an Elite Dangerous installation
// (22 December, first-launch round). It only reads: the known stores' own
// records name the folders (Steam libraries, Epic manifests, the Frontier
// launcher's registration and default folders), and a folder counts only
// when the game's executable is there. No drive is searched and no running
// process is consulted.
package gameinstall

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// State of one discovery.
type State string

const (
	Checking State = "checking"
	Verified State = "verified"
	// NotFound: every known location was read and none holds the game.
	NotFound State = "not_found"
	// Failed: a location could not be read or the search did not finish, so
	// the result says nothing about the game.
	Failed State = "failed"
)

type Result struct {
	State  State
	Dir    string // the installation folder (holding Products)
	Source string // steam, epic, frontier or manual
}

// Candidate is a folder a store's records name.
type Candidate struct{ Dir, Source string }

const executable = "EliteDangerous64.exe"

// maxEntries bounds one directory listing.
const maxEntries = 512

// errNotGame: the folder is readable and is not an installation.
var errNotGame = errors.New("Elite Dangerous was not found in this folder.")

func isFile(path string) (bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.Mode().IsRegular() && info.Size() > 0, nil
}

// Verify returns the installation folder for dir: the folder holding
// Products, given directly or through Products, one product folder, or the
// folder above it (a chosen "Elite Dangerous" parent). The executable of at
// least one product must exist.
func Verify(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", errors.New("Choose an absolute folder")
	}
	dir = filepath.Clean(dir)
	if info, err := os.Stat(dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", errNotGame
		}
		return "", errors.New("The folder could not be read")
	} else if !info.IsDir() {
		return "", errNotGame
	}
	var failed error
	for _, root := range []string{dir, filepath.Dir(dir), filepath.Dir(filepath.Dir(dir))} {
		// Only the chosen folder and, when it is inside an installation,
		// that installation.
		if root != dir && !strings.EqualFold(filepath.Base(dir), "Products") && !strings.EqualFold(filepath.Base(filepath.Dir(dir)), "Products") {
			break
		}
		ok, err := hasProduct(root)
		if ok {
			return root, nil
		}
		if err != nil && failed == nil {
			failed = err
		}
	}
	if failed != nil {
		return "", errors.New("The folder could not be read")
	}
	return "", errNotGame
}

func hasProduct(root string) (bool, error) {
	f, err := os.Open(filepath.Join(root, "Products"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	entries, err := f.ReadDir(maxEntries)
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	var failed error
	for _, entry := range entries {
		ok, err := isFile(filepath.Join(root, "Products", entry.Name(), executable))
		if ok {
			return true, nil
		}
		if err != nil {
			failed = err
		}
	}
	return false, failed
}

// Find verifies the candidates in order. A verified folder wins over any
// unreadable one; an unreadable location without a verified folder is a
// failure, never "not found".
func Find(ctx context.Context, candidates []Candidate, listErr error) Result {
	failed := listErr != nil
	seen := map[string]bool{}
	for _, c := range candidates {
		if ctx.Err() != nil {
			return Result{State: Failed}
		}
		key := filepath.Clean(c.Dir)
		if !filepath.IsAbs(c.Dir) || seen[key] {
			continue
		}
		seen[key] = true
		dir, err := Verify(c.Dir)
		if err == nil {
			return Result{State: Verified, Dir: dir, Source: c.Source}
		}
		failed = failed || !errors.Is(err, errNotGame)
	}
	if failed {
		return Result{State: Failed}
	}
	return Result{State: NotFound}
}

// Discover runs the platform's discovery, starting with the folder found or
// chosen earlier.
func Discover(ctx context.Context, known Result) Result {
	candidates, err := Candidates()
	if known.Dir != "" {
		candidates = append([]Candidate{{known.Dir, known.Source}}, candidates...)
	}
	return Find(ctx, candidates, err)
}

// steamCandidates: every library a Steam root names, and the root itself.
func steamCandidates(roots []string) ([]Candidate, error) {
	var out []Candidate
	var failed error
	seen := map[string]bool{}
	add := func(library string) {
		if library = filepath.Clean(library); filepath.IsAbs(library) && !seen[library] {
			seen[library] = true
			out = append(out, Candidate{filepath.Join(library, "steamapps", "common", "Elite Dangerous"), "steam"})
		}
	}
	for _, root := range roots {
		if !filepath.IsAbs(root) {
			continue
		}
		add(root)
		for _, file := range []string{filepath.Join(root, "steamapps", "libraryfolders.vdf"), filepath.Join(root, "config", "libraryfolders.vdf")} {
			raw, err := readBounded(file, 1<<20)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				failed = err
				continue
			}
			for _, library := range vdfPaths(raw) {
				if len(seen) < 64 {
					add(library)
				}
			}
		}
	}
	return out, failed
}

func readBounded(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(raw)) > limit {
		err = errors.New("file too large")
	}
	return raw, err
}

// vdfPaths reads the quoted "path" values of libraryfolders.vdf and the
// older numbered form.
func vdfPaths(raw []byte) []string {
	var tokens []string
	for i := 0; i < len(raw); i++ {
		if raw[i] != '"' {
			continue
		}
		var b strings.Builder
		for i++; i < len(raw) && raw[i] != '"'; i++ {
			if raw[i] == '\\' && i+1 < len(raw) {
				i++
			}
			b.WriteByte(raw[i])
		}
		tokens = append(tokens, b.String())
	}
	var out []string
	for i := 0; i+1 < len(tokens); i++ {
		_, err := strconv.Atoi(tokens[i])
		if (strings.EqualFold(tokens[i], "path") || err == nil) && filepath.IsAbs(tokens[i+1]) {
			out = append(out, tokens[i+1])
		}
	}
	return out
}

// epicCandidates reads the Epic launcher's installed-app manifests.
func epicCandidates(dir string) ([]Candidate, error) {
	f, err := os.Open(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, err := f.ReadDir(maxEntries)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	var out []Candidate
	for _, entry := range entries {
		if !strings.HasSuffix(strings.ToLower(entry.Name()), ".item") {
			continue
		}
		raw, err := readBounded(filepath.Join(dir, entry.Name()), 1<<20)
		if err != nil {
			continue
		}
		var item struct{ DisplayName, InstallLocation, MandatoryAppFolderName string }
		if json.Unmarshal(raw, &item) != nil || !filepath.IsAbs(filepath.FromSlash(item.InstallLocation)) {
			continue
		}
		name := strings.ToLower(strings.ReplaceAll(item.DisplayName+item.MandatoryAppFolderName, " ", ""))
		if strings.Contains(name, "elitedangerous") {
			out = append(out, Candidate{filepath.FromSlash(item.InstallLocation), "epic"})
		}
	}
	return out, nil
}

// The verified folder is kept in the private profile, so game controls and
// key presets of an installation outside the usual folders work after a
// restart.
const recordFile = "game-installation.json"

type record struct {
	Version   int    `json:"version"`
	Directory string `json:"directory"`
	Source    string `json:"source"`
}

// Load returns the kept folder, not verified again.
func Load(profile string) Result {
	raw, err := privatefs.Read(profile, recordFile)
	if err != nil {
		return Result{}
	}
	var v record
	if json.Unmarshal(raw, &v) != nil || v.Version != 1 || !filepath.IsAbs(v.Directory) {
		return Result{}
	}
	return Result{Dir: v.Directory, Source: v.Source}
}

func Save(profile string, r Result) error {
	raw, _ := json.Marshal(record{1, r.Dir, r.Source})
	return privatefs.Write(profile, recordFile, raw)
}
