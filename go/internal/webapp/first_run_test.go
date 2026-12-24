package webapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/gameinstall"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/netcost"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

type setupView struct {
	Completed        bool     `json:"completed"`
	Profile          string   `json:"profile"`
	ExistingSettings []string `json:"existingSettings"`
	Notice           string   `json:"notice"`
	Step             string   `json:"step"`
	Tested           []string `json:"tested"`
	Proposals        []string `json:"proposals"`
	Checks           struct{ Game, Journal, Commanders string }
}

// setupRig is a host with a synthetic journal, installation and transport.
type setupRig struct {
	t              *testing.T
	s              *Server
	profile, dir   string
	mu             sync.Mutex
	hosts          []string
	install        func(context.Context, gameinstall.Result) gameinstall.Result
	folder         string // what the native dialog returns
	cost           netcost.State
	discoveryRoots string // Saved Games for the automatic journal discovery
	updates        Updates
}

const (
	setupHeader = `{"event":"Fileheader","timestamp":"2026-12-16T10:00:00Z","part":1,"gameversion":"4.5.0.1","build":"r337574/r0 "}`
	setupLoad   = `{"event":"LoadGame","timestamp":"2026-12-16T10:00:01Z","FID":"SYNTHETIC-W","Commander":"Fixture Writer","Odyssey":true}`
	setupEnd    = `{"event":"Shutdown","timestamp":"2026-12-16T11:00:00Z"}`
)

func newSetupRig(t *testing.T, events ...string) *setupRig {
	t.Helper()
	r := &setupRig{t: t, profile: t.TempDir(), dir: t.TempDir(), cost: netcost.Unknown}
	r.install = func(context.Context, gameinstall.Result) gameinstall.Result {
		return gameinstall.Result{State: gameinstall.Verified, Dir: r.dir, Source: "steam"}
	}
	for _, e := range events {
		writeGameEvent(t, r.dir, e)
	}
	return r
}

func (r *setupRig) start() *Server {
	r.t.Helper()
	transport := transportFunc(func(req *http.Request) (*http.Response, error) {
		r.mu.Lock()
		r.hosts = append(r.hosts, req.URL.Host)
		r.mu.Unlock()
		return nil, errors.New("no network in this test")
	})
	options := Options{Updates: r.updates, StorageDir: r.profile, JournalDir: r.dir, EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true,
		Discovery: journal.DiscoveryOptions{Roots: []string{}, SavedGames: r.discoveryRoots}, PollInterval: 5 * time.Millisecond,
		CommunityClient: &http.Client{Transport: transport},
		ProviderOptions: providers.Options{Vault: &accountTestVault{}, Manual: true, Client: &http.Client{Transport: transport}},
		ChooseFolder:    func(string) (string, error) { r.mu.Lock(); defer r.mu.Unlock(); return r.folder, nil },
		DiscoverGame: func(ctx context.Context, known gameinstall.Result) gameinstall.Result {
			return r.install(ctx, known)
		},
		NetworkCost: func() netcost.State { r.mu.Lock(); defer r.mu.Unlock(); return r.cost }, NetworkCostInterval: 5 * time.Millisecond}
	s, err := StartLocalWithOptions(context.Background(), fixtureFS(), options)
	if err != nil {
		r.t.Fatal(err)
	}
	r.s = s
	r.t.Cleanup(func() { s.Close(context.Background()) })
	return s
}

func (r *setupRig) call(name string, message any) (setupView, string) {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	reply := rpcWithMessage(r.t, ctx, dialScoped(r.t, r.s, "launcher"), name, message)
	var v setupView
	var failure string
	_ = json.Unmarshal(reply["error"], &failure)
	_ = json.Unmarshal(reply["message"], &v)
	return v, failure
}

func (r *setupRig) wait(what string, ok func(setupView) bool) setupView {
	r.t.Helper()
	deadline := time.Now().Add(fixtureReadyTimeout)
	// Each question opens a session, and the host allows 128: a slow machine
	// is asked less and less often.
	for pause := 5 * time.Millisecond; ; pause = min(pause*5/4, 300*time.Millisecond) {
		v, failure := r.call("getGoSetup", map[string]any{})
		if failure == "" && ok(v) {
			return v
		}
		if time.Now().After(deadline) {
			r.t.Fatalf("%s: %+v %s", what, v, failure)
		}
		time.Sleep(pause)
	}
}

