package webapp

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// Spansh targeting timings (15 December): the launcher owner can adjust
// every hold and pause of the route-targeting operation while verbose
// logging is on, to tune them physically without a new build. Stored on
// the host in whole milliseconds; a profile without the file uses
// gamecontrol.DefaultTargetTiming. Only the timing of the fixed sequence:
// no key, input, script or flight control can be added.
const targetTimingFile = "targeting-timings.json"

// targetTimingVersion is the stored schema (16 December: afterPaste, no
// Enter). A file without a version is the first schema and is migrated.
const targetTimingVersion = 2

type targetTimingRecord struct {
	Version int `json:"version"`
	gamecontrol.TimingMillis
}

// loadTargetTiming applies a stored configuration. A first-schema file is
// migrated (gamecontrol.MigrateTiming) and rewritten; an unreadable or
// invalid file is ignored (the defaults stay) and reported.
func (s *Server) loadTargetTiming(dir string) {
	raw, err := privatefs.Read(dir, targetTimingFile)
	if err != nil {
		return
	}
	var record targetTimingRecord
	if strictDecode(raw, &record) == nil && record.Version == targetTimingVersion {
		timing, verr := record.TimingMillis.Timing()
		if verr != nil {
			diaglog.Warn("game.control", "Stored targeting timings ignored; defaults used", "reason", verr.Error())
			return
		}
		s.gameControls.SetTargetTiming(timing)
		diaglog.Info("game.control", "Targeting timings loaded", "ms", record.TimingMillis.String())
		return
	}
	var legacy map[string]int
	if json.Unmarshal(raw, &legacy) != nil || legacy["version"] != 0 {
		diaglog.Warn("game.control", "Stored targeting timings ignored; defaults used", "reason", "unreadable file")
		return
	}
	migrated, kept := gamecontrol.MigrateTiming(legacy)
	timing, verr := migrated.Timing()
	if verr != nil {
		return
	}
	if err := writeTargetTiming(dir, migrated); err != nil {
		diaglog.Warn("game.control", "Migrated targeting timings not stored", "reason", err.Error())
	}
	s.gameControls.SetTargetTiming(timing)
	diaglog.Info("game.control", "Targeting timings migrated", "kept", strings.Join(kept, " "), "ms", migrated.String())
}

func writeTargetTiming(dir string, m gamecontrol.TimingMillis) error {
	encoded, _ := json.Marshal(targetTimingRecord{Version: targetTimingVersion, TimingMillis: m})
	return privatefs.Write(dir, targetTimingFile, encoded)
}

func targetTimingView(current gamecontrol.TargetTiming) map[string]any {
	return map[string]any{
		"verbose":  diaglog.Verbose(),
		"values":   current.Millis(),
		"defaults": gamecontrol.DefaultTargetTiming.Millis(),
		"limits":   gamecontrol.TimingLimits,
	}
}

// targetTimingRPC serves getG4FTargetTiming and setG4FTargetTiming. Both
// are launcher-owner-only (rpcAllowed, and checked again here) and refused
// unless the host's verbose logging is on.
func (s *Server) targetTimingRPC(name string, raw json.RawMessage, principal socketPrincipal) (any, error) {
	if principal.lan || principal.role != "owner" || principal.scope != scopeLauncher {
		return nil, errors.New(launcherOnlyError)
	}
	if !diaglog.Verbose() {
		return nil, errors.New("Spansh targeting timings are available while verbose logging is on")
	}
	if name == "getG4FTargetTiming" {
		return targetTimingView(s.gameControls.TargetTiming()), nil
	}
	var q struct {
		Values          *gamecontrol.TimingMillis `json:"values"`
		RestoreDefaults bool                      `json:"restoreDefaults"`
	}
	if strictDecode(raw, &q) != nil || (q.Values == nil) == !q.RestoreDefaults {
		return nil, errors.New("Enter every timing as a whole number of milliseconds")
	}
	m := gamecontrol.DefaultTargetTiming.Millis()
	if q.Values != nil {
		m = *q.Values
	}
	timing, err := m.Timing()
	if err != nil {
		return nil, err // the previous configuration stays in effect
	}
	if q.RestoreDefaults {
		if err := privatefs.Remove(s.profile, targetTimingFile); err != nil {
			return nil, err
		}
	} else {
		if err := writeTargetTiming(s.profile, m); err != nil {
			return nil, err
		}
	}
	s.gameControls.SetTargetTiming(timing)
	diaglog.Info("game.control", "Targeting timings changed", "restoreDefaults", q.RestoreDefaults, "ms", m.String())
	return targetTimingView(timing), nil
}
