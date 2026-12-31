package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
)

func linkSale(tx *sql.Tx, fid string, sale int64, kind, stamp string, v map[string]any) error {
	names := map[string]bool{}
	if kind == "SellExplorationData" {
		a, _ := v["Systems"].([]any)
		for _, x := range a {
			if text(x) != "" {
				names[text(x)] = true
			}
		}
	}
	if kind == "MultiSellExplorationData" {
		a, _ := v["Discovered"].([]any)
		for _, x := range a {
			m, _ := x.(map[string]any)
			if text(m["SystemName"]) != "" {
				names[text(m["SystemName"])] = true
			}
		}
	}
	for name := range names {
		var address string
		// Identical names at different witnessed addresses cannot establish a sale.
		err := tx.QueryRow("SELECT min(system_address) FROM system_aliases WHERE name=? HAVING count(DISTINCT system_address)=1", name).Scan(&address)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT OR IGNORE INTO sale_item_links SELECT ?,e.event_id,'proven','Unique witnessed system name in exploration sale; prior scan only' FROM journal_events e WHERE e.commander_fid=? AND e.system_address=? AND e.type IN ('Scan','SAAScanComplete') AND e.event_id<? AND (?='' OR e.event_utc<=?)`, sale, fid, address, sale, stamp, stamp)
		if err != nil {
			return err
		}
	}
	if kind != "SellOrganicData" {
		return nil
	}
	data, _ := v["BioData"].([]any)
	for _, x := range data {
		item, _ := x.(map[string]any)
		genus, species := text(item["Genus"]), text(item["Species"])
		if genus == "" || species == "" {
			continue
		}
		// Even a single candidate is not proof that old/missing journal files contained
		// no second matching sample. Preserve ambiguity rather than infer a sale.
		if _, err := tx.Exec(`INSERT OR IGNORE INTO sale_item_links SELECT ?,b.source_event_id,'ambiguous','Organic sale omits source system/body; owner must confirm matching sample' FROM bio_completed b WHERE b.commander_fid=? AND b.source_event_id<? AND json_extract(b.raw_json,'$.Genus')=? AND json_extract(b.raw_json,'$.Species')=? AND (?='' OR b.observed_at<=?)`, sale, fid, sale, genus, species, stamp, stamp); err != nil {
			return err
		}
	}
	return nil
}
func (s *Store) ConfirmOrganicSale(fid, sale, observation string, ack bool) error {
	if !ack || fid == "" {
		return errors.New("Explicit matching sample confirmation required")
	}
	for _, id := range []string{sale, observation} {
		n, e := strconv.ParseInt(id, 10, 64)
		if e != nil || n < 1 || strconv.FormatInt(n, 10) != id {
			return errors.New("Invalid event reference")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	result, err := s.writer.Exec(`UPDATE sale_item_links SET confidence='owner_confirmed',reason='Owner explicitly matched organic sale to this completed sample' WHERE sale_event_id=? AND observation_event_id=? AND confidence='ambiguous' AND EXISTS(SELECT 1 FROM journal_events a JOIN journal_events b ON b.event_id=observation_event_id WHERE a.event_id=sale_event_id AND a.commander_fid=? AND b.commander_fid=a.commander_fid)`, sale, observation, fid)
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	if n != 1 {
		return errors.New("No ambiguous matching sample for this commander")
	}
	return nil
}

type SaleLink struct {
	Sale        string `json:"sale"`
	Observation string `json:"observation"`
	Confidence  string `json:"confidence"`
	Reason      string `json:"reason"`
	Sample      string `json:"sample"`
}

func (s *Store) SaleLinks(fid string) ([]SaleLink, error) {
	rows, err := s.reader.Query(`SELECT cast(l.sale_event_id AS TEXT),cast(l.observation_event_id AS TEXT),l.confidence,l.reason,e.raw_relevant_json FROM sale_item_links l JOIN journal_events e ON e.event_id=l.observation_event_id WHERE e.commander_fid=? ORDER BY l.sale_event_id DESC LIMIT 100`, fid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SaleLink{}
	for rows.Next() {
		var v SaleLink
		var raw string
		if err = rows.Scan(&v.Sale, &v.Observation, &v.Confidence, &v.Reason, &raw); err != nil {
			return nil, err
		}
		if len(raw) <= 16384 {
			v.Sample = raw
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// RouteOrganicSaleCounts reports explicitly linked completed samples by source
// system. The payout remains on the sale receipt, which may span systems.
func (s *Store) RouteOrganicSaleCounts(ctx context.Context, fid string, addresses []string) (map[string]int, error) {
	output := map[string]int{}
	if fid == "" || len(addresses) == 0 || len(addresses) > 2048 {
		return output, nil
	}
	filter, err := json.Marshal(addresses)
	if err != nil {
		return nil, err
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT b.system_address, count(DISTINCT b.source_event_id)
		FROM bio_completed b JOIN sale_item_links l ON l.observation_event_id=b.source_event_id
		JOIN organic_sales s ON s.source_event_id=l.sale_event_id AND s.commander_fid=b.commander_fid
		WHERE b.commander_fid=? AND l.confidence='owner_confirmed' AND b.system_address IN (SELECT value FROM json_each(?))
		GROUP BY b.system_address`, fid, string(filter))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var address string
		var count int
		if err := rows.Scan(&address, &count); err != nil {
			return nil, err
		}
		output[address] = count
	}
	return output, rows.Err()
}

// OrganicSaleTotals are owner-confirmed sale receipt lines for one system:
// the receipt's own Value and Bonus for each linked completed sample.
type OrganicSaleTotals struct {
	Value, Bonus float64
	Species      []string
}

// RouteOrganicSaleTotals sums, per source system, the receipt line that
// matches each owner-confirmed sample link (G4H). Each receipt line is used
// at most once, so two links never claim the same payout.
func (s *Store) RouteOrganicSaleTotals(ctx context.Context, fid string, addresses []string) (map[string]OrganicSaleTotals, error) {
	output := map[string]OrganicSaleTotals{}
	if fid == "" || len(addresses) == 0 || len(addresses) > 2048 {
		return output, nil
	}
	filter, err := json.Marshal(addresses)
	if err != nil {
		return nil, err
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT b.system_address, coalesce(json_extract(b.raw_json,'$.Species'),''), s.source_event_id, s.raw_json
		FROM bio_completed b JOIN sale_item_links l ON l.observation_event_id=b.source_event_id
		JOIN organic_sales s ON s.source_event_id=l.sale_event_id AND s.commander_fid=b.commander_fid
		WHERE b.commander_fid=? AND l.confidence='owner_confirmed' AND b.system_address IN (SELECT value FROM json_each(?))
		ORDER BY s.source_event_id, b.source_event_id`, fid, string(filter))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	used := map[int64]map[int]bool{}
	for rows.Next() {
		var address, species, raw string
		var sale int64
		if err := rows.Scan(&address, &species, &sale, &raw); err != nil {
			return nil, err
		}
		var receipt struct {
			BioData []struct {
				Species string
				Value   *float64
				Bonus   *float64
			}
		}
		if json.Unmarshal([]byte(raw), &receipt) != nil {
			continue
		}
		if used[sale] == nil {
			used[sale] = map[int]bool{}
		}
		for i, line := range receipt.BioData {
			if used[sale][i] || line.Species != species || line.Value == nil {
				continue
			}
			used[sale][i] = true
			t := output[address]
			t.Value += *line.Value
			if line.Bonus != nil {
				t.Bonus += *line.Bonus
			}
			t.Species = append(t.Species, species)
			output[address] = t
			break
		}
	}
	return output, rows.Err()
}
