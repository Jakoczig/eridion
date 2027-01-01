package webapp

import (
	"context"
	"encoding/json"
	"github.com/Jakoczig/eridion/go/internal/community"
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/docking"
	"github.com/Jakoczig/eridion/go/internal/fieldops"
	"github.com/Jakoczig/eridion/go/internal/gamestate"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/navcontext"
	"github.com/Jakoczig/eridion/go/internal/paritystate"
	"github.com/Jakoczig/eridion/go/internal/perfstats"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

func (s *Server) loadingStatus(importing bool) map[string]any {
	marker := s.prototype()
	return map[string]any{"loadingComplete": !importing, "loadingInProgress": importing, "numberOfFiles": 0, "numberOfEventsImported": 0, "numberOfLogLines": 0, "logSizeInBytes": 0, "offline": marker["offline"], "stage": marker["stage"]}
}

// gameplayLoading: a gameplay terminal is ready when the journal history is
// loaded and the startup service checks have answered (or their time limit
// passed).
func (s *Server) gameplayLoading(importing, servicesChecking bool) map[string]any {
	m := s.loadingStatus(importing || servicesChecking)
	if servicesChecking {
		m["servicesChecking"] = true
	}
	return m
}

func (s *Server) socket(w http.ResponseWriter, r *http.Request) {
	token := s.sessions.token(r)
	if !s.sameOrigin(r) || !s.sessions.valid(token) {
		http.Error(w, "Forbidden", 403)
		return
	}
	// Launcher management is bound to the connection the launcher window
	// opens (scope=launcher); every other owner connection is a gameplay
	// display with exactly the paired-display capability set.
	scope := scopeGameplay
	if r.URL.Query().Get("scope") == scopeLauncher {
		scope = scopeLauncher
	}
	s.serveSocket(w, r, socketPrincipal{role: "owner", scope: scope, url: s.url, valid: func() bool { return s.sessions.valid(token) }})
}

type socketPrincipal struct {
	role, scope, url, deviceID, token string
	valid                             func() bool
	remote                            *remoteManager
	epoch                             uint64
	lan                               bool
	// canonical marks the ERIDION terminal (compat=g4a): it decides its own
	// automatic navigation, so it receives renderer capabilities only.
	canonical bool
}

func (s *Server) serveSocket(w http.ResponseWriter, r *http.Request, principal socketPrincipal) {
	legacyTrial := s.legacyTrial && r.URL.Query().Get("compat") == "g4a" && principal.scope != scopeLauncher
	principal.canonical = legacyTrial
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	if principal.remote != nil {
		m := principal.remote
		m.mu.Lock()
		valid := principal.lan
		if !principal.lan {
			_, valid = m.findLocked(principal.token)
		}
		count := 0
		for _, id := range m.connections {
			if id == principal.deviceID {
				count++
			}
		}
		if !valid || m.epoch != principal.epoch || m.http == nil || len(m.connections) >= 64 || count >= 4 {
			m.mu.Unlock()
			conn.CloseNow()
			return
		}
		m.connections[conn] = principal.deviceID
		m.mu.Unlock()
		defer func() { m.mu.Lock(); delete(m.connections, conn); m.mu.Unlock() }()
	}
	s.socketMu.Lock()
	if s.closing {
		s.socketMu.Unlock()
		_ = conn.CloseNow()
		return
	}
	s.sockets[conn] = principal.scope
	s.socketMu.Unlock()
	if principal.lan {
		diaglog.Info("lan.display", "LAN display connected", "device", diaglog.Commander(principal.deviceID))
		defer diaglog.Info("lan.display", "LAN display disconnected", "device", diaglog.Commander(principal.deviceID))
	}
	defer func() { _ = conn.CloseNow(); s.socketMu.Lock(); delete(s.sockets, conn); s.socketMu.Unlock() }()
	conn.SetReadLimit(1 << 20)
	readCtx, cancelRead := context.WithCancel(context.Background())
	defer cancelRead()
	go func() {
		ticker := time.NewTicker(s.pingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-readCtx.Done():
				return
			case <-ticker.C:
				if !principal.valid() {
					conn.CloseNow()
					return
				}
				pingCtx, cancel := context.WithTimeout(readCtx, s.pongTimeout)
				err := conn.Ping(pingCtx)
				cancel()
				if err != nil {
					if readCtx.Err() == nil {
						diaglog.Warn("socket.lifecycle", "Display did not answer the keep-alive; connection closed", "display", diaglog.Commander(principal.deviceID), "lan", principal.lan)
					}
					conn.CloseNow()
					return
				}
			}
		}
	}()
	var writeMu sync.Mutex
	var wishlistFID string
	display := principal.deviceID
	if display == "" {
		display = "main"
	}
	diaglog.Info("socket.lifecycle", "Terminal connection opened", "display", diaglog.Commander(display), "lan", principal.lan, "scope", string(principal.scope))
	var cancelLookup context.CancelFunc
	var cancelSearch context.CancelFunc
	// lookupMu: newLookup is called from inline and read-lane handlers.
	var lookupMu sync.Mutex
	newLookup := func() context.Context {
		lookupMu.Lock()
		defer lookupMu.Unlock()
		if cancelLookup != nil {
			cancelLookup()
		}
		ctx, cancel := context.WithCancel(readCtx)
		cancelLookup = cancel
		return ctx
	}
	var journalRequested atomic.Bool
	var providerRequested atomic.Bool
	var contextRequested atomic.Bool
	var spatialRequested atomic.Bool
	var landingPadRequested atomic.Bool
	var fuelRequested atomic.Bool
	var telemetryRequested atomic.Bool
	// communityBase is the consent revision (+1; 0 = never requested) this
	// connection last observed; set when community data are served.
	var communityBase atomic.Uint64
	var navRequested, surveyRequested, navDelivered, surveyDelivered atomic.Bool
	var shipRequested, shipDelivered atomic.Bool
	var workspaceRequested, workspaceDelivered atomic.Bool
	navigationReady := func() {
		if principal.role == "owner" && (!s.g2e || (workspaceRequested.Load() && workspaceDelivered.Load())) && (!s.g2d || (shipRequested.Load() && shipDelivered.Load())) && navRequested.Load() && surveyRequested.Load() && navDelivered.Load() && surveyDelivered.Load() {
			s.navigationReadyOnce.Do(func() { close(s.navigationReady) })
		}
	}
	send := func(value any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		if !principal.valid() {
			return context.Canceled
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		recordFrame(value, len(data))
		return conn.Write(ctx, websocket.MessageText, data)
	}
	// These closures retain only the authenticated display's server-side grant.
	// No FID, credential or session token goes into a provider request.
	queueLookup := func(ctx context.Context, epoch uint64, point navcontext.Point, stillRelevant func() bool) community.Ticket {
		if s.community == nil || point.Address == "" {
			return community.Ticket{}
		}
		fid := s.game.FieldCommander()
		_, origin := s.game.SystemIdentity()
		if fid == "" || origin == "" {
			return community.Ticket{}
		}
		revision, _ := s.community.Revision()
		communityBase.Store(revision + 1)
		valid := func() bool {
			if !principal.valid() || s.account.current() != epoch || s.game.FieldCommander() != fid {
				return false
			}
			_, current := s.game.SystemIdentity()
			return current == origin && stillRelevant()
		}
		return s.community.Schedule(ctx, display, point.Name, point.Address, point.Coordinates == nil && point.Source != "current", valid)
	}
	waitLookup := func(ctx context.Context, ticket community.Ticket) {
		if ticket.Immediate {
			select {
			case <-ticket.Done:
			case <-ctx.Done():
			}
		}
	}
	sendRaw := func(name string, frame []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		if !principal.valid() {
			return context.Canceled
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		recordFrame(map[string]any{"name": name}, len(frame))
		return conn.Write(ctx, websocket.MessageText, frame)
	}
	var bioSubscribed atomic.Bool
	bioResync := make(chan struct{}, 1)
	initialImport := legacyTrial && s.game != nil && s.game.Snapshot().ImportInProgress
	// Startup service checks: a gameplay terminal opened in the first
	// seconds waits (at most serviceGateLimit) until they have answered.
	servicesPending := legacyTrial && !s.serviceGateOpen()
	if send(map[string]any{"name": "loadingProgress", "message": s.gameplayLoading(initialImport, servicesPending)}) != nil {
		return
	}
	if servicesPending {
		go func() {
			select {
			case <-s.serviceGate():
				if s.game == nil || !s.game.Snapshot().ImportInProgress {
					_ = send(map[string]any{"name": "loadingProgress", "message": s.loadingStatus(false)})
				}
			case <-readCtx.Done():
			}
		}()
	}
	// Account epoch: every connection learns the epoch it was opened under.
	// A commander switch closes gameplay connections (see accountSwitched);
	// the launcher connection stays open and is told the new epoch.
	connEpoch, epochChanged := s.account.watch()
	if send(map[string]any{"name": "accountEpoch", "message": map[string]any{"epoch": connEpoch}}) != nil {
		return
	}
	go func() {
		changed := epochChanged
		for {
			select {
			case <-readCtx.Done():
				return
			case <-changed:
				var epoch uint64
				epoch, changed = s.account.watch()
				if principal.scope != scopeLauncher {
					conn.CloseNow()
					return
				}
				if send(map[string]any{"name": "accountEpoch", "message": map[string]any{"epoch": epoch}}) != nil {
					return
				}
			}
		}
	}()
	if legacyTrial && s.routeEnrichment != nil {
		go func() {
			for {
				changed := s.routeEnrichment.changed()
				select {
				case <-readCtx.Done():
					return
				case <-changed:
					if send(map[string]any{"name": "syncMessage", "epoch": connEpoch, "message": map[string]string{"name": "g4cRouteEnriched"}}) != nil {
						return
					}
				}
			}
		}()
	}
	if legacyTrial && s.g2e && s.game != nil && principal.scope != scopeLauncher {
		go func() {
			timer := time.NewTimer(time.Hour)
			timer.Stop()
			defer timer.Stop()
			var lastRevision uint64
			var lastVisible, sent bool
			for {
				timer.Stop()
				var changed <-chan struct{}
				var expiry <-chan time.Time
				if bioSubscribed.Load() && s.account.current() == connEpoch {
					view, deadline, signal := s.game.BioSurfaceSignal()
					changed = signal
					if !deadline.IsZero() {
						timer.Reset(time.Until(deadline))
						expiry = timer.C
					}
					visible := view.Radar != nil
					if !sent || view.Revision != lastRevision || visible != lastVisible {
						if send(map[string]any{"name": "goBioSurfaceChanged", "epoch": connEpoch, "message": bioSurfacePayload(view)}) != nil {
							return
						}
						lastRevision, lastVisible, sent = view.Revision, visible, true
					}
				} else {
					sent = false
				}
				select {
				case <-readCtx.Done():
					return
				case <-changed:
				case <-expiry:
				case <-bioResync:
					sent = false
				}
			}
		}()
	}
	contextResync := make(chan struct{}, 1)
	// The context this connection last received, by push or by an explicit
	// getGoNavigationContext reply; the push loop never resends it.
	var contextMu sync.Mutex
	var contextSent any
	contextFlightOnly := false
	if s.game != nil && s.g2e {
		go func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			var previousProviders any
			var spatialRevision uint64
			for {
				select {
				case <-readCtx.Done():
					return
				case <-ticker.C:
					// Declared demand gates every push; a hidden display
					// receives none until it is visible again.
					d := s.connDemand(conn)
					want := func(t topic, requested bool) bool {
						if !d.declared {
							return requested
						}
						return d.allows(t) && requested
					}
					if want(topicSpatial, spatialRequested.Load()) && s.spatial != nil {
						revision := s.spatial.Revision()
						if revision != spatialRevision {
							spatialRevision = revision
							if send(map[string]any{"name": "goSpatialChanged", "message": map[string]any{"revision": revision}}) != nil {
								return
							}
						}
					}
					// Audit F8: an EDSM consent change made in the launcher
					// reaches every open community consumer at once.
					// Consent invalidation is privacy-relevant: it reaches
					// every consumer at once, hidden or not, so revoked data
					// is never shown when a hidden display returns.
					if base := communityBase.Load(); base != 0 && s.community != nil {
						revision, enabled := s.community.Revision()
						if revision+1 != base {
							communityBase.Store(revision + 1)
							if send(map[string]any{"name": "goCommunityChanged", "message": map[string]any{"enabled": enabled}}) != nil {
								return
							}
						}
					}
					if principal.role == "owner" && want(topicProviders, providerRequested.Load()) && s.providers != nil {
						v := s.providers.Status()
						if !reflect.DeepEqual(previousProviders, v) {
							previousProviders = v
							if send(map[string]any{"name": "goProviderStatusChanged", "message": v}) != nil {
								return
							}
						}
					}
				}
			}
		}()
		// Navigation context (G3L): delivered on change, not sampled. The
		// loop wakes when a context input changes (journal, Status flight
		// mode, NavRoute, commander, source state), the display policy
		// changes, demand/visibility changes, or the time-dependent mode
		// window opens/closes. It sends only the latest value, only when it
		// differs from what this connection last received, and nothing while
		// the display is hidden; a resumed display gets the current state.
		go func() {
			timer := time.NewTimer(time.Hour)
			timer.Stop()
			defer timer.Stop()
			for {
				_, changed := s.game.NavigationContextSignal()
				policy := s.policySignal()
				timer.Stop()
				d := s.connDemand(conn)
				requested := contextRequested.Load()
				if (!d.declared && requested) || (d.declared && d.allows(topicContext) && requested) {
					contextMu.Lock()
					v, until := s.contextView(principal, contextFlightOnly)
					fresh := !reflect.DeepEqual(contextSent, v)
					if fresh {
						contextSent = v
					}
					contextMu.Unlock()
					if fresh {
						perfstats.Add("context.push", 1)
						if send(map[string]any{"name": "goNavigationContextChanged", "message": v}) != nil {
							return
						}
					}
					if !until.IsZero() {
						timer.Reset(time.Until(until))
					}
				}
				select {
				case <-readCtx.Done():
					return
				case <-changed:
				case <-policy:
				case <-timer.C:
				case <-contextResync:
				}
			}
		}()
	}

	resyncSummary := make(chan struct{}, 1)
	if s.game != nil {
		changes, unsubscribe := s.game.Subscribe(readCtx)
		defer unsubscribe()
		go func() {
			// A hidden display (declared visible=false) receives no summary
			// updates; the latest one is sent when it is visible again.
			importing := initialImport
			sendLegacyProgress := func(summary gamestate.Summary) error {
				if !legacyTrial || importing == summary.ImportInProgress || s.account.current() != connEpoch {
					return nil
				}
				importing = summary.ImportInProgress
				return send(map[string]any{"name": "loadingProgress", "message": s.gameplayLoading(importing, !s.serviceGateOpen())})
			}
			var held *gamestate.Summary
			for {
				select {
				case <-readCtx.Done():
					return
				case <-resyncSummary:
					if d := s.connDemand(conn); held != nil && (!d.declared || d.visible) {
						summary := *held
						held = nil
						if sendLegacyProgress(summary) != nil || send(map[string]any{"name": "journalSummaryChanged", "message": summary}) != nil {
							conn.CloseNow()
							return
						}
					}
				case summary, ok := <-changes:
					if !ok {
						return
					}
					if d := s.connDemand(conn); d.declared && !d.visible {
						held = &summary
						continue
					}
					held = nil
					if sendLegacyProgress(summary) != nil || send(map[string]any{"name": "journalSummaryChanged", "message": summary}) != nil {
						conn.CloseNow()
						return
					}
					if principal.role == "owner" && journalRequested.Load() && summary.CurrentSystem != "" {
						s.journalReadyOnce.Do(func() { close(s.journalReady) })
					}
				}
			}
		}()
	}
	// Demand (G3K PERF-06): legacy until the client declares it.
	s.registerDemand(conn)
	defer s.updateDemand(conn, connDemand{}, true)
	resync := make(chan struct{}, 1)
	if s.g2b && s.game != nil {
		changes, unsubscribe := s.game.SubscribeProjections(readCtx)
		defer unsubscribe()
		go func() {
			var latest *gamestate.Projections
			var sent gamestate.Revisions
			var trialFlight, trialSurvey, trialNavigation uint64
			var trialTransition uint64
			var sentLandingPad docking.Assignment
			landingPadPushed := false
			var trialMaterials paritystate.MaterialView
			var hasTrialMaterials bool
			var trialMining *gamestate.WorkspaceView
			first := true
			// sendTopic sends a domain value encoded once for every connection.
			sendTopicKeyed := func(key, name string, revision uint64, value any) error {
				frame, err := s.payloads.frame(key, name, revision, value)
				if err != nil {
					return err
				}
				return sendRaw(name, frame)
			}
			sendTopic := func(name string, revision uint64, value any) error {
				return sendTopicKeyed(name, name, revision, value)
			}
			evaluate := func(p gamestate.Projections) bool {
				d := s.connDemand(conn)
				legacy := !d.declared
				// Declared demand narrows, never widens, what a connection
				// requested (review R7).
				want := func(t topic, requested bool) bool {
					if legacy {
						return requested
					}
					return d.allows(t) && requested
				}
				changed := func(cur, last uint64) bool { return first || cur != last || !s.g2e }
				if landingPadRequested.Load() && (!d.declared || d.visible) && s.account.current() == connEpoch && (!landingPadPushed || p.LandingPad != sentLandingPad) {
					pad := s.game.LandingPad()
					if s.account.current() == connEpoch && (!landingPadPushed || pad != sentLandingPad) {
						if send(map[string]any{"name": "goLandingPadChanged", "message": pad}) != nil {
							return false
						}
						sentLandingPad = pad
						landingPadPushed = true
					}
				}
				if legacyTrial && s.account.current() == connEpoch {
					// Every live transition newer than the last one seen, in
					// order (G4I): one push can carry an arrival and the
					// arrival star's Scan. The cursor always advances: the
					// first push, and pushes while the display is hidden,
					// send none, so a reconnect or a display becoming
					// visible never replays earlier events.
					deliver := !first && (!d.declared || d.visible)
					for _, transition := range p.LegacyTransitions {
						if transition.Sequence <= trialTransition {
							continue
						}
						if deliver && sendTopic("newLogEntry", transition.Sequence, transition) != nil {
							return false
						}
						trialTransition = transition.Sequence
					}
					if transition := p.LegacyTransition; transition.Sequence > trialTransition {
						trialTransition = transition.Sequence
					}
				}
				if legacyTrial && (!d.declared || d.visible) && (p.Revisions.Exploration != trialSurvey || p.Revisions.Navigation != trialNavigation) && s.account.current() == connEpoch {
					if !first && send(map[string]any{"name": "syncMessage", "message": map[string]string{"name": "g4aSurveyChanged"}}) != nil {
						return false
					}
					trialSurvey, trialNavigation = p.Revisions.Exploration, p.Revisions.Navigation
				}
				if legacyTrial && (!d.declared || d.visible) && p.Workspace != nil && changed(p.Revisions.Flight, trialFlight) && s.account.current() == connEpoch {
					if status := legacyStatus(p.Workspace.Parity.Status); status != nil {
						if sendTopic("gameStateChange", p.Revisions.Flight, status) != nil {
							return false
						}
					}
					trialFlight = p.Revisions.Flight
				}
				if legacyTrial && (!d.declared || d.visible) && p.Workspace != nil && s.account.current() == connEpoch {
					if trialMining != nil && (!reflect.DeepEqual(trialMining.Activity.Mining, p.Workspace.Activity.Mining) || !reflect.DeepEqual(trialMining.Parity.Cargo, p.Workspace.Parity.Cargo) ||
						!reflect.DeepEqual(trialMining.Parity.Modules, p.Workspace.Parity.Modules) ||
						!reflect.DeepEqual(trialMining.Parity.Status.Pips, p.Workspace.Parity.Status.Pips)) {
						if sendTopic("miningStateChange", p.Revisions.Workspace, legacyMining(*p.Workspace)) != nil {
							return false
						}
					}
					if trialMining != nil {
						if !reflect.DeepEqual(trialMining.Parity.Cargo, p.Workspace.Parity.Cargo) {
							if sendTopicKeyed("legacyCargo", "gameStateChange", p.Revisions.Workspace, map[string]string{"_changedFile": "Cargo"}) != nil {
								return false
							}
						}
						if !reflect.DeepEqual(trialMining.Parity.Inventory, p.Workspace.Parity.Inventory) {
							if sendTopicKeyed("legacyLocker", "gameStateChange", p.Revisions.Workspace, map[string]string{"_changedFile": "ShipLocker"}) != nil {
								return false
							}
						}
					}
					trialMining = p.Workspace
					materials := p.Workspace.Parity.Materials
					if hasTrialMaterials && !reflect.DeepEqual(materials, trialMaterials) {
						if sendTopicKeyed("legacyMaterials", "syncMessage", p.Revisions.Workspace, map[string]string{"name": "g4bMaterialsChanged"}) != nil {
							return false
						}
					}
					trialMaterials, hasTrialMaterials = materials, true
				}
				if want(topicNavigation, true) && changed(p.Revisions.Navigation, sent.Navigation) {
					if sendTopic("goNavigationChanged", p.Revisions.Navigation, p.Navigation) != nil {
						return false
					}
					sent.Navigation = p.Revisions.Navigation
				}
				if len(p.Navigation.Hops) > 0 && navRequested.Load() {
					navDelivered.Store(true)
				}
				if want(topicExploration, true) && changed(p.Revisions.Exploration, sent.Exploration) {
					if sendTopic("goExplorationChanged", p.Revisions.Exploration, p.Exploration) != nil {
						return false
					}
					sent.Exploration = p.Revisions.Exploration
				}
				if len(p.Exploration.Bodies) > 0 && surveyRequested.Load() {
					surveyDelivered.Store(true)
				}
				if s.g2d && want(topicShip, shipRequested.Load()) && changed(p.Revisions.Ship, sent.Ship) {
					if sendTopic("goShipChanged", p.Revisions.Ship, p.Ship) != nil {
						return false
					}
					sent.Ship = p.Revisions.Ship
					if p.Ship.ShipType != "" {
						shipDelivered.Store(true)
					}
				}
				if s.g2e && want(topicWorkspace, workspaceRequested.Load()) && p.Workspace != nil {
					if first || p.Revisions.Workspace != sent.Workspace {
						if sendTopicKeyed("goWorkspaceChanged:"+strconv.FormatUint(p.Revisions.Flight, 10), "goWorkspaceChanged", p.Revisions.Workspace, p.Workspace) != nil {
							return false
						}
					} else if p.Revisions.Flight != sent.Flight {
						if sendTopic("goFlightChanged", p.Revisions.Flight, p.Workspace.Parity.Status) != nil {
							return false
						}
					}
					sent.Workspace, sent.Flight = p.Revisions.Workspace, p.Revisions.Flight
					if len(p.Workspace.Parity.Modules) > 0 {
						workspaceDelivered.Store(true)
					}
				}
				first = false
				navigationReady()
				return true
			}
			for {
				select {
				case <-readCtx.Done():
					return
				case <-resync:
					// Demand changed: take a projection published meanwhile
					// first, then send what the new demand lacks.
					select {
					case p, ok := <-changes:
						if !ok {
							return
						}
						latest = &p
					default:
					}
					if latest != nil && !evaluate(*latest) {
						conn.CloseNow()
						return
					}
				case p, ok := <-changes:
					if !ok {
						return
					}
					latest = &p
					if !evaluate(p) {
						conn.CloseNow()
						return
					}
				}
			}
		}()
	}

	clientReports := newRateLimit(20, time.Minute)
	// handle runs one authorized request and sends its reply. It returns
	// false when the connection must close. readCtx is the connection's
	// context: handlers keep their background work bound to the connection.
	handle := func(readCtx context.Context, request rpcRequest, response map[string]any, epoch uint64) bool {
		if rpcTestDelay != nil {
			rpcTestDelay(request.Name)
		}
		navigationNonempty, surveyNonempty, shipNonempty, workspaceNonempty := false, false, false, false
		switch request.Name {
		case "galnetGetArticles", "galnetRefresh":
			if !legacyTrial || s.providers == nil {
				response["error"] = "Galnet unavailable"
				break
			}
			articles, err := s.providers.Galnet(readCtx, request.Name == "galnetRefresh")
			if err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = articles
			}
		case "getLegacyGameplayLog":
			if !legacyTrial || s.game == nil {
				response["error"] = "Compatibility gameplay log unavailable"
				break
			}
			db, _ := s.game.History()
			if db == nil {
				response["error"] = "History unavailable"
				break
			}
			entries, err := db.RecentLegacyGameplayLog(readCtx, s.game.FieldCommander())
			if err != nil {
				response["error"] = "Gameplay log unavailable"
			} else {
				response["message"] = entries
			}
		case "getKeybindFiles", "getKeybinds":
			if !legacyTrial || !s.g2e {
				response["error"] = "Compatibility bindings unavailable"
				break
			}
			bindings, err := legacyKeybinds(request.Name, request.Message)
			if err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = bindings
			}
		case "getSystemMediaSession", "systemMediaTransport":
			if !legacyTrial || !s.g2e {
				response["error"] = "Compatibility media unavailable"
				break
			}
			state, err := legacyMedia(readCtx, request.Name, request.Message)
			if err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = state
			}
		case "getPowerplay", "getPowerplayNearbySources":
			if !legacyTrial || s.game == nil || !s.g2e {
				response["error"] = "Compatibility Powerplay unavailable"
				break
			}
			db, _ := s.game.History()
			if db == nil {
				response["error"] = "History unavailable"
				break
			}
			pledge, err := db.LegacyPledge(readCtx, s.game.FieldCommander())
			if err != nil {
				response["error"] = "Powerplay unavailable"
				break
			}
			if request.Name == "getPowerplayNearbySources" {
				if !pledge.Pledged {
					response["message"] = nil
					break
				}
				sources, err := s.nearbyPowerplay(readCtx, display, pledge.Power)
				if err != nil {
					response["error"] = err.Error()
				} else {
					response["message"] = sources
				}
				break
			}
			var system any
			if current := s.game.NavigationContext().Current; current != nil {
				system = map[string]any{"name": current.Name, "position": current.Coordinates, "powers": current.Powers, "powerState": current.Powerplay}
			}
			response["message"] = struct {
				history.LegacyPledge
				CurrentSystem any `json:"currentSystem"`
			}{pledge, system}
		case "getExplorationInventory":
			if !legacyTrial || s.game == nil || !s.g2e {
				response["error"] = "Compatibility exploration inventory unavailable"
				break
			}
			db, _ := s.game.History()
			if db == nil {
				response["error"] = "History unavailable"
				break
			}
			// Bounded: a slow history read answers with a retryable error
			// instead of holding the request open (G4I P0-03).
			invCtx, cancelInv := context.WithTimeout(readCtx, inventoryReadTimeout)
			started := time.Now()
			bodies, err := db.ExplorationInventory(invCtx, s.game.FieldCommander())
			timedOut := invCtx.Err() == context.DeadlineExceeded
			cancelInv()
			if err != nil {
				diaglog.Warn("inventory.read", "Data Inventory read failed", "ms", time.Since(started).Milliseconds(), "timedOut", timedOut, "error", err)
				response["error"] = "Exploration inventory unavailable. Retry shortly."
				if timedOut {
					response["error"] = "The exploration history took too long to read. Retry shortly."
				}
			} else {
				response["message"] = map[string]any{"g4bInventoryBodies": bodies}
			}
		case "getMiningRings":
			if !legacyTrial || s.game == nil || !s.g2e {
				response["error"] = "Compatibility ring read unavailable"
				break
			}
			rings, err := s.legacyMiningRings(readCtx)
			if err != nil {
				response["error"] = "Ring survey unavailable"
			} else {
				response["message"] = rings
			}
		case "getMiningStatus":
			if !legacyTrial || s.game == nil || !s.g2e {
				response["error"] = "Compatibility mining read unavailable"
				break
			}
			response["message"] = s.legacyMiningStatus(readCtx, s.game.Workspace())
		case "getEngineeringWishlist", "saveEngineeringWishlist":
			if !legacyTrial || s.game == nil || !s.g2e {
				response["error"] = "Compatibility wishlist unavailable"
				break
			}
			if request.Name == "getEngineeringWishlist" {
				view, fid, err := s.game.ReadEngineeringWishlist(readCtx)
				if err != nil || (wishlistFID != "" && wishlistFID != fid) {
					response["error"] = "Wishlist commander unavailable"
					break
				}
				wishlistFID = fid
				response["message"] = view
				break
			}
			var value history.Wishlist
			if strictDecode(request.Message, &value) != nil {
				response["error"] = "Invalid wishlist change"
				break
			}
			if err := s.game.SaveEngineeringWishlist(readCtx, wishlistFID, value); err != nil {
				response["error"] = "Wishlist was not saved. Reload the current plan before retrying."
			} else {
				response["message"] = map[string]int64{"revision": value.Revision + 1}
			}
		case "getShipStatus", "getCmdrStatus", "getPreferences", "getNavRoute", "getSystem", "getExplorationSystem", "getExplorationRoute", "getInventory":
			if !legacyTrial || s.game == nil || !s.g2e {
				response["error"] = "Compatibility read unavailable"
				break
			}
			switch request.Name {
			case "getInventory":
				response["message"] = legacyLocker(s.game.Workspace().Parity.Inventory)
			case "getExplorationRoute":
				var query struct {
					CacheOnly bool   `json:"cacheOnly"`
					Selected  string `json:"selectedAddress"`
				}
				// The original page also sends legacy value preferences.
				if len(request.Message) != 0 && json.Unmarshal(request.Message, &query) != nil {
					response["error"] = "Invalid route query"
					break
				}
				navigation, navContext, survey, species := s.game.ExplorationRouteSnapshot()
				navigation = s.visibleNavigation(navigation)
				route := legacyExplorationRoute(navigation, navContext, survey)
				surveyView := legacyExploration(survey)
				addLegacyRouteBioValue(route, species)
				if db, _ := s.game.History(); db != nil && len(navigation.Hops) != 0 {
					addresses := make([]string, 0, len(navigation.Hops))
					for _, hop := range navigation.Hops {
						addresses = append(addresses, hop.Address)
					}
					sales, _ := db.RouteOrganicSaleCounts(readCtx, s.game.FieldCommander(), addresses)
					for _, row := range route["route"].([]map[string]any) {
						if count := sales[row["address"].(string)]; count > 0 {
							row["bioSalesLinked"] = count
						}
					}
					totals, _ := db.RouteOrganicSaleTotals(readCtx, s.game.FieldCommander(), addresses)
					addLegacyRouteFirstLogged(route, species, func(name, address string) fieldops.ProviderEvidence {
						return s.bioProviderEvidence(readCtx, name, address)
					}, totals)
				}
				if s.community != nil {
					revision, enabled := s.community.Revision()
					communityBase.Store(revision + 1)
					addLegacyRouteCommunity(route, func(systems map[string]string) map[string]community.RouteSummary {
						return s.community.RouteSummaries(readCtx, systems)
					})
					route["communityEnabled"] = enabled
					if progress := s.routeEnrichment; progress != nil {
						state, statuses, _ := progress.snapshot(enabled, s.community.ActiveAstronomy())
						for _, row := range route["route"].([]map[string]any) {
							if status := statuses[row["address"].(string)]; status != "" {
								row["g4gCommunityStatus"] = status
							}
						}
						route["g4fCommunityProgress"] = state
					} else if enabled && !query.CacheOnly {
						ctx := newLookup()
						points := legacyRouteLookupPoints(navigation, navContext, query.Selected)
						if len(points) > 0 {
							go func() {
								for _, point := range points {
									relevant := func() bool {
										latest, current := s.game.Navigation(), s.game.NavigationContext()
										for _, candidate := range legacyRouteLookupPoints(latest, current, query.Selected) {
											if candidate.Address == point.Address && candidate.Name == point.Name {
												return true
											}
										}
										return false
									}
									ticket := queueLookup(ctx, epoch, point, relevant)
									if ticket.Done == nil {
										return
									}
									select {
									case <-ctx.Done():
										return
									case <-ticket.Done:
										if ctx.Err() == nil && s.account.current() == epoch && relevant() && s.community.View(point.Name, point.Address).Status == "cached" {
											_ = send(map[string]any{"name": "syncMessage", "epoch": epoch, "message": map[string]string{"name": "g4cRouteEnriched"}})
										}
									}
								}
							}()
						}
					}
				}
				if current := navContext.Current; navContext.Fresh && current != nil && current.Name == survey.SystemName {
					if s.community != nil {
						addCommunitySurveySignals(surveyView, s.community.View(current.Name, current.Address), current.Name, current.Address)
					}
					addLegacyRouteSurveySignals(route, surveyView, current.Address)
				}
				route["g4bSurvey"] = surveyView
				if fuel := legacyFuelEvidence(s.game.Workspace().Parity); fuel != nil && navContext.Fresh {
					if navigation.Boost.Kind != "" {
						fuel["boost"] = navigation.Boost
					}
					route["g4bFuelEvidence"] = fuel
				}
				response["message"] = route
			case "getExplorationSystem":
				name, address := s.game.SystemIdentity()
				survey := s.game.Exploration()
				view := legacyExploration(survey)
				if s.community != nil {
					if latestName, latestAddress := s.game.SystemIdentity(); latestName == name && latestAddress == address && address != "" {
						addCommunitySurveySignals(view, s.community.View(name, address), name, address)
					}
				}
				legacySurveyBiology(view, survey, s.game.LegacyBioSurvey(readCtx, survey))
				var sold history.OrganicSaleTotals
				if db, _ := s.game.History(); db != nil && address != "" {
					if totals, err := db.RouteOrganicSaleTotals(readCtx, s.game.FieldCommander(), []string{address}); err == nil {
						sold = totals[address]
					}
				}
				addLegacySystemFirstLogged(view, survey, s.bioProviderEvidence(readCtx, name, address), sold)
				addLegacyBioPotential(view)
				response["message"] = view
			case "getShipStatus":
				response["message"] = s.legacyShipStatus()
			case "getCmdrStatus":
				response["message"] = legacyCmdrStatus(s.game.Workspace().Parity.Status)
			case "getNavRoute":
				response["message"] = legacyRoute(s.visibleNavigation(s.game.Navigation()), s.game.NavigationContext())
			case "getSystem":
				var query struct {
					Name     string `json:"name"`
					UseCache *bool  `json:"useCache"`
				}
				if strictDecode(request.Message, &query) != nil || (query.Name != "" && !cleanSystemName(query.Name)) {
					response["error"] = "Invalid system query"
					break
				}
				point := s.game.NavigationContext().Current
				survey := s.game.Exploration()
				if query.Name != "" {
					named, cached := s.game.KnownSystem(query.Name)
					if named.Name == "" {
						named.Name = query.Name
					}
					point, survey = &named, cached
				}
				if s.community != nil {
					revision, _ := s.community.Revision()
					communityBase.Store(revision + 1)
				}
				explicit := query.UseCache != nil && !*query.UseCache || query.UseCache == nil && query.Name != ""
				if explicit && point != nil && point.Address != "" {
					ctx := newLookup()
					selected := *point
					valid := func() bool {
						current, _ := s.game.KnownSystem(selected.Name)
						return current.Address == selected.Address && current.Name == selected.Name
					}
					ticket := queueLookup(ctx, epoch, selected, valid)
					if ticket.Immediate {
						waitLookup(ctx, ticket)
						if query.Name == "" {
							point, survey = s.game.NavigationContext().Current, s.game.Exploration()
						}
					} else if ticket.Done != nil {
						go func() {
							select {
							case <-ctx.Done():
							case <-ticket.Done:
								if ctx.Err() == nil && s.account.current() == epoch && valid() && s.community.View(selected.Name, selected.Address).Status == "cached" {
									_ = send(map[string]any{"name": "g4cSystemChanged", "epoch": epoch, "message": map[string]string{"name": selected.Name}})
								}
							}
						}()
					}
				}
				system := s.legacyOrbitalView(point, survey)
				addLegacyNavigationState(system, point, s.game.NavigationContext().Current, survey)
				response["message"] = system
			case "getPreferences":
				// No legacy provider credentials or settings are exported.
				response["message"] = map[string]any{}
			}
		case "getMaterials", "getEngineers", "getBlueprints", "getMaterialTraders", "getMaterialSources", "getEngineerPrerequisites", "getEngineerUnlockStations":
			if !legacyTrial || s.game == nil || !s.g2e {
				response["error"] = "Compatibility read unavailable"
				break
			}
			message := map[string]any{"g4bEngineering": true}
			switch request.Name {
			case "getMaterials", "getEngineers", "getBlueprints":
				view, shipID := s.game.EngineeringWorkspace()
				switch request.Name {
				case "getMaterials":
					message["data"] = view.Parity.Materials
				case "getEngineers":
					message["data"] = map[string]any{"engineers": view.Activity.Commander.Engineers, "reported": view.Activity.Commander.EngineersReported}
				case "getBlueprints":
					// The wishlist belongs to the main ship, also while the
					// commander pilots its Nomad.
					view.Parity.Ship.Vessel = nil
					message["data"] = map[string]any{"materials": view.Parity.Materials, "engineers": view.Activity.Commander.Engineers, "engineersReported": view.Activity.Commander.EngineersReported, "ship": legacyShip(view.Parity, view.Boost), "shipId": shipID}
				}
			}
			response["message"] = message
		case "setGoBioSurface":
			var requestBody struct {
				Enabled *bool `json:"enabled"`
			}
			if !legacyTrial || !s.g2e || s.game == nil || principal.scope == scopeLauncher ||
				strictDecode(request.Message, &requestBody) != nil || requestBody.Enabled == nil {
				response["error"] = "Surface telemetry subscription unavailable"
				break
			}
			if bioSubscribed.Swap(*requestBody.Enabled) != *requestBody.Enabled {
				select {
				case bioResync <- struct{}{}:
				default:
				}
			}
			response["message"] = map[string]bool{"enabled": *requestBody.Enabled}
		case "getExplorationBiologicals":
			if !legacyTrial || s.game == nil || !s.g2e {
				response["error"] = "Compatibility read unavailable"
				break
			}
			surface, _, _ := s.game.BioSurfaceSignal()
			body := surface.Body
			if body == "" {
				result := legacyBiology(nil)
				result["surface"] = bioSurfacePayload(surface)
				response["message"] = result
				break
			}
			bio, err := s.game.LegacyFieldBio(body)
			if err != nil {
				response["error"] = "Biological survey unavailable"
			} else {
				latest, _, _ := s.game.BioSurfaceSignal()
				if latest.System != surface.System || latest.Body != body {
					bio = nil
				}
				result := legacyBiology(bio)
				if name, address := s.game.SystemIdentity(); bio != nil && address != "" && address == surface.System {
					evidenceBody := fieldops.WitnessedOrganism{BodyID: body}
					for _, b := range s.game.Exploration().Bodies {
						if b.BodyID == body {
							evidenceBody.PreviouslyDiscovered, evidenceBody.PreviouslyFootfalled = b.PreviouslyDiscovered, b.PreviouslyFootfalled
							markGenusConfirmed(result, b.GenusIDs)
							markCodexIdentified(result, b.CodexSpecies)
						}
					}
					addLegacyBiologicalsFirstLoggedBody(result, evidenceBody, s.bioProviderEvidence(readCtx, name, address))
				}
				if s.providers != nil && s.providers.ReadEnabled("canonn") {
					addLegacyBioImages(result)
				}
				result["surface"] = bioSurfacePayload(latest)
				result["systemAddress"], result["bodyId"] = surface.System, body
				result["cycle"] = surface.Cycle
				response["message"] = result
			}
		case "setGoDemand":
			d, err := parseDemand(request.Message)
			if err != nil {
				response["error"] = err.Error()
				break
			}
			cur, applied := s.updateDemand(conn, d, false)
			response["message"] = map[string]any{"generation": strconv.FormatUint(cur.generation, 10), "applied": applied}
			if applied {
				select {
				case resync <- struct{}{}:
				default:
				}
				select {
				case contextResync <- struct{}{}:
				default:
				}
				select {
				case resyncSummary <- struct{}{}:
				default:
				}
			}
		case "getLoadingStatus":
			response["message"] = s.gameplayLoading(legacyTrial && s.game != nil && s.game.Snapshot().ImportInProgress, legacyTrial && !s.serviceGateOpen())
		case "hostInfo":
			response["message"] = map[string]any{"urls": []string{principal.url}}
		case "getGoAccountGate":
			// Gameplay displays only learn whether a launcher commander choice
			// is pending; cards, portraits and settings stay on the launcher.
			response["message"] = map[string]any{"choiceRequired": s.accountChoiceRequired()}
		case "getGoShipName":
			if s.game == nil {
				response["error"] = "Ship identity unavailable"
			} else {
				response["message"] = s.game.OwnerShipIdentity()
			}
		case "getGoGalaxyLayers":
			if s.providers == nil {
				response["message"] = map[string]any{"points": []any{}}
			} else {
				response["message"] = s.providers.Layers()
			}
		case "refreshGoCommunityGoals":
			if s.providers == nil || s.game == nil {
				response["error"] = "Consented Frontier connection required"
			} else if _, err := s.readCommunityGoals(readCtx, display); err != nil {
				response["error"] = err.Error()
			} else if value, err := s.operationsRPC(readCtx, "getGoOperations", json.RawMessage(`{"kind":"goals","limit":30}`)); err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = value
			}
		case "getG4FGameControls", "runG4FGameAction", "getG4FGameSettings", "setG4FGameSettings", "cancelG4FGameAction", "getG4FTargetingSetup", "previewG4FTargeting", "setupG4FTargeting", "restoreG4FTargeting", "getG4FTargetTiming", "setG4FTargetTiming":
			if value, err := s.gameControlRPC(readCtx, request.Name, request.Message, principal, epoch); err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = value
			}
		case "getG4DExplorationLog", "getG4DLocalActivity", "exportG4FLocalActivity", "getG4DMarketQuotes", "getG4DSessionEvidence", "getG4DBindingGuide":
			if !legacyTrial || !s.g2e {
				response["error"] = "Canonical gameplay data unavailable"
			} else if value, err := s.g4dRPC(readCtx, request.Name, request.Message, principal.role == "owner", principal.deviceID != ""); err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = value
			}
		case "getGoOperations", "exportGoOperations", "backfillGoOperationsSource":
			if principal.lan && !lanOperationAllowed(request.Message) {
				response["error"] = "This history is available on the main display"
			} else if value, err := s.operationsRPC(readCtx, request.Name, request.Message); err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = value
			}
		case "getGoSpanshPlan", "startGoSpanshPlan", "findGoSpanshOrigin", "cancelGoSpanshPlan", "activateGoSpanshPlan", "setGoRouteLifecycle":
			if v, err := s.spanshRPC(request.Name, request.Message, true); err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = v
			}
		case "getGoLegalStatus":
			if value, err := s.legalStatus(readCtx); err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = value
			}
		case "setGoAutoCopy":
			if v, err := s.setAutoCopy(request.Message); err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = v
			}
		case "clearGoPlannedRoute":
			if s.game == nil || strictDecode(request.Message, &struct{}{}) != nil {
				response["error"] = "Invalid request"
			} else if err := s.clearPlannedRoute(); err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = map[string]bool{"cleared": true}
			}
		case "copyGoSystem":
			if v, err := s.copySystemRPC(request.Message); err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = v
			}
		case "getGoFieldView":
			response["message"] = s.fieldView(true)
		case "getGoBioScan":
			var req struct {
				Body string `json:"body"`
			}
			if s.game == nil || strictDecode(request.Message, &req) != nil || len(req.Body) > 20 {
				response["error"] = "Invalid BioScan body"
			} else if v, e := s.game.FieldBio(req.Body, true); e != nil {
				response["error"] = "BioScan unavailable"
			} else {
				response["message"] = v
			}
		case "getGoBuiltinModules", "setGoBuiltinModule", "importGoItinerary", "deleteGoItinerary", "getGoItinerary", "editGoItinerary", "copyGoItineraryNext", "exportGoItinerary", "getGoBGSTally", "exportGoBGSTally":
			if v, e := s.fieldRPC(readCtx, request.Name, request.Message); e != nil {
				response["error"] = e.Error()
			} else {
				response["message"] = v
			}
		case "getGoConstruction", "getGoSaleLinks", "confirmGoOrganicSale", "getGoNearest", "getGoSourceFacts", "getGoDataStatus", "queryGoHistory", "backupGoHistory", "exportGoHistory", "stageGoRestore", "rebuildGoHistory", "reimportGoSource", "getGoPublicationPolicy":
			value, err := s.historyRPC(readCtx, request.Name, request.Message)
			if err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = value
			}
		case "getGoPublicationSession", "shareGoPublicationSession", "stopGoPublicationSession":
			// Owner-attested sessions (publication trust model, option B):
			// launcher only, never a gameplay display.
			if s.providers == nil || principal.scope != scopeLauncher {
				response["error"] = "Publication sessions unavailable"
				break
			}
			value, err := s.publicationSessionRPC(readCtx, request.Name, request.Message)
			if err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = value
			}
		case "previewGoHistorical", "confirmGoHistorical", "getGoProviders", "configureGoProvider", "setGoProviderCredential", "disconnectGoProvider", "readGoProvider", "connectGoFrontier", "completeGoFrontierReturn", "setGoFrontierClient":
			if request.Name == "getGoProviders" && principal.role == "owner" {
				providerRequested.Store(true)
			}
			if s.providers == nil {
				response["error"] = "Providers unavailable"
				break
			}
			value, err := s.providerRPC(readCtx, request.Name, request.Message)
			if err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = value
			}
		case "getGoFuelWarning":
			// 16 December: the host's insufficient-fuel warning. The first
			// read subscribes this connection to its changes.
			if s.game == nil || !s.g2e || s.fuel == nil {
				response["error"] = "Fuel warning unavailable"
				break
			}
			view, _ := s.fuel.current()
			response["message"] = view
			if fuelRequested.CompareAndSwap(false, true) {
				epoch := connEpoch
				go func() {
					sent := view
					for {
						next, changed := s.fuel.current()
						if !next.equal(sent) {
							if s.account.current() != epoch || send(map[string]any{"name": "goFuelWarningChanged", "message": next}) != nil {
								return
							}
							sent = next
						}
						select {
						case <-readCtx.Done():
							return
						case <-changed:
						}
					}
				}()
			}
		case "getGoShipTelemetry":
			// 17 December: live Ship Status telemetry (fuel, cargo, current
			// jump range) from the host's single evaluation. The first read
			// subscribes this connection; a push follows only a change.
			if s.game == nil || !s.g2e || s.telemetry == nil {
				response["error"] = "Ship telemetry unavailable"
				break
			}
			view, _ := s.telemetry.current()
			response["message"] = view
			if telemetryRequested.CompareAndSwap(false, true) {
				epoch := connEpoch
				go func() {
					sent := view
					for {
						next, changed := s.telemetry.current()
						if !next.equal(sent) {
							if s.account.current() != epoch || send(map[string]any{"name": "goShipTelemetryChanged", "message": next}) != nil {
								return
							}
							sent = next
						}
						select {
						case <-readCtx.Done():
							return
						case <-changed:
						}
					}
				}()
			}
		case "getGoLandingPad":
			if s.game == nil || !s.g2e {
				response["error"] = "LandingPad unavailable"
			} else {
				landingPadRequested.Store(true)
				response["message"] = s.game.LandingPad()
				// Synchronize the notifier's held value with the initial read,
				// including when the grant already existed at subscription time.
				select {
				case resync <- struct{}{}:
				default:
				}
			}
		case "getGoNavigationContext":
			if !s.g2e || s.game == nil {
				response["error"] = "Navigation context unavailable"
			} else {
				var query struct {
					FlightOnly bool `json:"flightOnly"`
				}
				if len(request.Message) > 0 && strictDecode(request.Message, &query) != nil {
					response["error"] = "Invalid navigation context query"
					break
				}
				contextMu.Lock()
				contextFlightOnly = query.FlightOnly
				v := s.freshContextView(principal, contextFlightOnly)
				contextSent = v
				contextMu.Unlock()
				contextRequested.Store(true)
				response["message"] = v
				select {
				case contextResync <- struct{}{}:
				default:
				}
			}
		case "getGoSystem", "lookupGoSystem":
			if !s.g2e || s.game == nil || s.community == nil {
				response["error"] = "System lookup unavailable"
				break
			}
			var q struct {
				Name   string `json:"name"`
				Search bool   `json:"search,omitempty"`
			}
			if strictDecode(request.Message, &q) != nil || !cleanSystemName(q.Name) {
				response["error"] = "Invalid system name"
				break
			}
			if request.Name == "lookupGoSystem" || q.Search {
				if cancelSearch != nil {
					cancelSearch()
					cancelSearch = nil
				}
			}
			revision, _ := s.community.Revision()
			communityBase.Store(revision + 1)
			cached := s.systemView(q.Name)
			if request.Name == "getGoSystem" || cached.Point.Coordinates != nil || !cached.Community.Enabled {
				response["message"] = cached
				break
			}
			fid := s.game.FieldCommander()
			_, origin := s.game.SystemIdentity()
			if fid == "" || origin == "" || s.accountChoiceRequired() {
				cached.Community.Notice = "EDSM lookup needs a verified current system and commander."
				response["message"] = cached
				break
			}
			point, _ := s.game.KnownSystem(q.Name)
			target, expected := q.Name, point.Address
			if point.Name != "" {
				target = point.Name
			}
			ctx, cancel := context.WithCancel(readCtx)
			cancelSearch = cancel
			valid := func() bool {
				if !principal.valid() || s.account.current() != epoch || s.game.FieldCommander() != fid || s.accountChoiceRequired() {
					return false
				}
				_, current := s.game.SystemIdentity()
				point, _ := s.game.KnownSystem(target)
				return current == origin && point.Address == expected
			}
			ticket := s.community.Schedule(ctx, display, target, expected, true, valid)
			// Waiting on the shared queue must not stop this display from
			// viewing or replacing the lookup with a newer search.
			go func() {
				defer cancel()
				select {
				case <-ctx.Done():
				case <-ticket.Done:
				}
				if readCtx.Err() != nil {
					return
				}
				if s.account.current() != epoch {
					response["error"] = staleEpochError
				} else if ctx.Err() != nil || !valid() {
					response["error"] = "System search replaced or no longer in the verified flight context"
				} else {
					response["message"] = s.systemView(q.Name)
				}
				_ = send(response)
			}()
			return true
		case "getGoSpatialView", "getGoSpatialStatus", "configureGoSpatial", "installGoSpatial", "installGoBubble", "removeGoBubble", "rollbackGoSpatial", "retryGoSpatial", "checkGoSpatial", "updateGoSpatial", "startGoSpatialOffline", "pauseGoSpatialOffline", "stopGoSpatialOffline", "clearGoSpatial":
			if request.Name == "getGoSpatialView" {
				spatialRequested.Store(true)
			}
			if value, err := s.spatialRPC(readCtx, request.Name, request.Message, true); err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = value
			}
		case "getGoAtlasView", "getGoAtlasStatus", "configureGoAtlas", "checkGoAtlas", "installGoAtlas", "updateGoAtlas", "rollbackGoAtlas", "clearGoAtlasDetails", "clearGoAtlas":
			if value, err := s.atlasRPC(readCtx, request.Name, request.Message, true); err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = value
			}
		case "getGoAccounts", "setGoAccounts", "getGoCommanderOverview", "setGoAvatar", "chooseGoAvatar", "removeGoAvatar":
			value, err := s.accountRPC(readCtx, request.Name, request.Message)
			if err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = value
			}
		case "getGoDiagnostics", "getGoServiceRound", "testGoService", "testGoServices", "setGoVerboseLogging", "exportGoDiagnostics", "copyGoDiagnostics", "openGoLogFolder":
			value, err := s.diagnosticsRPC(readCtx, request.Name, request.Message)
			if err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = value
			}
		case "getGoSetup", "checkGoSetup", "chooseGoGameFolder", "chooseGoJournalFolder", "setGoSetupStep", "setGoSetupGalaxy", "reportGoLauncherDisplay", "completeGoSetup":
			if value, err := s.setupRPC(request.Name, request.Message); err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = value
			}
		case "getGoUpdates", "checkGoUpdates", "downloadGoUpdate", "cancelGoUpdate", "installGoUpdate", "postponeGoUpdate", "setGoUpdates", "dismissGoUpdateResult", "openGoReleasePage":
			if value, err := s.updateRPC(request.Name, request.Message); err != nil {
				response["error"] = err.Error()
			} else {
				response["message"] = value
			}
		case "getGoLauncher", "setGoCompanion", "desktopAction":
			if s.companion == nil {
				response["error"] = "Native launcher unavailable"
				break
			}
			if request.Name == "setGoCompanion" {
				if err := s.saveDisplayConfig(request.Message); err != nil {
					response["error"] = err.Error()
					break
				}
			}
			if request.Name == "desktopAction" {
				var q struct {
					Action string `json:"action"`
				}
				if strictDecode(request.Message, &q) != nil {
					response["error"] = "Invalid desktop action"
					break
				}
				if q.Action != "dashboard" && q.Action != "launcher" && q.Action != "hide" && q.Action != "closeDashboard" && q.Action != "closeLauncher" && q.Action != "quit" {
					response["error"] = "Unsupported desktop action"
					break
				}
				if s.companion.action == nil {
					response["error"] = "Native desktop unavailable"
					break
				}
				if q.Action == "dashboard" && s.accountChoiceRequired() {
					response["error"] = "Choose a commander in the launcher before opening the terminal"
					break
				}
				if err := s.companion.action(q.Action); err != nil {
					response["error"] = err.Error()
					break
				}
			}
			response["message"] = s.launcherView()
			if request.Name == "getGoLauncher" {
				s.launcherOnce.Do(func() { close(s.launcherReady) })
			}
		case "getG4FAstronomyCache", "setG4FAstronomyCache":
			if s.community == nil {
				response["error"] = "System cache unavailable"
				break
			}
			if request.Name == "setG4FAstronomyCache" {
				var q struct {
					MaxBytes    *int64 `json:"maxBytes"`
					Clear       bool   `json:"clear"`
					Acknowledge bool   `json:"acknowledge"`
				}
				if strictDecode(request.Message, &q) != nil || !q.Acknowledge || (q.Clear == (q.MaxBytes != nil)) ||
					(q.MaxBytes != nil && *q.MaxBytes != 0 && *q.MaxBytes != 1_000_000_000 && *q.MaxBytes != 5_000_000_000 && *q.MaxBytes != 20_000_000_000) {
					response["error"] = "Select a cache size or explicitly confirm clearing"
					break
				}
				var size int64
				if q.MaxBytes != nil {
					size = *q.MaxBytes
				}
				v, err := s.community.ChangeCache(readCtx, size, q.Clear)
				if err != nil {
					response["error"] = "System cache change failed"
				} else {
					response["message"] = v
				}
			} else if v, err := s.community.CacheUsage(readCtx); err != nil {
				response["error"] = "System cache unavailable"
			} else {
				response["message"] = v
			}
		case "getGoCommunity", "refreshGoCommunity", "setGoCommunityEnabled":
			if s.community != nil {
				revision, _ := s.community.Revision()
				communityBase.Store(revision + 1)
			}
			if s.community == nil || s.game == nil {
				response["error"] = "Community enrichment unavailable"
				break
			}
			if request.Name == "setGoCommunityEnabled" {
				var value struct {
					Enabled *bool `json:"enabled"`
				}
				decoder := json.NewDecoder(strings.NewReader(string(request.Message)))
				decoder.DisallowUnknownFields()
				if decoder.Decode(&value) != nil || value.Enabled == nil {
					response["error"] = "Expected explicit enabled setting"
					break
				}
				// 19 December: the map's EDSM lookups follow EDSM public
				// reference's Read permission; this sets that permission.
				if s.providers == nil {
					response["error"] = "EDSM public reference unavailable"
					break
				}
				if err := s.providers.SetReadConsent("edsm-reference", *value.Enabled); err != nil {
					response["error"] = err.Error()
					break
				}
				s.edsmReferenceChanged()
			}
			name, address := s.game.SystemIdentity()
			if request.Name == "refreshGoCommunity" {
				ctx := newLookup()
				waitLookup(ctx, queueLookup(ctx, epoch, navcontext.Point{Name: name, Address: address, Source: "current"}, func() bool {
					_, current := s.game.SystemIdentity()
					return current == address
				}))
				name, address = s.game.SystemIdentity()
				response["message"] = s.community.View(name, address)
			} else {
				response["message"] = s.community.View(name, address)
			}
		case "getGoProviderGameplay":
			if s.providers == nil {
				response["message"] = []any{}
			} else {
				response["message"] = providerGameplay(s.providers.Status())
			}
		case "getGoEngineeredStatistics":
			if !s.g2e || s.game == nil {
				response["error"] = "Native statistics unavailable"
			} else {
				response["message"] = s.game.EngineeredStatistics()
			}
		case "getGoWorkspace":
			if !s.g2e || s.game == nil {
				response["error"] = "Workspace not enabled"
			} else {
				workspaceRequested.Store(true)
				value := s.game.Workspace()
				workspaceNonempty = len(value.Parity.Modules) > 0
				response["message"] = value
			}
		case "getGoShip":
			if !s.g2d || s.game == nil {
				response["error"] = "Ship journal view not enabled"
			} else {
				shipRequested.Store(true)
				value := s.game.Ship()
				shipNonempty = value.ShipType != ""
				response["message"] = value
			}
		case "getGoNavigation":
			if !s.g2b || s.game == nil {
				response["error"] = "Navigation not enabled"
			} else {
				navRequested.Store(true)
				value := s.visibleNavigation(s.game.Navigation())
				navigationNonempty = len(value.Hops) > 0
				response["message"] = value
			}
		case "getGoExploration":
			if !s.g2b || s.game == nil {
				response["error"] = "Exploration not enabled"
			} else {
				surveyRequested.Store(true)
				value := s.game.Exploration()
				surveyNonempty = len(value.Bodies) > 0
				response["message"] = value
			}
		case "getJournalSummary":
			if s.game == nil {
				response["error"] = "Journal ingestion disabled"
			} else {
				journalRequested.Store(true)
				response["message"] = s.game.Snapshot()
			}
		case "reportGoClientError":
			// G4I P1-04: frontend exceptions and rejected promises reach the
			// host's local log: sanitized, bounded, at most 20 per minute per
			// connection. No payload or page content is recorded.
			var report struct{ Kind, Message, Page string }
			if json.Unmarshal(request.Message, &report) == nil && clientReports.allow() {
				diaglog.Warn("terminal.client", "Display reported a frontend error", "kind", printable(report.Kind, 24), "page", printable(report.Page, 80), "message", printable(report.Message, 240), "display", diaglog.Commander(display), "lan", principal.lan)
			}
			response["message"] = true
		default:
			response["error"] = "This request is not known to ERIDION"
		}
		if now := s.account.current(); now != epoch {
			if epochExempt[request.Name] {
				// The account chooser itself switched the commander: report
				// the epoch its result belongs to.
				response["epoch"] = now
			} else {
				// The commander changed while this request ran: never deliver
				// a reply computed for (or across) the previous commander.
				delete(response, "message")
				response["error"] = staleEpochError
			}
		}
		if send(response) != nil {
			return false
		}
		if navigationNonempty {
			navDelivered.Store(true)
		}
		if surveyNonempty {
			surveyDelivered.Store(true)
		}
		if shipNonempty {
			shipDelivered.Store(true)
		}
		if workspaceNonempty {
			workspaceDelivered.Store(true)
		}
		navigationReady()
		if legacyTrial && request.Name == "getSystem" && principal.role == "owner" && response["message"] != nil {
			s.navigationReadyOnce.Do(func() { close(s.navigationReady) })
		}
		if request.Name == "getLoadingStatus" && principal.role == "owner" {
			s.readyOnce.Do(func() { close(s.clientReady) })
		}
		if request.Name == "getJournalSummary" && principal.role == "owner" && s.game != nil && s.game.Snapshot().CurrentSystem != "" {
			s.journalReadyOnce.Do(func() { close(s.journalReady) })
		}
		return true
	}
	lane := newReadLane(display, func() { _ = conn.CloseNow() })
	defer lane.close()
	// G4I P0-01: a dedicated reader keeps reading frames, so WebSocket
	// control frames (the pong that answers the server's ping) are processed
	// even while a request runs. Requests still execute one at a time, in
	// order, from the bounded inbox below.
	type frame struct {
		kind     websocket.MessageType
		data     []byte
		received time.Time
	}
	inbox := make(chan frame, socketInbox)
	connectedAt := time.Now()
	var requests atomic.Int64
	go func() {
		defer close(inbox)
		for {
			kind, data, err := conn.Read(readCtx)
			if err != nil {
				logSocketClosed(err, readCtx, display, principal.lan, time.Since(connectedAt), requests.Load())
				// The display is gone: cancel at once, so buffered requests,
				// queued lane work and running game actions stop now rather
				// than after the inbox drains.
				cancelRead()
				if socketReaderClosed != nil {
					socketReaderClosed()
				}
				return
			}
			select {
			case inbox <- frame{kind, data, time.Now()}:
			case <-readCtx.Done():
				return
			}
		}
	}()
	for f := range inbox {
		if readCtx.Err() != nil {
			return // never execute a request read before the disconnect
		}
		kind, data := f.kind, f.data
		requests.Add(1)
		if !principal.valid() {
			_ = conn.Close(websocket.StatusPolicyViolation, "Session expired")
			return
		}
		var request rpcRequest
		if kind != websocket.MessageText || json.Unmarshal(data, &request) != nil || len(request.RequestID) > 128 || len(request.Name) > 128 {
			if send(map[string]any{"error": "Invalid request"}) != nil {
				return
			}
			continue
		}
		response := map[string]any{"requestId": request.RequestID, "name": request.Name}
		// Reject anything issued under a previous commander: a gameplay
		// connection opened before the switch is no longer valid at all, and
		// a request stamped with an older epoch never runs.
		epoch := s.account.current()
		response["epoch"] = epoch
		if (principal.scope != scopeLauncher && connEpoch != epoch) || (request.Epoch != nil && *request.Epoch != epoch && !epochExempt[request.Name]) {
			response["error"] = staleEpochError
			if send(response) != nil || principal.scope != scopeLauncher {
				return
			}
			continue
		}
		// D1: one capability set for every trusted gameplay display; launcher
		// management stays on the local launcher (see rpc_authority.go).
		if !rpcAllowed(principal, request.Name) {
			response["error"] = launcherOnlyError
			if send(response) != nil {
				return
			}
			continue
		}
		if parallelRPC[request.Name] {
			// G4I: slow, read-only compatibility reads run on the bounded
			// per-connection lane, so the read loop keeps reading (pongs,
			// game input, writes) while they run.
			if !lane.submit(request.Name, func() {
				// Queued work revalidates before it starts: connection,
				// session and commander epoch may have changed meanwhile.
				if readCtx.Err() != nil || !principal.valid() {
					return
				}
				if now := s.account.current(); now != epoch || (principal.scope != scopeLauncher && now != connEpoch) {
					response["error"] = staleEpochError
					_ = send(response)
					return
				}
				started := time.Now()
				ok := handle(readCtx, request, response, epoch)
				observeRPC(request.Name, display, time.Since(started), response, true)
				lane.finish(ok)
			}) {
				countLaneBusy()
				response["error"] = readLaneBusyError
				diaglog.Warn("socket.rpc", "Read request refused: lane full", "rpc", request.Name, "display", diaglog.Commander(display), "queued", lane.depth())
				if send(response) != nil {
					return
				}
			}
			continue
		}
		started := time.Now()
		observeWait(request.Name, display, started.Sub(f.received))
		ok := handle(readCtx, request, response, epoch)
		observeRPC(request.Name, display, time.Since(started), response, false)
		if !ok {
			return
		}
		if lane.failed() {
			return
		}
	}
}

