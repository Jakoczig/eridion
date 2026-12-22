package providers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/sidecar"
)

func withoutPublication(t *testing.T) {
	t.Helper()
	before := publicationEnabled
	publicationEnabled = false
	t.Cleanup(func() { publicationEnabled = before })
}

// The physical gameplay preview submits no journal-derived data: not live
// events, not work queued by a previously enabled profile, not retries. The
// stored consent is kept, reads still work, and nothing suppressed is sent
// when publication is restored later.
func TestPreviewPublicationBoundary(t *testing.T) {
	// 12 December (final round): the maintainer approved trust-model option
	// B, so the build allows publication, but only through owner-attested
	// live sessions (publication_session_test.go). This previously required
	// the build constant to be false. The fail-closed boundary below is still
	// checked with publication switched off.
	if !publicationApproved {
		t.Fatal("the build must carry the option B approval")
	}
	uploads, reads := 0, 0
	m, _ := testManager(t, func(r *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(r.Body)
		if r.URL.Host == "inara.cz" && strings.Contains(string(raw), "getCommanderProfile") {
			reads++
			if !strings.Contains(string(raw), `"appName":"ERIDION"`) {
				t.Fatalf("read lost the registered identity: %s", raw)
			}
			return reply(`{"header":{"eventStatus":200},"events":[{"eventStatus":200,"eventData":{"userID":555,"commanderName":"Fixture CMDR"}}]}`, 200), nil
		}
		uploads++
		return reply(``, 200), nil
	})
	if err := m.Configure("eddn", Config{Upload: true, Categories: []string{"travel"}}); err != nil {
		t.Fatal(err)
	}
	// A profile enabled before this build already holds queued work.
	m.Observe(event(t, jump), journal.Live)
	if len(m.states["eddn"].queue) != 1 {
		t.Fatal("fixture did not queue the previously authorized event")
	}
	withoutPublication(t)
	m.dispatch("eddn")
	m.Observe(event(t, strings.Replace(jump, `"Fixture"`, `"Fixture Second"`, 1)), journal.Live)
	m.dispatch("eddn")
	if uploads != 0 || len(m.states["eddn"].queue) != 0 {
		t.Fatalf("preview submitted or kept work: uploads=%d queue=%d", uploads, len(m.states["eddn"].queue))
	}
	for _, s := range m.Status() {
		switch s.Capability.ID {
		case "eddn":
			if s.PublicationAvailable || s.PublicationNotice != PublicationUnavailable || !s.Config.Upload || len(s.Config.Categories) != 1 {
				t.Fatalf("eddn status: %+v", s)
			}
		case "spansh":
			if !s.PublicationAvailable || s.PublicationNotice != "" {
				t.Fatalf("read-only provider marked unavailable: %+v", s)
			}
		}
	}
	// Consented reads keep working under the registered Inara identity.
	if err := m.SetCredential("inara", Credential{APIKey: "synthetic-key", Commander: "Fixture CMDR"}); err != nil {
		t.Fatal(err)
	}
	if err := m.Configure("inara", Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	if snapshot, err := m.Read(context.Background(), "inara", "profile", ""); err != nil || snapshot == nil || reads != 1 {
		t.Fatalf("consented read: reads=%d err=%v", reads, err)
	}
	// Restoring publication later sends nothing that was suppressed.
	publicationEnabled = true
	m.dispatch("eddn")
	if uploads != 0 {
		t.Fatalf("suppressed events submitted after publication was restored: %d", uploads)
	}
}

// Local station evidence does not depend on publication: a dock and Market
// marker in a file's initial contents (Replay for providers) plus a fresh,
// exactly matching sidecar record the local quote with uploads disabled, and
// the confirmed historical review refuses to queue anything.
func TestLocalStationEvidenceWithoutPublication(t *testing.T) {
	withoutPublication(t)
	db, err := history.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	calls := 0
	m := New(context.Background(), t.TempDir(), Options{RequireHistory: true, Manual: true, Vault: &testVault{}, Now: func() time.Time { return now },
		Client: &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) { calls++; return reply(``, 200), nil })}})
	defer m.Close()
	if err = m.AttachHistory(db, history.ProviderSeed{}); err != nil {
		t.Fatal(err)
	}
	src := journal.Source{ID: "local-station", Identity: "synthetic"}
	cp, _ := db.Resume(src)
	raws := []string{`{"event":"Fileheader","gameversion":"4.1","build":"fixture"}`, `{"event":"LoadGame","FID":"SYNTHETIC-A","Commander":"Fixture"}`,
		`{"event":"Location","StarSystem":"Fixture","SystemAddress":9007199254740993,"StarPos":[1,2,3]}`,
		`{"event":"Docked","timestamp":"2026-11-15T12:00:00Z","StarSystem":"Fixture","StationName":"Fixture Port","MarketID":18446744073709551615}`,
		`{"event":"Market","timestamp":"2026-11-15T12:00:00Z","MarketID":18446744073709551615}`}
	records := []journal.Record{}
	for i, raw := range raws {
		e, err := journal.ParseLine([]byte(raw), journal.SourcePosition{FileID: src.ID, Sequence: uint64(i + 1), Offset: int64(i * 200), Length: 200})
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, journal.Record{Event: e, Phase: journal.Live})
	}
	cp.Offset, cp.Sequence = int64(len(raws)*200), uint64(len(raws))
	if err = db.Commit(context.Background(), cp, records, nil); err != nil {
		t.Fatal(err)
	}
	m.PinAccount("SYNTHETIC-A")
	if err = m.ActivateAccount("SYNTHETIC-A", false); err != nil {
		t.Fatal(err)
	}
	if err = m.SetPublicationPolicy("SYNTHETIC-A", "Live"); err != nil {
		t.Fatal(err)
	}
	// Initial contents of a file: providers see Replay, never publishable.
	for _, r := range records[:3] {
		m.Observe(r.Event, journal.Replay)
	}
	if err = m.Configure("eddn", Config{Upload: true, Categories: []string{"commodities"}}); err != nil {
		t.Fatal(err)
	}
	for _, r := range records[3:] {
		m.Observe(r.Event, journal.Replay)
	}
	m.ObserveSidecar(sidecar.Change{Kind: "Market", Valid: true, Timestamp: now, Raw: json.RawMessage(`{"event":"Market","timestamp":"2026-11-15T12:00:00Z","StarSystem":"Fixture","StationName":"Fixture Port","MarketID":18446744073709551615,"Items":[{"Name":"gold","MeanPrice":150,"BuyPrice":100,"Stock":10,"StockBracket":1,"SellPrice":90,"Demand":20,"DemandBracket":1}]}`)})
	quotes, err := db.GameplayMarketQuotes(context.Background(), "SYNTHETIC-A", "gold", now.Add(2*time.Second), false, false)
	if err != nil || len(quotes) != 1 {
		t.Fatalf("local quote: %d %v", len(quotes), err)
	}
	m.dispatch("eddn")
	if calls != 0 || len(m.states["eddn"].queue) != 0 {
		t.Fatalf("local evidence caused submission: calls=%d queue=%d", calls, len(m.states["eddn"].queue))
	}
	_, err = m.Historical(context.Background(), HistorySelection{FID: "SYNTHETIC-A", Provider: "inara", Category: "travel", From: "2026-11-15T00:00:00Z", To: "2026-11-15T23:00:00Z", Acknowledge: true}, true)
	if err == nil || err.Error() != PublicationUnavailable || calls != 0 {
		t.Fatalf("historical confirmation in the preview: %v", err)
	}
}
