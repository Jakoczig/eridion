package update

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// DataFormat numbers the format of the settings files in the profile. It is
// raised only by a version whose settings an earlier version cannot read;
// added fields do not need it. The database has its own schema versions
// (internal/history).
const DataFormat = 1

const formatName = "data-format.json"

type profileFormat struct {
	Version int `json:"version"`
}

func readFormat(profile string) (int, error) {
	raw, err := privatefs.Read(profile, formatName)
	if errors.Is(err, fs.ErrNotExist) {
		return 1, nil // before the number existed
	}
	var f profileFormat
	if err != nil {
		return 0, err
	}
	if json.Unmarshal(raw, &f) != nil || f.Version < 1 {
		return 0, errors.New("invalid data format record")
	}
	return f.Version, nil
}

// SettingsUsable: this version can read the profile's settings.
func SettingsUsable(profile string) (bool, error) {
	v, err := readFormat(profile)
	return err == nil && v <= DataFormat, err
}

// RecordFormat notes that this version writes the profile's settings.
func RecordFormat(profile string) error {
	if raw, err := privatefs.Read(profile, formatName); err == nil {
		var f profileFormat
		if json.Unmarshal(raw, &f) == nil && f.Version >= DataFormat {
			return nil
		}
	}
	raw, _ := json.Marshal(profileFormat{DataFormat})
	return privatefs.Write(profile, formatName, raw)
}

const (
	settingsPrefix = "settings-before-"
	keepSettings   = 3
	stampForm      = "20060102T150405Z"
)

// notKept: identities, keys and pairings are never copied or put back. Their
// newer state is the right one also after a rollback; at worst the player
// signs in or pairs again. The local address (webapp/local_port.go) stays as
// it is for another reason: the web view's settings, which are not copied
// either, are found only under it.
var notKept = []string{"local-port.json", "tls.json", "remote.json", "lan-remote.json", "restore.pending.json", "webview2-migration.json", formatName}

func settingsFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".json") && !strings.HasPrefix(e.Name(), ".") && !slices.Contains(notKept, e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names, err
}

func copySettings(from, to string) error {
	names, err := settingsFiles(from)
	if err != nil {
		return err
	}
	if err = privatefs.Prepare(to); err != nil {
		return err
	}
	for _, name := range names {
		raw, err := privatefs.Read(from, name)
		if err == nil {
			err = privatefs.Write(to, name, raw)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// KeepSettings copies the settings into the profile's backups before an
// update, and drops all but the newest copies made here.
func KeepSettings(profile string, now time.Time) error {
	backups := filepath.Join(profile, "backups")
	if err := privatefs.Prepare(backups); err != nil {
		return err
	}
	if err := copySettings(profile, filepath.Join(backups, settingsPrefix+now.UTC().Format(stampForm))); err != nil {
		return err
	}
	kept, _ := filepath.Glob(filepath.Join(backups, settingsPrefix+"*"))
	slices.Sort(kept)
	for len(kept) > keepSettings {
		_ = os.RemoveAll(kept[0])
		kept = kept[1:]
	}
	return nil
}

// RestoreSettings puts back the settings kept since the update began, if a
// newer version changed their format. The newer files are kept in backups.
func RestoreSettings(profile string, since, now time.Time) error {
	if usable, err := SettingsUsable(profile); err != nil || usable {
		return err
	}
	backups := filepath.Join(profile, "backups")
	kept, _ := filepath.Glob(filepath.Join(backups, settingsPrefix+"*"))
	slices.Sort(kept)
	for i := len(kept) - 1; i >= 0; i-- {
		at, err := time.Parse(stampForm, strings.TrimPrefix(filepath.Base(kept[i]), settingsPrefix))
		if err != nil || at.Before(since.Truncate(time.Second)) {
			continue
		}
		if err = copySettings(profile, filepath.Join(backups, "settings-after-"+now.UTC().Format(stampForm))); err != nil {
			return err
		}
		names, err := settingsFiles(profile)
		if err != nil {
			return err
		}
		earlier, err := settingsFiles(kept[i])
		if err != nil {
			return err
		}
		for _, name := range names {
			if !slices.Contains(earlier, name) {
				if err = privatefs.Remove(profile, name); err != nil {
					return err
				}
			}
		}
		if err = copySettings(kept[i], profile); err != nil {
			return err
		}
		raw, _ := json.Marshal(profileFormat{DataFormat})
		return privatefs.Write(profile, formatName, raw)
	}
	return errors.New("no settings from before the update")
}
