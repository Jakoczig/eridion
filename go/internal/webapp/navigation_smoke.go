package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/gamestate"
	"github.com/Jakoczig/eridion/go/internal/navcontext"
	"github.com/Jakoczig/eridion/go/internal/navstate"
	"github.com/Jakoczig/eridion/go/internal/shipstate"
	"github.com/coder/websocket"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"time"
)

func NavigationSmokeTest(ctx context.Context, s *Server) error {
	fail := errors.New("synthetic navigation and survey verification failed")
	if !s.g2b || s.game == nil {
		return fail
	}
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil}}
	defer client.CloseIdleConnections()
	req, _ := http.NewRequestWithContext(ctx, "POST", s.URL()+"/auth/session", nil)
	req.Header.Set("Origin", s.URL())
	res, err := client.Do(req)
	if err != nil {
		return fail
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		return fail
	}
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(s.URL(), "http"), &websocket.DialOptions{HTTPClient: client, HTTPHeader: http.Header{"Origin": {s.URL()}}})
	if err != nil {
		return fail
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)
	rpc := func(name string, out any) error {
		if conn.Write(ctx, websocket.MessageText, []byte(`{"requestId":"navigation-smoke","name":"`+name+`"}`)) != nil {
			return fail
		}
		for {
			_, raw, err := conn.Read(ctx)
			if err != nil {
				return fail
			}
			var reply struct {
				RequestID string
				Message   json.RawMessage
				Error     string
			}
			if json.Unmarshal(raw, &reply) != nil {
				return fail
			}
			if reply.RequestID == "navigation-smoke" {
				if reply.Error != "" || strings.Contains(string(reply.Message), "PRIVATE_") || json.Unmarshal(reply.Message, out) != nil {
					return fail
				}
				return nil
			}
		}
	}
	if s.legacyTrial && s.g2e {
		request, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.URL()+"/nav/galaxy", nil)
		page, err := client.Do(request)
		if err != nil {
			return errors.New("canonical Galaxy Map export did not respond")
		}
		html, readErr := io.ReadAll(io.LimitReader(page.Body, 256<<10))
		page.Body.Close()
		if readErr != nil || page.StatusCode != http.StatusOK || !strings.Contains(string(html), "data-g4e-galaxy") {
			return errors.New("canonical Galaxy Map export missing")
		}
	}

	for {
		var n navstate.NavigationView
		var e explorestate.ExplorationView
		if rpc("getGoNavigation", &n) != nil || rpc("getGoExploration", &e) != nil {
			return fail
		}
		validShip := true
		if s.g2d {
			var ship shipstate.View
			if rpc("getGoShip", &ship) != nil {
				return fail
			}
			validShip = ship.ShipType == "asp" && ship.HullHealth != nil && *ship.HullHealth == 0.82 && ship.FuelMainT != nil && *ship.FuelMainT == 16
		}
		if s.g2e {
			var w gamestate.WorkspaceView
			if rpc("getGoWorkspace", &w) != nil {
				return fail
			}
			validShip = validShip && len(w.Parity.Modules) == 3 && w.Parity.Status.State == "known" && w.Parity.Cargo.State == "known" && w.Parity.Materials.State == "known" && w.Parity.Inventory.State == "known" && len(w.Activity.Missions.Active) == 1 && len(w.Activity.Commander.Ranks) >= 3
		}
		validSurvey := len(e.Bodies) == 1
		if s.g2c {
			validSurvey = false
			for _, body := range e.Bodies {
				if body.BodyID == "9007199254740997" && body.Details != nil && body.Details.RadiusKM != nil && *body.Details.RadiusKM == 1000 && len(body.Organisms) >= 1 && body.Organisms[0].Complete && body.Organisms[0].Species == "Fixture Bacterium" {
					validSurvey = true
				}
			}
		}
		var found *explorestate.BodyView
		for i := range e.Bodies {
			if e.Bodies[i].BodyID == "9007199254740997" {
				found = &e.Bodies[i]
			}
		}
		if found != nil && validShip && validSurvey && n.CurrentSystem == "Fixture Alpha" && n.DestinationSystem == "Fixture Beta" && n.TargetSystem == "Fixture Beta" && len(n.Hops) == 2 && n.RemainingJumps != nil && *n.RemainingJumps == 1 && e.SystemName == "Fixture Alpha" && e.ReportedBodyCount != nil && *e.ReportedBodyCount == 12 && found.DSSMapped && found.BioSignals != nil && *found.BioSignals == 3 {
			if s.legacyTrial && s.g2e {
				var view struct{ Navigation navcontext.View }
				if rpc("getGoNavigationContext", &view) != nil || view.Navigation.Current == nil || view.Navigation.Current.Coordinates == nil ||
					view.Navigation.GalaxyRoute == nil || view.Navigation.GalaxyRoute.Destination.Name != "Fixture Beta" || len(view.Navigation.GalaxyRoute.Positions) != 2 {
					return errors.New("canonical Galaxy Map fixture coordinates unavailable")
				}
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return fail
		case <-time.After(10 * time.Millisecond):
		}
	}
}