func ready(v setupView) bool {
	return v.Checks.Game == "verified" && v.Checks.Journal == "verified" && v.Checks.Commanders == "found"
}

// 21 December (clean-installation physical test), 22 December (approved
// design): a partly reset profile keeps its settings; nothing is enabled by
// the setup itself; the setup resumes where it stopped; completion checks
// only the services the owner allowed and survives a restart. (Changed by
// mandate: the page's own confirmations were replaced by the host's checks.)
func TestFirstRunSetupKeepsSettingsAndChecksOnlyAllowedServices(t *testing.T) {
	r := newSetupRig(t, setupHeader, setupLoad, setupEnd)
	accounts := []byte(`{"version":2,"multiple":false,"selected":"","defaultFID":"SYNTHETIC-W"}`)
	if err := privatefs.Write(r.profile, "accounts-v1.json", accounts); err != nil {
		t.Fatal(err)
	}
	s := r.start()
	v := r.wait("checks", ready)
	if v.Completed || v.Profile != "existing" || !slices.Contains(v.ExistingSettings, "accounts-v1.json") {
		t.Fatalf("partly reset profile: %+v", v)
	}
	for _, d := range s.providers.Diagnostics() {
		if d.ReadConsent || d.UploadConsent {
			t.Fatalf("%s allowed before the owner chose it", d.ID)
		}
	}
	if raw, _ := privatefs.Read(r.profile, "accounts-v1.json"); !bytes.Equal(raw, accounts) {
		t.Fatalf("the commander choice changed: %s", raw)
	}
	deadline := time.Now().Add(fixtureReadyTimeout)
	for s.edsmDB.Load() == nil {
		if time.Now().After(deadline) {
			t.Fatal("history not ready")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := s.providers.ActivateAccount("SYNTHETIC-W", false); err != nil {
		t.Fatal(err)
	}
	if err := s.providers.Configure("spansh", providers.Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	// Interrupted at a service page: closed and started again.
	if _, failure := r.call("setGoSetupStep", map[string]any{"step": "service:edastro"}); failure != "" {
		t.Fatal(failure)
	}
	if _, failure := r.call("setGoSetupStep", map[string]any{"step": "../setup"}); failure == "" {
		t.Fatal("an unknown step was accepted")
	}
	s.Close(context.Background())
	s = r.start()
	if v = r.wait("resumed", ready); v.Completed || v.Step != "service:edastro" {
		t.Fatalf("resumed: %+v", v)
	}
	deadline = time.Now().Add(fixtureReadyTimeout)
	for !s.providers.ReadConsent("spansh") { // restored with the history
		if time.Now().After(deadline) {
			t.Fatal("the choice made before the interruption was lost")
		}
		time.Sleep(5 * time.Millisecond)
	}
	for _, d := range s.providers.Diagnostics() {
		if d.ID != "spansh" && d.ReadConsent || d.UploadConsent {
			t.Fatalf("%s allowed by the interruption", d.ID)
		}
	}
	// The Galaxy Map question is still open.
	if _, failure := r.call("completeGoSetup", map[string]any{}); !strings.Contains(failure, "Galaxy Map") {
		t.Fatalf("completed without the Galaxy Map choice: %q", failure)
	}
	if _, failure := r.call("setGoSetupGalaxy", map[string]any{"enabled": false}); failure != "" {
		t.Fatal(failure)
	}
	if _, failure := r.call("completeGoSetup", map[string]any{"everything": true}); failure == "" {
		t.Fatal("unknown fields accepted")
	}
	// Every request of both runs so far went to the one allowed service (the
	// check after the setup may wait for its request slot, which the check at
	// the second start already used).
	v, failure := r.call("completeGoSetup", map[string]any{})
	if failure != "" || !v.Completed || !slices.Equal(v.Tested, []string{"spansh"}) {
		t.Fatalf("finished: %+v %s", v, failure)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		r.mu.Lock()
		seen := slices.Clone(r.hosts)
		r.mu.Unlock()
		if len(seen) > 0 {
			if slices.ContainsFunc(seen, func(h string) bool { return h != "spansh.co.uk" }) {
				t.Fatalf("a service the owner did not allow was contacted: %v", seen)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the allowed service was not checked after setup")
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.Close(context.Background())

	s = r.start()
	if v, _ := r.call("getGoSetup", map[string]any{}); !v.Completed || v.Step != "" {
		t.Fatalf("after restart: %+v", v)
	}
	// A damaged record asks again and keeps everything else.
	if err := privatefs.Write(r.profile, setupFile, []byte("{")); err != nil {
		t.Fatal(err)
	}
	if v, _ := r.call("getGoSetup", map[string]any{}); v.Completed || v.Notice == "" {
		t.Fatalf("damaged record: %+v", v)
	}
	deadline = time.Now().Add(fixtureReadyTimeout)
	for !s.providers.ReadConsent("spansh") { // restored with the history
		if time.Now().After(deadline) {
			t.Fatal("a permission was lost with the setup record")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Slow, failed and empty checks stay apart, and none of them completes the
// setup.
func TestFirstRunDiscoveryIsTruthful(t *testing.T) {
	r := newSetupRig(t, setupHeader, setupLoad)
	release := make(chan gameinstall.Result)
	r.install = func(ctx context.Context, _ gameinstall.Result) gameinstall.Result {
		select {
		case v := <-release:
			return v
		case <-ctx.Done():
			return gameinstall.Result{State: gameinstall.Failed}
		}
	}
	r.start()
	v := r.wait("commander read", func(v setupView) bool { return v.Checks.Commanders == "found" })
	if v.Profile != "new" && v.Profile != "existing" || v.Checks.Game != "checking" || v.Checks.Journal != "checking" {
		t.Fatalf("slow discovery: %+v", v)
	}
	if _, failure := r.call("completeGoSetup", map[string]any{}); !strings.Contains(failure, "still checking") {
		t.Fatalf("completed during the check: %q", failure)
	}
	release <- gameinstall.Result{State: gameinstall.Failed}
	r.wait("failed", func(v setupView) bool { return v.Checks.Game == "failed" && v.Checks.Journal == "verified" })
	if _, failure := r.call("completeGoSetup", map[string]any{}); !strings.Contains(failure, "not been located") {
		t.Fatalf("%q", failure)
	}
	if v, _ := r.call("checkGoSetup", map[string]any{}); v.Checks.Game != "checking" {
		t.Fatalf("checked again: %+v", v)
	}
	release <- gameinstall.Result{State: gameinstall.NotFound}
	// Valid journals alone do not prove an installation.
	r.wait("not found", func(v setupView) bool { return v.Checks.Game == "not_found" && v.Checks.Journal == "verified" })

	// Locating it by hand: cancel, a wrong folder, then the game.
	r.install = func(_ context.Context, known gameinstall.Result) gameinstall.Result {
		if dir, err := gameinstall.Verify(known.Dir); err == nil {
			return gameinstall.Result{State: gameinstall.Verified, Dir: dir, Source: known.Source}
		}
		return gameinstall.Result{State: gameinstall.NotFound}
	}
	if v, failure := r.call("chooseGoGameFolder", map[string]any{}); failure != "" || v.Checks.Game != "not_found" {
		t.Fatalf("cancelled: %+v %q", v, failure)
	}
	set := func(dir string) { r.mu.Lock(); r.folder = dir; r.mu.Unlock() }
	set(t.TempDir())
	if _, failure := r.call("chooseGoGameFolder", map[string]any{}); !strings.Contains(failure, "not found in this folder") {
		t.Fatalf("wrong folder: %q", failure)
	}
	game := t.TempDir()
	product := filepath.Join(game, "Products", "elite-dangerous-odyssey-64")
	if err := os.MkdirAll(product, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(product, "EliteDangerous64.exe"), []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	set(product)
	if _, failure := r.call("chooseGoGameFolder", map[string]any{}); failure != "" {
		t.Fatal(failure)
	}
	r.wait("located", func(v setupView) bool { return v.Checks.Game == "verified" })
	if known := gameinstall.Load(r.profile); known.Dir != game || known.Source != "manual" {
		t.Fatalf("kept %+v", known)
	}
	if !slices.Contains(r.s.gameInstallations(), game) {
		t.Fatal("game controls do not know the located installation")
	}
}

// The journal folder: a folder without journals is refused, a real one is
// accepted, and a missing commander is not a completed scan's invention.
func TestFirstRunJournalFolderAndCommander(t *testing.T) {
	r := newSetupRig(t)
	r.dir = "" // automatic discovery finds nothing
	r.discoveryRoots = t.TempDir()
	r.start()
	r.wait("no journal", func(v setupView) bool { return v.Checks.Journal == "not_found" && v.Checks.Commanders == "none" })
	owner := ownerClient(t, r.s)
	choose := func(dir string) (int, string) {
		raw, _ := json.Marshal(map[string]any{"action": "selectDir", "directory": dir})
		req, _ := http.NewRequest("POST", r.s.URL()+"/owner/journal", bytes.NewReader(raw))
		req.Header.Set("Origin", r.s.URL())
		req.Header.Set("X-Eridion-Scope", "launcher")
		res, err := owner.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body)
	}
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "Journal.2026-12-16T100000.01.log"), []byte("not a journal\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if status, body := choose(folder); status != 400 || !strings.Contains(body, "no Elite Dangerous journal files") {
		t.Fatalf("%d %s", status, body)
	}
	if saved, _ := journal.LoadOverride(r.profile); saved != "" {
		t.Fatal("an invalid folder was saved")
	}
	// The dialog's folder is only shown; Continue saves it.
	var picked struct {
		Directory, Error string
		Valid            bool
	}
	r.mu.Lock()
	r.folder = folder
	r.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	reply := rpcWithMessage(t, ctx, dialScoped(t, r.s, "launcher"), "chooseGoJournalFolder", map[string]any{})
	if json.Unmarshal(reply["message"], &picked) != nil || picked.Directory != folder || picked.Valid || picked.Error == "" {
		t.Fatalf("%+v %s", picked, reply["error"])
	}
	// A real journal of a session without a commander (main menu only).
	real := t.TempDir()
	writeGameEvent(t, real, setupHeader)
	if status, body := choose(real); status != 200 {
		t.Fatalf("%d %s", status, body)
	}
	if _, failure := r.call("checkGoSetup", map[string]any{}); failure != "" {
		t.Fatal(failure)
	}
	r.wait("journal without a commander", func(v setupView) bool { return v.Checks.Journal == "verified" && v.Checks.Commanders == "none" })
	if _, failure := r.call("completeGoSetup", map[string]any{}); !strings.Contains(failure, "commander") {
		t.Fatalf("%q", failure)
	}
	writeGameEvent(t, real, setupLoad)
	r.wait("commander", ready)
}

// Several commanders: none is chosen by the setup, multi-commander mode
// stays off, and one explicit choice resolves it.
func TestFirstRunSeveralCommandersNeedAChoice(t *testing.T) {
	r := newSetupRig(t, setupHeader, setupLoad, setupEnd,
		`{"event":"LoadGame","timestamp":"2026-12-16T12:00:01Z","FID":"SYNTHETIC-X","Commander":"Fixture Second","Odyssey":true}`)
	s := r.start()
	r.wait("commanders", ready)
	if _, failure := r.call("setGoSetupGalaxy", map[string]any{"enabled": false}); failure != "" {
		t.Fatal(failure)
	}
	if _, failure := r.call("completeGoSetup", map[string]any{}); !strings.Contains(failure, "Choose your commander") {
		t.Fatalf("completed without a choice: %q", failure)
	}
	if a := s.game.Accounts(); a.Default != "" || a.Multiple {
		t.Fatalf("chosen on the player's behalf: %+v", a)
	}
	if _, failure := r.call("setGoAccounts", map[string]any{"multiple": false, "selected": "", "default": "SYNTHETIC-W"}); failure != "" {
		t.Fatal(failure)
	}
	if a := s.game.Accounts(); a.Default != "SYNTHETIC-W" || a.Multiple {
		t.Fatalf("%+v", a)
	}
	if v, failure := r.call("completeGoSetup", map[string]any{}); failure != "" || !v.Completed {
		t.Fatalf("%+v %q", v, failure)
	}
}

// No map data is configured or downloaded before the Galaxy Map answer;
// afterwards the pause follows the connection the system reports.
func TestMapsWaitForTheFirstLaunchChoice(t *testing.T) {
	r := newSetupRig(t, setupHeader, setupLoad)
	s := r.start()
	r.wait("checks", ready)
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatalf("%s: %+v %+v", what, s.atlas.Status(), s.spatial.Status())
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	cost := func(v netcost.State) { r.mu.Lock(); r.cost = v; r.mu.Unlock() }
	cost(netcost.Metered)
	waitFor("reading", func() bool { return s.atlas.Status().Connection == netcost.Metered })
	if a, p := s.atlas.Status(), s.spatial.Status(); !s.mapsAwaitChoice() || a.Details || a.Automatic || a.Busy || p.Downloads || p.Automatic || p.Busy {
		t.Fatalf("map data before the answer: %+v %+v", a, p)
	}
	if _, failure := r.call("setGoSetupGalaxy", map[string]any{}); failure == "" {
		t.Fatal("an empty answer was accepted")
	}
	if _, failure := r.call("setGoSetupGalaxy", map[string]any{"enabled": true}); failure != "" {
		t.Fatal(failure)
	}
	waitFor("enabled", func() bool {
		a, p := s.atlas.Status(), s.spatial.Status()
		return !a.Disabled && a.Details && a.Automatic && a.Metered && a.Paused && p.Downloads && p.Automatic && p.Metered && p.Paused
	})
	if p := s.spatial.Status(); p.OfflineWanted {
		t.Fatal("the setup asked for the full offline atlas")
	}
	// Unknown cost: said so, and only the owner's override lets it run. The
	// automatic checks are off here so nothing contacts the map server.
	a, p := s.atlas.Status().Preferences, s.spatial.Status().SpatialPreferences
	a.Automatic, p.Automatic = false, false
	if s.atlas.Configure(a) != nil || s.spatial.Configure(p) != nil {
		t.Fatal("configure")
	}
	cost(netcost.Unknown)
	waitFor("unknown", func() bool {
		return s.atlas.Status().Connection == netcost.Unknown && s.atlas.Status().Paused && s.spatial.Status().Paused
	})
	s.companion.mu.Lock()
	c := s.companion.config
	s.companion.mu.Unlock()
	c.MapsUnknownCost = true
	raw, _ := json.Marshal(c)
	if err := s.saveDisplayConfig(raw); err != nil {
		t.Fatal(err)
	}
	waitFor("override", func() bool { return !s.atlas.Status().Paused && !s.spatial.Status().Paused })
	cost(netcost.Metered)
	waitFor("the override never covers a metered connection", func() bool { return s.atlas.Status().Paused && s.spatial.Status().Paused })
	cost(netcost.Unmetered)
	waitFor("unmetered", func() bool { return !s.atlas.Status().Paused && !s.spatial.Status().Paused })
	// Declining stops both paths and deletes nothing.
	if _, failure := r.call("setGoSetupGalaxy", map[string]any{"enabled": false}); failure != "" {
		t.Fatal(failure)
	}
	waitFor("declined", func() bool { return s.atlas.Status().Disabled && !s.spatial.Status().Downloads })
}

// 22 December (final polish): a genuinely new profile is proposed every
// available service. A proposal allows nothing; a service the owner answered
// is never proposed again to that commander, also after an interruption or a
// completed setup.
func TestNewProfileProposesAndNeverGrants(t *testing.T) {
	r := newSetupRig(t, setupHeader, setupLoad, setupEnd,
		`{"event":"LoadGame","timestamp":"2026-12-16T12:00:01Z","FID":"SYNTHETIC-X","Commander":"Fixture Second","Odyssey":true}`)
	s := r.start()
	if v := r.wait("commanders", ready); len(v.Proposals) != 0 {
		t.Fatalf("proposed before a commander was chosen: %v", v.Proposals)
	}
	if _, failure := r.call("setGoSetupStep", map[string]any{"step": "service:eddn", "decided": true}); !strings.Contains(failure, "Choose your commander") {
		t.Fatalf("answered for nobody: %q", failure)
	}
	choose := func(fid string) {
		t.Helper()
		if _, failure := r.call("setGoAccounts", map[string]any{"multiple": false, "selected": "", "default": fid}); failure != "" {
			t.Fatal(failure)
		}
	}
	choose("SYNTHETIC-W")
	available := []string{}
	for _, v := range s.providers.Status() {
		if v.Capability.Gate == "" {
			available = append(available, v.Capability.ID)
		}
	}
	v := r.wait("proposals", func(v setupView) bool { return len(v.Proposals) > 0 })
	if !slices.Equal(v.Proposals, available) || !slices.Contains(available, "eddn") {
		t.Fatalf("proposed %v of %v", v.Proposals, available)
	}
	none := func() {
		t.Helper()
		for _, d := range s.providers.Diagnostics() {
			if d.ReadConsent || d.UploadConsent {
				t.Fatalf("%s was allowed by a proposal", d.ID)
			}
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if len(r.hosts) != 0 {
			t.Fatalf("contacted: %v", r.hosts)
		}
	}
	none()
	for _, bad := range []string{"galaxy", "services"} {
		if _, failure := r.call("setGoSetupStep", map[string]any{"step": bad, "decided": true}); failure == "" {
			t.Fatalf("%s answered as a service", bad)
		}
	}
	if _, failure := r.call("setGoSetupStep", map[string]any{"step": "service:eddn", "decided": true}); failure != "" {
		t.Fatal(failure)
	}
	if _, failure := r.call("setGoSetupStep", map[string]any{"step": "service:inara"}); failure != "" {
		t.Fatal(failure)
	}
	s.Close(context.Background())
	s = r.start()
	v = r.wait("resumed", func(v setupView) bool { return ready(v) && len(v.Proposals) > 0 })
	if slices.Contains(v.Proposals, "eddn") || !slices.Contains(v.Proposals, "inara") || v.Step != "service:inara" {
		t.Fatalf("after an interruption: %+v", v)
	}
	none()
	// The other commander has answered nothing yet.
	choose("SYNTHETIC-X")
	r.wait("the second commander", func(v setupView) bool { return slices.Contains(v.Proposals, "eddn") })
	if _, failure := r.call("setGoSetupGalaxy", map[string]any{"enabled": false}); failure != "" {
		t.Fatal(failure)
	}
	if v, failure := r.call("completeGoSetup", map[string]any{}); failure != "" || len(v.Proposals) != 0 || len(v.Tested) != 0 {
		t.Fatalf("%+v %q", v, failure)
	}
	none()
	// Setting up again later shows the settings, not proposals.
	if err := privatefs.Remove(r.profile, setupFile); err != nil {
		t.Fatal(err)
	}
	if v, _ := r.call("getGoSetup", map[string]any{}); v.Completed || len(v.Proposals) != 0 {
		t.Fatalf("a repeated setup: %+v", v)
	}
}

// Anything an earlier version, an interrupted setup of an earlier version or
// a partial reset left behind makes the profile not new: services start off.
func TestUsedProfilesProposeNothing(t *testing.T) {
	for name, content := range map[string]string{
		"accounts-v1.json":    `{"version":2,"multiple":false,"selected":"","defaultFID":"SYNTHETIC-W"}`,
		"setup-progress.json": `{"version":1,"step":"service:eddn"}`,
		"unknown.json":        `{}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := newSetupRig(t, setupHeader, setupLoad, setupEnd)
			if err := privatefs.Write(r.profile, name, []byte(content)); err != nil {
				t.Fatal(err)
			}
			r.start()
			if v := r.wait("checks", ready); len(v.Proposals) != 0 {
				t.Fatalf("proposed %v", v.Proposals)
			}
		})
	}
	dir := t.TempDir()
	for _, name := range []string{"logs", "webview2"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if !freshProfile(dir) || !freshProfile(filepath.Join(dir, "missing")) {
		t.Fatal("a new profile is not recognised")
	}
}
