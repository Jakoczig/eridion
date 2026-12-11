package diaglog

import "testing"

// G4I final refinement, item 7: the sidecar read state survives the export
// under its own name; an attribute named "state" (OAuth) stays redacted.
func TestReadStateSurvivesAndOAuthStateStaysRedacted(t *testing.T) {
	if got := redactValue("readState", "changing"); got != "changing" {
		t.Fatalf("readState redacted: %v", got)
	}
	if got := redactValue("detail", "empty"); got != "empty" {
		t.Fatalf("detail redacted: %v", got)
	}
	if got := redactValue("state", "oauth-state-value"); got == "oauth-state-value" {
		t.Fatal("an attribute named state was not redacted")
	}
}
