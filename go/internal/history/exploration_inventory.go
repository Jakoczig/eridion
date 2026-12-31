package history

import (
	"context"
	"encoding/json"
)

type ExplorationInventoryBody struct {
	SystemAddress   string             `json:"systemAddress"`
	SystemName      string             `json:"systemName"`
	BodyID          string             `json:"bodyId"`
	Name            string             `json:"name"`
	SubType         string             `json:"subType"`
	IsStar          bool               `json:"isStar"`
	IsTerraformable *bool              `json:"isTerraformable"`
	Mass            *float64           `json:"g4bMass"`
	IsSold          bool               `json:"isSold"`
	Organics        []InventoryOrganic `json:"organics"`
}

type InventoryOrganic struct {
	Genus   string `json:"genus"`
	Species string `json:"species"`
	IsSold  bool   `json:"isSold"`
	Reward  any    `json:"reward"`
}

// ExplorationInventory uses the latest witnessed scan for each exact body in
// the most recent observations. Sale links mark observations, never distribute
// an aggregate receipt across bodies.
func (s *Store) ExplorationInventory(ctx context.Context, fid string) ([]ExplorationInventoryBody, error) {
	out := []ExplorationInventoryBody{}
	if fid == "" {
		return out, nil
	}
	rows, err := s.reader.QueryContext(ctx, `
 SELECT b.system_address,coalesce(sys.name,''),b.body_id,b.raw_json,
 EXISTS(SELECT 1 FROM sale_item_links l JOIN journal_events sale ON sale.event_id=l.sale_event_id
 WHERE l.observation_event_id=b.source_event_id AND l.confidence='proven' AND sale.commander_fid=b.commander_fid)
 FROM body_observations b LEFT JOIN systems sys ON sys.system_address=b.system_address
 WHERE b.commander_fid=? ORDER BY b.observed_at DESC,b.source_event_id DESC LIMIT 512`, fid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[[2]string]bool{}
	index := map[[2]string]int{}
	for rows.Next() {
		var b ExplorationInventoryBody
		var raw []byte
		if err := rows.Scan(&b.SystemAddress, &b.SystemName, &b.BodyID, &raw, &b.IsSold); err != nil {
			return nil, err
		}
		key := [2]string{b.SystemAddress, b.BodyID}
		if seen[key] {
			continue
		}
		seen[key] = true
		var scan struct {
			BodyName, PlanetClass, StarType string
			TerraformState                  *string
			MassEM, StellarMass             *float64
		}
		if json.Unmarshal(raw, &scan) != nil || scan.BodyName == "" || len(scan.BodyName) > 160 {
			continue
		}
		b.Name, b.SubType, b.Mass = scan.BodyName, scan.PlanetClass, scan.MassEM
		if scan.StarType != "" {
			b.IsStar, b.SubType, b.Mass = true, scan.StarType, scan.StellarMass
		}
		if scan.TerraformState != nil {
			t := *scan.TerraformState == "Terraformable" || *scan.TerraformState == "Terraformed"
			b.IsTerraformable = &t
		}
		b.Organics = []InventoryOrganic{}
		index[key] = len(out)
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return out, s.inventoryOrganics(ctx, fid, out, index)
}

func (s *Store) inventoryOrganics(ctx context.Context, fid string, bodies []ExplorationInventoryBody, index map[[2]string]int) error {
	rows, err := s.reader.QueryContext(ctx, `
SELECT coalesce(b.system_address,''),coalesce(b.entity_id,''),b.raw_json,b.source_event_id
FROM bio_completed b WHERE b.commander_fid=? ORDER BY b.observed_at DESC,b.source_event_id DESC LIMIT 512`, fid)
	if err != nil {
		return err
	}
	defer rows.Close()
	seen := map[[4]string]bool{}
	type pendingOrganic struct {
		index                   int
		observation             int64
		genus, species, variant string
		organic                 InventoryOrganic
	}
	pending := []pendingOrganic{}
	for rows.Next() {
		var system, body string
		var raw []byte
		var observation int64
		o := InventoryOrganic{Reward: "Unknown"}
		if err := rows.Scan(&system, &body, &raw, &observation); err != nil {
			return err
		}
		i, found := index[[2]string{system, body}]
		if !found {
			continue
		}
		var e struct{ Genus, Species, Variant, Genus_Localised, Species_Localised string }
		if json.Unmarshal(raw, &e) != nil || e.Genus == "" || e.Species == "" {
			continue
		}
		key := [4]string{system, body, e.Genus, e.Species}
		if seen[key] {
			continue
		}
		seen[key] = true
		o.Genus, o.Species = e.Genus_Localised, e.Species_Localised
		if o.Genus == "" {
			o.Genus = e.Genus
		}
		if o.Species == "" {
			o.Species = e.Species
		}
		pending = append(pending, pendingOrganic{i, observation, e.Genus, e.Species, e.Variant, o})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, entry := range pending {
		sold, reward, err := s.organicReceipt(ctx, fid, entry.observation, entry.genus, entry.species, entry.variant)
		if err != nil {
			return err
		}
		o := entry.organic
		o.IsSold = sold
		if reward != nil {
			o.Reward = *reward
		}
		bodies[entry.index].Organics = append(bodies[entry.index].Organics, o)
	}
	return nil
}

func (s *Store) organicReceipt(ctx context.Context, fid string, observation int64, genus, species, variant string) (bool, *int64, error) {
	rows, err := s.reader.QueryContext(ctx, `
SELECT sale.raw_relevant_json,
 (SELECT count(*) FROM sale_item_links other JOIN bio_completed b ON b.source_event_id=other.observation_event_id
  WHERE other.sale_event_id=sale.event_id AND other.confidence='owner_confirmed' AND b.commander_fid=?
  AND json_extract(b.raw_json,'$.Genus')=? AND json_extract(b.raw_json,'$.Species')=?)
FROM sale_item_links l JOIN journal_events sale ON sale.event_id=l.sale_event_id
WHERE l.observation_event_id=? AND l.confidence='owner_confirmed' AND sale.commander_fid=? AND sale.type='SellOrganicData'
LIMIT 2`, fid, genus, species, observation, fid)
	if err != nil {
		return false, nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return false, nil, rows.Err()
	}
	var raw []byte
	var claims int
	if err := rows.Scan(&raw, &claims); err != nil {
		return false, nil, err
	}
	if rows.Next() || claims != 1 {
		return true, nil, rows.Err()
	}
	if err := rows.Err(); err != nil {
		return false, nil, err
	}
	var receipt struct {
		BioData []struct {
			Genus, Species, Variant string
			Value, Bonus            *int64
		}
	}
	if json.Unmarshal(raw, &receipt) != nil {
		return true, nil, nil
	}
	const maxExact = 1<<53 - 1
	var reward *int64
	matched := false
	for _, line := range receipt.BioData {
		if line.Genus != genus || line.Species != species || (variant != "" && line.Variant != "" && line.Variant != variant) {
			continue
		}
		if matched {
			return true, nil, nil
		}
		matched = true
		if line.Value != nil && line.Bonus != nil && *line.Value >= 0 && *line.Bonus >= 0 &&
			*line.Value <= maxExact && *line.Bonus <= maxExact-*line.Value {
			sum := *line.Value + *line.Bonus
			reward = &sum
		}
	}
	return true, reward, nil
}
