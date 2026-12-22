// Package gamecontrol coordinates the host's deliberately armed, finite game
// actions. Its input interface has no global keyboard, mouse, or text API.
package gamecontrol

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
)

const (
	Gear  = "landingGear.toggle"
	Route = "route.prepareNext"
	// G4I: ship lights and night vision, each one keyboard key from the
	// installed bindings, confirmed by the game's Status flags.
	Lights      = "shipLights.toggle"
	NightVision = "nightVision.toggle"
	// G4I final refinement: the Ship › Status cargo hatch and hardpoint
	// switches, from the installed preset, confirmed by Status flags.
	CargoScoop = "cargoScoop.toggle"
	Hardpoints = "hardpoints.toggle"
)

// toggle describes a Status-confirmed one-key toggle action.
type toggle struct {
	label string
	key   func(Bindings) string
	state func(Snapshot) bool
}

var toggles = map[string]toggle{
	Gear:        {"landing gear", func(b Bindings) string { return b.Gear }, func(v Snapshot) bool { return v.GearDown }},
	Lights:      {"ship lights", func(b Bindings) string { return b.Lights }, func(v Snapshot) bool { return v.LightsOn }},
	NightVision: {"night vision", func(b Bindings) string { return b.NightVision }, func(v Snapshot) bool { return v.NightVision }},
	CargoScoop:  {"cargo hatch", func(b Bindings) string { return b.CargoScoop }, func(v Snapshot) bool { return v.CargoScoop }},
	Hardpoints:  {"hardpoints", func(b Bindings) string { return b.Hardpoints }, func(v Snapshot) bool { return v.Hardpoints }},
}

// Config is the launcher's choice. An empty Preset follows the preset the
// game itself uses; an empty key follows that preset's binding.
type Config struct {
	Enabled        bool   `json:"enabled"`
	Preset         string `json:"preset"`
	GearKey        string `json:"gearKey"`
	MapKey         string `json:"mapKey"`
	LightsKey      string `json:"lightsKey,omitempty"`
	NightVisionKey string `json:"nightVisionKey,omitempty"`
	CargoScoopKey  string `json:"cargoScoopKey,omitempty"`
	HardpointsKey  string `json:"hardpointsKey,omitempty"`
}

type Bindings struct {
	Gear, Map, Lights, NightVision, CargoScoop, Hardpoints string
	// Target: the keys of the route-targeting operation (13 December),
	// resolved from the game's General preset after launcher setup.
	Target TargetKeys
}

// TargetKeys are the resolved UI panel and Galaxy Map camera keys of the
// route-targeting operation. Ready only when the launcher setup was done
// and the game's active bindings are compatible now; Note says why not.
type TargetKeys struct {
	Up, Down, Right, Select, YawRight string
	Ready                             bool
	Note                              string
}

// keyFor returns the key an action uses.
func (b Bindings) keyFor(action string) string {
	if t, isToggle := toggles[action]; isToggle {
		return t.key(b)
	}
	return b.Map
}

// armedKey is the action and key an operation was armed with. The key sent
// is this one, so it must still be the action's key when input is sent.
type armedKey struct {
	action, key string
	target      TargetKeys // the route-targeting operation's keys
}

// conflict names two actions that resolve to the same key ("" when none).
func (b Bindings) conflict() string {
	named := [][2]string{{"Landing gear", b.Gear}, {"Galaxy Map", b.Map}, {"Ship lights", b.Lights}, {"Night vision", b.NightVision}, {"Cargo hatch", b.CargoScoop}, {"Hardpoints", b.Hardpoints}}
	for i := range named {
		for j := i + 1; j < len(named); j++ {
			if named[i][1] != "" && named[i][1] == named[j][1] {
				return named[i][0] + " and " + named[j][0] + " require different bindings"
			}
		}
	}
	return ""
}

// Window identifies one verified foreground game process/window. The driver
// checks this identity again immediately before sending the single key pair.
type Window struct{ Handle, Process uintptr }

type Input interface {
	Foreground() Window
	Tap(Window, uint16) error
}

// Holder is an Input that can keep one key down for a bounded interval.
// 13 December: the Galaxy Map ignored a key-down and key-up inserted
// together (two physical attempts sent B and were never followed by an
// open map, while ten ship-switch taps were confirmed), so the map key is
// held across the game's input polling. The ship switches keep Tap.
type Holder interface {
	Hold(target Window, scan uint16, hold time.Duration) error
}

