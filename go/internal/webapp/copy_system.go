package webapp

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode"
)

// G4I consolidated item 7: copying a system or the next waypoint for use in
// Elite Dangerous puts it on the gaming PC's native clipboard, whichever
// terminal asked. The host resolves the next waypoint itself, validates any
// named system, uses its own native clipboard and reports success only when
// that clipboard accepted the text. Nothing is copied automatically.

const copyUnavailable = "The gaming PC clipboard is unavailable; select the name and copy it manually"

// validCopyName accepts one printable, trimmed system name.
func validCopyName(name string) bool {
	if !cleanSystemName(name) || strings.TrimSpace(name) != name {
		return false
	}
	for _, r := range name {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

func (s *Server) copySystemRPC(raw json.RawMessage) (any, error) {
	var r struct {
		Name string `json:"name"`
		Next bool   `json:"next"`
	}
	if strictDecode(raw, &r) != nil {
		return nil, errors.New("Invalid copy request")
	}
	name := r.Name
	if r.Next {
		// The page names the waypoint it shows; the host copies only its
		// own current next waypoint, and only when it is the same one.
		next, err := s.nextWaypoint()
		if err != nil {
			return nil, err
		}
		if r.Name != "" && r.Name != next {
			return nil, errors.New("The next waypoint changed; review it and copy again")
		}
		name = next
	}
	if !validCopyName(name) {
		return nil, errors.New("Invalid system name")
	}
	if s.copyWaypoint == nil {
		return nil, errors.New(copyUnavailable)
	}
	if err := s.copyWaypoint(name); err != nil {
		return nil, errors.New(copyUnavailable)
	}
	return map[string]string{"notice": "Copied to the gaming PC clipboard.", "copied": name}, nil
}

// nextWaypoint is the active itinerary's next stop as the pages show it.
func (s *Server) nextWaypoint() (string, error) {
	if s.game == nil {
		return "", errors.New("No active itinerary")
	}
	v, err := s.game.FieldProgress(false)
	if err != nil || !v.Enabled || v.Progress.Plan.ID == "" {
		return "", errors.New("No active itinerary")
	}
	if v.Progress.NextStop != nil && v.Progress.NextStop.System != "" {
		return v.Progress.NextStop.System, nil
	}
	if v.Progress.Next != nil && v.Progress.Next.Name != "" {
		return v.Progress.Next.Name, nil
	}
	return "", errors.New("The itinerary has no next waypoint")
}
