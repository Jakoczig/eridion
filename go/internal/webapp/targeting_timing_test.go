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
	if e != "" || v.Values != defaults || v.Defaults != defaults || !v.Verbose || len(v.Limits) != 11 {
		t.Fatalf("defaults: %+v %q", v, e)
	}

	// Invalid values are refused and the working configuration stays.
	changed := defaults
	changed.AfterPaste, changed.Press, changed.AfterSearch = 1350, 30, 2500
	for name, message := range map[string]any{
		"hold above the driver": map[string]any{"values": func() gamecontrol.TimingMillis { m := changed; m.Yaw = 300; return m }()},
		"negative":              map[string]any{"values": func() gamecontrol.TimingMillis { m := changed; m.Gap = -5; return m }()},
		"excessive":             map[string]any{"values": func() gamecontrol.TimingMillis { m := changed; m.Plot = 120000; return m }()},
		"fractional":            json.RawMessage(`{"values":{"mapHold":50.5,"mapSettle":100,"press":25,"gap":40,"afterSelect":100,"afterPaste":1000,"afterSearch":100,"yaw":50,"mapOpen":5000,"plot":8000,"mapClose":5000}}`),
		"missing value":         json.RawMessage(`{"values":{"mapHold":50}}`),
		"unknown field":         json.RawMessage(`{"values":{"mapHold":50,"mapSettle":100,"press":25,"gap":40,"afterSelect":100,"afterPaste":1000,"afterSearch":100,"yaw":50,"mapOpen":5000,"plot":8000,"mapClose":5000,"extraKey":1}}`),
		"retired Enter hold":    json.RawMessage(`{"values":{"mapHold":50,"mapSettle":100,"press":25,"gap":40,"afterSelect":100,"afterPaste":1000,"afterSearch":100,"yaw":50,"mapOpen":5000,"plot":8000,"mapClose":5000,"enterHold":50}}`),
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

// 16 December: a targeting-timings.json of the first schema (with
// beforeEnter and enterHold) is migrated at start-up, not refused:
// customised values are kept, beforeEnter becomes afterPaste, enterHold is
// discarded, old defaults take the new ones, and the file is rewritten in
// the current schema. A profile without the file uses the new defaults.
func TestTargetTimingMigratesTheFirstSchema(t *testing.T) {
	if err := diaglog.Init(t.TempDir(), false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(diaglog.Close)
	start := func(profile string) *Server {
		s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: profile, JournalDir: t.TempDir(), EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true, LegacyTrial: true,
			Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close(context.Background()) })
		return s
	}
	if s := start(t.TempDir()); s.gameControls.TargetTiming() != gamecontrol.DefaultTargetTiming {
		t.Fatalf("no file: %+v", s.gameControls.TargetTiming().Millis())
	}
	for name, c := range map[string]struct {
		file string
		want gamecontrol.TimingMillis
	}{
		"old defaults": {`{"mapHold":150,"mapSettle":600,"press":50,"gap":120,"afterSelect":1000,"beforeEnter":200,"enterHold":50,"afterSearch":1500,"yaw":150,"mapOpen":5000,"plot":8000,"mapClose":5000}`,
			gamecontrol.DefaultTargetTiming.Millis()},
		"tuned 15 December": {`{"mapHold":50,"mapSettle":100,"press":25,"gap":40,"afterSelect":100,"beforeEnter":1000,"enterHold":50,"afterSearch":100,"yaw":50,"mapOpen":5000,"plot":8000,"mapClose":5000}`,
			gamecontrol.TimingMillis{MapHold: 50, MapSettle: 100, Press: 25, Gap: 40, AfterSelect: 100, AfterPaste: 1000, AfterSearch: 100, Yaw: 50, MapOpen: 5000, Plot: 8000, MapClose: 5000}},
		"customised": {`{"mapHold":70,"mapSettle":600,"press":35,"gap":120,"afterSelect":1000,"beforeEnter":1400,"enterHold":90,"afterSearch":1500,"yaw":150,"mapOpen":5000,"plot":12000,"mapClose":5000}`,
			gamecontrol.TimingMillis{MapHold: 70, MapSettle: 100, Press: 35, Gap: 40, AfterSelect: 100, AfterPaste: 1400, AfterSearch: 100, Yaw: 50, MapOpen: 5000, Plot: 12000, MapClose: 5000}},
	} {
		profile := t.TempDir()
		if err := os.WriteFile(filepath.Join(profile, targetTimingFile), []byte(c.file), 0o600); err != nil {
			t.Fatal(err)
		}
		s := start(profile)
		if got := s.gameControls.TargetTiming().Millis(); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
			continue
		}
		raw, err := os.ReadFile(filepath.Join(profile, targetTimingFile))
		if err != nil || strings.Contains(string(raw), "enter") || !strings.Contains(string(raw), `"version":2`) {
			t.Errorf("%s: rewritten as %s %v", name, raw, err)
		}
		// The rewritten file loads unchanged on the next start.
		_ = s.Close(context.Background())
		if again := start(profile); again.gameControls.TargetTiming().Millis() != c.want {
			t.Errorf("%s: after a restart %+v", name, again.gameControls.TargetTiming().Millis())
		}
	}
}
