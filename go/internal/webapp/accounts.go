package webapp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"

	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

func (s *Server) accountRPC(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	if s.game == nil {
		return nil, errors.New("Journal service unavailable")
	}
	if name == "setGoAvatar" {
		return nil, errors.New("Use Change portrait in the native launcher")
	}
	if name == "chooseGoAvatar" || name == "removeGoAvatar" {
		var q struct {
			FID string `json:"fid"`
		}
		if strictDecode(raw, &q) != nil || (s.chooseAvatar == nil && name == "chooseGoAvatar") {
			return nil, errors.New("Native launcher portrait selection required")
		}
		found := false
		for _, c := range s.game.AccountCards() {
			if c.FID == q.FID {
				found = true
			}
		}
		if !found {
			return nil, errors.New("Choose a verified local commander")
		}
		if name == "removeGoAvatar" {
			if err := privatefs.Remove(s.profile, "avatar-"+tokenHash(q.FID)+".png"); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, errors.New("The portrait could not be removed")
			}
			return map[string]bool{"removed": true}, nil
		}
		data, err := s.chooseAvatar()
		if err != nil {
			return nil, err
		}
		image, err := avatarPNG(base64.StdEncoding.EncodeToString(data))
		if err != nil {
			return nil, err
		}
		if err = privatefs.Write(s.profile, "avatar-"+tokenHash(q.FID)+".png", image); err != nil {
			return nil, err
		}
		return map[string]bool{"saved": true}, nil
	}
	if name == "getGoCommanderOverview" {
		v, e := s.game.CommanderOverview(ctx)
		if e == nil {
			fid, _ := v["fid"].(string)
			v["avatar"] = s.avatarURIFor(fid)
			// Displays show the commander, never the account identifier.
			delete(v, "fid")
		}
		return v, e
	}
	confirmedChoice := false
	if name == "setGoAccounts" {
		s.accountMu.Lock()
		defer s.accountMu.Unlock()
		var q struct {
			Multiple bool   `json:"multiple"`
			Selected string `json:"selected"`
			Default  string `json:"default"`
		}
		if strictDecode(raw, &q) != nil {
			return nil, errors.New("Invalid account selection")
		}
		// Verify before touching any credential namespace.
		found, defaultFound := !q.Multiple, q.Default == ""
		for _, c := range s.game.AccountCards() {
			if c.FID == q.Selected {
				found = true
			}
			if c.FID == q.Default {
				defaultFound = true
			}
		}
		if !found || !defaultFound {
			return nil, errors.New("Select a verified local journal account")
		}
		previousState := s.game.SnapshotAccounts()
		previousSettings := previousState.Settings
		confirmedChoice = !q.Multiple || previousSettings.Multiple
		previousPin := s.game.PinnedAccount()
		// Pin the target before changing the display so no provider work can
		// run for an intermediate account.
		target := q.Selected
		if !q.Multiple {
			target = q.Default
			if target == "" {
				target = previousSettings.Default
			}
		}
		if s.providers != nil {
			s.providers.PinAccount(target)
		}
		restore := func() {
			_ = s.game.RestoreAccountsState(previousState)
			if s.providers != nil {
				s.providers.PinAccount(previousPin)
			}
		}
		if q.Default != "" {
			if e := s.game.SetDefaultAccount(q.Default); e != nil {
				restore()
				return nil, e
			}
		}
		if e := s.game.SetAccounts(q.Multiple, q.Selected); e != nil {
			restore()
			return nil, e
		}
		if s.providers != nil {
			s.providers.PinAccount(s.game.PinnedAccount())
			if fid := s.game.FieldCommander(); fid != "" {
				if e := s.providers.ActivateAccount(fid, false); e != nil {
					restore()
					return nil, e
				}
			}
		}
	}
	// Successful explicit selection (including reselecting the persisted profile)
	// confirms this launch. Enabling multi-account mode still requires card choice.
	if name == "setGoAccounts" {
		s.accountConfirmed.Store(confirmedChoice)
	}
	cards := []map[string]any{}
	for _, c := range s.game.AccountCards() {
		cards = append(cards, map[string]any{"fid": c.FID, "name": c.Name, "shipName": c.ShipName, "shipType": c.ShipType, "system": c.System, "active": c.Active, "default": c.Default, "avatar": s.avatarThumbnail(c.FID)})
	}
	return map[string]any{"settings": s.game.Accounts(), "cards": cards, "choiceRequired": s.accountChoiceRequired(), "defaultRequired": s.game.DefaultRequired(), "recovery": s.game.AccountRecovery() != ""}, nil
}

// accountChoiceRequired gates opening gameplay displays: multi mode needs a
// per-launch choice, and an ambiguous or unreadable default needs the
// one-time launcher setup. Single mode with a default never asks again.
func (s *Server) accountChoiceRequired() bool {
	if s.game == nil {
		return false
	}
	if s.game.DefaultRequired() {
		return true
	}
	return s.game.Accounts().Multiple && !s.accountConfirmed.Load()
}
