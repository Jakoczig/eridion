//go:build !updatetest

package update

import "embed"

// The production trust root (trust/README.md). Nothing at run time can
// replace it: no flag, setting or environment variable.
//
//go:embed trust
var trustFiles embed.FS

const testTrust = false

// Repository is where production builds look for updates.
const productionRepository = "https://eridion.fitoserver.org/updates/"

func trustSource() (root []byte, repository string) {
	root, err := trustFiles.ReadFile("trust/root.json")
	if err != nil {
		return nil, ""
	}
	return root, productionRepository
}
