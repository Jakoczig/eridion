package history

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

//go:embed fieldops.sql
var fieldSchema string

type TallyRow struct {
	Ordinal   int    `json:"ordinal"`
	Event     string `json:"event"`
	System    string `json:"system"`
	Faction   string `json:"faction"`
	Category  string `json:"category"`
	At        string `json:"at"`
	Amount    string `json:"amount"`
	Unit      string `json:"unit"`
	Qualifier string `json:"qualifier"`
	Mission   string `json:"mission"`
	Period    string `json:"period"`
}

func (s *Store) FieldTally(ctx context.Context, fid, system, faction string, before int64, limit int, ticks bool) ([]TallyRow, error) {
	return s.fieldTallyPage(ctx, fid, system, faction, before, -1, limit, ticks)
}
func (s *Store) FieldTallyCursor(ctx context.Context, fid, system, faction, cursor string, limit int, ticks bool, contexts ...string) ([]TallyRow, error) {
	before := int64(0)
	ordinal := -1
	if cursor != "" {
		a := strings.Split(cursor, ":")
		if len(a) != 2 {
			return nil, fmt.Errorf("Invalid tally cursor")
		}
		var e error
		before, e = strconv.ParseInt(a[0], 10, 64)
		if e != nil || before < 1 {
			return nil, fmt.Errorf("Invalid tally cursor")
		}
		ordinal, e = strconv.Atoi(a[1])
		if e != nil || ordinal < 0 {
			return nil, fmt.Errorf("Invalid tally cursor")
		}
	}
	return s.fieldTallyPage(ctx, fid, system, faction, before, ordinal, limit, ticks, contexts...)
}
func (s *Store) fieldTallyPage(ctx context.Context, fid, system, faction string, before int64, ordinal, limit int, ticks bool, contexts ...string) ([]TallyRow, error) {
	// Only fixed category predicates enter SQL. Filtering precedes LIMIT/cursors.
	scope := ""
	if len(contexts) > 1 {
		return nil, errors.New("Invalid activity context")
	}
	if len(contexts) == 1 {
		scope = contexts[0]
	}
	predicate := ""
	switch scope {
	case "", "commander":
	case "missions":
		predicate = " AND (category IN ('mission_completed','mission_influence','mission_reputation','MissionFailed','MissionAbandoned','bounty_awarded','voucher_redeemed','combat_bond_awarded'))"
	case "powerplay":
		predicate = " AND category LIKE 'Powerplay%'"
	case "trade":
		predicate = " AND category IN ('MarketBuy','MarketSell')"
	case "colonisation":
		predicate = " AND category IN ('colonisation_contribution','colonisation_commodity')"
	default:
		return nil, errors.New("Invalid activity context")
	}
	if limit < 1 || limit > 200 {
		return nil, errors.New("Choose 1–200 rows")
	}
	if before == 0 {
		before = 1<<63 - 1
	}
	rows, e := s.reader.QueryContext(ctx, "SELECT cast(source_event AS TEXT),ordinal,system_address,faction,category,observed_at,amount,unit,qualifier,mission_id,CASE WHEN category LIKE 'Powerplay%' THEN coalesce((SELECT raw_relevant_json FROM journal_events j WHERE j.event_id=field_tally.source_event AND j.commander_fid=field_tally.commander_fid),'{}') ELSE '{}' END FROM field_tally WHERE commander_fid=? AND (?='' OR system_address=?) AND (?='' OR faction=?) AND (source_event<? OR (source_event=? AND ordinal>?))"+predicate+" ORDER BY source_event DESC,ordinal LIMIT ?", fid, system, system, faction, faction, before, before, ordinal, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []TallyRow{}
	for rows.Next() {
		var r TallyRow
		var powerRaw string
		if e = rows.Scan(&r.Event, &r.Ordinal, &r.System, &r.Faction, &r.Category, &r.At, &r.Amount, &r.Unit, &r.Qualifier, &r.Mission, &powerRaw); e != nil {
			return nil, e
		}
		// Retained source repair is read-only and bounded by this indexed page.
		// Powerplay is a balance snapshot; only PowerplayMerits reports earned delta.
		if strings.HasPrefix(r.Category, "Powerplay") {
			v := object([]byte(powerRaw))
			r.Qualifier = text(v["Power"]) + "; no inferred influence"
			if r.Category == "PowerplayMerits" {
				r.Amount = ""
				r.Unit = "earned merits"
				if n, ok := v["MeritsGained"].(json.Number); ok {
					r.Amount = identifier(n)
				}
			} else if r.Category == "Powerplay" {
				r.Unit = "reported merit balance"
			}
		}
		at, e := time.Parse(time.RFC3339Nano, r.At)
		r.Period = "unknown date"
		if e == nil {
			r.Period = at.UTC().Format("2006-01-02") + " UTC day (not BGS tick)"
		}
		out = append(out, r)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	rows.Close()
	if ticks {
		bounds, e := s.reader.QueryContext(ctx, "SELECT at FROM field_ticks ORDER BY at DESC LIMIT 128")
		if e != nil {
			return nil, e
		}
		defer bounds.Close()
		var b []time.Time
		for bounds.Next() {
			var v string
			if e = bounds.Scan(&v); e != nil {
				return nil, e
			}
			if at, e := time.Parse(time.RFC3339Nano, v); e == nil {
				b = append(b, at)
			}
		}
		for i := range out {
			at, e := time.Parse(time.RFC3339Nano, out[i].At)
			if e != nil {
				continue
			}
			for j := 1; j < len(b); j++ {
				if !at.Before(b[j]) && at.Before(b[j-1]) {
					out[i].Period = b[j].UTC().Format(time.RFC3339) + " verified BGS tick"
					break
				}
			}
		}
	}
	return out, nil
}
func fieldTally(tx *sql.Tx, id int64, fid, system, kind, stamp string, v map[string]any) error {
	switch kind {
	case "MissionCompleted", "MissionFailed", "MissionAbandoned", "MarketBuy", "MarketSell", "Bounty", "RedeemVoucher", "FactionKillBond", "ColonisationContribution":
	default:
		if !strings.HasPrefix(kind, "Powerplay") {
			return nil
		}
	}
	if !moduleEnabled(tx, "bgs") {
		return nil
	}
	ordinal := 0
	add := func(sys, faction, category string, amount any, unit, qualifier string) error {
		if sys == "" {
			sys = "unattributed"
		}
		if faction == "" {
			faction = "unattributed"
		}
		n := ""
		if x, ok := amount.(json.Number); ok {
			n = string(x)
		}
		_, e := tx.Exec("INSERT OR IGNORE INTO field_tally VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", id, ordinal, fid, sys, faction, category, stamp, n, unit, qualifier, identifier(v["MissionID"]), "journal-effects-v1")
		ordinal++
		return e
	}
	faction := text(v["Faction"])
	switch kind {
	case "MissionCompleted":
		if e := add(system, faction, "mission_completed", v["Reward"], "CR", "Observed reward; no inferred influence"); e != nil {
			return e
		}
		effects, _ := v["FactionEffects"].([]any)
		for _, raw := range effects {
			x, _ := raw.(map[string]any)
			f := text(x["Faction"])
			inf, _ := x["Influence"].([]any)
			for _, raw := range inf {
				n, _ := raw.(map[string]any)
				if e := add(identifier(n["SystemAddress"]), f, "mission_influence", nil, "ordinal label (not percent)", text(n["Influence"])); e != nil {
					return e
				}
			}
			if rep := text(x["Reputation"]); rep != "" {
				if e := add("", f, "mission_reputation", nil, "ordinal label", rep); e != nil {
					return e
				}
			}
		}
	case "MissionFailed", "MissionAbandoned":
		return add(system, faction, kind, nil, "event", "Outcome only; impact unknown")
	case "MarketBuy", "MarketSell":
		return add(system, "", kind, v["Count"], "units", "Trade volume; faction impact unknown")
	case "Bounty":
		rewards, _ := v["Rewards"].([]any)
		for _, raw := range rewards {
			x, _ := raw.(map[string]any)
			if e := add(system, text(x["Faction"]), "bounty_awarded", x["Reward"], "CR", "Awarded, not redeemed; no percent change"); e != nil {
				return e
			}
		}
		if len(rewards) == 0 {
			return add(system, "", "bounty_awarded", v["TotalReward"], "CR", "Faction unattributed")
		}
	case "RedeemVoucher":
		if factions, ok := v["Factions"].([]any); ok && len(factions) > 0 {
			for _, raw := range factions {
				x, _ := raw.(map[string]any)
				if e := add(system, text(x["Faction"]), "voucher_redeemed", x["Amount"], "CR", text(v["Type"])+"; impact unknown"); e != nil {
					return e
				}
			}
			return nil
		}
		return add(system, faction, "voucher_redeemed", v["Amount"], "CR", text(v["Type"])+"; impact unknown")
	case "PowerplayMerits":
		return add(system, "", kind, v["MeritsGained"], "earned merits", text(v["Power"])+"; no inferred influence")
	case "FactionKillBond":
		return add(system, text(v["AwardingFaction"]), "combat_bond_awarded", v["Reward"], "CR", "Awarded, not redeemed")
	case "ColonisationContribution":
		if a, ok := v["Contributions"].([]any); ok {
			for _, raw := range a {
				x, _ := raw.(map[string]any)
				if e := add(system, "", "colonisation_commodity", x["Amount"], "units", text(x["Name"])+"; observed contribution, influence unknown"); e != nil {
					return e
				}
			}
			return nil
		}
		return add(system, "", "colonisation_contribution", v["Contribution"], "reported contribution", "No inferred BGS influence")
	default:
		if len(kind) >= 9 && kind[:9] == "Powerplay" {
			return add(system, "", kind, v["Merits"], "merits if reported", "No inferred influence")
		}
	}
	return nil
}
func backfillFieldTally(tx *sql.Tx) error {
	var cursor int64
	for {
		rows, e := tx.Query("SELECT event_id,commander_fid,coalesce(system_address,''),type,coalesce(event_utc,''),raw_relevant_json FROM journal_events WHERE event_id>? AND commander_fid IS NOT NULL AND (type IN ('MissionCompleted','MissionFailed','MissionAbandoned','MarketBuy','MarketSell','Bounty','RedeemVoucher','FactionKillBond','ColonisationContribution','ScanOrganic') OR type LIKE 'Powerplay%') ORDER BY event_id LIMIT 256", cursor)
		if e != nil {
			return e
		}
		type item struct {
			id                      int64
			fid, sys, kind, at, raw string
		}
		batch := []item{}
		for rows.Next() {
			var x item
			if e = rows.Scan(&x.id, &x.fid, &x.sys, &x.kind, &x.at, &x.raw); e != nil {
				rows.Close()
				return e
			}
			batch = append(batch, x)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if len(batch) == 0 {
			return nil
		}
		for _, x := range batch {
			if x.kind == "ScanOrganic" {
				if _, e = tx.Exec("UPDATE bio_samples SET entity_id=? WHERE source_event_id=? AND (entity_id IS NULL OR entity_id='')", identifier(object([]byte(x.raw))["Body"]), x.id); e != nil {
					return e
				}
			}

			if e = fieldTally(tx, x.id, x.fid, x.sys, x.kind, x.at, object([]byte(x.raw))); e != nil {
				return e
			}
			cursor = x.id
		}
	}
}