// Sequencer is an Input that can run the typed route-targeting operation:
// it holds one key, and pastes the host clipboard into the focused game
// window (Ctrl+V, from the window's own keyboard layout). Both always
// release exactly the keys they pressed. There is no general chord, text
// or macro method.
type Sequencer interface {
	Holder
	Paste(target Window, hold time.Duration) error
}

// MapKeyHold is the default Galaxy Map key hold (DefaultTargetTiming.MapHold):
// longer than a game frame at 20 fps, shorter than the 200 ms default of
// established Elite Dangerous automation (EDAPGui EDKeys.key_def_hold_time).
// 16 December: 50 ms, the maintainer's physically confirmed value
// (previously 150 ms).
const MapKeyHold = 50 * time.Millisecond

type Snapshot struct {
	Epoch          uint64
	Commander      string
	Session        string
	System         string
	Ready          bool
	Blocked        string // why Ready is false, for the player
	Docked, Landed bool
	InDanger       bool
	GuiFocus       int
	GearDown       bool
	LightsOn       bool
	NightVision    bool
	CargoScoop     bool
	Hardpoints     bool
	Supercruise    bool
	StatusAt       time.Time
	// StatusSeq counts accepted Status observations on this host; a later
	// one is newer evidence whatever the game's clock says (12 December).
	StatusSeq uint64
	// StatusUncertain: the newest read caught the game writing Status. The
	// last accepted Status is still the state; input waits for a read.
	StatusUncertain bool
	RouteIdentity   string
	RouteNote       string // why there is no next stop, for the player
	NextName        string
	NextAddress     string
	PlotDestination string
	PlotAt          time.Time
}

type Request struct {
	ID          string `json:"id"`
	Action      string `json:"action"`
	Ticket      string `json:"ticket"`
	Acknowledge bool   `json:"acknowledge"`
}

type Operation struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}

type View struct {
	Platform        string `json:"platform"`
	Supported       bool   `json:"supported"`
	Enabled         bool   `json:"enabled"`
	Reason          string `json:"reason,omitempty"`
	CanToggleGear   bool   `json:"canToggleGear"`
	CanPrepareRoute bool   `json:"canPrepareRoute"`
	// G4I: Status-confirmed toggles and their current game state.
	CanToggleLights      bool `json:"canToggleLights"`
	CanToggleNightVision bool `json:"canToggleNightVision"`
	LightsOn             bool `json:"lightsOn"`
	NightVisionOn        bool `json:"nightVisionOn"`
	CanToggleCargoScoop  bool `json:"canToggleCargoScoop"`
	CanToggleHardpoints  bool `json:"canToggleHardpoints"`
	// TargetingReady: Route to next stop runs the full targeting operation
	// (launcher setup done, active bindings compatible, input available).
	// TargetingNote says why not.
	TargetingReady bool       `json:"targetingReady"`
	TargetingNote  string     `json:"targetingNote,omitempty"`
	Ticket         string     `json:"ticket,omitempty"`
	Operation      *Operation `json:"operation,omitempty"`
	// Busy is true while an operation still holds the host. A finished
	// operation and the next ticket always appear together.
	Busy bool `json:"busy,omitempty"`
	// Unavailable says, per action, why it cannot be used now.
	Unavailable map[string]string `json:"unavailable,omitempty"`
}

// ActionSetting is one row of the launcher's Key Controls: the key in use,
// whether it was detected or chosen, and why a key could not be detected.
type ActionSetting struct {
	Action string `json:"action"`
	Label  string `json:"label"`
	Field  string `json:"field"`
	Key    string `json:"key"`
	Manual bool   `json:"manual"`
	Note   string `json:"note,omitempty"`
}

