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

type Bindings struct{ Gear, Map, Lights, NightVision, CargoScoop, Hardpoints string }

// keyFor returns the key an action uses.
func (b Bindings) keyFor(action string) string {
	if t, isToggle := toggles[action]; isToggle {
		return t.key(b)
	}
	return b.Map
}

// armedKey is the action and key an operation was armed with. The key sent
// is this one, so it must still be the action's key when input is sent.
type armedKey struct{ action, key string }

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

type Snapshot struct {
	Epoch           uint64
	Commander       string
	Session         string
	System          string
	Ready           bool
	Blocked         string // why Ready is false, for the player
	Docked, Landed  bool
	InDanger        bool
	GuiFocus        int
	GearDown        bool
	LightsOn        bool
	NightVision     bool
	CargoScoop      bool
	Hardpoints      bool
	Supercruise     bool
	StatusAt        time.Time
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
	CanToggleLights      bool       `json:"canToggleLights"`
	CanToggleNightVision bool       `json:"canToggleNightVision"`
	LightsOn             bool       `json:"lightsOn"`
	NightVisionOn        bool       `json:"nightVisionOn"`
	CanToggleCargoScoop  bool       `json:"canToggleCargoScoop"`
	CanToggleHardpoints  bool       `json:"canToggleHardpoints"`
	Ticket               string     `json:"ticket,omitempty"`
	Operation            *Operation `json:"operation,omitempty"`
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
	gearTimeout  time.Duration
	routeTimeout time.Duration
	now          func() time.Time
}

