// Test-only fixture host. This separate command is never packaged with DAEDALUS.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/frontend"
	"github.com/Jakoczig/eridion/go/internal/gamecontrol"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"github.com/Jakoczig/eridion/go/internal/providers"
	"github.com/Jakoczig/eridion/go/internal/webapp"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

type legacyFeedTransport struct{}

func (legacyFeedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodGet || r.URL.Host != "cms.zaonce.net" {
		return nil, fmt.Errorf("unexpected legacy fixture request")
	}
	const article = `{"data":[{"id":"fixture-galnet","type":"node--galnet_article","attributes":{"title":"Fixture Galnet Bulletin","field_galnet_date":"01 Jan 3312","body":{"value":"<p>Synthetic Galnet article for the original reader.</p>"}}}]}`
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(article)), Header: make(http.Header)}, nil
}

type overlay struct {
	fs.FS
	reference string
}

func (o overlay) Open(name string) (fs.File, error) {
	if name == "__legacy-reference.html" && o.reference != "" {
		return os.Open(o.reference)
	}
	return o.FS.Open(name)
}

type fixtureTransport []byte

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "www.edsm.net" || r.Method != "GET" {
		return nil, fmt.Errorf("unexpected fixture request")
	}
	var data map[string]any
	decoder := json.NewDecoder(bytes.NewReader(f))
	decoder.UseNumber()
	if err := decoder.Decode(&data); err != nil {
		return nil, err
	}
	data["id"] = 77
	name := r.URL.Query().Get("systemName")
	if name != "Fixture Alpha" {
		data["name"] = name
		data["id64"] = uint64(9007199254740994)
		data["bodies"] = []any{map[string]any{"bodyId": 0, "name": name, "type": "Star", "subType": "M star"}}
	}
	if strings.HasSuffix(r.URL.Path, "/system") {
		data["coords"] = map[string]float64{"x": 3, "y": 4, "z": 0}
	}
	if strings.HasSuffix(r.URL.Path, "/stations") {
		delete(data, "id64")
	}
	raw, _ := json.Marshal(data)
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(raw))}, nil
}
func main() {
	fixture := flag.String("fixture", "", "explicit fabricated fixture directory")
	stage := flag.String("stage", "G2D", "G2C, G2D or G2E test stage")
	reference := flag.String("reference", "", "generated synthetic legacy reference HTML")
	communityFixture := flag.Bool("community-fixture", false, "explicit synthetic EDSM transport; never contacts provider")
	frontierFixture := flag.Bool("frontier-fixture", false, "Explicit synthetic, fixed-transport CAPI reference; never contacts provider")
	deferJournal := flag.Bool("defer-journal", false, "G2H synthetic startup without a known system")
	firstRun := flag.Bool("first-run", false, "start without a completed first-run setup (the launcher shows the setup screen)")
	flag.Parse()
	if *deferJournal && filepath.Base(*fixture) != "g2h" {
		panic("deferred journal requires G2H fixture")
	}
	if *fixture == "" || (*stage != "G2D" && *stage != "G2C" && *stage != "G2E") {
		panic("explicit synthetic fixture/stage required")
	}
	root, err := os.MkdirTemp("", "daedalus-visual-synthetic-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(root)
	// The physical regressions restart ERIDION with the same profile and
	// journal: the test owns that folder.
	// The 1.0.1 navigation regressions use the same simulated game.
	orbital := *stage == "G2E" && filepath.Base(*fixture) == "orbital"
	physical := *stage == "G2E" && filepath.Base(*fixture) == "g4i-physical" || orbital
	restarted := false
	if kept := os.Getenv("ERIDION_VISUAL_ROOT"); physical && filepath.IsAbs(kept) {
		root = kept
		_, err := os.Stat(filepath.Join(root, "journals", "Status.json"))
		restarted = err == nil
	}
	journalDir := filepath.Join(root, "journals")
	os.MkdirAll(journalDir, 0700)
	pairs := [][2]string{{"replay.jsonl", "Journal.20260101.01.log"}, {"NavRoute.json", "NavRoute.json"}}
	if *stage == "G2E" {
		pairs = append(pairs, [2]string{"Status.json", "Status.json"}, [2]string{"Cargo.json", "Cargo.json"})
	}
	if restarted {
		pairs = nil
	}
	if *firstRun && os.Getenv("ERIDION_FIRST_RUN_JOURNALS") == "none" {
		pairs = nil
	}
	for _, pair := range pairs {
		raw, err := os.ReadFile(filepath.Join(*fixture, pair[0]))
		if err != nil {
			panic(err)
		}
		if *deferJournal && pair[1] == "Journal.20260101.01.log" {
			raw = []byte(`{"timestamp":"2026-01-01T00:00:00Z","event":"Fileheader","gameversion":"synthetic"}` + "\n" + `{"timestamp":"2026-01-01T00:00:01Z","event":"LoadGame","FID":"SYNTHETIC-G2B","Commander":"PRIVATE_SYNTHETIC"}` + "\n")
		}
		if err = os.WriteFile(filepath.Join(journalDir, pair[1]), raw, 0600); err != nil {
			panic(err)
		}
	}
	assets, err := frontend.FS()
	if err != nil {
		panic(err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	ctx, deadline := context.WithTimeout(ctx, 5*time.Minute)
	defer deadline()
	var communityClient *http.Client
	if *communityFixture {
		if *stage != "G2E" || !(strings.HasSuffix(filepath.Clean(*fixture), "g2f") || strings.HasSuffix(filepath.Clean(*fixture), "g2g") || strings.HasSuffix(filepath.Clean(*fixture), "g2h")) {
			panic("community fixture requires explicit G2F synthetic directory")
		}
		raw, err := os.ReadFile(filepath.Join(*fixture, "EDSM.json"))
		if err != nil {
			panic(err)
		}
		communityClient = &http.Client{Transport: fixtureTransport(raw)}
		if err = privatefs.Write(filepath.Join(root, "profile"), "community.json", []byte(`{"enabled":true}`)); err != nil {
			panic(err)
		}
		seedEDSMReference(filepath.Join(root, "profile"))
	}
	var providerOptions providers.Options
	var frontierClock atomic.Int64
	if *frontierFixture {
		if *stage != "G2E" || filepath.Base(*fixture) != "g2l" {
			panic("Frontier fixture requires explicit G2L synthetic journal")
		}
		clockStart := time.Now()
		frontierClock.Store(clockStart.Unix())
		fixtureRoot, e := filepath.Abs(filepath.Join(*fixture, "../../..", "go/internal/providers/testdata"))
		if e != nil {
			panic(e)
		}
		providerOptions = frontierFixtureOptions(fixtureRoot, func() time.Time {
			if os.Getenv("ERIDION_VISUAL_G4D") == "1" {
				return time.Now().Add(time.Duration(frontierClock.Load()-clockStart.Unix()) * time.Second)
			}
			return time.Unix(frontierClock.Load(), 0)
		})
	}
	g4d := os.Getenv("ERIDION_VISUAL_G4D") == "1" && filepath.Base(*fixture) == "g2l"
	g4e := os.Getenv("ERIDION_VISUAL_G4E") == "1" && (filepath.Base(*fixture) == "g2g" || filepath.Base(*fixture) == "g2h")
	g4fSpansh := os.Getenv("ERIDION_VISUAL_G4F") == "1" && filepath.Base(*fixture) == "g2l"
	g4fExploration := os.Getenv("ERIDION_VISUAL_G4F_EXPLORATION") == "1" && *stage == "G2E" && filepath.Base(*fixture) == "g2e"
	g4gLAN := os.Getenv("ERIDION_VISUAL_G4G_LAN") == "1" && *stage == "G2E" && g4fSpansh
	var communityClock func() time.Time
	if g4fExploration {
		stub := &g4fAstronomyTransport{start: time.Now()}
		communityClient = &http.Client{Transport: stub}
		communityClock = stub.now
		if err := privatefs.Write(filepath.Join(root, "profile"), "community.json", []byte(`{"enabled":true}`)); err != nil {
			panic(err)
		}
		seedEDSMReference(filepath.Join(root, "profile"))
	}
	var edsm *orbitalCommunity
	var communitySpacing time.Duration
	if orbital {
		// The Go tests cover the real spacing; the windows need not wait for it.
		communitySpacing = 50 * time.Millisecond
		// Without this permission no lookup may leave the host at all.
		edsm = &orbitalCommunity{mode: "known"}
		communityClient = &http.Client{Transport: edsm}
		if !restarted && os.Getenv("ERIDION_VISUAL_EDSM") != "off" {
			if err := privatefs.Write(filepath.Join(root, "profile"), "community.json", []byte(`{"enabled":true}`)); err != nil {
				panic(err)
			}
			seedEDSMReference(filepath.Join(root, "profile"))
		}
	}
	// Game update 4.5: a Copperhead session for the main and paired displays.
	update45 := *stage == "G2E" && filepath.Base(*fixture) == "update45"
	legacyTrial := physical || update45 || g4fExploration || g4fSpansh || g4e || g4d || os.Getenv("ERIDION_VISUAL_G4A") == "1" && filepath.Base(*fixture) == "g2e"
	if legacyTrial && !*frontierFixture {
		providerOptions.Client = &http.Client{Transport: legacyFeedTransport{}}
	}
	if g4fSpansh {
		providerOptions.Client = &http.Client{Transport: &g4fSpanshTransport{}}
	}
	var game *physicalGame
	var gameInput func([]string) gamecontrol.Input
	var gameBindings func() (*os.Root, *os.Root)
	var copyWaypoint func(string) error
	var gameRunning func() (bool, error)
	if physical {
		providerOptions.Client = &http.Client{Transport: physicalSpansh{}}
		game = newPhysicalGame(journalDir)
		gameInput = func([]string) gamecontrol.Input { return game }
		gameBindings, copyWaypoint = physicalBindings(*fixture, root), game.copy
		gameRunning = func() (bool, error) { return false, nil }
	}
	options := webapp.Options{}
	var setup *firstRunFixture
	if *firstRun {
		setup = newFirstRun(root)
		providerOptions.Client, providerOptions.Vault = &http.Client{Transport: setup}, setup
		if gameRunning != nil {
			gameRunning = setup.gameRunning
		}
		if os.Getenv("ERIDION_FIRST_RUN_CONTROLS") == "none" {
			gameInput, gameBindings, gameRunning = nil, nil, nil
		}
		options.ChooseAvatar = func() ([]byte, error) {
			return os.ReadFile(filepath.Join("resources", "branding", "eridion-app-icon.png"))
		}
		options.DiscoverGame, options.ChooseFolder, options.NetworkCost, options.OpenAuthorization = setup.discover, setup.chooseFolder, setup.connection, setup.openAuthorization
	}
	// 21 December (clean installation): suites drive the launcher of a profile that is set up.
	if !*firstRun {
		if err := webapp.RecordFixtureSetup(filepath.Join(root, "profile")); err != nil {
			panic(err)
		}
	}
	// The diagnostic log behaves as in the native app (G4H).
	_ = diaglog.Init(filepath.Join(root, "profile"), false)
	defer diaglog.Close()
	diaglog.Info("app.start", "Synthetic visual fixture starting", "stage", *stage)
	updates := newUpdates()
	server, err := webapp.StartLocalWithOptions(ctx, overlay{assets, *reference}, webapp.Options{Updates: updates, OpenReleasePage: func() error { return updates.asked("release page") }, ChooseAvatar: options.ChooseAvatar, DiscoverGame: options.DiscoverGame, ChooseFolder: options.ChooseFolder, NetworkCost: options.NetworkCost, OpenAuthorization: options.OpenAuthorization, GameInput: gameInput, GameBindings: gameBindings, GameRunning: gameRunning, CopyWaypoint: copyWaypoint, LegacyTrial: legacyTrial, LANRemote: physical || update45 || g4fExploration || g4gLAN, FixtureWholeRoute: g4fExploration, FixtureCommander: *communityFixture || g4fExploration || orbital, CommunityAstronomySpacing: communitySpacing, CommunityNow: communityClock, ProviderOptions: providerOptions, CommunityClient: communityClient, StorageDir: filepath.Join(root, "profile"), EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: *stage == "G2D" || *stage == "G2E", EnableParity: *stage == "G2E", JournalDir: journalDir, PollInterval: 500 * time.Millisecond})
	if err != nil {
		panic(err)
	}
	if setup != nil {
		setup.mu.Lock()
		setup.url = server.URL()
		setup.mu.Unlock()
	}
	go func() {
		var marketAt string
		var g4dMarket []byte
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			if setup != nil && setup.command(scanner.Text()) || updates.command(scanner.Text()) {
				continue
			}
			if !legacyTrial && filepath.Base(*fixture) != "g2g" && filepath.Base(*fixture) != "g2h" && filepath.Base(*fixture) != "g2k" && filepath.Base(*fixture) != "g2l" {
				continue
			}
			kind := scanner.Text()
			if edsm != nil && edsm.command(kind) || game != nil && game.command(kind) {
				continue
			}
			if g4fExploration && writeG4FExploration(journalDir, kind) {
				continue
			}
			if (g4gLAN || legacyTrial && os.Getenv("ERIDION_VISUAL_G4F_LANDING") == "1" && filepath.Base(*fixture) == "g2e") && writeLandingFixture(journalDir, kind) {
				continue
			}
			if legacyTrial && os.Getenv("ERIDION_VISUAL_G4J") == "1" && filepath.Base(*fixture) == "g2e" && writeDisplayFixture(journalDir, kind) {
				continue
			}
			if g4e && strings.HasPrefix(kind, "g4e-") && writeG4EJournal(journalDir, kind) {
				continue
			}
			if g4d && (kind == "g4d-buy-market" || kind == "g4d-sell-market") {
				var e error
				if kind == "g4d-buy-market" {
					g4dMarket, e = markG4DMarket(journalDir, "Fixture Alpha", "Fixture Buy Port", 9007199254740993, 40, 35)
				} else {
					g4dMarket, e = markG4DMarket(journalDir, "Fixture Beta", "Fixture Sell Port", 9007199254740994, 80, 70)
				}
				if e != nil {
					panic(e)
				}
				continue
			}
			if g4d && kind == "g4d-market-file" && g4dMarket != nil {
				if err := os.WriteFile(filepath.Join(journalDir, "Market.json"), g4dMarket, 0600); err != nil {
					panic(err)
				}
				g4dMarket = nil
				continue
			}
			if *frontierFixture && kind == "frontier-tick" {
				frontierClock.Add(61)
				fmt.Println("FRONTIER_TICKED")
				continue
			}
			if filepath.Base(*fixture) == "g2l" && kind == "accounts-other-session" {
				f, err := os.OpenFile(filepath.Join(journalDir, "Journal.20260101.01.log"), os.O_APPEND|os.O_WRONLY, 0600)
				if err != nil {
					panic(err)
				}
				for _, row := range []map[string]any{{"event": "LoadGame", "FID": "SYNTHETIC-OTHER", "Commander": "Other Fixture Commander"}, {"event": "Location", "StarSystem": "Other Account System", "SystemAddress": uint64(7001)}} {
					row["timestamp"] = time.Now().UTC().Format(time.RFC3339Nano)
					raw, _ := json.Marshal(row)
					if _, err = f.Write(append(raw, '\n')); err != nil {
						panic(err)
					}
				}
				f.Close()
				continue
			}
			if filepath.Base(*fixture) == "g2l" && kind == "operations-goals-empty" {
				raw, _ := json.Marshal(map[string]any{"event": "CommunityGoal", "timestamp": time.Now().UTC().Format(time.RFC3339Nano), "CurrentGoals": []any{}})
				f, err := os.OpenFile(filepath.Join(journalDir, "Journal.20260101.01.log"), os.O_APPEND|os.O_WRONLY, 0600)
				if err != nil {
					panic(err)
				}
				if _, err = f.Write(append(raw, '\n')); err != nil {
					panic(err)
				}
				f.Close()
				continue
			}
			if filepath.Base(*fixture) == "g2l" && kind == "operations-dock" {
				marketAt = time.Now().UTC().Format(time.RFC3339Nano)
				f, err := os.OpenFile(filepath.Join(journalDir, "Journal.20260101.01.log"), os.O_APPEND|os.O_WRONLY, 0600)
				if err != nil {
					panic(err)
				}
				for _, row := range []map[string]any{{"event": "Location", "StarSystem": "Fixture Alpha", "SystemAddress": uint64(9007199254740993)}, {"event": "Docked", "MarketID": uint64(9007199254740993), "StationName": "Fixture Port", "StarSystem": "Fixture Alpha"}, {"event": "Market", "MarketID": uint64(9007199254740993), "StationName": "Fixture Port", "StarSystem": "Fixture Alpha"}} {
					row["timestamp"] = marketAt
					raw, _ := json.Marshal(row)
					if _, err = f.Write(append(raw, '\n')); err != nil {
						panic(err)
					}
				}
				f.Close()
				continue
			}
			if filepath.Base(*fixture) == "g2l" && kind == "operations-market" && marketAt != "" {
				raw, _ := json.Marshal(map[string]any{"event": "Market", "timestamp": marketAt, "MarketID": uint64(9007199254740993), "StationName": "Fixture Port", "StarSystem": "Fixture Alpha", "Items": []any{map[string]any{"Name": "gold", "BuyPrice": 100, "SellPrice": 90, "Stock": 50, "Demand": 100}}})
				if err := os.WriteFile(filepath.Join(journalDir, "Market.json"), raw, 0600); err != nil {
					panic(err)
				}
				continue
			}

			if filepath.Base(*fixture) == "g2k" && (kind == "status-stowed" || kind == "status-deployed") {
				flags := 16777216
				if kind == "status-deployed" {
					flags |= 64
				}
				at := time.Now().UTC().Format(time.RFC3339Nano)
				raw, _ := json.Marshal(map[string]any{"event": "Status", "timestamp": at, "Flags": flags, "Fuel": map[string]any{"FuelMain": time.Now().UnixNano() % 20, "FuelReservoir": 0.5}, "Cargo": 1})
				if err := os.WriteFile(filepath.Join(journalDir, "Status.json"), raw, 0600); err != nil {
					panic(err)
				}
				fmt.Println("STATUS_WRITTEN=" + at)
				continue
			}
			if kind == "charge" || kind == "cancel-charge" {
				// Synthetic Status: main ship with the FSD charging for a
				// hyperspace jump (Flags FSDCharging plus Flags2
				// FSDHyperdriveCharging), the navigation context's charge input.
				at := time.Now().UTC().Format(time.RFC3339Nano)
				flags, flags2 := 16777216, 0
				if kind == "charge" {
					flags, flags2 = flags|131072, 524288
				}
				raw, _ := json.Marshal(map[string]any{"event": "Status", "timestamp": at, "Flags": flags, "Flags2": flags2, "Fuel": map[string]any{"FuelMain": 16, "FuelReservoir": 0.5}, "Cargo": 0})
				if err := os.WriteFile(filepath.Join(journalDir, "Status.json"), raw, 0600); err != nil {
					panic(err)
				}
				fmt.Println("STATUS_WRITTEN=" + at)
				continue
			}
			if kind == "bio-surface" && os.Getenv("ERIDION_VISUAL_G4A") == "1" {
				at := time.Now().UTC().Format(time.RFC3339Nano)
				raw, _ := json.Marshal(map[string]any{"event": "Status", "timestamp": at, "Flags": 2097152, "Flags2": 1,
					"BodyName": "Fixture Alpha 1", "Latitude": 24.0, "Longitude": 10.0, "PlanetRadius": 1000000})
				if err := os.WriteFile(filepath.Join(journalDir, "Status.json"), raw, 0600); err != nil {
					panic(err)
				}
				continue
			}
			if kind == "load" && *deferJournal {
				raw, err := os.ReadFile(filepath.Join(*fixture, "replay.jsonl"))
				if err != nil {
					panic(err)
				}
				f, err := os.OpenFile(filepath.Join(journalDir, "Journal.20260101.01.log"), os.O_WRONLY|os.O_APPEND, 0600)
				if err != nil {
					panic(err)
				}
				_, err = f.Write(append(raw, '\n'))
				f.Close()
				if err != nil {
					panic(err)
				}
				continue
			}
			at := time.Now().UTC().Format(time.RFC3339Nano)
			var e any
			if kind == "approach-body" && os.Getenv("ERIDION_VISUAL_G4A") == "1" {
				e = map[string]any{"event": "ApproachBody", "timestamp": at, "SystemAddress": uint64(9007199254740993), "Body": "Fixture Alpha 1", "BodyID": uint64(9007199254740997)}
			} else if kind == "leave-body" && os.Getenv("ERIDION_VISUAL_G4A") == "1" {
				e = map[string]any{"event": "LeaveBody", "timestamp": at, "SystemAddress": uint64(9007199254740993), "Body": "Fixture Alpha 1", "BodyID": uint64(9007199254740997)}
			} else if kind == "prospect-platinum" && os.Getenv("ERIDION_VISUAL_G4A") == "1" {
				e = map[string]any{"event": "ProspectedAsteroid", "timestamp": at, "Content": "High", "Remaining": 90,
					"Materials": []map[string]any{{"Name": "platinum", "Name_Localised": "Platinum", "Proportion": 32.5}}}
			} else if kind == "survey-ring" && os.Getenv("ERIDION_VISUAL_G4A") == "1" {
				e = map[string]any{"event": "SAASignalsFound", "timestamp": at, "SystemAddress": uint64(9007199254740993), "BodyID": 29, "BodyName": "Fixture Alpha 1 Ring",
					"Signals": []map[string]any{{"Type": "Platinum", "Count": 2}}}
			} else if kind == "sell-exploration" && os.Getenv("ERIDION_VISUAL_G4A") == "1" {
				e = map[string]any{"event": "SellExplorationData", "timestamp": at, "Systems": []string{"Fixture Alpha"}, "TotalEarnings": 1800}
			} else if kind == "collect-iron" && os.Getenv("ERIDION_VISUAL_G4A") == "1" {
				e = map[string]any{"event": "MaterialCollected", "timestamp": at, "Category": "Raw", "Name": "iron", "Count": 2}
			} else if kind == "empty-system" {
				e = map[string]any{"event": "Location", "timestamp": at, "StarSystem": "Fixture Empty", "SystemAddress": uint64(9007199254740995)}
			} else if kind == "clear-route" {
				e = map[string]any{"event": "NavRouteClear", "timestamp": at}
			} else if kind == "jump" {
				e = map[string]any{"event": "StartJump", "JumpType": "Hyperspace", "timestamp": at, "StarSystem": "Fixture Beta", "SystemAddress": uint64(9007199254740994)}
			} else if kind == "arrival" {
				e = map[string]any{"event": "FSDJump", "timestamp": at, "StarSystem": "Fixture Alpha", "SystemAddress": uint64(9007199254740993), "StarPos": []int{3, 4, 5}}
			} else if kind == "arrival-scan" {
				// The arrival star's automatic scan, the first body Scan after
				// an arrival (G4I exploration auto-switch).
				e = map[string]any{"event": "Scan", "timestamp": at, "ScanType": "AutoScan", "BodyName": "Fixture Alpha", "BodyID": 0, "StarSystem": "Fixture Alpha", "SystemAddress": uint64(9007199254740993), "DistanceFromArrivalLS": 0, "StarType": "G"}
			}
			if update45 && kind == "second-ship" {
				// Another ship of the commander, with a cannon.
				e = map[string]any{"event": "Loadout", "timestamp": at, "Ship": "python", "ShipID": 22, "ShipName": "Second Fixture", "ShipIdent": "FX-22",
					"Modules": []map[string]any{{"Slot": "LargeHardpoint1", "Item": "hpt_cannon_gimbal_large", "On": true, "Priority": 0, "Health": 1.0}}}
			}
			if e != nil {
				raw, _ := json.Marshal(e)
				f, err := os.OpenFile(filepath.Join(journalDir, "Journal.20260101.01.log"), os.O_WRONLY|os.O_APPEND, 0600)
				if err == nil {
					_, _ = f.Write(append(raw, '\n'))
					_ = f.Close()
				}
			}
		}
		cancel()
	}()
	fmt.Println("VISUAL_FIXTURE_URL=" + server.URL())
	<-ctx.Done()
	closeCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	if err := server.Close(closeCtx); err != nil {
		panic(err)
	}
}

// seedEDSMReference: since 19 December the system map's EDSM lookups follow
// EDSM public reference's Read permission, which belongs to a commander. The
// EDSM fixtures give it to their commander (SYNTHETIC-G2B), chosen as the
// default, beside the old map switch (community.json) they always wrote.
func seedEDSMReference(profile string) {
	account := sha256.Sum256([]byte("SYNTHETIC-G2B"))
	if err := privatefs.Write(profile, "accounts-v1.json", []byte(`{"version":2,"multiple":false,"selected":"","defaultFID":"SYNTHETIC-G2B"}`)); err != nil {
		panic(err)
	}
	if err := privatefs.Write(profile, "providers.json", []byte(`{"activeAccount":"`+hex.EncodeToString(account[:])+`","providers":{"edsm-reference":{"read":true}}}`)); err != nil {
		panic(err)
	}
}