type Settings struct {
	Actions []ActionSetting `json:"actions"`
	// ActivePreset is the preset the game uses for the ship; PresetNote
	// says why it could not be read.
	ActivePreset string   `json:"activePreset,omitempty"`
	PresetNote   string   `json:"presetNote,omitempty"`
	Config       Config   `json:"config"`
	Platform     string   `json:"platform"`
	Supported    bool     `json:"supported"`
	Reason       string   `json:"reason,omitempty"`
	Keys         []string `json:"keys"`
	Presets      []string `json:"presets"`
	ResolvedGear string   `json:"resolvedGear"`
	ResolvedMap  string   `json:"resolvedMap"`
	// G4I: resolved keyboard keys for lights and night vision, and a note
	// when the installed binding exists only on another device.
	ResolvedLights      string `json:"resolvedLights"`
	ResolvedNightVision string `json:"resolvedNightVision"`
	LightsNote          string `json:"lightsNote,omitempty"`
	NightVisionNote     string `json:"nightVisionNote,omitempty"`
	ResolvedCargoScoop  string `json:"resolvedCargoScoop,omitempty"`
	ResolvedHardpoints  string `json:"resolvedHardpoints,omitempty"`
}

type identity struct {
	epoch                                            uint64
	commander, session, system, route, name, address string
	gearDown, lightsOn, nightVision                  bool
	cargoScoop, hardpoints                           bool
}

func (s Snapshot) identity() identity {
	return identity{s.Epoch, s.Commander, s.Session, s.System, s.RouteIdentity, s.NextName, s.NextAddress, s.GearDown, s.LightsOn, s.NightVision, s.CargoScoop, s.Hardpoints}
}

type Service struct {
	mu      sync.Mutex
	input   Input
	copy    func(string) error
	observe func() Snapshot
	config  Config
	keys    Bindings
	save    func(Config) error

	notes     map[string]string // per action: why its key is not usable
	sequence  identity
	ticket    string
	offered   string // last logged availability
	cancel    context.CancelFunc
	armed     armedKey // the running operation's action and key
	last      Operation
	lastEpoch uint64
	history   map[string]struct {
		epoch     uint64
		operation Operation
	}
	order []string

	poll         time.Duration
	focusTimeout time.Duration
	statusSettle time.Duration
	gearTimeout  time.Duration
	now          func() time.Time
	// timing of the route-targeting sequence (DefaultTargetTiming).
	timing TargetTiming
	// automatic: the running operation was started by Auto-target, not by
	// a click.
	automatic bool
}

func New(input Input, copyWaypoint func(string) error, observe func() Snapshot, config Config, keys Bindings, save func(Config) error) *Service {
	return &Service{
		input: input, copy: copyWaypoint, observe: observe, config: config, keys: keys, save: save,
		history: make(map[string]struct {
			epoch     uint64
			operation Operation
		}),
		poll: 75 * time.Millisecond, focusTimeout: 6 * time.Second, statusSettle: 1500 * time.Millisecond, gearTimeout: 4 * time.Second, now: time.Now,
		timing: DefaultTargetTiming,
	}
}

// SetInput installs the native input once the installation is known (22
// December: the first launch can locate it after the start). An input in use
// is never replaced.
func (s *Service) SetInput(input Input) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.input == nil && input != nil {
		s.input = input
	}
}

func (s *Service) capability() (bool, string) {
	if s.input == nil {
		if runtime.GOOS == "windows" {
			return false, "No supported Elite Dangerous installation was found. Use your game controls manually."
		}
		return false, "Native key input is unavailable on this platform. Use your game controls manually."
	}
	return true, ""
}

func (s *Service) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	supported, reason := s.capability()
	return Settings{Config: s.config, Platform: runtime.GOOS, Supported: supported, Reason: reason, Keys: Keys(), Presets: []string{}, ResolvedGear: s.keys.Gear, ResolvedMap: s.keys.Map,
		ResolvedLights: s.keys.Lights, ResolvedNightVision: s.keys.NightVision, ResolvedCargoScoop: s.keys.CargoScoop, ResolvedHardpoints: s.keys.Hardpoints}
}

func (s *Service) Configure(config Config, bindings Bindings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.save == nil {
		return errors.New("Native game control preferences unavailable")
	}
	if conflict := bindings.conflict(); conflict != "" {
		return errors.New(conflict)
	}
	if err := s.save(config); err != nil {
		return err
	}
	if s.cancel != nil {
		s.cancel()
	}
	s.config, s.keys = config, bindings
	s.ticket = ""
	return nil
}

// Bindings returns the keys in use.
func (s *Service) Bindings() Bindings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keys
}

