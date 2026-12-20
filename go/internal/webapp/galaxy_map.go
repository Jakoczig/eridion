package webapp

import (
	"context"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
)

// Galaxy Map settings (19 December, maintainer request and approved
// prototype). The launcher's two switches decide the map data:
//
//   - Enable Galaxy Map: the Galaxy Atlas (density maps) is installed and
//     kept while the map is on; off stops every map download and check.
//   - Enable detailed local atlas: the Spatial Atlas (index, metadata and the
//     350 LY Bubble, regional data on demand) and the high-resolution density
//     tiles of the visible area (bounded by the atlas working-set budget).
//     Off keeps the density overview.
//
// The owner's own update settings (check at startup, metered pause, cache
// limit, offline mode) stay in each atlas. The initial install runs without
// a separate step, in the background, unless the metered pause is on; the
// desktop build enables it (Options.AutoInstallMaps), tests and fixtures do
// not, so they never contact the map server.

const galaxyInstallRetry = 15 * time.Minute

// galaxySwitches: the effective switches (both default on).
func (s *Server) galaxySwitches() (galaxy, detailed bool) {
	if s.companion == nil {
		return true, true
	}
	s.companion.mu.Lock()
	c := s.companion.config
	s.companion.mu.Unlock()
	galaxy = c.GalaxyMap == nil || *c.GalaxyMap
	return galaxy, galaxy && (c.LocalAtlas == nil || *c.LocalAtlas)
}

// applyGalaxyMap brings both atlases in line with the switches and starts a
// missing initial install.
func (s *Server) applyGalaxyMap() {
	galaxy, detailed := s.galaxySwitches()
	if s.atlas != nil {
		st := s.atlas.Status()
		p := st.Preferences
		p.Disabled, p.Details = !galaxy, detailed
		if p != st.Preferences {
			if e := s.atlas.Configure(p); e != nil {
				diaglog.Warn("galaxy.atlas", "Galaxy atlas settings not applied", "reason", e.Error())
			}
		}
		if s.autoInstallMaps && galaxy && st.Installed == "" && !st.Busy && !p.Metered {
			if e := s.atlas.StartUpdateNow(); e == nil {
				diaglog.Info("galaxy.atlas", "Installing the Galaxy atlas")
			}
		}
	}
	if s.spatial != nil {
		st := s.spatial.Status()
		p := st.SpatialPreferences
		p.Downloads = detailed
		if p != st.SpatialPreferences {
			if e := s.spatial.Configure(p); e != nil {
				diaglog.Warn("galaxy.spatial", "Spatial atlas settings not applied", "reason", e.Error())
			}
		}
		if s.autoInstallMaps && detailed && st.Installed == "" && !st.Busy && !p.Metered {
			if e := s.spatial.StartUpdate(true, false); e == nil {
				diaglog.Info("galaxy.spatial", "Installing the Spatial atlas index and Bubble")
			}
		}
	}
}

// watchGalaxyMap applies the switches at startup, after every change, and
// retries a missing initial install now and then.
func (s *Server) watchGalaxyMap(ctx context.Context) {
	retry := time.NewTicker(galaxyInstallRetry)
	defer retry.Stop()
	for {
		// Subscribe before reading the switches, so a change saved while
		// they are applied is not missed.
		changed := s.policySignal()
		s.applyGalaxyMap()
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-retry.C:
		}
	}
}
