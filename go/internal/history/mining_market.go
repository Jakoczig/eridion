package history

import (
	"context"
	"strconv"
	"time"
)

type MiningQuote struct {
	Credits    uint64 `json:"credits"`
	Station    string `json:"station"`
	ObservedAt string `json:"observedAt"`
	Source     string `json:"source"`
}

// MiningMarket estimates a single sale of the witnessed output at a station
// in this exact system. Mixing quotes across stations can invent an attainable
// price. A previously seen quote cannot replace a newer snapshot at that market.
func (s *Store) MiningMarket(ctx context.Context, fid, address string, output map[string]uint64, now time.Time) (*MiningQuote, error) {
	if fid == "" || identifier(address) == "" || !s.BuiltinEnabled("economy") || len(output) == 0 || len(output) > 64 {
		return nil, nil
	}
	const stamp = "2006-01-02T15:04:05.000000000Z"
	rows, err := s.reader.QueryContext(ctx, `SELECT m.market_id,m.station_name,m.observed_at,c.commodity,coalesce(c.sell_price,''),coalesce(c.demand,'')
	FROM market_observations m
	JOIN station_reference s ON s.market_id=m.market_id AND s.system_name=m.system_name AND s.name=m.station_name
	JOIN commodity_quotes c ON c.observation_id=m.id
	WHERE m.commander_fid=? AND s.provider='edsm-reference' AND s.system_address=? AND s.station_type<>'' AND lower(s.station_type) NOT LIKE '%carrier%'
	AND m.source='edsm-reference-market' AND m.kind='Market'
	AND m.observed_at>? AND m.observed_at<=? AND m.expires_at>?
	AND m.id=(SELECT id FROM market_observations WHERE commander_fid=m.commander_fid AND market_id=m.market_id AND kind='Market' AND source=m.source ORDER BY observed_at DESC,id DESC LIMIT 1)
	ORDER BY m.observed_at DESC,m.market_id,c.commodity LIMIT 32768`, fid, address, now.Add(-time.Hour).UTC().Format(stamp), now.UTC().Format(stamp), now.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type stationQuote struct {
		quote   MiningQuote
		matched int
	}
	markets := map[string]*stationQuote{}
	var best *MiningQuote
	for rows.Next() {
		var market, station, at, commodity, price, demand string
		if err := rows.Scan(&market, &station, &at, &commodity, &price, &demand); err != nil {
			return nil, err
		}
		units := output[commodity]
		p, pErr := strconv.ParseUint(price, 10, 64)
		d, dErr := strconv.ParseUint(demand, 10, 64)
		if units == 0 || pErr != nil || dErr != nil || d < units || p == 0 || p > (1<<53-1)/units {
			continue
		}
		if markets[market] == nil {
			markets[market] = &stationQuote{quote: MiningQuote{Station: station, ObservedAt: at, Source: "EDSM"}}
		}
		entry := markets[market]
		if entry.quote.Credits > (1<<53-1)-p*units {
			continue
		}
		entry.quote.Credits += p * units
		entry.matched++
		if entry.matched == len(output) && (best == nil || entry.quote.Credits > best.Credits) {
			best = &entry.quote
		}
	}
	return best, rows.Err()
}

func (s *Store) MiningReceipts(ctx context.Context, fid string, since time.Time) ([]string, error) {
	if fid == "" || since.IsZero() || !s.BuiltinEnabled("economy") {
		return nil, nil
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT receipts FROM trade_mining_summary
		WHERE commander_fid=? AND evidence=? AND julianday(observed_at)>=julianday(?)
		ORDER BY event_id DESC LIMIT 20`, fid, miningReceiptEvidence, since.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var receipts []string
	for rows.Next() {
		var receipt string
		if err := rows.Scan(&receipt); err != nil {
			return nil, err
		}
		receipts = append(receipts, receipt)
	}
	return receipts, rows.Err()
}
