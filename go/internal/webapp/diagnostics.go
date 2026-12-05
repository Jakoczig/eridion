package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/buildinfo"
	"github.com/Jakoczig/eridion/go/internal/community"
	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

// Launcher diagnostics (G4H). Every RPC here is launcher-only (see
// launcherRPC): LAN and gameplay displays never see private logs. Service
// tests are owner-initiated, one real read each; viewing the workspace
// makes no network request.

type diagnosticsHooks struct {
	save       func(string, string) error
	copy       func(string) error
	openFolder func() error
}

type communityDiagnostics struct {
	ID       string                    `json:"id"`
	Enabled  bool                      `json:"enabled"`
	LastTest *community.ConnectionTest `json:"lastTest,omitempty"`
}

type diagnosticsView struct {
	Identity    buildinfo.Identity             `json:"identity"`
	Publication map[string]any                 `json:"publication"`
	Services    []providers.ServiceDiagnostics `json:"services"`
	Community   *communityDiagnostics          `json:"community,omitempty"`
	Logging     diaglog.Stats                  `json:"logging"`
	Running     []string                       `json:"running"`
	Recent      []diaglog.Record               `json:"recent"`
	Native      map[string]bool                `json:"native"`
}

func (s *Server) diagnosticsSnapshot() diagnosticsView {
	v := diagnosticsView{Identity: buildinfo.Current(), Services: []providers.ServiceDiagnostics{},
		Publication: map[string]any{"available": false, "notice": providers.PublicationUnavailable},
		Logging:     diaglog.CurrentStats(), Recent: diaglog.Recent(300),
		Native: map[string]bool{"save": s.diagnostics.save != nil, "copy": s.diagnostics.copy != nil, "openFolder": s.diagnostics.openFolder != nil}}
	if s.providers != nil {
		v.Services = s.providers.Diagnostics()
		for _, d := range v.Services {
			if len(d.Upload) > 0 {
				v.Publication["available"] = d.PublicationAvailable
				break
			}
		}
	}
	s.diagMu.Lock()
	v.Running = []string{}
	for id := range s.diagRunning {
		v.Running = append(v.Running, id)
	}
	s.diagMu.Unlock()
	if s.community != nil {
		_, enabled := s.community.Revision()
		v.Community = &communityDiagnostics{ID: "community", Enabled: enabled}
		s.diagMu.Lock()
		if s.communityTest != nil {
			t := *s.communityTest
			v.Community.LastTest = &t
		}
		s.diagMu.Unlock()
	}
	return v
}

// localCommanderName is the verified journal commander used only for a local
// identity comparison; it is never sent by a test.
func (s *Server) localCommanderName(ctx context.Context) string {
	if s.game == nil {
		return ""
	}
	overview, err := s.game.CommanderOverview(ctx)
	if err != nil {
		return ""
	}
	name, _ := overview["name"].(string)
	return name
}

func (s *Server) testService(ctx context.Context, id string) (any, error) {
	if id == "community" {
		if s.community == nil {
			return nil, errors.New("Community system information unavailable")
		}
		t := s.community.TestConnection(ctx)
		s.diagMu.Lock()
		s.communityTest = &t
		s.diagMu.Unlock()
		diaglog.Info("diagnostics.test", "Service test finished", "provider", "community", "status", t.Status, "latency", time.Duration(t.LatencyMS)*time.Millisecond)
		return t, nil
	}
	if s.providers == nil {
		return nil, errors.New("External services unavailable")
	}
	return s.providers.TestService(ctx, id, s.localCommanderName(ctx)), nil
}

