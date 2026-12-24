package gamestate

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/providers"
)

// copyInTwoParts writes data to path as a restore would: the reader observes
// the first part before the rest of the same copy arrives.
func copyInTwoParts(r *publicationRig, path string, data []byte, split int, read uint64) {
	r.t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		r.t.Fatal(err)
	}
	defer f.Close()
	if _, err = f.Write(data[:split]); err != nil {
		r.t.Fatal(err)
	}
	r.waitRead(read)
	if _, err = f.Write(data[split:]); err != nil {
		r.t.Fatal(err)
	}
}

// Physical gameplay preview: a progressively copied journal cannot be told
// apart from game appends. Its tail reaches providers as publishable (Live),
// which is the documented limitation, and the fail-closed boundary still sends
// nothing. All transports are mocked.
func TestProgressiveRestoreNeverPublishes(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	now := time.Now().UTC().Truncate(time.Second)
	startup := filepath.Join(dir, "Journal."+now.Add(-time.Minute).Format("2006-01-02T150405")+".01.log")
	if err := os.WriteFile(startup, []byte(journalHead(now.Add(-time.Minute), "SYNTHETIC-A")), 0600); err != nil {
		t.Fatal(err)
	}
	r := startPublicationRig(t, dir, profile, true)
	defer r.stop()
	head := journalHead(now, "SYNTHETIC-A")
	data := []byte(head + jump("Progressive Restore", now) + "\n")
	read := r.svc.Snapshot().EventsRead
	copyInTwoParts(r, filepath.Join(dir, "Journal."+now.Format("2006-01-02T150405")+".01.log"), data, len(head), read+2)
	if r.phase("Progressive Restore") == "" {
		t.Fatal("restored tail never reached providers")
	}
	if got := r.outboundAfter(time.Second); got != 0 {
		t.Fatalf("progressive restore submitted %d requests in the preview", got)
	}
}

// Station sidecars: markers copied in the tail of a restore plus a fresh
// matching snapshot send nothing, while the local quote is still recorded.
func TestProgressiveRestoreStationSidecarKeepsLocalQuoteOnly(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	now := time.Now().UTC().Truncate(time.Second)
	startup := filepath.Join(dir, "Journal."+now.Add(-time.Minute).Format("2006-01-02T150405")+".01.log")
	if err := os.WriteFile(startup, []byte(journalHead(now.Add(-time.Minute), "SYNTHETIC-A")+jump("Fixture", now.Add(-time.Minute))+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r := startPublicationRig(t, dir, profile, false)
	defer r.stop()
	if err := r.manager.Configure("eddn", providers.Config{Upload: true, Categories: []string{"commodities"}}); err != nil {
		t.Fatal(err)
	}
	head := journalHead(now, "SYNTHETIC-A") + jump("Station Restore", now) + "\n"
	tail := fmt.Sprintf(`{"event":"Docked","timestamp":%q,"StarSystem":"Station Restore","StationName":"Fixture Port","MarketID":18446744073709551615}`+"\n"+
		`{"event":"Market","timestamp":%q,"MarketID":18446744073709551615}`+"\n", now.Format(time.RFC3339), now.Format(time.RFC3339))
	read := r.svc.Snapshot().EventsRead
	copyInTwoParts(r, filepath.Join(dir, "Journal."+now.Format("2006-01-02T150405")+".01.log"), []byte(head+tail), len(head), read+3)
	r.waitRead(read + 5)
	market := fmt.Sprintf(`{"event":"Market","timestamp":%q,"StarSystem":"Station Restore","StationName":"Fixture Port","MarketID":18446744073709551615,"Items":[{"Name":"gold","MeanPrice":150,"BuyPrice":100,"Stock":10,"StockBracket":1,"SellPrice":90,"Demand":20,"DemandBracket":1}]}`, now.Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(dir, "Market.json"), []byte(market), 0600); err != nil {
		t.Fatal(err)
	}
	if !localQuote(r, "gold") {
		t.Fatal("local quote not recorded")
	}
	if got := r.outboundAfter(time.Second); got != 0 {
		t.Fatalf("station sidecar submitted %d requests in the preview", got)
	}
}

// Local market information from a new file's initial contents, uploads off:
// the dock and marker reach providers as Replay, and the quote is recorded
// with its exact station identity.
func TestLocalMarketQuoteFromInitialContents(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	now := time.Now().UTC().Truncate(time.Second)
	if err := os.WriteFile(filepath.Join(dir, "Journal."+now.Add(-time.Minute).Format("2006-01-02T150405")+".01.log"), []byte(journalHead(now.Add(-time.Minute), "SYNTHETIC-A")+jump("Fixture", now.Add(-time.Minute))+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r := startPublicationRig(t, dir, profile, false)
	defer r.stop()
	read := r.svc.Snapshot().EventsRead
	contents := journalHead(now, "SYNTHETIC-A") + jump("Initial Station", now) + "\n" +
		fmt.Sprintf(`{"event":"Docked","timestamp":%q,"StarSystem":"Initial Station","StationName":"Fixture Port","MarketID":18446744073709551615}`+"\n"+
			`{"event":"Market","timestamp":%q,"MarketID":18446744073709551615}`+"\n", now.Format(time.RFC3339), now.Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(dir, "Journal."+now.Format("2006-01-02T150405")+".01.log"), []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	r.waitRead(read + 5)
	market := fmt.Sprintf(`{"event":"Market","timestamp":%q,"StarSystem":"Initial Station","StationName":"Fixture Port","MarketID":18446744073709551615,"Items":[{"Name":"gold","MeanPrice":150,"BuyPrice":100,"Stock":10,"StockBracket":1,"SellPrice":90,"Demand":20,"DemandBracket":1}]}`, now.Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(dir, "Market.json"), []byte(market), 0600); err != nil {
		t.Fatal(err)
	}
	if !localQuote(r, "gold") {
		t.Fatal("local quote from the newest file's initial contents not recorded")
	}
	if got := r.outboundAfter(300 * time.Millisecond); got != 0 {
		t.Fatalf("outbound requests = %d", got)
	}
}

func localQuote(r *publicationRig, commodity string) bool {
	r.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		db, dbError := r.svc.History()
		if dbError != "" {
			r.t.Fatal(dbError)
		}
		quotes, err := db.GameplayMarketQuotes(r.t.Context(), "SYNTHETIC-A", commodity, time.Now().Add(2*time.Second), false, false)
		if err != nil {
			r.t.Fatal(err)
		}
		if len(quotes) == 1 {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}
