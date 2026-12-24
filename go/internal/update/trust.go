//go:build !updatetest

package update

import (
	"embed"

	"github.com/Jakoczig/eridion/go/internal/site"
)

// The production trust root (trust/README.md). Nothing at run time can
// replace it: no flag, setting or environment variable.
//
//go:embed trust
var trustFiles embed.FS

const testTrust = false

// Repository is where production builds look for updates.
const productionRepository = site.Origin + "/updates/"

func trustSource() (root []byte, repository string) {
	root, err := trustFiles.ReadFile("trust/root.json")
	if err != nil {
		return nil, ""
	}
	return root, productionRepository
}
