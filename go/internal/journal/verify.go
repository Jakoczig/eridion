package journal

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// ErrNoJournals: the folder is readable and holds no Elite Dangerous
// journal.
var ErrNoJournals = errors.New("This folder has no Elite Dangerous journal files")

// maxVerified bounds how many of the newest journals are opened.
const maxVerified = 25

// VerifyDir checks a chosen journal folder against its content (22
// December): at least one file with the journal's name must start with the
// game's own Fileheader record. A folder that is merely readable, or holds
// only similarly named or empty files, is refused.
func VerifyDir(dir string) error {
	if err := ValidateDir(dir); err != nil {
		return err
	}
	f, err := os.Open(dir)
	if err != nil {
		return errors.New("journal directory unavailable or unreadable")
	}
	defer f.Close()
	var names []string
	for {
		entries, err := f.ReadDir(1024)
		for _, entry := range entries {
			if entry.Type().IsRegular() && journalName.MatchString(entry.Name()) {
				names = append(names, entry.Name())
			}
		}
		if errors.Is(err, io.EOF) || len(names) > 100_000 {
			break
		}
		if err != nil {
			return errors.New("journal directory unreadable")
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for _, name := range names[:min(len(names), maxVerified)] {
		if startsWithHeader(filepath.Join(dir, name)) {
			return nil
		}
	}
	return ErrNoJournals
}

func startsWithHeader(path string) bool {
	f, err := OpenReadOnly(path)
	if err != nil {
		return false
	}
	defer f.Close()
	line, err := bufio.NewReader(io.LimitReader(f, 64<<10)).ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	var header struct {
		Timestamp time.Time `json:"timestamp"`
		Event     string    `json:"event"`
	}
	line = bytes.TrimPrefix(line, []byte("\xef\xbb\xbf"))
	return json.Unmarshal(line, &header) == nil && header.Event == "Fileheader" && !header.Timestamp.IsZero()
}