// diagnosticsSummary is the sanitized, human-readable header of exports and
// copied diagnostics. It never includes keys, tokens or journal paths.
func (s *Server) diagnosticsSummary() string {
	v := s.diagnosticsSnapshot()
	var b strings.Builder
	fmt.Fprintf(&b, "ERIDION diagnostics\nVersion %s (revision %s) %s/%s\nGenerated %s\n", v.Identity.Version, v.Identity.ShortRevision, v.Identity.Target.OS, v.Identity.Target.Arch, time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "Automatic publication: %v — %s\n", v.Publication["available"], v.Publication["notice"])
	fmt.Fprintf(&b, "Verbose logging: %v; log write failing: %v\n\nServices\n", v.Logging.Verbose, v.Logging.WriteFailing)
	for _, d := range v.Services {
		line := fmt.Sprintf("- %s: read=%v upload=%v paused=%v credential=%v", d.ID, d.ReadConsent, d.UploadConsent, d.Paused, d.CredentialStored)
		if d.Gate != "" {
			line += " gate=" + d.Gate
		}
		if d.LastTest != nil {
			line += fmt.Sprintf(" lastTest=%s (%s) at %s", d.LastTest.Status, d.LastTest.Message, d.LastTest.At)
		}
		if d.LastSuccess != nil {
			line += " lastSuccess=" + d.LastSuccess.At
		}
		if d.LastFailure != nil {
			line += fmt.Sprintf(" lastFailure=%s (%s)", d.LastFailure.At, d.LastFailure.Message)
		}
		b.WriteString(diaglog.RedactText(line) + "\n")
	}
	if v.Community != nil {
		line := fmt.Sprintf("- community (EDSM system information): enabled=%v", v.Community.Enabled)
		if v.Community.LastTest != nil {
			line += fmt.Sprintf(" lastTest=%s (%s)", v.Community.LastTest.Status, v.Community.LastTest.Message)
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func (s *Server) diagnosticsRPC(ctx context.Context, name string, message json.RawMessage) (any, error) {
	switch name {
	case "getGoDiagnostics":
		return s.diagnosticsSnapshot(), nil
	case "testGoService", "testGoServices":
		var q struct {
			ID string `json:"id"`
		}
		if len(message) != 0 && strictDecode(message, &q) != nil {
			return nil, errors.New("Choose a service to test")
		}
		ids := []string{}
		if name == "testGoService" {
			if q.ID == "" || len(q.ID) > 32 {
				return nil, errors.New("Choose a service to test")
			}
			ids = append(ids, q.ID)
		} else {
			if s.community != nil {
				ids = append(ids, "community")
			}
			if s.providers != nil {
				for _, d := range s.providers.Diagnostics() {
					ids = append(ids, d.ID)
				}
			}
			diaglog.Info("diagnostics.test", "Testing all services", "count", len(ids))
		}
		// Tests run in the background so the launcher stays responsive; the
		// workspace polls getGoDiagnostics for results.
		s.diagMu.Lock()
		if s.diagRunning == nil {
			s.diagRunning = map[string]bool{}
		}
		start := []string{}
		for _, id := range ids {
			if !s.diagRunning[id] {
				s.diagRunning[id] = true
				start = append(start, id)
			}
		}
		s.diagMu.Unlock()
		parent := s.gameContext
		if parent == nil {
			parent = context.Background()
		}
		go func() {
			testCtx, cancel := context.WithTimeout(parent, 3*time.Minute)
			defer cancel()
			for _, id := range start {
				_, _ = s.testService(testCtx, id)
				s.diagMu.Lock()
				delete(s.diagRunning, id)
				s.diagMu.Unlock()
			}
		}()
		return map[string]any{"started": start}, nil
	case "setGoVerboseLogging":
		var q struct {
			Enabled *bool `json:"enabled"`
		}
		if strictDecode(message, &q) != nil || q.Enabled == nil || s.companion == nil {
			return nil, errors.New("Invalid verbose logging setting")
		}
		s.companion.mu.Lock()
		c := s.companion.config
		s.companion.mu.Unlock()
		c.VerboseLogging = *q.Enabled
		raw, _ := json.Marshal(c)
		if err := s.saveDisplayConfig(raw); err != nil {
			return nil, err
		}
		return diaglog.CurrentStats(), nil
	case "exportGoDiagnostics":
		text := s.diagnosticsSummary() + "\nLog (sanitized JSON lines)\n" + string(diaglog.Export(ctx, 6<<20))
		filename := "eridion-diagnostics-" + time.Now().UTC().Format("20060102-150405") + ".txt"
		if s.diagnostics.save != nil {
			if err := s.diagnostics.save(filename, text); err != nil {
				return nil, err
			}
			diaglog.Info("diagnostics.export", "Diagnostics exported through the native save dialog", "bytes", len(text))
			return map[string]any{"saved": true, "filename": filename}, nil
		}
		return map[string]any{"saved": false, "filename": filename, "text": text}, nil
	case "copyGoDiagnostics":
		text := s.diagnosticsSummary()
		if s.diagnostics.copy != nil {
			if err := s.diagnostics.copy(text); err != nil {
				return nil, err
			}
			return map[string]any{"copied": true}, nil
		}
		return map[string]any{"copied": false, "text": text}, nil
	case "openGoLogFolder":
		if s.diagnostics.openFolder == nil {
			return nil, errors.New("Opening the log folder needs the native launcher")
		}
		return map[string]any{"opened": true}, s.diagnostics.openFolder()
	}
	return nil, errors.New("Unknown diagnostics request")
}
