package webapp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

// These queries are scoped to the selected commander by the host. The
// canonical private history and BGS views retain a local-owner gate.
func (s *Server) g4dRPC(ctx context.Context, name string, raw json.RawMessage, owner bool) (any, error) {
	if name == "getG4DBindingGuide" {
		var q struct{ Base64 string }
		if strictDecode(raw, &q) != nil || q.Base64 == "" || len(q.Base64) > base64.StdEncoding.EncodedLen(512<<10) {
			return nil, errors.New("Choose a binding preset up to 512 KiB")
		}
		decoded, err := base64.StdEncoding.Strict().DecodeString(q.Base64)
		if err != nil || len(decoded) > 512<<10 {
			return nil, errors.New("Invalid binding preset bytes")
		}
		return parseLegacyBindings(decoded)
	}
	if s.game == nil {
		return nil, errors.New("Gameplay data unavailable")
	}
	db, _ := s.game.History()
	if db == nil {
		return nil, errors.New("Gameplay history is starting")
	}
	fid := s.game.FieldCommander()
	switch name {
	case "getG4DExplorationLog":
		if !owner {
			return nil, errors.New("Private exploration history is available on the main display")
		}
		var q struct{ View, Before string }
		if strictDecode(raw, &q) != nil {
			return nil, errors.New("Invalid exploration log request")
		}
		return db.GameplayExplorationLog(ctx, fid, q.View, q.Before)
	case "getG4DLocalActivity", "exportG4FLocalActivity":
		if !owner {
			return nil, errors.New("Private BGS activity is available on the main display")
		}
		if name == "exportG4FLocalActivity" {
			return s.fieldRPC(ctx, "exportGoBGSTally", raw)
		}
		return s.fieldRPC(ctx, "getGoBGSTally", raw)
	case "getG4DMarketQuotes":
		var q struct{ Commodity string }
		if strictDecode(raw, &q) != nil {
			return nil, errors.New("Invalid commodity request")
		}
		readEnabled := func(id string) bool { return s.providers != nil && s.providers.ReadEnabled(id) }
		edsm, spansh := readEnabled("edsm-reference"), readEnabled("spansh")
		rows, err := db.GameplayMarketQuotes(ctx, fid, q.Commodity, time.Now(), edsm, spansh)
		if err == nil && (edsm && !readEnabled("edsm-reference") || spansh && !readEnabled("spansh")) {
			return nil, errors.New("Market reference consent changed. Refresh quotes.")
		}
		return rows, err
	case "getG4DSessionEvidence":
		return db.GameplaySessionEvidence(ctx, fid, s.game.Workspace().Activity.Commander.Session.StartedAt)
	default:
		return nil, errors.New("Unknown gameplay query")
	}
}
