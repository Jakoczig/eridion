package history

import (
	"context"
	"database/sql"
	"errors"
	"math/big"
	"strconv"
	"strings"
	"time"
)

type GameplayMarketQuote struct {
	Market     string `json:"market"`
	System     string `json:"system"`
	Station    string `json:"station"`
	ObservedAt string `json:"observedAt"`
	Source     string `json:"source"`
	Buy        string `json:"buy"`
	Sell       string `json:"sell"`
	Stock      string `json:"stock"`
	Demand     string `json:"demand"`
	LargePad   *bool  `json:"largePad"`
}

// GameplayMarketQuotes exposes the latest fresh observation for each exact
// station and commodity. A newer snapshot can correct or remove an older quote.
func (s *Store) GameplayMarketQuotes(ctx context.Context, fid, commodity string, now time.Time, edsm, spansh bool) ([]GameplayMarketQuote, error) {
	out := []GameplayMarketQuote{}
	if fid == "" || !s.BuiltinEnabled("economy") {
		return out, nil
	}
	commodity = strings.TrimSpace(commodity)
	if commodity == "" || len(commodity) > 128 || commodity != symbol(commodity) {
		return out, errors.New("Enter a commodity journal symbol")
	}
	const stamp = "2006-01-02T15:04:05.000000000Z"
	rows, err := s.reader.QueryContext(ctx, `
	WITH eligible AS (
		SELECT m.*, coalesce(e.system_address, ref.system_address, '') AS address
		FROM market_observations m
		LEFT JOIN journal_events e ON e.event_id=m.source_event_id AND e.commander_fid=m.commander_fid
		LEFT JOIN station_reference ref ON ref.provider='edsm-reference' AND ref.market_id=m.market_id
			AND ref.system_name=m.system_name AND ref.name=m.station_name
		WHERE m.commander_fid=? AND m.kind='Market' AND m.observed_at>? AND m.observed_at<=?
			AND ((m.source='journal-sidecar' AND e.system_address IS NOT NULL AND e.system_address!='')
			  OR (? AND m.source='edsm-reference-market' AND ref.system_address IS NOT NULL AND m.expires_at>?))
	), ranked AS (
		SELECT eligible.*, row_number() OVER (PARTITION BY market_id ORDER BY observed_at DESC, source='journal-sidecar' DESC, id DESC) AS newest
		FROM eligible
	)
	SELECT m.market_id,m.system_name,m.station_name,m.observed_at,m.source,
		coalesce(c.buy_price,''),coalesce(c.sell_price,''),coalesce(c.stock,''),coalesce(c.demand,''),
		json_extract(p.services_json,'$.large_pad')
	FROM ranked m JOIN commodity_quotes c ON c.observation_id=m.id AND c.commodity=?
	LEFT JOIN station_reference p ON ? AND p.provider='spansh' AND p.market_id=m.market_id
		AND p.system_address=m.address AND p.system_name=m.system_name AND p.name=m.station_name AND p.expires_at>?
	WHERE m.newest=1
	ORDER BY m.observed_at DESC,m.market_id LIMIT 100`,
		fid, now.Add(-time.Hour).UTC().Format(stamp), now.UTC().Format(stamp), edsm, now.UTC().Format(time.RFC3339),
		commodity, spansh, now.UTC().Format(time.RFC3339))
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var q GameplayMarketQuote
		var pad sql.NullBool
		if err = rows.Scan(&q.Market, &q.System, &q.Station, &q.ObservedAt, &q.Source, &q.Buy, &q.Sell, &q.Stock, &q.Demand, &pad); err != nil {
			return nil, err
		}
		if pad.Valid {
			q.LargePad = &pad.Bool
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

type GameplayExplorationEntry struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	System  string `json:"system"`
	At      string `json:"at"`
	Subject string `json:"subject"`
}

func (s *Store) GameplayExplorationLog(ctx context.Context, fid, view, before string) (any, error) {
	out := struct {
		Rows []GameplayExplorationEntry `json:"rows"`
		Next string                     `json:"next"`
	}{Rows: []GameplayExplorationEntry{}}
	if fid == "" {
		return out, nil
	}
	cursor := int64(9223372036854775807)
	if before != "" {
		v, err := strconv.ParseInt(before, 10, 64)
		if err != nil || v <= 0 || strconv.FormatInt(v, 10) != before {
			return nil, errors.New("Invalid exploration history cursor")
		}
		cursor = v
	}
	var query string
	switch view {
	case "", "visits":
		query = `SELECT cast(v.source_event_id AS TEXT),e.type,s.name,coalesce(v.event_utc,''),''
			FROM system_visits v JOIN journal_events e ON e.event_id=v.source_event_id
			JOIN systems s ON s.system_address=v.system_address
			WHERE v.commander_fid=? AND v.source_event_id<?
			ORDER BY v.source_event_id DESC LIMIT 41`
	case "survey":
		query = `SELECT cast(e.event_id AS TEXT),e.type,coalesce(s.name,''),coalesce(e.event_utc,''),
			coalesce(substr(json_extract(e.raw_relevant_json,'$.BodyName'),1,160),'')
			FROM journal_events e LEFT JOIN systems s USING(system_address)
			WHERE e.commander_fid=? AND e.event_id<? AND e.raw_relevant_json!='{}'
			AND e.type IN ('Scan','SAAScanComplete','ScanOrganic','SellExplorationData','MultiSellExplorationData','SellOrganicData')
			ORDER BY e.event_id DESC LIMIT 41`
	default:
		return nil, errors.New("Unknown exploration log filter")
	}
	rows, err := s.reader.QueryContext(ctx, query, fid, cursor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(out.Rows) == 40 {
			out.Next = out.Rows[len(out.Rows)-1].ID
			break
		}
		var row GameplayExplorationEntry
		if err := rows.Scan(&row.ID, &row.Kind, &row.System, &row.At, &row.Subject); err != nil {
			return nil, err
		}
		out.Rows = append(out.Rows, row)
	}
	return out, rows.Err()
}

type GameplaySessionEvidence struct {
	CreditsAtStart string   `json:"creditsAtStart"`
	TradeSpent     string   `json:"tradeSpent"`
	TradeReceipts  string   `json:"tradeReceipts"`
	SystemsVisited *int     `json:"systemsVisited"`
	JumpDistance   *float64 `json:"jumpDistanceLY"`
}

// GameplaySessionEvidence uses the reducer's witnessed LoadGame boundary and
// the existing exact trade ledger. Commodity receipts do not imply net income.
func (s *Store) GameplaySessionEvidence(ctx context.Context, fid, started string) (GameplaySessionEvidence, error) {
	var out GameplaySessionEvidence
	at, err := time.Parse(time.RFC3339Nano, started)
	if fid == "" || err != nil {
		return out, nil
	}
	stamp := at.UTC().Format("2006-01-02T15:04:05.000000000Z")
	var raw, session string
	err = s.reader.QueryRowContext(ctx, `SELECT raw_relevant_json, session_id FROM journal_events
		WHERE commander_fid=? AND event_utc=? AND type='LoadGame' AND session_id IS NOT NULL
		ORDER BY event_id DESC LIMIT 1`, fid, stamp).Scan(&raw, &session)
	if err == sql.ErrNoRows {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.CreditsAtStart = identifier(object([]byte(raw))["Credits"])
	var systems int
	var distance sql.NullFloat64
	err = s.reader.QueryRowContext(ctx, `
		WITH jumps AS (
			SELECT CASE WHEN json_type(raw_relevant_json,'$.JumpDist') IN ('real','integer')
				AND json_extract(raw_relevant_json,'$.JumpDist') BETWEEN 0 AND 1000000
				THEN json_extract(raw_relevant_json,'$.JumpDist') END AS distance
			FROM journal_events WHERE commander_fid=? AND session_id=? AND type='FSDJump'
		)
		SELECT (SELECT count(DISTINCT v.system_address) FROM system_visits v
			JOIN journal_events e ON e.event_id=v.source_event_id
			WHERE v.commander_fid=? AND e.session_id=?),
			CASE WHEN count(distance)=count(*) THEN coalesce(sum(distance),0) END
		FROM jumps`, fid, session, fid, session).Scan(&systems, &distance)
	if err != nil {
		return out, err
	}
	out.SystemsVisited = &systems
	if distance.Valid {
		out.JumpDistance = &distance.Float64
	}
	if !s.BuiltinEnabled("economy") {
		return out, nil
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT t.action, coalesce(t.total_credits,'') FROM trade_ledger t
		WHERE t.commander_fid=? AND t.session_id=?`, fid, session)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	totals := map[string]*big.Int{"MarketBuy": new(big.Int), "MarketSell": new(big.Int)}
	unknown := map[string]bool{}
	for rows.Next() {
		var action, value string
		if err := rows.Scan(&action, &value); err != nil {
			return out, err
		}
		if sum := totals[action]; sum != nil {
			if n, ok := new(big.Int).SetString(value, 10); ok {
				sum.Add(sum, n)
			} else {
				unknown[action] = true
			}
		}
	}
	if !unknown["MarketBuy"] {
		out.TradeSpent = totals["MarketBuy"].String()
	}
	if !unknown["MarketSell"] {
		out.TradeReceipts = totals["MarketSell"].String()
	}
	return out, rows.Err()
}
