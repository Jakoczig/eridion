package history

import (
	"context"
	"encoding/json"
)

type LegacyPledge struct {
	Power       string `json:"power"`
	Pledged     bool   `json:"pledged"`
	Rank        *int64 `json:"rank"`
	Merits      *int64 `json:"merits"`
	TimePledged *int64 `json:"timePledged"`
}

// LegacyPledge scopes rank and balance to the most recent witnessed pledge.
// MeritsGained is a transaction delta and is never used as the balance.
func (s *Store) LegacyPledge(ctx context.Context, fid string) (LegacyPledge, error) {
	out := LegacyPledge{}
	if fid == "" {
		return out, nil
	}
	rows, err := s.reader.QueryContext(ctx, `
SELECT type,raw_relevant_json FROM journal_events WHERE commander_fid=?
AND type IN ('Powerplay','PowerplayJoin','PowerplayLeave','PowerplayDefect','PowerplayRank','PowerplayMerits')
ORDER BY event_utc DESC,event_id DESC LIMIT 256`, fid)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	type state struct {
		Power, ToPower                         string
		Rank, Merits, TotalMerits, TimePledged *int64
	}
	rank, merits := map[string]int64{}, map[string]int64{}
	for rows.Next() {
		var kind string
		var raw []byte
		if err := rows.Scan(&kind, &raw); err != nil {
			return out, err
		}
		var e state
		if json.Unmarshal(raw, &e) != nil {
			continue
		}
		switch kind {
		case "PowerplayLeave":
			return out, nil
		case "PowerplayRank":
			if _, exists := rank[e.Power]; !exists && e.Rank != nil && *e.Rank >= 1 {
				rank[e.Power] = *e.Rank
			}
		case "PowerplayMerits":
			if _, exists := merits[e.Power]; !exists && e.TotalMerits != nil && *e.TotalMerits >= 0 {
				merits[e.Power] = *e.TotalMerits
			}
		case "Powerplay", "PowerplayJoin", "PowerplayDefect":
			if kind == "PowerplayDefect" {
				e.Power = e.ToPower
			}
			if e.Power == "" || len(e.Power) > 128 {
				return out, nil
			}
			out = LegacyPledge{Power: e.Power, Pledged: true, Rank: e.Rank, Merits: e.Merits, TimePledged: e.TimePledged}
			if value, found := rank[e.Power]; found {
				out.Rank = &value
			}
			if value, found := merits[e.Power]; found {
				out.Merits = &value
			}
			return out, nil
		}
	}
	return out, rows.Err()
}
