package desktop

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// What the window system reports goes to the diagnostic log; only what ends
// the program is also told to the player.
func TestNativeErrorsReachTheLog(t *testing.T) {
	if err := diaglog.Init(t.TempDir(), false); err != nil {
		t.Fatal(err)
	}
	defer diaglog.Close()
	told := 0
	shell := Shell{Failed: func(error) { told++ }}
	shell.nativeError(errors.New("synthetic error"))
	if told != 0 {
		t.Fatal("an ordinary error was shown as fatal")
	}
	shell.nativeError(&application.FatalError{})
	if told != 1 {
		t.Fatal("a fatal error was not told")
	}
	logger := slog.New(nativeLog{}).With("window", 1)
	logger.Info("detail")
	logger.Warn("synthetic warning", "code", 7)
	events := []string{}
	for _, r := range diaglog.Recent(0) {
		events = append(events, r.Level+" "+r.Event)
	}
	if len(events) != 3 || events[0] != "error desktop.error" || events[1] != "error desktop.fatal" || events[2] != "warn desktop.native" {
		t.Fatal(events)
	}
	if last := diaglog.Recent(1)[0]; last.Attrs["code"] == nil || last.Attrs["window"] == nil {
		t.Fatalf("%+v", last)
	}
}
