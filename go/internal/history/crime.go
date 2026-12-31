package history

import (
	"context"
	"encoding/json"
	"strings"
)

// Game update 4.5 crime records. The journal reports each crime per
// jurisdiction (a faction or a Power) and whether the bounty is confirmed;
// CrimeConfirm and CrimeBountyPayoff follow it. ERIDION lists exactly what
// was reported. It computes no outstanding balance: the journal gives no
// starting balance, and how a confirmation relates to earlier amounts has
// not been observed yet. These are the commander's liabilities; bounty
// vouchers (Bounty, RedeemVoucher) are income and stay elsewhere. Ship
// notoriety is not reported by any known journal field, so none is shown.
//
// Event and field names: docs/api-reference/journal (community schemas,
// revision of 10 December 2026). Records written before 4.5 have no
// jurisdictions and followed other rules: they stay in history unchanged
// and are never presented as current liabilities.
const (
	CrimeUnconfirmed = "unconfirmed"
	CrimeConfirmed   = "confirmed"
	CrimePaid        = "paid"
)

// CrimeRecord is one witnessed amount for one jurisdiction. Bounty and Fine
// are nil when the journal did not report them.
type CrimeRecord struct {
	At           string `json:"at"`
	Status       string `json:"status"`
	Jurisdiction string `json:"jurisdiction"` // "faction" or "power"
	Name         string `json:"name"`
	Bounty       *int64 `json:"bounty"`
	Fine         *int64 `json:"fine"`
	Tier         *int64 `json:"tier"`
}

// CrimeRecords returns the newest crime records of one commander, newest
// first. Records of a jurisdiction that was paid off later are settled and
// left out, and so is an unconfirmed record whose amounts a later
// confirmation of the same jurisdiction covers: one crime is listed once.
func (s *Store) CrimeRecords(ctx context.Context, fid string, limit int) ([]CrimeRecord, error) {
	out := []CrimeRecord{}
	if fid == "" || limit <= 0 {
		return out, nil
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT type,coalesce(event_utc,''),raw_relevant_json FROM journal_events
		WHERE commander_fid=? AND type IN ('CommitCrime','CrimeConfirm','CrimeBountyPayoff') AND event_utc>='2026-12-09'
		ORDER BY event_utc DESC,event_id DESC LIMIT 256`, fid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	settled := map[string]bool{}
	type amounts struct{ bounty, fine int64 }
	covered := map[string]amounts{}
	value := func(v *int64) int64 {
		if v == nil {
			return 0
		}
		return *v
	}
	for rows.Next() && len(out) < limit {
		var kind, at, raw string
		if err := rows.Scan(&kind, &at, &raw); err != nil {
			return nil, err
		}
		list, _ := object([]byte(raw))["Jurisdictions"].([]any)
		if len(list) > 32 {
			list = list[:32]
		}
		paid := []string{}
		for _, item := range list {
			j, _ := item.(map[string]any)
			r := CrimeRecord{At: at, Jurisdiction: strings.ToLower(text(j["Type"])), Name: text(j["Name_Localised"])}
			id := identifier(j["FactionID"])
			if r.Jurisdiction == "power" {
				id = identifier(j["PowerID"])
			}
			if r.Name == "" {
				r.Name = text(j["Name"])
			}
			if r.Name == "$faction_PilotsFederation;" {
				r.Name = "Pilots' Federation"
			}
			if id == "" {
				id = text(j["Name"])
			}
			if id == "" || r.Name == "" || (r.Jurisdiction != "faction" && r.Jurisdiction != "power") {
				continue
			}
			key := r.Jurisdiction + "/" + id
			switch kind {
			case "CommitCrime":
				confirmed, known := j["Confirmed"].(bool)
				if !known {
					continue // without it the record may not be called either
				}
				r.Status, r.Bounty, r.Fine = CrimeUnconfirmed, credits(j["Bounty"]), credits(j["Fine"])
				if confirmed {
					r.Status = CrimeConfirmed
				}
				if c := covered[key]; !confirmed && value(r.Bounty)+value(r.Fine) > 0 && value(r.Bounty) <= c.bounty && value(r.Fine) <= c.fine {
					covered[key] = amounts{c.bounty - value(r.Bounty), c.fine - value(r.Fine)}
					continue
				}
			case "CrimeConfirm":
				r.Status, r.Bounty, r.Fine = CrimeConfirmed, credits(j["ConfirmedBounty"]), credits(j["ConfirmedFine"])
				c := covered[key]
				covered[key] = amounts{c.bounty + value(r.Bounty), c.fine + value(r.Fine)}
			case "CrimeBountyPayoff":
				r.Status, r.Bounty, r.Fine, r.Tier = CrimePaid, credits(j["Bounty"]), credits(j["Fine"]), credits(j["CrimeTier"])
				paid = append(paid, key)
			}
			if !settled[key] && len(out) < limit {
				out = append(out, r)
			}
		}
		for _, key := range paid {
			settled[key] = true
		}
	}
	return out, rows.Err()
}

// credits reads a non-negative whole amount; anything else is unknown.
func credits(v any) *int64 {
	n, ok := v.(json.Number)
	if !ok {
		return nil
	}
	i, err := n.Int64()
	if err != nil || i < 0 {
		return nil
	}
	return &i
}
