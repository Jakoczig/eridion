package webapp

import (
	"context"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/journal"

	"github.com/Jakoczig/eridion/go/internal/desktop"
)

// G4H follow-up: Open Dashboard's active state comes from the native window's
// real visibility, not from button focus; without a native host it is absent.
func TestLauncherReportsRealDashboardVisibility(t *testing.T) {
	visible := false
	c := &desktop.Controller{}
	if c.WindowState() != nil {
		t.Fatal("window state before the native host binds it")
	}
	c.BindWindowState(func() map[string]bool { return map[string]bool{"dashboard": visible} })
	s, err := StartLocalWithOptions(context.Background(), fixtureFS(), launcherOptions(t, func(o *Options) {
		o.DesktopAction = func(string) error { return nil }
		o.DesktopWindows = c.WindowState
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	view := func() map[string]bool { return s.launcherView().(map[string]any)["windows"].(map[string]bool) }
	if view()["dashboard"] {
		t.Fatal("hidden dashboard reported open")
	}
	visible = true
	if !view()["dashboard"] {
		t.Fatal("visible dashboard not reported")
	}
	preview, err := StartLocalWithOptions(context.Background(), fixtureFS(), launcherOptions(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer preview.Close(context.Background())
	if w := preview.launcherView().(map[string]any)["windows"].(map[string]bool); len(w) != 0 {
		t.Fatalf("browser preview reports native windows: %v", w)
	}
}

func launcherOptions(t *testing.T, edit func(*Options)) Options {
	o := Options{StorageDir: t.TempDir(), JournalDir: t.TempDir(), EnableJournal: true, EnableNavigation: true, EnableExploration: true, EnableDashboard: true, EnableParity: true,
		Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond}
	if edit != nil {
		edit(&o)
	}
	return o
}
