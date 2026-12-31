package gameinstall

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

func install(t *testing.T, dir, product string) string {
	t.Helper()
	folder := filepath.Join(dir, "Products", product)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, executable), []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func vdf(paths ...string) string {
	var b strings.Builder
	b.WriteString("\"libraryfolders\"\n{\n")
	for i, p := range paths {
		quoted, _ := json.Marshal(p)
		b.WriteString("\t\"" + string(rune('0'+i)) + "\"\n\t{\n\t\t\"path\"\t\t" + string(quoted) + "\n\t\t\"label\"\t\t\"\"\n\t}\n")
	}
	return b.String() + "}\n"
}

// A second Steam library named only in libraryfolders.vdf (Windows and
// Proton use the same layout).
func TestSteamLibraryIsFoundAndVerified(t *testing.T) {
	steam, library := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(steam, "steamapps"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(steam, "steamapps", "libraryfolders.vdf"), []byte(vdf(steam, library)), 0o600); err != nil {
		t.Fatal(err)
	}
	game := filepath.Join(library, "steamapps", "common", "Elite Dangerous")
	candidates, err := steamCandidates([]string{steam})
	if r := Find(context.Background(), candidates, err); r.State != NotFound {
		t.Fatalf("before installing: %+v", r)
	}
	// Steam creates the folder and the launcher before the game itself.
	if err := os.MkdirAll(filepath.Join(game, "Products", "elite-dangerous-odyssey-64"), 0o700); err != nil {
		t.Fatal(err)
	}
	if r := Find(context.Background(), candidates, err); r.State != NotFound {
		t.Fatalf("a folder without the game: %+v", r)
	}
	install(t, game, "elite-dangerous-odyssey-64")
	if r := Find(context.Background(), candidates, err); r.State != Verified || r.Dir != game || r.Source != "steam" {
		t.Fatalf("installed: %+v", r)
	}
}

func TestEpicManifestNamesTheFolder(t *testing.T) {
	manifests, game := t.TempDir(), install(t, t.TempDir(), "elite-dangerous-64")
	write := func(name string, v any) {
		raw, _ := json.Marshal(v)
		if err := os.WriteFile(filepath.Join(manifests, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.item", map[string]string{"DisplayName": "Another Game", "InstallLocation": t.TempDir()})
	write("b.item", map[string]string{"DisplayName": "Elite Dangerous", "InstallLocation": filepath.ToSlash(game)})
	if err := os.WriteFile(filepath.Join(manifests, "c.item"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	candidates, err := epicCandidates(manifests)
	if err != nil || len(candidates) != 1 {
		t.Fatalf("%v %v", candidates, err)
	}
	if r := Find(context.Background(), candidates, nil); r.State != Verified || r.Source != "epic" {
		t.Fatalf("%+v", r)
	}
	if c, err := epicCandidates(filepath.Join(manifests, "missing")); c != nil || err != nil {
		t.Fatal("no Epic launcher is not a failure")
	}
}

// The player may choose the installation, Products or one product.
func TestVerifyAcceptsFoldersInsideTheInstallation(t *testing.T) {
	game := install(t, filepath.Join(t.TempDir(), "Elite Dangerous"), "elite-dangerous-odyssey-64")
	for _, dir := range []string{game, filepath.Join(game, "Products"), filepath.Join(game, "Products", "elite-dangerous-odyssey-64")} {
		if got, err := Verify(dir); err != nil || got != game {
			t.Errorf("%s: %q %v", dir, got, err)
		}
	}
	for _, dir := range []string{filepath.Dir(game), t.TempDir(), filepath.Join(game, "missing"), "relative"} {
		if got, err := Verify(dir); err == nil {
			t.Errorf("%s accepted as %s", dir, got)
		}
	}
}

// An unfinished or failed search is never "not found".
func TestFailuresAreNotAnEmptyResult(t *testing.T) {
	if r := Find(context.Background(), nil, errors.New("unreadable library list")); r.State != Failed {
		t.Fatalf("%+v", r)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := Find(ctx, []Candidate{{t.TempDir(), "steam"}}, nil); r.State != Failed {
		t.Fatalf("cancelled: %+v", r)
	}
	game := install(t, t.TempDir(), "elite-dangerous-64")
	if r := Find(context.Background(), []Candidate{{game, "steam"}}, errors.New("another library unreadable")); r.State != Verified {
		t.Fatalf("a verified folder wins: %+v", r)
	}
	if r := Find(context.Background(), []Candidate{{t.TempDir(), "steam"}}, nil); r.State != NotFound {
		t.Fatalf("%+v", r)
	}
}

func TestFoundFolderIsKeptPrivately(t *testing.T) {
	profile := t.TempDir()
	if err := privatefs.Prepare(profile); err != nil {
		t.Fatal(err)
	}
	if Load(profile).Dir != "" {
		t.Fatal("unexpected folder")
	}
	want := Result{Dir: t.TempDir(), Source: "manual"}
	if err := Save(profile, want); err != nil || Load(profile) != want {
		t.Fatal(err, Load(profile))
	}
	if err := privatefs.Write(profile, recordFile, []byte("{")); err != nil || Load(profile).Dir != "" {
		t.Fatal("a damaged record is ignored")
	}
}

// The real discovery finishes on this system, and a kept folder is verified
// again rather than trusted.
func TestDiscoverFinishes(t *testing.T) {
	if r := Discover(context.Background(), Result{}); r.State == Checking || r.State == "" {
		t.Fatalf("%+v", r)
	}
	gone := Result{Dir: filepath.Join(t.TempDir(), "gone"), Source: "manual"}
	if r := Discover(context.Background(), gone); r.Dir == gone.Dir {
		t.Fatalf("%+v", r)
	}
}
