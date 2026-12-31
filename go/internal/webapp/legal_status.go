package webapp

import (
	"context"
	"errors"

	"github.com/Jakoczig/eridion/go/internal/history"
)

// legalStatus is the Commander page's legal evidence (update 4.5): the
// game's current legal status word, and the newest crime records the journal
// reported for the active commander. An unreported status stays "", which
// the page leaves out; it is never replaced by "Clean" or a zero amount.
func (s *Server) legalStatus(ctx context.Context) (any, error) {
	if s.game == nil {
		return nil, errors.New("Gameplay data unavailable")
	}
	out := map[string]any{"status": s.game.Workspace().Parity.Status.LegalState, "records": []history.CrimeRecord{}}
	if db, _ := s.game.History(); db != nil {
		records, err := db.CrimeRecords(ctx, s.game.FieldCommander(), 6)
		if err != nil {
			return nil, errors.New("Crime records unavailable")
		}
		out["records"] = records
	}
	return out, nil
}
