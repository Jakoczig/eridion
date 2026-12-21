package webapp

import (
	"encoding/json"
	"errors"
	"io/fs"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// First-run setup (21 December clean-installation physical test). The
// launcher shows its setup screen until setup.json records a completed
// setup. The record holds no settings of its own: the journal directory,
// commander choice and each service's permissions stay in their own files,
// so an upgraded or partially reset profile keeps every valid setting, and
// the screen only shows them for review. Nothing is enabled by the setup
// itself; every permission is the owner's explicit choice in it.
const setupFile = "setup.json"

type setupRecord struct {
	Version            int    `json:"version"`
	CompletedAt        string `json:"completedAt"`
	JournalConfirmed   bool   `json:"journalConfirmed"`
	CommanderConfirmed bool   `json:"commanderConfirmed"`
}

// profileSettingFiles are the settings an earlier version or a partial
// reset can leave behind.
var profileSettingFiles = []string{"journal.json", "accounts-v1.json", "providers.json", "companion.json", "community.json", "lan-remote.json"}

// setupStatus reads the record and describes the profile (no network).
func (s *Server) setupStatus() map[string]any {
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	out := map[string]any{"completed": false}
	existing := []string{}
	for _, name := range profileSettingFiles {
		if _, err := privatefs.Read(s.profile, name); !errors.Is(err, fs.ErrNotExist) {
			existing = append(existing, name)
		}
	}
	out["existingSettings"] = existing
	out["profile"] = "new"
	if len(existing) > 0 {
		// An upgrade from a version without first-run setup, or a profile
		// whose setup record was removed: its settings are kept as found.
		out["profile"] = "existing"
	}
	raw, err := privatefs.Read(s.profile, setupFile)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		out["notice"] = "The setup record could not be read. Review the setup; your existing settings are kept."
	default:
		var r setupRecord
		if json.Unmarshal(raw, &r) != nil || r.Version != 1 {
			out["notice"] = "The setup record could not be read. Review the setup; your existing settings are kept."
			break
		}
		out["completed"], out["completedAt"] = true, r.CompletedAt
		out["journalConfirmed"], out["commanderConfirmed"] = r.JournalConfirmed, r.CommanderConfirmed
	}
	return out
}

func (s *Server) setupRPC(name string, message json.RawMessage) (any, error) {
	if s.profile == "" {
		return nil, errors.New("Setup is unavailable without a private profile")
	}
	if name == "getGoSetup" {
		return s.setupStatus(), nil
	}
	var q struct {
		JournalConfirmed   bool `json:"journalConfirmed"`
		CommanderConfirmed bool `json:"commanderConfirmed"`
	}
	if strictDecode(message, &q) != nil {
		return nil, errors.New("Invalid setup confirmation")
	}
	raw, _ := json.Marshal(setupRecord{Version: 1, CompletedAt: time.Now().UTC().Format(time.RFC3339), JournalConfirmed: q.JournalConfirmed, CommanderConfirmed: q.CommanderConfirmed})
	s.setupMu.Lock()
	err := privatefs.Write(s.profile, setupFile, raw)
	s.setupMu.Unlock()
	if err != nil {
		diaglog.Warn("setup", "Setup record could not be saved", "error", err.Error())
		return nil, errors.New("The setup could not be saved. Your settings are kept; try again.")
	}
	// The services the owner allowed are checked now; services left off
	// send nothing.
	tested := []string{}
	if s.providers != nil {
		for _, d := range s.providers.Diagnostics() {
			if (d.ReadConsent || d.UploadConsent) && !d.Paused && d.Gate == "" {
				tested = append(tested, d.ID)
			}
		}
	}
	if len(tested) > 0 {
		s.enqueueTests(tested)
	}
	diaglog.Info("setup", "First-run setup completed", "journalConfirmed", q.JournalConfirmed, "commanderConfirmed", q.CommanderConfirmed, "servicesChecked", len(tested))
	out := s.setupStatus()
	out["tested"] = tested
	return out, nil
}

// RecordFixtureSetup marks a synthetic test host's profile as set up, so
// suites that drive the launcher start where a returning player does. Only
// the visual and performance fixture hosts call it; the first-run screen has
// its own tests. An existing record is kept.
func RecordFixtureSetup(profile string) error {
	if err := privatefs.Prepare(profile); err != nil {
		return err
	}
	if _, err := privatefs.Read(profile, setupFile); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	raw, _ := json.Marshal(setupRecord{Version: 1, CompletedAt: "2026-01-01T00:00:00Z", JournalConfirmed: true, CommanderConfirmed: true})
	return privatefs.Write(profile, setupFile, raw)
}
