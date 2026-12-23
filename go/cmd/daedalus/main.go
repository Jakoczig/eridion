package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/Jakoczig/eridion/go/internal/netcost"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"github.com/Jakoczig/eridion/go/internal/providers"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Jakoczig/eridion/go/internal/buildinfo"
	"github.com/Jakoczig/eridion/go/internal/desktop"
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/frontend"
	"github.com/Jakoczig/eridion/go/internal/notice"
	"github.com/Jakoczig/eridion/go/internal/update"
	"github.com/Jakoczig/eridion/go/internal/webapp"
	"github.com/Jakoczig/eridion/go/internal/webviewdata"
)

// Set only for the separately built G4A trial executable.
var compatibilityTrial string

type launcher func(context.Context, string, func()) error

func canonicalFrontend(assets fs.FS) bool {
	if assets == nil {
		return false
	}
	provenance, err := fs.ReadFile(assets, "canonical-frontend.txt")
	return err == nil && string(provenance) == "06a69635623c5bfacff51785a33fbb5f09948c9d\n"
}

func run(ctx context.Context, args []string, assets fs.FS, launch launcher, out io.Writer) (failure error) {
	flags := flag.NewFlagSet("eridion", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	smoke := flags.Bool("smoke-test", false, "verify offline service without a window")
	nativeSmoke := flags.Bool("desktop-smoke-test", false, "open native window, require React authentication and RPC, then close")
	journalSmoke := flags.Bool("journal-smoke-test", false, "verify an explicitly supplied synthetic journal fixture")
	nativeJournalSmoke := flags.Bool("desktop-journal-smoke-test", false, "verify native React journal card using an explicit fixture")
	navigationSmoke := flags.Bool("navigation-smoke-test", false, "verify explicitly supplied synthetic route and survey")
	nativeNavigationSmoke := flags.Bool("desktop-navigation-smoke-test", false, "verify native owner React route and survey using explicit fixture")
	explorationSmoke := flags.Bool("exploration-smoke-test", false, "verify explicit synthetic map, physical details and organic samples")
	nativeExplorationSmoke := flags.Bool("desktop-exploration-smoke-test", false, "verify native G2C exploration React workspace with explicit fixture")
	terminalSmoke := flags.Bool("terminal-smoke-test", false, "verify explicit synthetic G2D terminal and ship")
	nativeTerminalSmoke := flags.Bool("desktop-terminal-smoke-test", false, "verify native G2D terminal and ship using explicit fixture")
	paritySmoke := flags.Bool("parity-smoke-test", false, "verify explicit synthetic native parity workspace")
	nativeCompanionSmoke := flags.Bool("desktop-companion-smoke-test", false, "verify launcher, optional dashboard closure and shared-service shutdown")
	nativeParitySmoke := flags.Bool("desktop-parity-smoke-test", false, "verify native React G2E parity workspace and shutdown")
	diagnostic := flags.String("frontier-diagnostic", "", "One explicit read-only Frontier structural diagnostic; starts no desktop/service")
	diagnosticOutput := flags.String("diagnostic-output", "", "Private sanitized diagnostic output outside the existing profile")
	ownerReadOnly := flags.Bool("owner-read-only", false, "Authorize a single read with this OS owner's existing Frontier consent")
	dataDir := flags.String("data-dir", "", "private Go profile directory (legacy profile is never used)")
	journalDir := flags.String("journal-dir", "", "local owner journal directory override")
	buildInfo := flags.Bool("build-info", false, "print the embedded build identity and exit; opens no window, profile or network")
	checkOnly := flags.Bool("check-data", false, "report whether this version can use --data-dir and exit; changes nothing")
	restoreSince := flags.String("restore-data", "", "put back what was kept in --data-dir before the update that began at this time, and exit")
	if flags.Parse(args) != nil || flags.NArg() != 0 {
		return errors.New("usage: eridion [--smoke-test | --desktop-smoke-test | --build-info]")
	}
	// G3L Task 10: identity only. It must be the sole argument and runs before
	// anything that could touch a profile, start a service or open a window.
	if *buildInfo {
		if len(args) != 1 {
			return errors.New("--build-info cannot be combined with other options")
		}
		_, err := out.Write(buildinfo.JSON())
		return err
	}
	if *checkOnly || *restoreSince != "" {
		if flags.NFlag() != 2 || *dataDir == "" || !filepath.IsAbs(*dataDir) {
			return errors.New("--check-data and --restore-data need exactly an absolute --data-dir")
		}
		if *checkOnly {
			return checkData(*dataDir, out)
		}
		return restoreData(ctx, *dataDir, *restoreSince)
	}
	if compatibilityTrial == "g4a" && (*dataDir == "" || *journalDir == "" || *diagnostic != "") {
		return errors.New("G4A requires explicit disposable --data-dir and synthetic --journal-dir")
	}
	if *diagnostic == "" && (*ownerReadOnly || *diagnosticOutput != "") {
		return errors.New("Explicit --frontier-diagnostic endpoint required; no service or request started")
	}
	if *diagnostic != "" {
		for _, enabled := range []bool{*smoke, *nativeSmoke, *journalSmoke, *nativeJournalSmoke, *navigationSmoke, *nativeNavigationSmoke, *explorationSmoke, *nativeExplorationSmoke, *terminalSmoke, *nativeTerminalSmoke, *paritySmoke, *nativeParitySmoke, *nativeCompanionSmoke} {
			if enabled {
				return errors.New("Diagnostic and smoke modes cannot be combined")
			}
		}
		if !*ownerReadOnly || *dataDir == "" || *diagnosticOutput == "" {
			return errors.New("Frontier diagnostic requires explicit --owner-read-only, --data-dir and --diagnostic-output; no service or request started")
		}
		return providers.AuditNativeFrontier(ctx, *dataDir, *diagnosticOutput, *diagnostic)
	}
	modes := 0
	for _, enabled := range []bool{*smoke, *nativeSmoke, *journalSmoke, *nativeJournalSmoke, *navigationSmoke, *nativeNavigationSmoke, *explorationSmoke, *nativeExplorationSmoke, *terminalSmoke, *nativeTerminalSmoke, *paritySmoke, *nativeParitySmoke, *nativeCompanionSmoke} {
		if enabled {
			modes++
		}
	}
	if modes > 1 {
		return errors.New("choose one smoke mode")
	}
	if (*journalSmoke || *nativeJournalSmoke || *navigationSmoke || *nativeNavigationSmoke || *explorationSmoke || *nativeExplorationSmoke || *terminalSmoke || *nativeTerminalSmoke || *paritySmoke || *nativeParitySmoke || *nativeCompanionSmoke) && *journalDir == "" {
		return errors.New("journal smoke requires --journal-dir with a synthetic fixture")
	}
	usualProfile := false
	if modes > 0 {
		temporary, err := os.MkdirTemp("", "daedalus-go-smoke-")
		if err != nil {
			return errors.New("cannot create isolated smoke profile")
		}
		defer os.RemoveAll(temporary)
		*dataDir = temporary
	} else if *dataDir == "" {
		usualProfile = true
		config, err := os.UserConfigDir()
		if err != nil {
			return errors.New("cannot locate private Go profile")
		}
		*dataDir, err = privatefs.IdentityProfile(config)
		if err != nil {
			return err
		}
	}
	// Local diagnostic log (G4H): warnings, errors and lifecycle records are
	// always kept; debug records follow the launcher's verbose setting.
	if err := diaglog.Init(*dataDir, false); err != nil {
		fmt.Fprintln(out, "Diagnostic log unavailable:", err)
	}
	defer diaglog.Close()
	defer func() {
		if failure != nil {
			diaglog.Error("app.failed", failure.Error())
		}
	}()
	if modes == 0 {
		defer keepCrashes(diaglog.Dir())()
	}
	identity := buildinfo.Current()
	diaglog.Info("app.start", "ERIDION starting", "version", identity.Version, "revision", identity.ShortRevision, "os", identity.Target.OS, "arch", identity.Target.Arch, "smokeModes", modes)
	defer diaglog.Info("app.stop", "ERIDION stopped")
	controller := &desktop.Controller{}
	controller.SetWindowProfile(*dataDir)
	if modes == 0 || *nativeCompanionSmoke {
		ctx = desktop.WithController(ctx, controller)
	}
	var updates *update.Manager
	installation, installed := update.Layout{}, false
	busy := func() string { return "" }
	if modes == 0 {
		if usable, err := update.SettingsUsable(*dataDir); err != nil {
			return fmt.Errorf("The settings in ERIDION's profile could not be read: %w", err)
		} else if !usable {
			return errors.New("These settings were written by a newer version of ERIDION, which this version cannot read. Install the newest version. Nothing was changed.")
		}
		var err error
		if program, e := os.Executable(); e == nil {
			installation, installed = update.Detect(program)
		}
		// Started past the launcher program (a pinned icon) during an update.
		if installed && os.Getenv(update.ConfirmVariable) == "" && installation.Pending() && startDetached(installation.Launcher(), args) == nil {
			return nil
		}
		if installed {
			// Not from inside its own folder, which an update renames: the web
			// view's processes would keep it in use on Windows for a while.
			for _, path := range []*string{dataDir, journalDir} {
				if *path != "" {
					if *path, err = filepath.Abs(*path); err != nil {
						return err
					}
				}
			}
			if home, e := os.UserHomeDir(); e == nil {
				_ = os.Chdir(home)
			}
		}
		kept := []string{}
		if !usualProfile {
			kept = append(kept, "--data-dir", *dataDir)
		}
		if *journalDir != "" {
			kept = append(kept, "--journal-dir", *journalDir)
		}
		options := update.Options{Version: identity.Version, Profile: *dataDir, Args: kept, Busy: func() string { return busy() },
			Quit: func() { _ = controller.Action("quit") }, Launch: startDetached,
			Log: func(event, text string, attrs ...any) { diaglog.Info(event, text, attrs...) }}
		if installed {
			options.Layout = &installation
		}
		if updates, err = update.New(options); err != nil {
			diaglog.Warn("update.unavailable", "Updates are unavailable", "error", err.Error())
			updates = nil
		} else if r := updates.State().Result; r != nil {
			diaglog.Info("update.result", "The last update", "outcome", r.Outcome, "version", r.Version, "from", r.From, "reason", r.Reason)
		}
	}
	gameInput := desktop.GameInput
	gameRunning := desktop.GameRunning
	if modes != 0 {
		gameInput = nil // Smoke modes never create a native game-input driver.
		gameRunning = nil
	}
	var saveDiagnostics func(string, string) error
	var copyDiagnostics func(string) error
	var openLogFolder func() error
	if modes == 0 {
		saveDiagnostics, copyDiagnostics = controller.SaveDiagnostics, controller.CopyDiagnostics
		openLogFolder = func() error { return desktop.OpenFolder(diaglog.Dir()) }
	}
	var networkCost func() netcost.State
	if modes == 0 {
		networkCost = netcost.Current
	}
	var updater webapp.Updates
	if updates != nil {
		updater = updates
	}
	service, err := webapp.StartLocalWithOptions(ctx, assets, webapp.Options{Updates: updater, OpenReleasePage: desktop.OpenReleasePage, SaveDiagnostics: saveDiagnostics, CopyDiagnostics: copyDiagnostics, OpenLogFolder: openLogFolder, GameInput: gameInput, GameRunning: gameRunning, LANRemote: canonicalFrontend(assets), LegacyTrial: canonicalFrontend(assets) || compatibilityTrial == "g4a", OpenAuthorization: desktop.OpenAuthorizationURL, AutoInstallMaps: modes == 0, DesktopAction: controller.Action, CopyWaypoint: controller.CopyWaypoint, SaveFieldCSV: controller.SaveFieldCSV, ChooseAvatar: controller.ChooseAvatar, ChooseFolder: controller.ChooseFolder, NetworkCost: networkCost, DesktopCloseMode: controller.SetCloseMode, DesktopWindows: controller.WindowState, StorageDir: *dataDir, EnableJournal: !*smoke && !*nativeSmoke, EnableNavigation: !*smoke && !*nativeSmoke && !*journalSmoke && !*nativeJournalSmoke, EnableDashboard: modes == 0 || *terminalSmoke || *nativeTerminalSmoke || *paritySmoke || *nativeParitySmoke || *nativeCompanionSmoke, EnableParity: modes == 0 || *paritySmoke || *nativeParitySmoke || *nativeCompanionSmoke, EnableExploration: modes == 0 || *explorationSmoke || *nativeExplorationSmoke || *terminalSmoke || *nativeTerminalSmoke || *paritySmoke || *nativeParitySmoke || *nativeCompanionSmoke, NavigationSmoke: *nativeNavigationSmoke || *nativeExplorationSmoke || *nativeTerminalSmoke || *nativeParitySmoke || *nativeCompanionSmoke, JournalDir: *journalDir})
	if err != nil {
		return fmt.Errorf("The local service could not start. ERIDION may already be running; look for its icon in the notification area. (%w)", err)
	}
	stop := func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = service.Close(closeCtx)
	}
	defer stop()
	// The service holds the profile's lock from here on.
	if modes == 0 {
		busy = service.UpdateBusy
		if err := update.RecordFormat(*dataDir); err != nil {
			diaglog.Warn("profile.format", "The format of the settings could not be recorded", "error", err.Error())
		}
		if installed {
			go confirmStart(ctx, service, installation)
		}
	}
	shell := desktop.Shell{WebData: webData(*dataDir, usualProfile, service)}
	if modes == 0 {
		shell.Failed = func(err error) { reportFailure(err, nil) }
	}
	ctx = desktop.WithShell(ctx, shell)
	if *smoke {
		checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := webapp.SmokeTest(checkCtx, service, assets); err != nil {
			return errors.New("G1A offline smoke failed")
		}
		stop()
		fmt.Fprintln(out, "G1A offline smoke passed")
		return nil
	}
	if *journalSmoke {
		checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := webapp.JournalSmokeTest(checkCtx, service); err != nil {
			return err
		}
		fmt.Fprintln(out, "G2A synthetic journal smoke passed")
		return nil
	}
	if *navigationSmoke || *explorationSmoke || *terminalSmoke || *paritySmoke {
		checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if err := webapp.NavigationSmokeTest(checkCtx, service); err != nil {
			return err
		}
		if *paritySmoke {
			fmt.Fprintln(out, "G2E synthetic parity smoke passed")
		} else if *terminalSmoke {
			fmt.Fprintln(out, "G2D synthetic terminal and ship smoke passed")
		} else if *explorationSmoke {
			fmt.Fprintln(out, "G2C synthetic map, biology and navigation smoke passed")
		} else {
			fmt.Fprintln(out, "G2B synthetic navigation and survey smoke passed")
		}
		return nil
	}
	if *nativeCompanionSmoke {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 35*time.Second)
		defer cancel()
		result := make(chan error, 1)
		go func() {
			select {
			case <-service.LauncherReady():
			case <-ctx.Done():
				result <- errors.New("launcher did not bootstrap")
				cancel()
				return
			}
			if err := controller.Action("dashboard"); err != nil {
				result <- err
				cancel()
				return
			}
			select {
			case <-service.NavigationClientReady():
			case <-ctx.Done():
				result <- errors.New("separate dashboard did not bootstrap")
				cancel()
				return
			}
			_ = controller.Action("closeDashboard")
			_ = controller.Action("closeLauncher")
			if err := webapp.NavigationSmokeTest(ctx, service); err != nil {
				result <- err
				cancel()
				return
			}
			_ = controller.Action("launcher")
			result <- nil
			cancel()
		}()
		if err := launch(ctx, service.URL()+"/launcher", stop); err != nil {
			return err
		}
		if err := <-result; err != nil {
			return err
		}
		fmt.Fprintln(out, "G2G native launcher, separate dashboard close, background service and quit smoke passed")
		return nil
	}
	var ready atomic.Bool
	if *nativeSmoke || *nativeJournalSmoke || *nativeNavigationSmoke || *nativeExplorationSmoke || *nativeTerminalSmoke || *nativeParitySmoke {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		go func() {
			readyChannel := service.ClientReady()
			if *nativeJournalSmoke {
				readyChannel = service.JournalClientReady()
			}
			if *nativeNavigationSmoke || *nativeExplorationSmoke || *nativeTerminalSmoke || *nativeParitySmoke {
				readyChannel = service.NavigationClientReady()
			}
			select {
			case <-readyChannel:
				ready.Store(true)
				select {
				case <-time.After(time.Second):
				case <-ctx.Done():
				}
				cancel()
			case <-ctx.Done():
			}
		}()
	}
	location := service.URL()
	if modes == 0 {
		location += "/launcher"
	}
	if *nativeNavigationSmoke || *nativeExplorationSmoke || *nativeTerminalSmoke || *nativeParitySmoke {
		location += "/nav/route"
	}
	if err := launch(ctx, location, stop); err != nil {
		return fmt.Errorf("native desktop failed: %w", err)
	}
	if *nativeSmoke || *nativeJournalSmoke || *nativeNavigationSmoke || *nativeExplorationSmoke || *nativeTerminalSmoke || *nativeParitySmoke {
		if !ready.Load() {
			return errors.New("native React bootstrap was not observed")
		}
		if *nativeNavigationSmoke || *nativeExplorationSmoke || *nativeTerminalSmoke || *nativeParitySmoke {
			if *nativeParitySmoke {
				fmt.Fprintln(out, "G2E native parity workspace bootstrap and shutdown passed")
			} else if *nativeTerminalSmoke {
				fmt.Fprintln(out, "G2D native terminal and ship bootstrap and shutdown passed")
			} else if *nativeExplorationSmoke {
				fmt.Fprintln(out, "G2C native exploration and biology bootstrap and shutdown passed")
			} else {
				fmt.Fprintln(out, "G2B native navigation and survey bootstrap and shutdown passed")
			}
		} else if *nativeJournalSmoke {
			fmt.Fprintln(out, "G2A native journal bootstrap and shutdown passed")
		} else {
			fmt.Fprintln(out, "G1A native React bootstrap and shutdown passed")
		}
	}
	return nil
}

