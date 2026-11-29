package history

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
)

type RingHotspot struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

type MiningRing struct {
	Name     string        `json:"bodyName"`
	Type     string        `json:"ringType"`
	Hotspots []RingHotspot `json:"hotspots"`
}

// MiningRings joins ring definitions and DSS signals already attributed by
// the journal writer. Planet surface signals cannot create a ring.
func (s *Store) MiningRings(ctx context.Context, fid, system string) ([]MiningRing, error) {
	out := []MiningRing{}
	if fid == "" || system == "" {
		return out, nil
	}
	rows, err := s.reader.QueryContext(ctx, `
SELECT type,raw_relevant_json FROM journal_events
WHERE commander_fid=? AND system_address=? AND type IN ('Scan','SAASignalsFound')
ORDER BY event_utc DESC,event_id DESC LIMIT 512`, fid, system)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rings := map[string]MiningRing{}
	signals := map[string][]RingHotspot{}
	for rows.Next() {
		var kind string
		var raw []byte
		if err := rows.Scan(&kind, &raw); err != nil {
			return nil, err
		}
		var e struct {
			BodyName string
			Rings    []struct{ Name, RingClass string }
			Signals  []struct {
				Type  string
				Count int
			}
		}
		if json.Unmarshal(raw, &e) != nil {
			continue
		}
		if kind == "Scan" {
			for _, ring := range e.Rings {
				t := strings.TrimPrefix(ring.RingClass, "eRingClass_")
				if _, seen := rings[ring.Name]; seen || len(rings) >= 64 || len(ring.Name) > 160 || !strings.HasSuffix(ring.Name, " Ring") {
					continue
				}
				switch t {
				case "Icy", "Rocky", "Metallic", "MetalRich":
					rings[ring.Name] = MiningRing{Name: ring.Name, Type: t}
				}
			}
			continue
		}
		if _, seen := signals[e.BodyName]; seen || len(signals) >= 64 || !strings.HasSuffix(e.BodyName, " Ring") ||
			len(e.BodyName) > 160 || e.Signals == nil || len(e.Signals) > 32 {
			continue
		}
		hotspots := []RingHotspot{}
		seen := map[string]bool{}
		valid := true
		for _, signal := range e.Signals {
			key := strings.Join(strings.Fields(strings.ToLower(signal.Type)), "")
			if key == "" || len(key) > 48 || strings.ContainsAny(key, "$;") || seen[key] || signal.Count <= 0 || signal.Count > 100000 {
				valid = false
				break
			}
			seen[key] = true
			hotspots = append(hotspots, RingHotspot{Key: key, Count: signal.Count})
		}
		if valid {
			signals[e.BodyName] = hotspots
		}
	}
	for name, ring := range rings {
		ring.Hotspots = append([]RingHotspot{}, signals[name]...)
		out = append(out, ring)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, rows.Err()
}
