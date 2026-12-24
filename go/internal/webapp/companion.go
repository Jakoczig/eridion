package webapp

import (
	"encoding/json"
	"errors"
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"os"
	"slices"
	"sync"
)

type displayConfig struct {
	GalaxyMap    *bool    `json:"galaxyMap,omitempty"`
	LocalAtlas   *bool    `json:"localAtlas,omitempty"`
	MapDuringFSD bool     `json:"mapDuringFSD"`
	Charge       bool     `json:"charge"`
	Jump         bool     `json:"jump"`
	Restore      bool     `json:"restore"`
	Owner        bool     `json:"owner"`
	AllViewers   bool     `json:"allViewers"`
	Devices      []string `json:"devices"`
	CloseMode    string   `json:"closeMode"`
	// LowLatency ("Low latency: keep views ready", default off) keeps a
	// bounded set of gameplay views prepared while no display shows them.
	LowLatency bool `json:"lowLatency"`
	// VerboseLogging (G4H, default off) keeps debug records in the local
	// diagnostic log.
	VerboseLogging bool `json:"verboseLogging"`
	// MapsUnknownCost (22 December): the owner lets map downloads run while
	// the system does not say whether the connection is metered.
	MapsUnknownCost bool `json:"mapsUnknownCost,omitempty"`
}
type companionState struct {
	mu       sync.Mutex
	config   displayConfig
	notice   string
	action   func(string) error
	windows  func() map[string]bool
	setClose func(string)
	// policyChanged is closed (and replaced) when the display policy changes,
	// so navigation-context delivery reacts without sampling (G3L).
	policyChanged chan struct{}
}

// policySignal returns a channel closed at the next display-policy change.
func (s *Server) policySignal() <-chan struct{} {
	if s.companion == nil {
		return nil
	}
	s.companion.mu.Lock()
	defer s.companion.mu.Unlock()
	if s.companion.policyChanged == nil {
		s.companion.policyChanged = make(chan struct{})
	}
	return s.companion.policyChanged
}

func (s *Server) initCompanion(opts Options) {
	s.copyWaypoint = opts.CopyWaypoint
	s.saveFieldCSV = opts.SaveFieldCSV
	s.chooseAvatar = opts.ChooseAvatar
	s.diagnostics = diagnosticsHooks{save: opts.SaveDiagnostics, copy: opts.CopyDiagnostics, openFolder: opts.OpenLogFolder}
	s.companion = &companionState{config: displayConfig{Restore: true, CloseMode: "tray"}, action: opts.DesktopAction, windows: opts.DesktopWindows, setClose: opts.DesktopCloseMode}
	if raw, err := privatefs.Read(opts.StorageDir, "companion.json"); err == nil {
		var c displayConfig
		if json.Unmarshal(raw, &c) == nil && validDisplayConfig(c) {
			s.companion.config = c
		} else {
			s.companion.notice = "Invalid companion settings; automatic transitions disabled. Save settings to recover."
		}
	} else if !os.IsNotExist(err) {
		s.companion.notice = "Companion settings unavailable; automatic transitions disabled."
	}
	if opts.DesktopCloseMode != nil {
		opts.DesktopCloseMode(s.companion.config.CloseMode)
	}
	diaglog.SetVerbose(s.companion.config.VerboseLogging)
}
func validDisplayConfig(c displayConfig) bool {
	if c.CloseMode != "tray" && c.CloseMode != "quit" || len(c.Devices) > 64 {
		return false
	}
	for _, id := range c.Devices {
		if len(id) > 128 || id == "" {
			return false
		}
	}
	return true
}
func (s *Server) displayPolicy(p socketPrincipal) map[string]any {
	if s.companion == nil {
		return map[string]any{"selected": false}
	}
	s.companion.mu.Lock()
	c := s.companion.config
	s.companion.mu.Unlock()
	// 19 December: Enable Galaxy Map is the master switch; the detailed
	// local atlas is available only with the map.
	galaxyMap := c.GalaxyMap == nil || *c.GalaxyMap
	localAtlas := galaxyMap && (c.LocalAtlas == nil || *c.LocalAtlas)
	if p.canonical || s.legacyTrial {
		// G4I item 1: the ERIDION terminal's own preferences (header Auto
		// Switch, Galaxy Map › Show map during FSD) decide navigation. The
		// host publishes which renderers are available, never a decision,
		// so stored launcher rules (display selection, charge, jump, map
		// during FSD, restore) cannot switch its screens. 19 December: the
		// launcher no longer shows those rules, so in the desktop build they
		// reach no display at all (also not the experimental terminal); the
		// stored values stay in the profile unchanged.
		return map[string]any{"galaxyMap": galaxyMap, "localAtlas": localAtlas}
	}
	selected := c.Owner
	if p.role != "owner" {
		selected = c.AllViewers || slices.Contains(c.Devices, p.deviceID)
	}
	return map[string]any{"selected": selected, "charge": c.Charge, "jump": c.Jump, "restore": c.Restore, "galaxyMap": galaxyMap, "localAtlas": localAtlas, "mapDuringFSD": c.MapDuringFSD}
}
func (s *Server) saveDisplayConfig(raw []byte) error {
	var c displayConfig
	if strictDecode(raw, &c) != nil || !validDisplayConfig(c) {
		return errors.New("invalid companion settings")
	}
	s.companion.mu.Lock()
	defer s.companion.mu.Unlock()
	b, _ := json.Marshal(c)
	if privatefs.Write(s.profile, "companion.json", b) != nil {
		return errors.New("companion settings could not be saved")
	}
	s.companion.config = c
	s.companion.notice = ""
	diaglog.SetVerbose(c.VerboseLogging)
	if s.companion.policyChanged != nil {
		close(s.companion.policyChanged)
		s.companion.policyChanged = nil
	}
	if s.companion.setClose != nil {
		s.companion.setClose(c.CloseMode)
	}
	// The effective mode changes only after the configuration was saved.
	go s.recomputeDemand()
	return nil
}
func (s *Server) launcherView() any {
	s.companion.mu.Lock()
	c, native, notice, windowState := s.companion.config, s.companion.action != nil, s.companion.notice, s.companion.windows
	s.companion.mu.Unlock()
	windows := map[string]bool{}
	if windowState != nil {
		if w := windowState(); w != nil {
			windows = w
		}
	}
	devices := []map[string]string{}
	connected := 0
	lan := false
	if s.remote != nil {
		s.remote.mu.Lock()
		lan = s.remote.lan
		for _, d := range s.remote.state.Devices {
			devices = append(devices, map[string]string{"id": d.ID, "name": d.Name})
		}
		seen := map[string]bool{}
		for _, id := range s.remote.connections {
			seen[id] = true
		}
		connected = len(seen)
		s.remote.mu.Unlock()
	}
	provider := any(nil)
	if s.community != nil {
		a, b := s.game.SystemIdentity()
		v := s.community.View(a, b)
		provider = map[string]any{"enabled": v.Enabled, "status": v.Status, "fetchedAt": v.FetchedAt, "expiresAt": v.ExpiresAt, "notice": v.Notice}
	}
	return map[string]any{"config": c, "notice": notice, "native": native, "lan": lan, "devices": devices, "connectedDevices": connected, "journal": s.game.Snapshot(), "provider": provider, "windows": windows}
}
