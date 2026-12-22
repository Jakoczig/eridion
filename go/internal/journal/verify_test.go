package journal

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyDirReadsTheJournalsThemselves(t *testing.T) {
	const header = `{"timestamp":"2026-12-16T10:00:00Z","event":"Fileheader","part":1}` + "\r\n"
	for name, c := range map[string]struct {
		files map[string]string
		ok    bool
	}{
		"empty folder":              {nil, false},
		"other files":               {map[string]string{"notes.txt": header, "Status.json": `{"event":"Status"}`}, false},
		"named like a journal only": {map[string]string{"Journal.2026-12-16T100000.01.log": "hello\n"}, false},
		"empty journal":             {map[string]string{"Journal.2026-12-16T100000.01.log": ""}, false},
		"another program's record":  {map[string]string{"Journal.2026-12-16T100000.01.log": `{"event":"Start","timestamp":"2026-12-16T10:00:00Z"}` + "\n"}, false},
		"current name":              {map[string]string{"Journal.2026-12-16T100000.01.log": header}, true},
		"older name":                {map[string]string{"Journal.201216100000.01.log": header}, true},
		"newest damaged":            {map[string]string{"Journal.2026-12-16T100000.01.log": header, "Journal.2026-12-17T100000.01.log": "{"}, true},
	} {
		dir := t.TempDir()
		for file, content := range c.files {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		err := VerifyDir(dir)
		if c.ok && err != nil || !c.ok && !errors.Is(err, ErrNoJournals) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := VerifyDir(filepath.Join(t.TempDir(), "missing")); err == nil || errors.Is(err, ErrNoJournals) {
		t.Errorf("an unreadable folder is not an empty one: %v", err)
	}
	if err := VerifyDir("relative"); err == nil {
		t.Error("relative folder accepted")
	}
}
