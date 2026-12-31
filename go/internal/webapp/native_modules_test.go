package webapp

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

// 13 December (maintainer): native modules are always available. An older
// profile whose records disabled every native module is upgraded, and the
// features work (BGS Tally, economy, fleet, itinerary, LandingPad), with
// exactly the same external requests (none: no provider consent) and the
// same game input (none: game input and Auto-target stay off) as a fresh
// profile. Every HTTP request, key, hold, paste and clipboard copy is
// recorded.
func TestNativeModulesUpgradeAddsNoRequestsOrInput(t *testing.T) {
	type outcome struct {
		requests, inputs, copies int64
	}
	run := func(t *testing.T, older bool) outcome {
		dir, profile := t.TempDir(), t.TempDir()
		start := time.Now().UTC().Add(-time.Minute)
		for _, line := range []string{
			`{"event":"Fileheader","timestamp":"` + stamp(start) + `","part":1,"gameversion":"4.5.0.0"}`,
			`{"event":"LoadGame","timestamp":"` + stamp(start) + `","FID":"SYNTHETIC-A","Commander":"Fixture","Ship":"explorer_nx","ShipID":8}`,
			`{"event":"Loadout","timestamp":"` + stamp(start) + `","Ship":"explorer_nx","ShipID":8,"Modules":[]}`,
			`{"event":"Location","timestamp":"` + stamp(start) + `","StarSystem":"Fixture Alpha","SystemAddress":9007199254740993,"StarPos":[0,0,0]}`,
		} {
			writeGameEvent(t, dir, line)
		}
		status := `{"timestamp":"` + stamp(start) + `","event":"Status","Flags":16777224,"Flags2":0,"Pips":[4,4,4],"GuiFocus":0,"Fuel":{"FuelMain":20.0,"FuelReservoir":0.5},"Cargo":0.0}`
		if err := os.WriteFile(filepath.Join(dir, "Status.json"), []byte(status), 0o600); err != nil {
			t.Fatal(err)
		}
		var requests, copies atomic.Int64
		counting := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
			requests.Add(1)
			return nil, http.ErrHandlerTimeout
		})}
		input := &recordedInput{}
		var mu sync.Mutex
		open := func() *Server {
			s, err := StartLocalWithOptions(context.Background(), fixtureFS(), Options{StorageDir: profile, JournalDir: dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true, LegacyTrial: true,
				Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond,
				ProviderOptions: providers.Options{Vault: &accountTestVault{}, Client: counting},
				CommunityClient: counting,
				GameInput:       func([]string) gamecontrol.Input { return input },
				GameRunning:     func() (bool, error) { return false, nil },
				CopyWaypoint:    func(string) error { mu.Lock(); defer mu.Unlock(); copies.Add(1); return nil }})
			if err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(fixtureReadyTimeout)
			for v := s.game.Snapshot(); v.ImportInProgress || v.CurrentSystem != "Fixture Alpha"; v = s.game.Snapshot() {
				if time.Now().After(deadline) {
					t.Fatal("journal replay not ready")
				}
				time.Sleep(5 * time.Millisecond)
			}
			return s
		}
		ctx := context.Background()
		if older {
			// The profile before this round: its records disable every
			// native module, and the native modules migration is not applied.
			s := open()
			if err := s.Close(ctx); err != nil {
				t.Fatal(err)
			}
			db, err := sql.Open("sqlite3", filepath.Join(profile, "daedalus.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			var tables int
			if err = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name='builtin_modules'").Scan(&tables); err != nil || tables != 0 {
				t.Fatalf("activation records after the newest migration: %d %v", tables, err)
			}
			values := []string{}
			for _, id := range history.NativeModules {
				values = append(values, "('"+id+"',0)")
			}
			for _, q := range []string{
				"CREATE TABLE builtin_modules(id TEXT PRIMARY KEY,enabled INTEGER NOT NULL)",
				"INSERT INTO builtin_modules VALUES" + strings.Join(values, ","),
				// The native modules migration is the newest one.
				"DELETE FROM schema_migrations WHERE version=(SELECT max(version) FROM schema_migrations)",
			} {
				if _, err = db.Exec(q); err != nil {
					t.Fatal(q, err)
				}
			}
			db.Close()
		}
		s := open()
		t.Cleanup(func() { _ = s.Close(ctx) })
		raw, _ := json.Marshal(map[string]any{"name": "Fixture route", "csv": "System Name,SystemAddress\nFixture Alpha,9007199254740993\nFixture Beta,9007199254740994\nFixture Gamma,9007199254740996\n"})
		if _, err := s.fieldRPC(ctx, "importGoItinerary", raw); err != nil {
			t.Fatal(err)
		}
		at := time.Now().UTC()
		for _, line := range []string{
			`{"event":"MissionCompleted","timestamp":"` + stamp(at) + `","MissionID":9,"Faction":"Home","Reward":100,"FactionEffects":[{"Faction":"A","Reputation":"+","Influence":[{"SystemAddress":9007199254740993,"Influence":"+"}]}]}`,
			`{"event":"MarketBuy","timestamp":"` + stamp(at) + `","MarketID":3228,"Type":"gold","Count":2,"BuyPrice":10,"TotalCost":20}`,
			`{"event":"ShipyardNew","timestamp":"` + stamp(at) + `","NewShipID":9,"ShipType":"asp"}`,
			`{"event":"FSDJump","timestamp":"` + stamp(at) + `","StarSystem":"Fixture Beta","SystemAddress":9007199254740994,"StarPos":[3,4,0]}`,
			`{"event":"DockingGranted","timestamp":"` + stamp(at) + `","StationName":"Fixture Port","StationType":"Coriolis","LandingPad":7}`,
		} {
			writeGameEvent(t, dir, line)
		}
		store, _ := s.game.History()
		deadline := time.Now().Add(10 * time.Second)
		for {
			tally, tallyErr := s.fieldRPC(ctx, "getGoBGSTally", json.RawMessage(`{}`))
			trades, _ := store.Operations(ctx, "SYNTHETIC-A", history.OperationQuery{Kind: "trades"})
			fleet, _ := store.Operations(ctx, "SYNTHETIC-A", history.OperationQuery{Kind: "fleet"})
			progress, _ := store.ItineraryProgress("SYNTHETIC-A")
			pad := s.game.LandingPad()
			rows, _ := tally.([]history.TallyRow)
			if tallyErr == nil && len(rows) > 0 && len(trades.Rows) > 0 && len(fleet.Rows) > 0 && progress.Plan.Next == 2 && pad.Pad == 7 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("native features unavailable: tally %d (%v), trades %d %q, fleet %d %q, itinerary next %d, pad %+v",
					len(rows), tallyErr, len(trades.Rows), trades.Notice, len(fleet.Rows), fleet.Notice, progress.Plan.Next, pad)
			}
			time.Sleep(20 * time.Millisecond)
		}
		if older {
			db, err := sql.Open("sqlite3", filepath.Join(profile, "daedalus.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			var tables int
			err = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name='builtin_modules'").Scan(&tables)
			db.Close()
			if err != nil || tables != 0 {
				t.Fatalf("the upgrade kept the activation records: %d %v", tables, err)
			}
		}
		for _, m := range store.BuiltinModules() {
			if !m.Enabled {
				t.Fatalf("%s listed as disabled", m.ID)
			}
		}
		// Background work (route enrichment, deferred checks) gets time to
		// act before the requests and inputs are counted.
		time.Sleep(time.Second)
		return outcome{requests: requests.Load(), inputs: int64(input.count()), copies: copies.Load()}
	}
	fresh := run(t, false)
	upgraded := run(t, true)
	if upgraded != fresh || fresh != (outcome{}) {
		t.Fatalf("fresh profile %+v, upgraded profile %+v: requests, game inputs and clipboard copies must be none in both", fresh, upgraded)
	}
}
