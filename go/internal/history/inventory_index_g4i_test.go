package history

import (
	"strings"
	"testing"
)

// G4I item 7: the Data Inventory query must walk the commander's newest
// observations through an index, not sort the whole history first.
func TestExplorationInventoryUsesCommanderTimeIndex(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, err := s.reader.Query(`EXPLAIN QUERY PLAN SELECT b.system_address,b.body_id FROM body_observations b
		WHERE b.commander_fid=? ORDER BY b.observed_at DESC,b.source_event_id DESC LIMIT 512`, "F1")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	joined := strings.Join(plan, " | ")
	if !strings.Contains(joined, "body_commander_time") || strings.Contains(joined, "TEMP B-TREE") {
		t.Fatalf("inventory plan sorts the history: %s", joined)
	}
}
