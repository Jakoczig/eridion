//go:build updatetest

package update

import "os"

// Test builds (tag updatetest) trust a synthetic repository named by the
// environment. CI makes them for its update tests with keys that exist only
// for that run. Release packaging refuses a program that contains the names
// of these variables.
const testTrust = true

func trustSource() (root []byte, repository string) {
	root, err := os.ReadFile(os.Getenv("ERIDION_UPDATE_TEST_ROOT"))
	if err != nil {
		return nil, ""
	}
	return root, os.Getenv("ERIDION_UPDATE_TEST_URL")
}
