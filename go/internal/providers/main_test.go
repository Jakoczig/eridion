package providers

import (
	"os"
	"testing"
)

// The existing upload contract tests exercise a build where publication is
// approved. Boundary tests switch it off explicitly (publication_boundary_test.go).
func TestMain(m *testing.M) {
	publicationEnabled = true
	os.Exit(m.Run())
}
