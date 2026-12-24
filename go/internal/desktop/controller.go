package desktop

import (
	"context"
	"errors"
	"github.com/Jakoczig/eridion/go/internal/fieldexport"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sync"
	"sync/atomic"
	"unicode/utf8"
)

type Controller struct {
	windowProfile string
	mu            sync.Mutex
	handle        func(string) error
	clipboard     func(string) bool
	saveCSV       func(string, string) error
	chooseAvatar  func() ([]byte, error)
	chooseFolder  func(string) (string, error)
	quitOnClose   atomic.Bool

	windowState     func() map[string]bool
	saveDiagnostics func(string, string) error
}

// SetWindowProfile is supplied by the native entry point, never browser RPC.
func (c *Controller) SetWindowProfile(profile string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.windowProfile = profile
}
func (c *Controller) BindAvatar(f func() ([]byte, error)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.chooseAvatar = f
}
func (c *Controller) ChooseAvatar() ([]byte, error) {
	c.mu.Lock()
	f := c.chooseAvatar
	c.mu.Unlock()
	if f == nil {
		return nil, errors.New("Use the native launcher to change portraits")
	}
	return f()
}

// BindFolder and ChooseFolder (22 December): the native folder dialog of the
// first launch. "" means the player cancelled. The host verifies the folder;
// nothing is read or written here.
func (c *Controller) BindFolder(f func(string) (string, error)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.chooseFolder = f
}
func (c *Controller) ChooseFolder(title string) (string, error) {
	c.mu.Lock()
	f := c.chooseFolder
	c.mu.Unlock()
	if f == nil {
		return "", errors.New("Use the native launcher to choose a folder")
	}
	return f(title)
}

func (c *Controller) BindCSV(f func(string, string) error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saveCSV = f
}

// SaveFieldCSV accepts exactly the filenames the web exports emit
// (fieldexport is the shared contract; Task 19 / F25).
func (c *Controller) SaveFieldCSV(name, data string) error {
	if !fieldexport.Allowed(name) || len(data) > fieldexport.MaxBytes {
		return errors.New("Invalid field export")
	}
	c.mu.Lock()
	f := c.saveCSV
	c.mu.Unlock()
	if f == nil {
		return errors.New("Native save dialog unavailable")
	}
	return f(name, data)
}

func (c *Controller) BindClipboard(f func(string) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clipboard = f
}
func (c *Controller) CopyWaypoint(name string) error {
	if name == "" || len(name) > 256 || !utf8.ValidString(name) {
		return errors.New("Invalid waypoint")
	}
	c.mu.Lock()
	f := c.clipboard
	c.mu.Unlock()
	if f == nil || !f(name) {
		return errors.New("Native clipboard unavailable; select and copy manually")
	}
	return nil
}

type controllerKey struct{}

func WithController(ctx context.Context, c *Controller) context.Context {
	return context.WithValue(ctx, controllerKey{}, c)
}
func (c *Controller) Bind(f func(string) error) { c.mu.Lock(); defer c.mu.Unlock(); c.handle = f }

// BindWindowState reports the native windows' real visibility (G4H
// follow-up), so launcher buttons show an open window as active.
func (c *Controller) BindWindowState(f func() map[string]bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.windowState = f
}

// WindowState returns which native windows are open and visible; nil before
// the native host binds it.
func (c *Controller) WindowState() map[string]bool {
	c.mu.Lock()
	f := c.windowState
	c.mu.Unlock()
	if f == nil {
		return nil
	}
	return f()
}
func (c *Controller) SetCloseMode(mode string) { c.quitOnClose.Store(mode == "quit") }
func (c *Controller) Action(action string) error {
	switch action {
	case "dashboard", "launcher", "hide", "closeDashboard", "closeLauncher", "quit":
	default:
		return errors.New("unsupported desktop action")
	}
	c.mu.Lock()
	f := c.handle
	c.mu.Unlock()
	if f == nil {
		return errors.New("native desktop not ready")
	}
	return f(action)
}

// Diagnostics (G4H): saving a sanitized export, copying it to the
// clipboard and opening the private log folder are native, owner-only
// actions. The webapp never chooses arbitrary paths.
var diagnosticsName = regexp.MustCompile(`^eridion-diagnostics-[0-9]{8}-[0-9]{6}\.txt$`)

const maxDiagnosticsBytes = 8 << 20

func (c *Controller) BindDiagnostics(save func(name, data string) error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saveDiagnostics = save
}

func (c *Controller) SaveDiagnostics(name, data string) error {
	if !diagnosticsName.MatchString(name) || len(data) > maxDiagnosticsBytes || !utf8.ValidString(data) {
		return errors.New("Invalid diagnostics export")
	}
	c.mu.Lock()
	f := c.saveDiagnostics
	c.mu.Unlock()
	if f == nil {
		return errors.New("Native save dialog unavailable")
	}
	return f(name, data)
}

// CopyDiagnostics places the sanitized summary on the native clipboard.
func (c *Controller) CopyDiagnostics(text string) error {
	if len(text) > maxDiagnosticsBytes || !utf8.ValidString(text) {
		return errors.New("Invalid diagnostics text")
	}
	c.mu.Lock()
	f := c.clipboard
	c.mu.Unlock()
	if f == nil || !f(text) {
		return errors.New("Native clipboard unavailable; select and copy manually")
	}
	return nil
}

// OpenFolder opens a local folder in the system file manager.
func OpenFolder(dir string) error {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() || !filepath.IsAbs(dir) {
		return errors.New("Log folder unavailable")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	if err := cmd.Start(); err != nil {
		return errors.New("No file manager could open the log folder")
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
