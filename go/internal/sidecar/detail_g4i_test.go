package sidecar

import (
	"context"
	"testing"
)

// G4I: an invalid Status read says why, so transient write races can be
// told apart from malformed content and semantic rejection.
func TestInvalidReadDetail(t *testing.T) {
	for _, tc := range []struct{ body, detail string }{
		{"", "empty"},
		{"   ", "empty"},
		{`{"event":"Status","Flags":`, "partial"},
		{`{"event":"Status","Flags":1}{`, "malformed"},
		{`not json`, "malformed"},
		{`{"event":"Cargo","timestamp":"2026-12-06T08:00:00Z"}`, "rejected"},
		{`{"event":"Status","timestamp":"yesterday"}`, "rejected"},
	} {
		dir := t.TempDir()
		writeSnapshot(t, dir, "Status", tc.body)
		r, _ := NewReader(dir, Options{})
		changes, _ := r.Poll(context.Background())
		c := findChange(changes, "Status")
		if c == nil || c.Valid || c.State != "invalid" || c.Detail != tc.detail {
			t.Errorf("%q: %+v, want invalid/%s", tc.body, c, tc.detail)
		}
	}
}
