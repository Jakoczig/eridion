package webapp

import (
	"context"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/netcost"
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

// mapsAwaitChoice: until the first launch asked about the Galaxy Map, no map
// data is downloaded or configured (22 December; before, a new profile
// started its downloads while the player had not been asked).
func (s *Server) mapsAwaitChoice() bool {
	if s.companion == nil || s.profile == "" {
		return false
	}
	s.companion.mu.Lock()
	chosen := s.companion.config.GalaxyMap != nil
	s.companion.mu.Unlock()
	return !chosen && !s.setupCompleted()
}

// connectionCost is the latest reading of the connection's cost.
func (s *Server) connectionCost() netcost.State {
	if v, ok := s.netCost.Load().(netcost.State); ok {
		return v
	}
	return netcost.Unknown
}

// applyConnection passes the connection's cost and the owner's choice for an
// unknown cost to both atlases, which pause or resume their downloads.
func (s *Server) applyConnection() {
	allowUnknown := false
	if s.companion != nil {
		s.companion.mu.Lock()
		allowUnknown = s.companion.config.MapsUnknownCost
		s.companion.mu.Unlock()
	}
	cost := s.connectionCost()
	if s.atlas != nil {
		s.atlas.SetConnection(cost, allowUnknown)
	}
	if s.spatial != nil {
		s.spatial.SetConnection(cost, allowUnknown)
	}
}

// applyGalaxyMap brings both atlases in line with the switches and starts a
// missing initial install.
func (s *Server) applyGalaxyMap() {
	s.applyConnection()
	if s.mapsAwaitChoice() {
		return
	}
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
		if s.autoInstallMaps && galaxy && st.Installed == "" && !st.Busy && !st.Paused {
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
		if s.autoInstallMaps && detailed && st.Installed == "" && !st.Busy && !st.Paused {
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
	connection := make(chan struct{}, 1)
	if s.readNetCost != nil {
		// The first reading comes before anything may download.
		s.netCost.Store(s.readNetCost())
		interval := s.netCostInterval
		if interval <= 0 {
			interval = netcost.Interval
		}
		go netcost.Watch(ctx, interval, s.readNetCost, func(cost netcost.State) {
			s.netCost.Store(cost)
			diaglog.Info("galaxy.connection", "Connection cost", "cost", string(cost))
			select {
			case connection <- struct{}{}:
			default:
			}
		})
	}
	for {
		// Subscribe before reading the switches, so a change saved while
		// they are applied is not missed.
		changed := s.policySignal()
		s.applyGalaxyMap()
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-connection:
		case <-retry.C:
		}
	}
}
