package update_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Jakoczig/eridion/go/internal/update"
)

// The change from the inherited 2.2.0 to ERIDION's own 1.0.0: an installer
// replaces a development build when the player agrees, and nothing else that
// has a higher number.
func TestReplaceDevelopmentBuild(t *testing.T) {
	build := func(version, base, made string) string {
		dir := folder(t, runtime.GOOS, version)
		id, _ := json.Marshal(map[string]any{"product": "ERIDION", "version": version + "+0123456789ab", "baseVersion": base, "revision": revision, "sourceDate": made, "target": map[string]string{"os": runtime.GOOS, "arch": "amd64"}})
		write(t, filepath.Join(dir, "BUILD-IDENTITY.json"), id)
		addManifest(t, dir, runtime.GOOS, version)
		return dir
	}
	const before, after = "2026-12-22T20:36:00Z", "2027-06-01T00:00:00Z"
	ctx := context.Background()
	for _, c := range []struct {
		name, installed, base, made, next string
		asks                              string
	}{
		{"candidate", "2.2.0-rc.1", "2.2.0", before, "1.0.0-rc.1", update.CodeRenumbered},
		{"milestone", "2.2.0-g4h", "2.2.0", before, "1.0.0", update.CodeRenumbered},
		{"a later 2.2.0 candidate", "2.2.0-rc.1", "2.2.0", after, "1.0.0", update.CodeOlder},
		{"a released 2.2.0", "2.2.0", "2.2.0", before, "1.0.0", update.CodeOlder},
		{"another newer version", "1.3.0", "1.3.0", before, "1.0.0", update.CodeOlder},
		{"an identity that does not fit", "2.2.0-rc.1", "2.3.0", before, "1.0.0", update.CodeOlder},
		{"not the first series", "2.2.0-rc.3", "2.2.0", before, "2.2.0-rc.2", update.CodeOlder},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBench(t, "1.0.0", "1.1.0")
			write(t, filepath.Join(b.profile, "settings.json"), []byte("the player's"))
			if _, err := b.runner.Install(ctx, build(c.installed, c.base, c.made), b.profile, update.ReplaceAny); err != nil {
				t.Fatal(err)
			}
			var coded *update.Error
			_, err := b.runner.Install(ctx, build(c.next, "1.0.0", before), b.profile, update.RefuseOlder)
			if !errors.As(err, &coded) || coded.Code != c.asks {
				t.Fatalf("without an answer: %v", err)
			}
			_, err = b.runner.Install(ctx, build(c.next, "1.0.0", before), b.profile, update.ReplaceDevelopment)
			if c.asks == update.CodeRenumbered {
				if err != nil {
					t.Fatal(err)
				}
				b.expect(c.next, c.installed, "")
				// Once: the new number is an ordinary one, and going back is refused.
				if _, err = b.runner.Install(ctx, build(c.next, "1.0.0", before), b.profile, update.RefuseOlder); err != nil {
					t.Fatal("repairing the new version", err)
				}
			} else if !errors.As(err, &coded) || coded.Code != update.CodeOlder {
				t.Fatalf("the answer for development builds replaced %s: %v", c.installed, err)
			}
			if string(must(os.ReadFile(filepath.Join(b.profile, "settings.json")))) != "the player's" {
				t.Fatal("the profile was changed")
			}
		})
	}
}
