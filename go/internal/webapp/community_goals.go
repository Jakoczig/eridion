package webapp

import (
	"context"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

// readCommunityGoals is the Refresh of a Community Goals page: a refusal
// only because another Frontier read used the shared budget a moment ago
// waits its turn (bounded) and tries once more (19 December).
func (s *Server) readCommunityGoals(ctx context.Context, display string) (*providers.Snapshot, error) {
	fid := s.game.FieldCommander()
	snapshot, err := s.providers.ReadGameplay(ctx, display, fid, "frontier", "communitygoals", "")
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "cooldown") {
		return snapshot, err
	}
	if err = s.providers.WaitFrontierRead(ctx, fid); err != nil {
		return nil, err
	}
	return s.providers.ReadGameplay(ctx, display, fid, "frontier", "communitygoals", "")
}

// watchCommunityGoals keeps the global Community Goals current without a
// display: once a minute it asks whether a read is due (Frontier consent and
// authorization, older than 30 minutes, the shared budget free) and reads
// them. Journal participation is separate and unaffected.
func (s *Server) watchCommunityGoals(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		fid := s.game.FieldCommander()
		if fid == "" || !s.providers.CommunityGoalsDue(fid) {
			continue
		}
		read, cancel := context.WithTimeout(ctx, time.Minute)
		_, err := s.providers.ReadGameplay(read, "host-community-goals", fid, "frontier", "communitygoals", "")
		cancel()
		if err != nil {
			diaglog.Info("community.goals", "Global Community Goals not read", "reason", err.Error())
		} else {
			diaglog.Info("community.goals", "Global Community Goals read")
		}
	}
}
