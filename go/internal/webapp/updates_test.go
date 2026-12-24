package webapp

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/update"
)

type fakeUpdates struct {
	mu    sync.Mutex
	calls []string
	auto  bool
}

func (f *fakeUpdates) note(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, name)
	return nil
}
func (f *fakeUpdates) made() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.calls, " ")
}
func (f *fakeUpdates) State() update.State {
	return update.State{Version: "1.0.0", Phase: update.PhaseIdle, Configured: true, Automatic: f.auto}
}
func (f *fakeUpdates) Check() error              { return f.note("check") }
func (f *fakeUpdates) CheckAtStart()             { _ = f.note("start") }
func (f *fakeUpdates) Download() error           { return f.note("download") }
func (f *fakeUpdates) Cancel()                   { _ = f.note("cancel") }
func (f *fakeUpdates) Install() error            { return f.note("install") }
func (f *fakeUpdates) Postpone() error           { return f.note("postpone") }
func (f *fakeUpdates) SetAutomatic(v bool) error { f.auto = v; return f.note("automatic") }
func (f *fakeUpdates) DismissResult()            { _ = f.note("dismiss") }
func (f *fakeUpdates) Close()                    { _ = f.note("close") }

var updateRPCs = []string{"getGoUpdates", "checkGoUpdates", "downloadGoUpdate", "cancelGoUpdate", "installGoUpdate", "postponeGoUpdate", "setGoUpdates", "dismissGoUpdateResult", "openGoReleasePage"}

// Only the local launcher may look for, download or install updates.
func TestUpdatesBelongToTheLauncher(t *testing.T) {
	for _, name := range updateRPCs {
		if !launcherRPC[name] || gameplayRPC[name] {
			t.Errorf("%s is not a launcher request", name)
		}
		for _, p := range []socketPrincipal{{lan: true, role: "viewer"}, {lan: true, role: "owner", scope: scopeLauncher}, {role: "owner"}, {role: "viewer", scope: scopeLauncher}} {
			if rpcAllowed(p, name) {
				t.Errorf("%s is open to %+v", name, p)
			}
		}
	}
	r := newSetupRig(t, setupHeader, setupLoad)
	fake := &fakeUpdates{}
	r.updates = fake
	s := r.start()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ask := func(scope, name string, message any) (string, string) {
		t.Helper()
		reply := rpcWithMessage(t, ctx, dialScoped(t, s, scope), name, message)
		var failure string
		_ = json.Unmarshal(reply["error"], &failure)
		return string(reply["message"]), failure
	}
	for _, name := range updateRPCs {
		if _, failure := ask("gameplay", name, map[string]any{}); failure == "" {
			t.Errorf("a gameplay display used %s", name)
		}
	}
	if fake.made() != "" {
		t.Fatalf("reached the updater: %s", fake.made())
	}
	for _, name := range updateRPCs[1:6] {
		if message, failure := ask("launcher", name, map[string]any{}); failure != "" || !strings.Contains(message, `"version":"1.0.0"`) {
			t.Errorf("%s: %s %s", name, message, failure)
		}
	}
	if _, failure := ask("launcher", "setGoUpdates", map[string]any{"automatic": true}); failure != "" {
		t.Error(failure)
	}
	for name, message := range map[string]any{"setGoUpdates": map[string]any{}, "downloadGoUpdate": map[string]any{"url": "https://example.invalid"}, "installGoUpdate": map[string]any{"version": "9"}} {
		if _, failure := ask("launcher", name, message); failure == "" {
			t.Errorf("%s accepted %v", name, message)
		}
	}
	if fake.made() != "check download cancel install postpone automatic" {
		t.Fatal(fake.made())
	}
	// Closing ERIDION ends a running operation.
	s.Close(context.Background())
	for until := time.Now().Add(5 * time.Second); !strings.HasSuffix(fake.made(), "close"); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatal(fake.made())
		}
	}
}

// A new version has proved to work when its launcher has loaded and the
// history is open, not before.
func TestWorkingNeedsLauncherAndHistory(t *testing.T) {
	r := newSetupRig(t, setupHeader, setupLoad)
	s := r.start()
	working := s.Working()
	select {
	case <-working:
		t.Fatal("working without a launcher")
	case <-time.After(200 * time.Millisecond):
	}
	if _, failure := r.call("getGoLauncher", map[string]any{}); failure != "" {
		t.Fatal(failure)
	}
	select {
	case <-working:
	case <-time.After(fixtureReadyTimeout):
		t.Fatal("not working although the launcher has loaded")
	}
	deadline := time.Now().Add(fixtureReadyTimeout)
	for s.UpdateBusy() != "" {
		if time.Now().After(deadline) {
			t.Fatal(s.UpdateBusy())
		}
		time.Sleep(5 * time.Millisecond)
	}
}