func New(input Input, copyWaypoint func(string) error, observe func() Snapshot, config Config, keys Bindings, save func(Config) error) *Service {
	return &Service{
		input: input, copy: copyWaypoint, observe: observe, config: config, keys: keys, save: save,
		history: make(map[string]struct {
			epoch     uint64
			operation Operation
		}),
		poll: 75 * time.Millisecond, focusTimeout: 6 * time.Second, gearTimeout: 4 * time.Second, routeTimeout: 3 * time.Second, now: time.Now,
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
		if s.cancel != nil && bindings.keyFor(s.armed.action) != s.armed.key {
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
	return v.Ready && v.Commander != "" && v.Session != "" && v.System != "" && !v.StatusAt.IsZero() && s.now().Sub(v.StatusAt) >= -2*time.Second
}

// unavailable says why an action cannot run now, or "". Start and the
// checks before input use the same rules as the view.
func (s *Service) unavailable(action string, v Snapshot) string {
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
		case v.InDanger:
			return "Not available while in danger"
		case v.GuiFocus == 6:
			return ""
		case ScanCode(s.keys.Map) == 0:
			return s.keyNote(Route, "No usable Galaxy Map key")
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
	armed := armedKey{request.Action, s.keys.keyFor(request.Action)}
	scan := ScanCode(armed.key)
	op := Operation{ID: request.ID, Action: request.Action, State: "waiting_focus", Detail: "Focus the Elite Dangerous game window within six seconds."}
	opCtx, cancel := context.WithCancel(ctx)
	s.cancel, s.armed = cancel, armed
	s.order = append(s.order, request.ID)
	if len(s.order) > 64 {
		delete(s.history, s.order[0])
		s.order = s.order[1:]
	}
	s.record(v.Epoch, op)
	binding := "preset"
	if (Bindings{Gear: s.config.GearKey, Map: s.config.MapKey, Lights: s.config.LightsKey, NightVision: s.config.NightVisionKey, CargoScoop: s.config.CargoScoopKey, Hardpoints: s.config.HardpointsKey}).keyFor(op.Action) != "" {
		binding = "manual"
	}
	diaglog.Info("game.control", "Action armed", "action", op.Action, "binding", binding, "mapAlreadyOpen", op.Action == Route && v.GuiFocus == 6)
	go s.execute(opCtx, cancel, authorized, verifyBinding, op, v, armed, scan)
	return op, nil
}

func (s *Service) record(epoch uint64, op Operation) {
	s.last, s.lastEpoch = op, epoch
	s.history[op.ID] = struct {
		epoch     uint64
		operation Operation
	}{epoch, op}
}

func (s *Service) execute(ctx context.Context, cancel context.CancelFunc, authorized, verifyBinding func() bool, op Operation, initial Snapshot, armed armedKey, scan uint16) {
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
		s.cancel, s.ticket, s.armed = nil, "", armedKey{}
		s.mu.Unlock()
		cancel()
		diaglog.Info("game.control", "Action finished; controls released", "action", op.Action, "state", state, "detail", detail)
	}
	stillAuthorized := func() bool { return ctx.Err() == nil && authorized() }
	contextMatches := func(current Snapshot) bool {
		return s.usable(current) && current.Epoch == initial.Epoch &&
			current.Commander == initial.Commander && current.Session == initial.Session && current.System == initial.System &&
			(op.Action != Route || (current.RouteIdentity == initial.RouteIdentity && current.NextName == initial.NextName && current.NextAddress == initial.NextAddress))
	}
	checkBeforeInput := func() bool {
		current := s.observe()
		return stillAuthorized() && contextMatches(current) && current.GuiFocus == initial.GuiFocus && current.GearDown == initial.GearDown &&
			current.LightsOn == initial.LightsOn && current.NightVision == initial.NightVision &&
			current.CargoScoop == initial.CargoScoop && current.Hardpoints == initial.Hardpoints && s.allowedNow(op.Action, current)
	}
	var target Window
	focusBy := s.now().Add(s.focusTimeout)
	for checkBeforeInput() {
		target = s.input.Foreground()
		if target.Handle != 0 {
			break
		}
		if !s.now().Before(focusBy) {
			finish("failed", "The supported game window did not gain focus. No input was sent.")
			return
		}
		if !s.wait(ctx) {
			break
		}
	}
	if target.Handle == 0 || !checkBeforeInput() {
		finish("cancelled", "Game context or permission changed before input.")
		return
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
		return s.keys.keyFor(armed.action) == armed.key
	}
	if !armedStillBound() {
		finish("cancelled", "The installed binding changed. Review the launcher settings before arming again.")
		return
	}

	if op.Action == Route {
		if s.input.Foreground() != target || !checkBeforeInput() {
			finish("cancelled", "Game focus or waypoint changed before copying.")
			return
		}
		if err := s.copy(initial.NextName); err != nil {
			finish("failed", "Could not copy the verified waypoint to the host clipboard.")
			return
		}
		diaglog.Info("game.control", "Next stop copied to the clipboard", "action", op.Action)
		// 11 December: the map is left open for the player, who searches
		// and plots there. ERIDION never closes it.
		if initial.GuiFocus == 6 {
			finish("confirmed", "Waypoint copied. The Galaxy Map is open.")
			return
		}
	}
	if !checkBeforeInput() || s.input.Foreground() != target || !armedStillBound() {
		finish("cancelled", "Game focus, permission, or flight context changed before input.")
		return
	}
	sentAt := s.now().Truncate(time.Second)
	if err := s.input.Tap(target, scan); err != nil {
		finish("failed", "The game did not accept the requested input pair. Check the binding and focus.")
		return
	}
	diaglog.Info("game.control", "Key sent", "action", op.Action)
	timeout := s.gearTimeout
	if op.Action == Route {
		timeout = s.routeTimeout
		update("checking", "Waypoint copied. Waiting for the Galaxy Map.")
	} else {
		update("checking", strings.ToUpper(toggles[op.Action].label[:1])+toggles[op.Action].label[1:]+" input sent. Waiting for new game status.")
	}
	deadline := s.now().Add(timeout)
	for {
		current := s.observe()
		if op.Action == Route && current.GuiFocus == 6 {
			// The map opened: finished, whatever the player does next.
			finish("confirmed", "Waypoint copied. The Galaxy Map is open.")
			return
		}
		if !stillAuthorized() || !contextMatches(current) || s.input.Foreground() != target {
			finish("cancelled", "Game focus, permission, or flight context changed while waiting for confirmation.")
			return
		}
		if t, isToggle := toggles[op.Action]; isToggle && !current.StatusAt.Before(sentAt) && t.state(current) != t.state(initial) {
			finish("confirmed", "The game reported the expected "+t.label+" change.")
			return
		}
		if !s.now().Before(deadline) {
			if op.Action == Route {
				finish("unconfirmed", "Waypoint copied. The game did not report an open Galaxy Map.")
			} else {
				finish("unconfirmed", "No new "+toggles[op.Action].label+" change was confirmed. Check the game directly.")
			}
			return
		}
		if !s.wait(ctx) {
			finish("cancelled", "Action cancelled while waiting for game evidence.")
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
