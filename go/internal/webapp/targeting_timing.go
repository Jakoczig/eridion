package webapp

import (
	"encoding/json"
	"errors"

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

// loadTargetTiming applies a stored, valid configuration; an invalid file
// is ignored (the defaults stay) and reported.
func (s *Server) loadTargetTiming(dir string) {
	raw, err := privatefs.Read(dir, targetTimingFile)
	if err != nil {
		return
	}
	var m gamecontrol.TimingMillis
	timing, verr := gamecontrol.TargetTiming{}, errors.New("unreadable file")
	if strictDecode(raw, &m) == nil {
		timing, verr = m.Timing()
	}
	if verr != nil {
		diaglog.Warn("game.control", "Stored targeting timings ignored; defaults used", "reason", verr.Error())
		return
	}
	s.gameControls.SetTargetTiming(timing)
	diaglog.Info("game.control", "Targeting timings loaded", "ms", m.String())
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
		encoded, _ := json.Marshal(m)
		if err := privatefs.Write(s.profile, targetTimingFile, encoded); err != nil {
			return nil, err
		}
	}
	s.gameControls.SetTargetTiming(timing)
	diaglog.Info("game.control", "Targeting timings changed", "restoreDefaults", q.RestoreDefaults, "ms", m.String())
	return targetTimingView(timing), nil
}
