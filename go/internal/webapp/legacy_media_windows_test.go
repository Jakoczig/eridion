package webapp

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Runs the real Windows PowerShell/WinRT helper (no mock). A get must
// succeed on a CI runner without a media session, and a press for an
// application that does not own the current session must be refused
// without acting (AUD-06).
func TestWindowsMediaHelperExecutesAndRefusesForeignSession(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	start := time.Now()
	state, err := runLegacyMedia(ctx, "get", "")
	t.Logf("Windows media helper get took %v", time.Since(start))
	if err != nil || state == nil {
		t.Fatalf("real Windows helper failed: %v", err)
	}
	start = time.Now()
	_, err = runLegacyMedia(ctx, "pause", "ERIDION.AuditTest.NoSuchApplication")
	t.Logf("Windows media helper refused press in %v", time.Since(start))
	if !errors.Is(err, errLegacyMediaChanged) {
		t.Fatalf("press for a foreign application was not refused: %v", err)
	}
}
