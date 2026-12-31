package webapp

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/Jakoczig/eridion/go/internal/providers"
)

// publicationSessionRPC: the launcher's Share this game session and Stop
// sharing. Sharing is the owner's attestation of the current game session;
// it is never recorded automatically.
func (s *Server) publicationSessionRPC(ctx context.Context, name string, raw json.RawMessage) (providers.PublicationSession, error) {
	return s.publicationSession(ctx, name, raw)
}

func (s *Server) publicationSession(ctx context.Context, name string, raw json.RawMessage) (providers.PublicationSession, error) {
	if s.game != nil {
		if fid := s.game.FieldCommander(); fid != "" {
			if err := s.providers.ActivateAccount(fid, false); err != nil {
				return s.providers.PublicationSessionView(), err
			}
		}
	}
	switch name {
	case "shareGoPublicationSession":
		var q struct {
			ID      string `json:"id"`
			Confirm bool   `json:"confirm"`
		}
		if len(raw) > 512 || strictDecode(raw, &q) != nil || !q.Confirm || q.ID == "" || len(q.ID) > 64 {
			return s.providers.PublicationSessionView(), errors.New("Confirm sharing this game session")
		}
		s.providers.CheckPublicationClock(ctx)
		s.providers.RefreshEDSMDiscard(ctx)
		return s.providers.AttestPublicationSession(q.ID)
	case "stopGoPublicationSession":
		return s.providers.EndPublicationSession(), nil
	}
	return s.providers.PublicationSessionView(), nil
}