// webData is the folder of the window's browser data: inside the profile in
// use, with the data of earlier versions brought over once (usual profile
// only). Other platforms keep the web view's default.
func webData(profile string, usual bool, service *webapp.Server) string {
	if runtime.GOOS != "windows" {
		return ""
	}
	var earlier []string
	if usual {
		executable, _ := os.Executable()
		earlier = webviewdata.Legacy(os.Getenv("AppData"), executable)
	}
	r := webviewdata.Prepare(profile, earlier, time.Now)
	if r.Err != nil {
		diaglog.Warn("webview.data", "The window's browser data could not be prepared; it stays where it was and is tried again at the next start", "state", r.State, "error", r.Err.Error())
	} else {
		diaglog.Info("webview.data", "Window browser data ready", "migration", r.State, "files", r.Files, "bytes", r.Bytes)
	}
	go func() {
		select {
		case <-service.LauncherReady():
			if err := webviewdata.Confirm(profile, time.Now); err != nil {
				diaglog.Warn("webview.data", "The migration could not be confirmed; the earlier folder is kept", "error", err.Error())
			}
		case <-service.Done():
		}
	}()
	return r.Dir
}

// confirmStart tells the launcher program that this version works, which
// completes an update, and then brings the launcher program up to date.
func confirmStart(ctx context.Context, service *webapp.Server, l update.Layout) {
	select {
	case <-service.Working():
	case <-service.Done():
		return
	}
	if err := l.Confirm(os.Getenv(update.ConfirmVariable)); err != nil {
		diaglog.Warn("update.confirm", "The start of this version could not be confirmed", "error", err.Error())
	}
	version, _, _ := strings.Cut(buildinfo.Current().Version, "+")
	if err := registerVersion(l.Root, version); err != nil {
		diaglog.Warn("update.registration", "The version in the list of installed programs could not be changed", "error", err.Error())
	}
	limited, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if err := l.RefreshLauncher(limited); err != nil && ctx.Err() == nil {
		diaglog.Warn("update.launcher", "The launcher program could not be brought up to date", "error", err.Error())
	}
}

func main() {
	if printsAndExits(os.Args[1:]) {
		notice.UseCallersConsole()
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	assets, err := frontend.FS()
	if err == nil {
		err = run(ctx, os.Args[1:], assets, desktop.Run, os.Stdout)
	}
	var code exitCode
	if errors.As(err, &code) {
		os.Exit(int(code))
	}
	if err != nil {
		reportFailure(err, os.Args[1:])
		os.Exit(1)
	}
}