// SetBindings replaces the resolved keys after the game's preset or its
// file changed. It sends nothing and does not touch the opt-in; a ticket
// issued for the earlier keys is no longer valid.
func (s *Service) SetBindings(bindings Bindings, notes map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.keys != bindings {
		s.keys, s.ticket = bindings, ""
		// An operation armed with a key the game no longer binds to its
		// action never sends it.
		if s.cancel != nil && (bindings.keyFor(s.armed.action) != s.armed.key || s.armed.action == Route && bindings.Target != s.armed.target) {
			s.cancel()
			diaglog.Info("game.control", "Armed action cancelled: its key binding changed", "action", s.armed.action)
		}
		diaglog.Info("game.control", "Key bindings resolved", "gear", bindings.Gear != "", "map", bindings.Map != "", "lights", bindings.Lights != "", "nightVision", bindings.NightVision != "", "cargoScoop", bindings.CargoScoop != "", "hardpoints", bindings.Hardpoints != "")
	}
	s.notes = notes
}

func (s *Service) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

// usable reports a Status that describes the running session's ship. Elite
// writes Status only when something changes, so its age says nothing: a ship
// parked for an hour is still in the state last written. A closed or crashed
// game has no focused window, and no input is ever sent without one.
func (s *Service) usable(v Snapshot) bool {
	// 12 December: the game stamps Status with its own clock, which can run
	// ahead of the PC's (about 13 s in the physical session). Freshness is
	// the order in which this host accepted Status records, never a
	// comparison of the two clocks.
	return v.Ready && v.Commander != "" && v.Session != "" && v.System != "" && !v.StatusAt.IsZero()
}

// unavailable says why an action cannot run now, or "". Start and the
// checks before input use the same rules as the view.
func (s *Service) unavailable(action string, v Snapshot) string {
	if action == Route {
		// 13 December: Route to next stop is the full targeting operation;
		// until the launcher setup made the game's bindings compatible it
		// sends nothing at all.
		if reason := s.targetingUnavailable(); reason != "" {
			return reason
		}
	}
	if !s.usable(v) {
		if v.Blocked != "" {
			return v.Blocked
		}
		return "Waiting for the game's ship status"
	}
	if action == Route {
		switch {
		case s.copy == nil:
			return "The gaming PC clipboard is unavailable"
		case !validNext(v):
			if v.RouteNote != "" {
				return v.RouteNote
			}
			return "No next stop"
		case !validAddress(v.NextAddress):
			return "The next stop has no system address, so its plotted route cannot be confirmed"
		case v.InDanger:
			return "Not available while in danger"
		case ScanCode(s.keys.Map) == 0:
			return s.keyNote(Route, "No usable Galaxy Map key")
		case v.GuiFocus == 6:
			// The map's own navigation position is unknown: never navigate
			// it blindly.
			return "Close the Galaxy Map first"
		case v.GuiFocus != 0:
			return "Close the open game panel first"
		}
		return ""
	}
	t := toggles[action]
	if ScanCode(t.key(s.keys)) == 0 {
		return s.keyNote(action, "No usable key for "+t.label)
	}
	switch action {
	case Gear, CargoScoop, Hardpoints:
		if v.Supercruise {
			return "Not available in supercruise"
		}
		if v.Docked {
			return "Not available while docked"
		}
		if v.Landed && action != CargoScoop {
			return "Not available while landed"
		}
	}
	if v.GuiFocus != 0 {
		return "Close the open game panel first"
	}
	return ""
}

func (s *Service) keyNote(action, fallback string) string {
	if note := s.notes[action]; note != "" {
		return note
	}
	return fallback + ". Set it in the launcher (General › Key Controls)"
}

func validNext(v Snapshot) bool {
	return v.RouteIdentity != "" && v.NextName != "" && len(v.NextName) <= 128 && utf8.ValidString(v.NextName) && !strings.ContainsAny(v.NextName, "\x00\r\n\t")
}

func (s *Service) updateTicket(v Snapshot) {
	key := v.identity()
	if key != s.sequence || s.ticket == "" {
		s.sequence = key
		var bytes [24]byte
		if _, err := rand.Read(bytes[:]); err != nil {
			s.ticket = ""
			return
		}
		s.ticket = base64.RawURLEncoding.EncodeToString(bytes[:])
	}
}

