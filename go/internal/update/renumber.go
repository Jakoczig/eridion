package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"golang.org/x/mod/semver"
)

// ERIDION's own version numbers begin with 1.0.0. Its development builds
// carried the number of the application it continues, 2.2.0, which a
// comparison takes for newer. An installer of version 1 may therefore replace
// exactly those builds, once, when the player agrees (ReplaceDevelopment).
//
// This is a rule of the installer, which the player starts. The updater has
// no such rule: it only ever offers a higher version (Newer).

// CodeRenumbered: a development build with an inherited number is installed.
const CodeRenumbered = "renumbered"

var (
	inheritedForm = regexp.MustCompile(`^2\.2\.0-(g[0-9][a-z](-[a-z])?|rc\.[1-9][0-9]{0,3})$`)
	// No build after this moment has an inherited number: a later 2.2.0 is a
	// version of ERIDION like any other.
	inheritedUntil = time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)
)

// inherited says whether the folder app holds such a development build, and
// next is a version of the first series, which follows them.
func inherited(app string, current Manifest, next string) bool {
	if !inheritedForm.MatchString(current.Version) || semver.Major("v"+next) != "v1" {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(app, "BUILD-IDENTITY.json"))
	if err != nil {
		return false
	}
	var id struct{ Product, BaseVersion, Revision, SourceDate string }
	if json.Unmarshal(raw, &id) != nil || id.Product != "ERIDION" || id.BaseVersion != "2.2.0" || id.Revision != current.Revision {
		return false
	}
	made, err := time.Parse(time.RFC3339, id.SourceDate)
	return err == nil && made.Before(inheritedUntil)
}

// Older is what the player agreed to when an installer holds a lower number.
type Older int

const (
	RefuseOlder        Older = iota // nothing was asked yet
	ReplaceDevelopment              // only a development build with an inherited number
	ReplaceAny                      // any newer version
)
