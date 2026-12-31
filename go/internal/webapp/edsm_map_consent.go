package webapp

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

// One EDSM public permission (19 December, maintainer request). The system
// map's EDSM lookups had their own launcher switch ("Community system map ·
// EDSM") beside EDSM public reference. Both send a system name and the
// network address to EDSM's public endpoints, within the same "edsm" request
// budget. EDSM public reference's Read permission (per commander, like every
// provider permission) now controls both, and the map lookups follow it.
//
// The merge runs once, when the database is ready. It never widens a
// permission: where only one of the two switches was on, both end off and
// EDSM public reference says so in one line until the owner changes it.

const edsmMergeNotice = "EDSM system map lookups now use this Read permission. It is off because only one of the two EDSM switches was on before; turn Read on to allow both."

type edsmMergeState struct {
	Merged bool `json:"merged"`
	Notice bool `json:"notice,omitempty"`
}

// mergeEDSMConsent runs the one-time merge, then keeps the map lookups in
// step with the active commander's Read permission.
func (s *Server) mergeEDSMConsent(ctx context.Context, db *history.Store) {
	if s.providers == nil || s.community == nil || db == nil {
		return
	}
	var state edsmMergeState
	raw, err := db.SingleConsent("edsm-merge", []byte(`{"merged":false}`))
	if err == nil {
		err = json.Unmarshal(raw, &state)
	}
	if err == nil && !state.Merged {
		_, mapOn := s.community.Revision()
		var changed bool
		if changed, err = s.providers.MergeEDSMMapConsent(mapOn); err == nil {
			state = edsmMergeState{Merged: true, Notice: changed}
			raw, _ = json.Marshal(state)
			err = db.SetSingleConsent("edsm-merge", raw)
			diaglog.Info("providers.edsm", "EDSM map lookups merged into EDSM public reference", "mapLookups", mapOn, "permissionWithdrawn", changed)
		}
	}
	if err != nil {
		// Without a recorded merge the map lookups may only be turned off.
		diaglog.Warn("providers.edsm", "EDSM permission merge unavailable", "reason", err.Error())
		if !s.providers.ReadConsent(providers.EDSMReferenceID) {
			s.syncEDSMMap()
		}
		return
	}
	if state.Notice {
		s.providers.SetConsentNotice(providers.EDSMReferenceID, edsmMergeNotice)
	}
	s.edsmDB.Store(db)
	s.syncEDSMMap()
	go s.followEDSMReference(ctx)
}

// syncEDSMMap sets the map lookups to the active commander's EDSM public
// reference Read permission (a change clears the map's EDSM cache and stops
// pending lookups, as the old switch did).
func (s *Server) syncEDSMMap() {
	if s.providers == nil || s.community == nil {
		return
	}
	on := s.providers.ReadConsent(providers.EDSMReferenceID)
	if _, current := s.community.Revision(); current == on {
		return
	}
	if err := s.community.SetEnabled(on); err != nil {
		diaglog.Warn("providers.edsm", "EDSM map lookups could not follow the Read permission", "reason", err.Error())
	}
}

// edsmReferenceChanged: the owner changed EDSM public reference; the merge
// notice has done its job.
func (s *Server) edsmReferenceChanged() {
	if db := s.edsmDB.Load(); db != nil {
		raw, _ := json.Marshal(edsmMergeState{Merged: true})
		_ = db.SetSingleConsent("edsm-merge", raw)
	}
	s.providers.SetConsentNotice(providers.EDSMReferenceID, "")
	s.syncEDSMMap()
}

// followEDSMReference also follows changes that do not pass through the
// launcher (a commander switch loads that commander's permissions).
func (s *Server) followEDSMReference(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if s.fixtureCommander && s.game != nil {
				if fid := s.game.FieldCommander(); fid != "" {
					_ = s.providers.ActivateAccount(fid, false)
				}
			}
			s.syncEDSMMap()
		}
	}
}

// wireEDSMConsent (21 December, review): the system map's EDSM lookups ask
// EDSM public reference's Read permission of the active commander when a
// lookup is admitted and again before each request (community/consent.go),
// so no queued or new lookup runs under a withdrawn permission, another
// commander's permission or a permission whose saving failed. A change is
// also pushed at once (not only the periodic follow-up), and every lookup's
// outcome counts for EDSM public reference's service status.
func (s *Server) wireEDSMConsent() {
	if s.providers == nil || s.community == nil {
		return
	}
	s.community.SetConsentGate(func() (string, bool) { return s.providers.ReadConsentKey(providers.EDSMReferenceID) })
	s.community.SetOutcomeListener(func(status int, message string) {
		s.providers.RecordGameplayOutcome(providers.EDSMReferenceID, "system map", status, message)
	})
	s.providers.OnConsentChange(func() {
		s.community.ConsentChanged()
		if s.edsmDB.Load() != nil {
			s.syncEDSMMap()
		}
	})
}