func (s *Service) View() View {
	v := s.observe()
	s.mu.Lock()
	defer s.mu.Unlock()
	supported, reason := s.capability()
	out := View{Platform: runtime.GOOS, Supported: supported, Enabled: s.config.Enabled, Reason: reason}
	if v.Epoch == s.lastEpoch && s.last.ID != "" {
		operation := s.last
		out.Operation = &operation
	}
	out.Busy = s.cancel != nil
	out.TargetingNote = s.targetingUnavailable()
	out.TargetingReady = supported && s.config.Enabled && out.TargetingNote == ""
	if !supported || !s.config.Enabled {
		return out
	}
	// The switches show the game's own flags, also while an operation runs.
	out.LightsOn, out.NightVisionOn = v.LightsOn, v.NightVision
	out.Unavailable = map[string]string{}
	available := ""
	for _, offer := range []struct {
		action string
		can    *bool
	}{{Gear, &out.CanToggleGear}, {Route, &out.CanPrepareRoute}, {Lights, &out.CanToggleLights}, {NightVision, &out.CanToggleNightVision}, {CargoScoop, &out.CanToggleCargoScoop}, {Hardpoints, &out.CanToggleHardpoints}} {
		if reason := s.unavailable(offer.action, v); reason != "" {
			out.Unavailable[offer.action] = reason
			available += offer.action + ": " + reason + "; "
			continue
		}
		*offer.can = !out.Busy
		available += offer.action + ": available; "
	}
	if available != s.offered {
		s.offered = available
		diaglog.Debug("game.control", "Availability changed", "actions", strings.TrimSuffix(available, "; "))
	}
	if out.Busy || len(out.Unavailable) == 1+len(toggles) {
		return out
	}
	s.updateTicket(v)
	out.Ticket = s.ticket
	return out
}

var requestID = regexp.MustCompile(`^[A-Za-z0-9_-]{12,80}$`)

// Start only accepts a typed, acknowledged request against a host issued
// intent. The RPC returns immediately while one host-wide operation runs.
// A ticket is good for one click: it is spent here, and the next one is
// issued only after the operation released the host. The player can always
// click again; nothing is repeated without a new click.
func (s *Service) Start(ctx context.Context, request Request, authorized, verifyBinding func() bool) (Operation, error) {
	op, err := s.start(ctx, request, authorized, verifyBinding)
	if err != nil {
		diaglog.Info("game.control", "Action refused", "action", loggedAction(request.Action), "reason", err.Error())
	}
	return op, err
}

func loggedAction(action string) string {
	if _, known := toggles[action]; known || action == Route {
		return action
	}
	return "unknown"
}

func (s *Service) start(ctx context.Context, request Request, authorized, verifyBinding func() bool) (Operation, error) {
	if _, isToggle := toggles[request.Action]; !request.Acknowledge || !requestID.MatchString(request.ID) || (!isToggle && request.Action != Route) || authorized == nil || !authorized() {
		return Operation{}, errors.New("Review and explicitly arm a supported game action")
	}
	v := s.observe()
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, exists := s.history[request.ID]; exists {
		if old.epoch != v.Epoch || old.operation.Action != request.Action {
			return Operation{}, errors.New("Operation ID already used")
		}
		return old.operation, nil
	}
	if s.cancel != nil {
		return Operation{}, errors.New("A game action is already in progress")
	}
	if s.input == nil || !s.config.Enabled {
		return Operation{}, errors.New("Game actions require launcher opt-in and a supported game installation")
	}
	if reason := s.unavailable(request.Action, v); reason != "" {
		return Operation{}, errors.New(reason)
	}
	s.updateTicket(v)
	if s.ticket == "" || request.Ticket != s.ticket {
		return Operation{}, errors.New("The game changed since this page loaded. Try again.")
	}
	s.ticket = ""
	return s.beginLocked(ctx, request.ID, request.Action, v, authorized, verifyBinding, false), nil
}

