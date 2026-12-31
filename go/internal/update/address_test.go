//go:build !updatetest

package update

import "testing"

// Written out, so that a change of the shared constant is noticed here.
func TestProductionRepositoryAddress(t *testing.T) {
	if productionRepository != "https://eridion.org/updates/" {
		t.Fatal(productionRepository)
	}
	if _, err := newSource([]byte("{}"), productionRepository, t.TempDir(), nil); err != nil {
		t.Fatal(err)
	}
}