func (s *Server) handler(assets http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		if !s.trustedPeer(r) {
			http.Error(w, "Forbidden", 403)
			return
		}
		if r.URL.Path == "/auth/session" {
			s.session(w, r)
			return
		}
		if r.URL.Path == "/owner/frontier-callback" {
			s.frontierCallback(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/owner/") {
			if r.URL.Path == "/owner/journal" {
				s.ownerJournal(w, r)
			} else {
				s.ownerRemote(w, r)
			}
			return
		}
		if r.Header.Get("Upgrade") != "" {
			if r.URL.Path != "/" {
				http.Error(w, "Forbidden", 403)
				return
			}
			s.socket(w, r)
			return
		}
		if len(r.URL.Path) >= 6 && r.URL.Path[:6] == "/auth/" {
			http.Error(w, "Forbidden", 403)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/atlas/assets/") {
			s.atlasAsset(w, r, s.sessions.valid(s.sessions.token(r)))
			return
		}
		assets.ServeHTTP(w, r)
	})
}

// Status ticks must not resend static loadouts, inventories or system bodies.
func sameStaticWorkspace(a, b *gamestate.WorkspaceView) bool {
	if a == nil || b == nil {
		return false
	}
	x, y := *a, *b
	x.Parity.Status = paritystate.StatusView{}
	y.Parity.Status = paritystate.StatusView{}
	return reflect.DeepEqual(x, y)
}