// beginLocked arms one operation (s.mu held, availability checked). A
// route whose verified in-game plot already ends at the next stop needs no
// input: it is recorded as done and nothing is armed.
func (s *Service) beginLocked(ctx context.Context, id, action string, v Snapshot, authorized, verifyBinding func() bool, automatic bool) Operation {
	s.order = append(s.order, id)
	if len(s.order) > 64 {
		delete(s.history, s.order[0])
		s.order = s.order[1:]
	}
	if action == Route && alreadyPlotted(v) {
		op := Operation{ID: id, Action: action, State: "confirmed", Detail: "The game route already ends at " + v.NextName + "."}
		s.record(v.Epoch, op)
		diaglog.Info("game.control", "Route already plotted; no input sent", "action", action, "automatic", automatic)
		return op
	}
	armed := armedKey{action, s.keys.keyFor(action), s.keys.Target}
	scan := ScanCode(armed.key)
	op := Operation{ID: id, Action: action, State: "waiting_focus", Detail: "Focus the Elite Dangerous game window within six seconds."}
	opCtx, cancel := context.WithCancel(ctx)
	s.cancel, s.armed, s.automatic = cancel, armed, automatic
	s.record(v.Epoch, op)
	binding := "preset"
	if (Bindings{Gear: s.config.GearKey, Map: s.config.MapKey, Lights: s.config.LightsKey, NightVision: s.config.NightVisionKey, CargoScoop: s.config.CargoScoopKey, Hardpoints: s.config.HardpointsKey}).keyFor(op.Action) != "" {
		binding = "manual"
	}
	diaglog.Info("game.control", "Action armed", "action", op.Action, "binding", binding, "automatic", automatic)
	go s.execute(opCtx, cancel, authorized, verifyBinding, op, v, armed, scan, automatic)
	return op
}

func (s *Service) record(epoch uint64, op Operation) {
	s.last, s.lastEpoch = op, epoch
	s.history[op.ID] = struct {
		epoch     uint64
		operation Operation
	}{epoch, op}
}

