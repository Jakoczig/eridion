// Package site is the one place that names ERIDION's own website. The Frontier
// return page, the update repository, the download page and the atlas files are
// all on it. It is a constant of the build: no setting, flag or environment
// variable changes it.
//
// The project's former address is not known to the program. Older builds still
// use it, so the server keeps answering there
// (docs/release/domain-migration.md).
package site

// Host is the canonical production host, and Origin its HTTPS origin, without
// a slash at the end.
const (
	Host   = "eridion.org"
	Origin = "https://" + Host
)
