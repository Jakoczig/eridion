package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/Jakoczig/eridion/go/internal/update"
)

// updatesFixture shows the states of the Updates section. A line
// "updates {json}" sets one; what the launcher asks for is only named on
// stdout. It has no repository and installs nothing.
type updatesFixture struct {
	mu    sync.Mutex
	state update.State
}

func newUpdates() *updatesFixture {
	return &updatesFixture{state: update.State{Version: "1.0.0-rc.1+0123456789ab", Installed: true, Configured: true, Automatic: true, Phase: update.PhaseIdle}}
}

func (u *updatesFixture) command(line string) bool {
	raw, found := strings.CutPrefix(line, "updates ")
	if !found {
		return false
	}
	next := newUpdates().state
	if err := json.Unmarshal([]byte(raw), &next); err != nil {
		panic(err)
	}
	u.mu.Lock()
	u.state = next
	u.mu.Unlock()
	fmt.Println("UPDATES_SET")
	return true
}

func (u *updatesFixture) asked(name string) error { fmt.Println("UPDATES_ASKED " + name); return nil }

func (u *updatesFixture) State() update.State {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.state
}
func (u *updatesFixture) Check() error    { return u.asked("check") }
func (u *updatesFixture) CheckAtStart()   {} // the suites' launcher is not a real start
func (u *updatesFixture) Download() error { return u.asked("download") }
func (u *updatesFixture) Cancel()         { _ = u.asked("cancel") }
func (u *updatesFixture) Install() error  { return u.asked("install") }
func (u *updatesFixture) Postpone() error { return u.asked("postpone") }
func (u *updatesFixture) SetAutomatic(on bool) error {
	u.mu.Lock()
	u.state.Automatic = on
	u.mu.Unlock()
	return u.asked("automatic " + fmt.Sprint(on))
}
func (u *updatesFixture) DismissResult() {
	u.mu.Lock()
	u.state.Result = nil
	u.mu.Unlock()
	_ = u.asked("dismiss")
}
func (u *updatesFixture) Close() {}
