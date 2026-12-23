package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"runtime"
	"strings"

	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/config"
	"github.com/theupdateframework/go-tuf/v2/metadata/updater"
	"golang.org/x/mod/semver"
)

// Reasons a check or download can fail, as the launcher shows them.
const (
	CodeOffline    = "offline"    // the repository could not be reached
	CodeStale      = "stale"      // the signed information has expired
	CodeUntrusted  = "untrusted"  // a signature, version or hash is wrong
	CodeRepository = "repository" // the server answered with an error
	CodeStorage    = "storage"    // not enough space, or the disk failed
	CodeCancelled  = "cancelled"
	CodeBusy       = "busy" // ERIDION is doing something that must finish first
	CodeInstall    = "install"
)

// Error carries a code beside a text for the player.
type Error struct {
	Code string
	Text string
	Err  error
}

func (e *Error) Error() string { return e.Text }
func (e *Error) Unwrap() error { return e.Err }

func fail(code, text string, err error) error { return &Error{Code: code, Text: text, Err: err} }

// ReleaseInfo is the signed description of one release package: the custom
// part of its TUF target. Everything that decides whether a package suits
// this computer is in here, and therefore signed with the package's hash.
type ReleaseInfo struct {
	Schema   string `json:"schema"`
	Version  string `json:"version"` // semantic version without build metadata
	Revision string `json:"revision"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Released string `json:"released"` // date
	// DataFormat is the format of the profile's settings files; a rollback
	// past a change of it needs the settings kept before the update.
	DataFormat int `json:"dataFormat"`
	// From is the oldest version that can update directly ("" for any).
	From     string   `json:"from,omitempty"`
	Unpacked int64    `json:"unpacked"`
	Notes    []string `json:"notes"`
}

const (
	infoSchema = "eridion-release/1"
	maxNotes   = 12
	maxNote    = 240
	maxPackage = 512 << 20
	maxContent = 1 << 30
)

var (
	revisionForm = regexp.MustCompile(`^[0-9a-f]{40}$`)
	versionForm  = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)
)

// TargetPath is the only place a package of this description may have. A
// description signed for one file can therefore not be found under another.
func (r ReleaseInfo) TargetPath() string {
	return fmt.Sprintf("releases/%s/eridion-%s-%s-%s.update.zip", r.Version, r.Version, r.OS, r.Arch)
}

func (r ReleaseInfo) Validate() error {
	switch {
	case r.Schema != infoSchema:
		return errors.New("unknown release schema")
	case !versionForm.MatchString(r.Version) || !semver.IsValid("v"+r.Version):
		return errors.New("invalid version")
	case !revisionForm.MatchString(r.Revision):
		return errors.New("invalid revision")
	case r.OS != "windows" && r.OS != "linux" || r.Arch != "amd64":
		return errors.New("unsupported platform")
	case r.DataFormat < 1:
		return errors.New("invalid data format")
	case r.From != "" && !versionForm.MatchString(r.From):
		return errors.New("invalid starting version")
	case r.Unpacked <= 0 || r.Unpacked > maxContent:
		return errors.New("invalid size")
	case len(r.Notes) > maxNotes:
		return errors.New("too many release notes")
	}
	for _, n := range r.Notes {
		if n == "" || len(n) > maxNote || strings.ContainsAny(n, "\n\r\x00") {
			return errors.New("invalid release note")
		}
	}
	return nil
}

// Newer compares versions by semantic versioning; build metadata (the
// revision in development builds) does not count.
func Newer(candidate, current string) bool {
	return semver.IsValid("v"+candidate) && (!semver.IsValid("v"+current) || semver.Compare("v"+candidate, "v"+current) > 0)
}

// Release is a verified release that this installation may install.
type Release struct {
	ReleaseInfo
	Size   int64
	target *metadata.TargetFiles
}

// Source is the signed repository.
type Source struct {
	root   []byte
	base   *url.URL
	dir    string // accepted metadata
	client *http.Client
}

// OpenSource returns nil without an error when this build has no trust root.
func OpenSource(dir string, client *http.Client) (*Source, error) {
	root, repository := trustSource()
	if len(root) == 0 || repository == "" {
		return nil, nil
	}
	return newSource(root, repository, dir, client)
}

func newSource(root []byte, repository, dir string, client *http.Client) (*Source, error) {
	base, err := url.Parse(repository)
	if err != nil || base.Host == "" || base.User != nil || base.RawQuery != "" || !strings.HasSuffix(base.Path, "/") {
		return nil, errors.New("invalid update repository")
	}
	local := testTrust && base.Hostname() == "127.0.0.1"
	if base.Scheme != "https" && !(base.Scheme == "http" && local) {
		return nil, errors.New("the update repository must use HTTPS")
	}
	if client == nil {
		client = &http.Client{}
	}
	secured := *client
	secured.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || r.URL.Scheme != base.Scheme || r.URL.Host != base.Host {
			return errors.New("the update repository redirected elsewhere")
		}
		return nil
	}
	return &Source{root: root, base: base, dir: dir, client: &secured}, nil
}

func (s *Source) open(ctx context.Context, f *fetch, offline bool) (*updater.Updater, error) {
	c, err := config.New(s.base.JoinPath("metadata").String(), s.root)
	if err != nil {
		return nil, err
	}
	c.RemoteTargetsURL = s.base.JoinPath("targets").String()
	c.MetadataStore = store{dir: s.dir, embedded: s.root}
	c.Fetcher = f
	c.UnsafeLocalMode = offline // "unsafe" as it cannot see newer metadata
	return updater.NewContext(ctx, c)
}

// refresh loads the signed metadata: from the repository, or (offline) the
// accepted copy, with the same signature, version and expiry checks.
func (s *Source) refresh(ctx context.Context, f *fetch, offline bool) (*updater.Updater, error) {
	u, err := s.open(ctx, f, offline)
	if err == nil {
		err = u.RefreshContext(ctx)
	}
	if err != nil {
		return nil, classify(ctx, err)
	}
	return u, nil
}

// Releases lists what the metadata offers this platform, in no
// particular order. Descriptions that do not fit their file are ignored and named.
func releases(u *updater.Updater, system, arch string) (found []Release, ignored []string) {
	for name, target := range u.GetTopLevelTargets() {
		if target == nil || target.Custom == nil {
			continue
		}
		var info ReleaseInfo
		if json.Unmarshal(*target.Custom, &info) != nil || info.Schema != infoSchema {
			continue // another kind of file, such as an installer's checksums
		}
		if err := info.Validate(); err != nil || info.TargetPath() != name || path.Clean(name) != name || target.Length <= 0 || target.Length > maxPackage || len(target.Hashes["sha256"]) != 32 {
			ignored = append(ignored, name)
			continue
		}
		if info.OS != system || info.Arch != arch {
			continue
		}
		target.Path = name
		found = append(found, Release{ReleaseInfo: info, Size: target.Length, target: target})
	}
	return found, ignored
}

// newest picks the newest release that current can update to directly.
func newest(all []Release, current string) *Release {
	var best *Release
	for i := range all {
		r := &all[i]
		if !Newer(r.Version, current) || r.From != "" && Newer(r.From, current) {
			continue
		}
		if best == nil || Newer(r.Version, best.Version) {
			best = r
		}
	}
	return best
}

func classify(ctx context.Context, err error) error {
	var coded *Error
	var http *metadata.ErrDownloadHTTP
	switch {
	case errors.As(err, &coded):
		return err
	case ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled):
		return fail(CodeCancelled, "Cancelled.", err)
	case errors.As(err, &http):
		return fail(CodeRepository, "The update server did not answer as expected. Try again later.", err)
	case errors.Is(err, &metadata.ErrExpiredMetadata{}):
		return fail(CodeStale, "The update information has expired and is not used. If this computer's date is correct, try again later.", err)
	case errors.Is(err, &metadata.ErrRepository{}), errors.Is(err, &metadata.ErrDownloadLengthMismatch{}), errors.Is(err, &metadata.ErrDeserialization{}), errors.Is(err, &metadata.ErrValue{}):
		return fail(CodeUntrusted, "The update information could not be verified and is not used.", err)
	case missing(err):
		return fail(CodeStale, "There is no verified update information. Check for updates again.", err)
	}
	var syntax *json.SyntaxError
	var kind *json.UnmarshalTypeError
	if errors.As(err, &syntax) || errors.As(err, &kind) {
		return fail(CodeUntrusted, "The update information could not be verified and is not used.", err)
	}
	return fail(CodeOffline, "The update server could not be reached.", err)
}

// staged verifies a downloaded package against the accepted metadata without
// the network and returns it with its description.
func (s *Source) staged(ctx context.Context, file, version string) (*Release, []byte, error) {
	u, err := s.refresh(ctx, &fetch{client: s.client}, true)
	if err != nil {
		return nil, nil, err
	}
	all, _ := releases(u, runtime.GOOS, runtime.GOARCH)
	for i := range all {
		if all[i].Version != version {
			continue
		}
		info, err := os.Lstat(file)
		if err != nil || !info.Mode().IsRegular() || info.Size() != all[i].Size {
			return nil, nil, fail(CodeUntrusted, "The downloaded update is missing or damaged. Download it again.", err)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, nil, storage(err)
		}
		if err = all[i].target.VerifyLengthHashes(data); err == nil {
			_, err = readPackage(data, all[i].ReleaseInfo, nil)
		}
		if err != nil {
			return nil, nil, fail(CodeUntrusted, "The downloaded update is damaged and was not used. Download it again.", err)
		}
		return &all[i], data, nil
	}
	return nil, nil, fail(CodeUntrusted, "This version is no longer offered. Check for updates again.", nil)
}
