package history

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"
)

// 13 December: EliteBGS's API has accepted connections without replying
// since 5 December. The local BGS Tally needs no remote tick: without ticks
// activity is grouped by UTC day and labelled as not a BGS tick; activity
// after the latest known tick is never classified against an unverified
// next boundary.
func TestBGSTallyWithoutRemoteTicks(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	src := journal.Source{ID: "bgs-offline", Identity: "synthetic"}
	cp, _ := s.Resume(src)
	add := func(raw string) {
		t.Helper()
		ev, e := journal.ParseLine([]byte(raw), journal.SourcePosition{FileID: src.ID, Sequence: cp.Sequence + 1, Offset: cp.Offset, Length: 100})
		if e != nil {
			t.Fatal(e)
		}
		cp.Offset += 100
		cp.Sequence++
		if e = s.Commit(context.Background(), cp, []journal.Record{{Event: ev, Phase: journal.Live}}, nil); e != nil {
			t.Fatal(e)
		}
	}
	add(`{"event":"LoadGame","timestamp":"2026-12-13T07:00:00Z","FID":"SYNTHETIC"}`)
	add(`{"event":"MarketSell","timestamp":"2026-12-13T07:30:00Z","MarketID":128,"Type":"gold","Count":10,"SellPrice":100,"TotalSale":1000,"AvgPricePaid":90}`)
	rows, e := s.FieldTally(context.Background(), "SYNTHETIC", "", "", 0, 100, true)
	if e != nil || len(rows) == 0 {
		t.Fatalf("tally without ticks: %v %v", rows, e)
	}
	for _, r := range rows {
		if !strings.Contains(r.Period, "UTC day (not BGS tick)") {
			t.Fatalf("period without ticks: %q", r.Period)
		}
	}
	// One known tick before the activity: the next boundary is unknown, so
	// the activity is not assigned to a tick.
	if e = s.SaveFieldTicks(context.Background(), []byte(`[{"time":"2026-12-12T15:00:00Z"}]`), time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)); e != nil {
		t.Fatal(e)
	}
	rows, _ = s.FieldTally(context.Background(), "SYNTHETIC", "", "", 0, 100, true)
	for _, r := range rows {
		if strings.Contains(r.Period, "verified BGS tick") {
			t.Fatalf("classified against an unverified boundary: %q", r.Period)
		}
	}
}
