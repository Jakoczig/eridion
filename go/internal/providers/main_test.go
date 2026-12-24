package providers

import (
	"os"
	"testing"
)

// The existing upload contract tests exercise a build where publication is
// approved. Boundary tests switch it off explicitly (publication_boundary_test.go).
//
// They predate owner-attested sessions (12 December): they test encoding,
// receipts, retries and the older gates with attestation cleared; the
// session tests (publication_session_test.go) set it.
func TestMain(m *testing.M) {
	publicationEnabled = true
	attestationRequired = false
	os.Exit(m.Run())
}
