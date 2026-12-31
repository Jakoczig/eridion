package history

import (
	"strings"
	"testing"
)

// 12 December: the Data Inventory took 4 to 6 seconds on a physical
// profile. Its per-body question "is this observation sold?" scanned every
// sale link; it now uses an index.
func TestInventorySaleLookupUsesAnIndex(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, err := s.reader.Query("EXPLAIN QUERY PLAN SELECT 1 FROM sale_item_links l JOIN journal_events sale ON sale.event_id=l.sale_event_id WHERE l.observation_event_id=? AND l.confidence='proven'", 1)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err = rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if text := strings.Join(plan, "; "); !strings.Contains(text, "SEARCH l USING INDEX sale_links_observation") {
		t.Fatalf("sale links are not looked up by observation: %s", text)
	}
}
