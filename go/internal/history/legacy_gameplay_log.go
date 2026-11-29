package history

import (
	"context"
	"strconv"
	"time"
)

// LegacyGameplayLog contains only names and times of gameplay events that the
// original dashboard already receives as live transition notifications.
type LegacyGameplayLog struct {
	Event     string `json:"event"`
	Timestamp string `json:"timestamp"`
	Key       string `json:"_checksum"`
}

func (s *Store) RecentLegacyGameplayLog(ctx context.Context, fid string) ([]LegacyGameplayLog, error) {
	out := []LegacyGameplayLog{}
	if fid == "" {
		return out, nil
	}
	rows, err := s.reader.QueryContext(ctx, `
SELECT event_id,type,event_utc FROM journal_events
WHERE commander_fid=? AND event_utc != '' AND type IN
 ('FSDJump','Location','ApproachBody','LeaveBody','SupercruiseEntry','SupercruiseExit',
 'Loadout','Scan','SAASignalsFound','SAAScanComplete','ScanOrganic','SellExplorationData',
 'MultiSellExplorationData','SellOrganicData','Powerplay','PowerplayMerits','PowerplayRank',
 'PowerplayJoin','PowerplayLeave','PowerplayDefect')
ORDER BY event_id DESC LIMIT 100`, fid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r LegacyGameplayLog
		var id int64
		if err := rows.Scan(&id, &r.Event, &r.Timestamp); err != nil {
			return nil, err
		}
		if _, err := time.Parse(time.RFC3339Nano, r.Timestamp); err != nil {
			continue
		}
		r.Key = "history-" + strconv.FormatInt(id, 10)
		out = append(out, r)
	}
	return out, rows.Err()
}
