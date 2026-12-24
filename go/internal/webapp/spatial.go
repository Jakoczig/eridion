package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Jakoczig/eridion/go/internal/atlas"
)

func (s *Server) spatialRPC(ctx context.Context, name string, raw json.RawMessage, owner bool) (any, error) {
	if name != "getGoSpatialView" && !owner {
		return nil, errors.New("Local owner required")
	}
	if s.spatial == nil {
		if name == "getGoSpatialView" {
			return atlas.SpatialView{Points: [][3]float64{}, Notice: "Spatial cache unavailable; use density overview"}, nil
		}
		return nil, errors.New("Spatial cache unavailable")
	}
	switch name {
	case "getGoSpatialView":
		var q atlas.SpatialQuery
		if strictDecode(raw, &q) != nil {
			return nil, errors.New("Invalid spatial query")
		}
		return s.spatial.View(q, owner)
	case "getGoSpatialStatus":
	case "configureGoSpatial":
		var q atlas.SpatialPreferences
		if strictDecode(raw, &q) != nil {
			return nil, errors.New("Invalid spatial settings")
		}
		if e := s.spatial.Configure(q); e != nil {
			return nil, e
		}
	case "installGoBubble":
		var q struct {
			SHA256 string `json:"sha256"`
			Bytes  int64  `json:"bytes"`
		}
		if strictDecode(raw, &q) != nil {
			return nil, errors.New("Confirm Bubble size")
		}
		if e := s.spatial.StartBubble(q.SHA256, q.Bytes); e != nil {
			return nil, e
		}
	case "installGoSpatial":
		if e := s.spatial.StartUpdate(name == "installGoBubble", false); e != nil {
			return nil, e
		}
	// 19 December: Check only checks; Update now installs the index,
	// metadata and Bubble of the newest release; the full offline atlas
	// starts with the confirmed signed size; Clear deletes every downloaded
	// spatial file after the owner confirmed it.
	case "checkGoSpatial":
		if e := s.spatial.StartCheck(false); e != nil {
			return nil, e
		}
	case "updateGoSpatial":
		if e := s.spatial.StartUpdate(true, false); e != nil {
			return nil, e
		}
	case "startGoSpatialOffline":
		// 22 December: the confirmation names its release, that release's
		// signed total and the download size the owner saw.
		var q struct {
			Release string `json:"release"`
			Bytes   int64  `json:"bytes"`
			Needed  int64  `json:"needed"`
		}
		if strictDecode(raw, &q) != nil || q.Release == "" {
			return nil, errors.New("Confirm the full download size")
		}
		if e := s.spatial.StartOffline(q.Release, q.Bytes, q.Needed); e != nil {
			return nil, e
		}
	case "pauseGoSpatialOffline":
		// 22 December: pauses a pending update; the installed offline atlas
		// stays complete and in use.
		if e := s.spatial.PauseOfflineUpdate(); e != nil {
			return nil, e
		}
	case "stopGoSpatialOffline":
		var q struct {
			Remove bool `json:"remove"`
		}
		if strictDecode(raw, &q) != nil {
			return nil, errors.New("Invalid offline mode change")
		}
		if e := s.spatial.StopOffline(q.Remove); e != nil {
			return nil, e
		}
	case "clearGoSpatial":
		var q struct {
			Confirm bool `json:"confirm"`
		}
		if strictDecode(raw, &q) != nil || !q.Confirm {
			return nil, errors.New("Confirm deletion of downloaded spatial data")
		}
		if e := s.spatial.Clear(); e != nil {
			return nil, e
		}
	case "rollbackGoSpatial":
		if e := s.spatial.Rollback(); e != nil {
			return nil, e
		}
	case "retryGoSpatial":
		s.spatial.Retry()
	case "removeGoBubble":
		var q struct {
			Confirm bool `json:"confirm"`
		}
		if strictDecode(raw, &q) != nil {
			return nil, errors.New("Confirm Bubble removal")
		}
		if e := s.spatial.RemoveBubble(q.Confirm); e != nil {
			return nil, e
		}
	default:
		return nil, errors.New("Unknown spatial operation")
	}
	return s.spatial.Status(), nil
}