func (s *Service) execute(ctx context.Context, cancel context.CancelFunc, authorized, verifyBinding func() bool, op Operation, initial Snapshot, armed armedKey, scan uint16, automatic bool) {
	update := func(state, detail string) {
		op.State, op.Detail = state, detail
		s.mu.Lock()
		s.record(initial.Epoch, op)
		s.mu.Unlock()
	}
	// finish records the outcome and releases the host in one step: no view
	// can show a finished operation without the next click being possible.
	finish := func(state, detail string) {
		op.State, op.Detail = state, detail
		s.mu.Lock()
		s.record(initial.Epoch, op)
		s.cancel, s.ticket, s.armed, s.automatic = nil, "", armedKey{}, false
		s.mu.Unlock()
		cancel()
		diaglog.Info("game.control", "Action finished; controls released", "action", op.Action, "state", state, "detail", detail)
	}
	// changed names the first reason the game context no longer matches the
	// armed one ("" when it does), so a cancellation says exactly why.
	changed := func(current Snapshot) string {
		switch {
		case ctx.Err() != nil:
			return "cancelled by the launcher or a newer setting"
		case !authorized():
			return "the display disconnected, was revoked or the commander changed"
		case current.Epoch != initial.Epoch || current.Commander != initial.Commander:
			return "the commander changed"
		case current.Session != initial.Session:
			return "the game session or ship changed"
		case current.System != initial.System:
			return "the ship left the system"
		case !s.usable(current):
			if current.Blocked != "" {
				return "the game state does not allow it: " + current.Blocked
			}
			return "no current ship status"
		case op.Action == Route && (current.RouteIdentity != initial.RouteIdentity || current.NextName != initial.NextName || current.NextAddress != initial.NextAddress):
			return "the itinerary changed"
		}
		return ""
	}
	changedBeforeInput := func(current Snapshot) string {
		if reason := changed(current); reason != "" {
			return reason
		}
		if current.GuiFocus != initial.GuiFocus || current.GearDown != initial.GearDown || current.LightsOn != initial.LightsOn ||
			current.NightVision != initial.NightVision || current.CargoScoop != initial.CargoScoop || current.Hardpoints != initial.Hardpoints {
			return "the game state changed before input"
		}
		if !s.allowedNow(op.Action, current) {
			return "the action is no longer available"
		}
		return ""
	}
	cancelled := func(when, reason string) {
		diaglog.Info("game.control", "Action cancelled", "action", op.Action, "when", when, "reason", reason)
		finish("cancelled", "Cancelled "+when+": "+reason+".")
	}
	var target Window
	focusBy := s.now().Add(s.focusTimeout)
	if automatic {
		// 13 December (second round): Auto-target never waits for focus; a
		// game that is not in the foreground when the cooldown ends is
		// skipped (StartAutomatic checks it; this covers a change since).
		focusBy = s.now()
	}
	// Input needs a completed Status read: while the newest read caught the
	// game writing the file, wait (bounded) for the completed write.
	settleBy := s.now().Add(s.statusSettle)
	for {
		current := s.observe()
		if reason := changedBeforeInput(current); reason != "" {
			cancelled("before input", reason)
			return
		}
		if current.StatusUncertain {
			if !s.now().Before(settleBy) {
				cancelled("before input", "the game's Status file stayed unreadable")
				return
			}
		} else if target = s.input.Foreground(); target.Handle != 0 {
			break
		} else if !s.now().Before(focusBy) {
			diaglog.Info("game.control", "Action not sent", "action", op.Action, "reason", "the game window did not gain focus")
			finish("failed", "The supported game window did not gain focus. No input was sent.")
			return
		}
		if !s.wait(ctx) {
			cancelled("before input", changed(s.observe()))
			return
		}
	}
	// The files are read again (verifyBinding: they still resolve to the
	// keys in use), and the key in use is still the armed one. Together the
	// game still binds exactly the armed key to this action.
	armedStillBound := func() bool {
		if verifyBinding != nil && !verifyBinding() {
			return false
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.keys.keyFor(armed.action) == armed.key && (armed.action != Route || s.keys.Target == armed.target)
	}
	if !armedStillBound() {
		cancelled("before input", "the key binding changed")
		return
	}

	if op.Action == Route {
		// 13 December: the typed route-targeting operation.
		// 15 December: one immutable timing snapshot for the whole
		// operation; a change in the launcher applies to the next one.
		s.mu.Lock()
		timing := s.timing
		s.mu.Unlock()
		s.runTarget(ctx, targetRun{timing: timing, target: target, op: op, initial: initial, update: update, finish: finish, cancelled: cancelled, changed: changed, bound: armedStillBound, armed: armed})
		return
	}
	if current := s.observe(); changedBeforeInput(current) != "" || current.StatusUncertain {
		reason := changedBeforeInput(current)
		if reason == "" {
			reason = "the game's Status file was being written"
		}
		cancelled("before input", reason)
		return
	}
	if s.input.Foreground() != target {
		cancelled("before input", "the game window lost focus")
		return
	}
	if !armedStillBound() {
		cancelled("before input", "the key binding changed")
		return
	}
	sentSeq := s.observe().StatusSeq
	if err := s.input.Tap(target, scan); err != nil {
		finish("failed", "The game did not accept the requested input pair. Check the binding and focus.")
		return
	}
	diaglog.Info("game.control", "Key sent", "action", op.Action)
	update("checking", strings.ToUpper(toggles[op.Action].label[:1])+toggles[op.Action].label[1:]+" input sent. Waiting for new game status.")
	deadline := s.now().Add(s.gearTimeout)
	for {
		current := s.observe()
		// A Status write in progress is not a context change: the last
		// accepted Status stays current until the completed write arrives.
		if reason := changed(current); reason != "" {
			cancelled("while waiting for the game", reason)
			return
		}
		if s.input.Foreground() != target {
			cancelled("while waiting for the game", "the game window lost focus")
			return
		}
		// Confirmation is a Status this host accepted after the key was
		// sent, with the action's flag changed. A re-read of unchanged data
		// is not a new observation (the reader deduplicates it).
		if t := toggles[op.Action]; current.StatusSeq > sentSeq && t.state(current) != t.state(initial) {
			finish("confirmed", "The game reported the expected "+t.label+" change.")
			return
		}
		if !s.now().Before(deadline) {
			finish("unconfirmed", "No new "+toggles[op.Action].label+" change was confirmed. Check the game directly.")
			return
		}
		if !s.wait(ctx) {
			cancelled("while waiting for the game", changed(s.observe()))
			return
		}
	}
}

// allowedNow rechecks an action's own rules with the host lock held.
func (s *Service) allowedNow(action string, v Snapshot) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unavailable(action, v) == ""
}

func (s *Service) wait(ctx context.Context) bool {
	t := time.NewTimer(s.poll)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}
