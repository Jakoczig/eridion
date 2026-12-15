package webapp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
	"github.com/Jakoczig/eridion/go/internal/journal"
)

// 15 December: the Spansh targeting timings in the launcher's Advanced page.
// Launcher-owner-only and only while verbose logging is on (enforced by
// the host, not just hidden); validated before saving (a refusal keeps the
// working configuration); stored on the host, so they survive a restart and
// stay in effect when verbose logging is switched off; Restore defaults
// returns to the maintainer's table.
func TestTargetTimingSettings(t *testing.T) {
	if err := diaglog.Init(t.TempDir(), false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(diaglog.Close)
	dir, profile := t.TempDir(), t.TempDir()
	writeGameEvent(t, dir, `{"event":"LoadGame","timestamp":"`+stamp(time.Now().Add(-time.Minute))+`","FID":"SYNTHETIC-A","Commander":"Fixture"}`)
	start := func() *Server {
		s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: profile, JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true, LegacyTrial: true,
			Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	s := start()
	launcher := dialScoped(t, s, scopeLauncher)
	display := dialScoped(t, s, "")
	call := func(conn interface{}, name string, message any) (gamecontrolView, string) {
		t.Helper()
		reply := rpcWithMessage(t, ctx, launcher, name, message)
		if conn != nil {
			reply = rpcWithMessage(t, ctx, display, name, message)
		}
		var v gamecontrolView
		_ = json.Unmarshal(reply["message"], &v)
		var e string
		_ = json.Unmarshal(reply["error"], &e)
		return v, e
	}
	defaults := gamecontrol.DefaultTargetTiming.Millis()

	// Verbose logging off: refused by the host, whatever the display shows.
	if _, e := call(nil, "getG4FTargetTiming", map[string]any{}); !strings.Contains(e, "verbose logging") {
		t.Fatalf("verbose off: %q", e)
	}
	diaglog.SetVerbose(true)
	// Only the launcher owner: a gameplay display is refused.
	if _, e := call(true, "getG4FTargetTiming", map[string]any{}); !strings.Contains(e, launcherOnlyError) {
		t.Fatalf("display: %q", e)
	}
	if _, err := s.targetTimingRPC("getG4FTargetTiming", nil, socketPrincipal{role: "viewer", scope: scopeLauncher}); err == nil {
		t.Fatal("a non-owner principal was served")
	}
	v, e := call(nil, "getG4FTargetTiming", map[string]any{})
	if e != "" || v.Values != defaults || v.Defaults != defaults || !v.Verbose || len(v.Limits) != 12 {
		t.Fatalf("defaults: %+v %q", v, e)
	}

	// Invalid values are refused and the working configuration stays.
	changed := defaults
	changed.BeforeEnter, changed.EnterHold, changed.AfterSearch = 350, 80, 2500
	for name, message := range map[string]any{
		"hold above the driver": map[string]any{"values": func() gamecontrol.TimingMillis { m := changed; m.EnterHold = 300; return m }()},
		"negative":              map[string]any{"values": func() gamecontrol.TimingMillis { m := changed; m.Gap = -5; return m }()},
		"excessive":             map[string]any{"values": func() gamecontrol.TimingMillis { m := changed; m.Plot = 120000; return m }()},
		"fractional":            json.RawMessage(`{"values":{"mapHold":150.5,"mapSettle":600,"press":50,"gap":120,"afterSelect":1000,"beforeEnter":200,"enterHold":50,"afterSearch":1500,"yaw":150,"mapOpen":5000,"plot":8000,"mapClose":5000}}`),
		"missing value":         json.RawMessage(`{"values":{"mapHold":150}}`),
		"unknown field":         json.RawMessage(`{"values":{"mapHold":150,"mapSettle":600,"press":50,"gap":120,"afterSelect":1000,"beforeEnter":200,"enterHold":50,"afterSearch":1500,"yaw":150,"mapOpen":5000,"plot":8000,"mapClose":5000,"extraKey":1}}`),
		"both actions":          map[string]any{"values": changed, "restoreDefaults": true},
	} {
		if _, e := call(nil, "setG4FTargetTiming", message); e == "" {
			t.Errorf("%s accepted", name)
		}
	}
	if s.gameControls.TargetTiming() != gamecontrol.DefaultTargetTiming {
		t.Fatal("a refused configuration changed the timing")
	}
	if _, err := os.Stat(filepath.Join(profile, targetTimingFile)); err == nil {
		t.Fatal("a refused configuration was stored")
	}

	// A valid configuration applies at once and is stored.
	if v, e = call(nil, "setG4FTargetTiming", map[string]any{"values": changed}); e != "" || v.Values != changed {
		t.Fatalf("save: %+v %q", v, e)
	}
	want, _ := changed.Timing()
	if s.gameControls.TargetTiming() != want {
		t.Fatal("not applied to the next operation")
	}
	if !strings.Contains(s.diagnosticsSummary(), "Spansh targeting timings (ms): "+changed.String()) {
		t.Fatal("the diagnostics do not show the effective timings")
	}
	// Verbose logging off hides and refuses the controls but keeps the
	// saved values in effect.
	diaglog.SetVerbose(false)
	if _, e = call(nil, "setG4FTargetTiming", map[string]any{"restoreDefaults": true}); !strings.Contains(e, "verbose logging") {
		t.Fatalf("change with verbose off: %q", e)
	}
	if s.gameControls.TargetTiming() != want {
		t.Fatal("verbose logging off discarded the timings")
	}

	// They survive a restart.
	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	s = start()
	if s.gameControls.TargetTiming() != want {
		t.Fatalf("after a restart: %+v", s.gameControls.TargetTiming().Millis())
	}
	// Restore defaults returns to the maintainer's table and removes the
	// stored file, so the profile follows the defaults again.
	diaglog.SetVerbose(true)
	launcher = dialScoped(t, s, scopeLauncher)
	if v, e = call(nil, "setG4FTargetTiming", map[string]any{"restoreDefaults": true}); e != "" || v.Values != defaults {
		t.Fatalf("restore: %+v %q", v, e)
	}
	if _, err := os.Stat(filepath.Join(profile, targetTimingFile)); err == nil {
		t.Fatal("the stored timings remained after Restore defaults")
	}
	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if s = start(); s.gameControls.TargetTiming() != gamecontrol.DefaultTargetTiming {
		t.Fatal("defaults not restored across a restart")
	}
	t.Cleanup(func() { _ = s.Close(context.Background()) })
}

type gamecontrolView struct {
	Verbose  bool                      `json:"verbose"`
	Values   gamecontrol.TimingMillis  `json:"values"`
	Defaults gamecontrol.TimingMillis  `json:"defaults"`
	Limits   []gamecontrol.TimingLimit `json:"limits"`
}
