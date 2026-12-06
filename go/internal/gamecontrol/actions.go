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

type Config struct {
	Enabled        bool   `json:"enabled"`
	Preset         string `json:"preset"`
	GearKey        string `json:"gearKey"`
	MapKey         string `json:"mapKey"`
	LightsKey      string `json:"lightsKey,omitempty"`
	NightVisionKey string `json:"nightVisionKey,omitempty"`
}

type Bindings struct{ Gear, Map, Lights, NightVision, CargoScoop, Hardpoints string }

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
	GuiFocus        int
	GearDown        bool
	LightsOn        bool
	NightVision     bool
	CargoScoop      bool
	Hardpoints      bool
	Supercruise     bool
	StatusAt        time.Time
	RouteIdentity   string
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
}

type Settings struct {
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

	sequence            identity
	ticket              string
	usedGear, usedRoute bool
	used                map[string]bool
	cancel              context.CancelFunc
	last                Operation
	lastEpoch           uint64
	history             map[string]struct {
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
		poll: 75 * time.Millisecond, focusTimeout: 6 * time.Second, gearTimeout: 4 * time.Second, routeTimeout: 20 * time.Second, now: time.Now,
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

func (s *Service) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *Service) usable(v Snapshot) bool {
	age := s.now().Sub(v.StatusAt)
	return v.Ready && v.Commander != "" && v.Session != "" && v.System != "" && age >= -2*time.Second && age <= 30*time.Second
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
		s.usedGear, s.usedRoute = false, false
		s.used = map[string]bool{}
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
	if !supported || !s.config.Enabled || !s.usable(v) || s.cancel != nil {
		return out
	}
	s.updateTicket(v)
	if s.ticket == "" {
		return out
	}
	out.CanToggleGear = !v.Supercruise && v.GuiFocus == 0 && ScanCode(s.keys.Gear) != 0 && !s.usedGear
	out.CanPrepareRoute = validNext(v) && (v.GuiFocus == 6 || (v.GuiFocus == 0 && ScanCode(s.keys.Map) != 0)) && !s.usedRoute && s.copy != nil
	out.LightsOn, out.NightVisionOn = v.LightsOn, v.NightVision
	out.CanToggleLights = v.GuiFocus == 0 && ScanCode(s.keys.Lights) != 0 && !s.used[Lights]
	out.CanToggleNightVision = v.GuiFocus == 0 && ScanCode(s.keys.NightVision) != 0 && !s.used[NightVision]
	out.CanToggleCargoScoop = v.GuiFocus == 0 && ScanCode(s.keys.CargoScoop) != 0 && !s.used[CargoScoop]
	out.CanToggleHardpoints = v.GuiFocus == 0 && !v.Supercruise && ScanCode(s.keys.Hardpoints) != 0 && !s.used[Hardpoints]
	if out.CanToggleGear || out.CanPrepareRoute || out.CanToggleLights || out.CanToggleNightVision || out.CanToggleCargoScoop || out.CanToggleHardpoints {
		out.Ticket = s.ticket
	}
	return out
}

var requestID = regexp.MustCompile(`^[A-Za-z0-9_-]{12,80}$`)

// Start only accepts a typed, acknowledged request against a host issued
// intent. The RPC returns immediately while one host-wide operation runs.
func (s *Service) Start(ctx context.Context, request Request, authorized, verifyBinding func() bool) (Operation, error) {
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
	if s.input == nil || !s.config.Enabled || !s.usable(v) {
		return Operation{}, errors.New("Game actions require launcher opt-in and fresh in-game flight status")
	}
	s.updateTicket(v)
	if s.ticket == "" || request.Ticket != s.ticket {
		return Operation{}, errors.New("Game context changed. Review the action again.")
	}
	var scan uint16
	switch request.Action {
	case Gear:
		scan = ScanCode(s.keys.Gear)
		if v.Supercruise || v.GuiFocus != 0 || scan == 0 || s.usedGear {
			return Operation{}, errors.New("Landing gear action is unavailable for the current context")
		}
		s.usedGear = true
	case Route:
		scan = ScanCode(s.keys.Map)
		if s.copy == nil || !validNext(v) || (v.GuiFocus != 6 && (v.GuiFocus != 0 || scan == 0)) || s.usedRoute {
			return Operation{}, errors.New("The next active waypoint cannot be prepared")
		}
		s.usedRoute = true
	case Lights, NightVision, CargoScoop, Hardpoints:
		t := toggles[request.Action]
		scan = ScanCode(t.key(s.keys))
		if v.GuiFocus != 0 || scan == 0 || s.used[request.Action] || (request.Action == Hardpoints && v.Supercruise) {
			return Operation{}, errors.New("The " + t.label + " action is unavailable for the current context or binding")
		}
		s.used[request.Action] = true
	}
	op := Operation{ID: request.ID, Action: request.Action, State: "waiting_focus", Detail: "Focus the Elite Dangerous game window within six seconds."}
	opCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.order = append(s.order, request.ID)
	if len(s.order) > 64 {
		delete(s.history, s.order[0])
		s.order = s.order[1:]
	}
	s.record(v.Epoch, op)
	go s.execute(opCtx, cancel, authorized, verifyBinding, op, v, scan)
	return op, nil
}

func (s *Service) record(epoch uint64, op Operation) {
	s.last, s.lastEpoch = op, epoch
	s.history[op.ID] = struct {
		epoch     uint64
		operation Operation
	}{epoch, op}
}

func (s *Service) execute(ctx context.Context, cancel context.CancelFunc, authorized, verifyBinding func() bool, op Operation, initial Snapshot, scan uint16) {
	sideEffect := false
	defer func() {
		cancel()
		s.mu.Lock()
		s.cancel = nil
		if !sideEffect && s.sequence == initial.identity() {
			switch op.Action {
			case Gear:
				s.usedGear = false
			case Route:
				s.usedRoute = false
			default:
				delete(s.used, op.Action)
			}
		}
		s.mu.Unlock()
	}()
	update := func(state, detail string) {
		op.State, op.Detail = state, detail
		s.mu.Lock()
		s.record(initial.Epoch, op)
		s.mu.Unlock()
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
			current.CargoScoop == initial.CargoScoop && current.Hardpoints == initial.Hardpoints &&
			(op.Action != Gear && op.Action != Hardpoints || !current.Supercruise)
	}
	var target Window
	focusBy := s.now().Add(s.focusTimeout)
	for checkBeforeInput() {
		target = s.input.Foreground()
		if target.Handle != 0 {
			break
		}
		if !s.now().Before(focusBy) {
			update("failed", "The supported game window did not gain focus. No input was sent.")
			return
		}
		if !s.wait(ctx) {
			break
		}
	}
	if target.Handle == 0 || !checkBeforeInput() {
		update("cancelled", "Game context or permission changed before input.")
		return
	}
	if verifyBinding != nil && !verifyBinding() {
		update("cancelled", "The installed binding changed. Review the launcher settings before arming again.")
		return
	}

	if op.Action == Route {
		if s.input.Foreground() != target || !checkBeforeInput() {
			update("cancelled", "Game focus or waypoint changed before copying.")
			return
		}
		sideEffect = true
		if err := s.copy(initial.NextName); err != nil {
			update("failed", "Could not copy the verified waypoint to the host clipboard.")
			return
		}
	}
	if !checkBeforeInput() || s.input.Foreground() != target {
		update("cancelled", "Game focus, permission, or flight context changed before input.")
		return
	}
	sentAt := s.now().Truncate(time.Second)
	if op.Action != Route || initial.GuiFocus != 6 {
		sideEffect = true
		if err := s.input.Tap(target, scan); err != nil {
			update("failed", "The game did not accept the requested input pair. Check the binding and focus.")
			return
		}
	}
	timeout := s.gearTimeout
	if op.Action == Route {
		timeout = s.routeTimeout
		update("checking", "Waypoint copied. Open the in-game Galaxy Map if needed and finish the search and plot there.")
	} else {
		update("checking", strings.ToUpper(toggles[op.Action].label[:1])+toggles[op.Action].label[1:]+" input sent. Waiting for new game status.")
	}
	deadline := s.now().Add(timeout)
	for {
		current := s.observe()
		if !stillAuthorized() || !contextMatches(current) || s.input.Foreground() != target {
			update("cancelled", "Game focus, permission, or flight context changed while waiting for confirmation.")
			return
		}
		if t, isToggle := toggles[op.Action]; isToggle && current.StatusAt.After(initial.StatusAt) && !current.StatusAt.Before(sentAt) && t.state(current) != t.state(initial) {
			update("confirmed", "The game reported the expected "+t.label+" change.")
			return
		}
		if op.Action == Route && current.PlotAt.After(initial.PlotAt) && !current.PlotAt.Before(sentAt) && current.PlotDestination == initial.NextAddress && initial.NextAddress != "" {
			// G4I final refinement: after a verified plot, close the Galaxy
			// Map with one tap of the same binding, only while it is still
			// open in the focused game. The plot itself stays the player's.
			if scan := ScanCode(s.keys.Map); scan != 0 && current.GuiFocus == 6 && stillAuthorized() && s.input.Foreground() == target {
				sideEffect = true
				if err := s.input.Tap(target, scan); err == nil {
					closeBy := s.now().Add(s.routeCloseTimeout())
					for s.now().Before(closeBy) && s.wait(ctx) {
						if s.observe().GuiFocus != 6 {
							break
						}
					}
				}
			}
			update("confirmed", "The game reported a new plotted route to the verified waypoint.")
			return
		}
		if !s.now().Before(deadline) {
			if op.Action == Route {
				update("manual", "Waypoint copied. Complete or verify the plot in the in-game Galaxy Map.")
			} else {
				update("unconfirmed", "No new "+toggles[op.Action].label+" change was confirmed. Check the game directly.")
			}
			return
		}
		if !s.wait(ctx) {
			update("cancelled", "Action cancelled while waiting for game evidence.")
			return
		}
	}
}

// routeCloseTimeout bounds the wait for the Galaxy Map to close.
func (s *Service) routeCloseTimeout() time.Duration {
	if s.gearTimeout > 0 && s.gearTimeout < 3*time.Second {
		return s.gearTimeout
	}
	return 3 * time.Second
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
