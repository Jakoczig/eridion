package gamestate

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/Jakoczig/eridion/go/internal/history"
)

type EngineeringWishlist struct {
	history.Wishlist
	ShipID string `json:"shipId"`
}

func (s *Service) ReadEngineeringWishlist(ctx context.Context) (EngineeringWishlist, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fid := s.hostAccountLocked()
	_, known := s.commanders[fid]
	if fid == "" || !known || fid != s.displayFIDLocked() || s.store == nil {
		return EngineeringWishlist{}, "", errors.New("Select a verified commander in the launcher")
	}
	w, err := s.store.Wishlist(ctx, fid)
	return EngineeringWishlist{Wishlist: w, ShipID: s.engineeringShipLocked(fid)}, fid, err
}

// engineeringShipLocked is the key of the commander's ship in the engineering
// wishlist. It is unknown during an import, which passes through earlier ships.
func (s *Service) engineeringShipLocked(fid string) string {
	ship := s.views.ship.LastKnownIdentity(fid)
	if ship == "" || s.summary.ImportInProgress {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte("engineering-ship\x00"+fid+"\x00"+ship)))
}

func (s *Service) SaveEngineeringWishlist(ctx context.Context, fid string, w history.Wishlist) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, known := s.commanders[fid]
	if fid == "" || !known || fid != s.hostAccountLocked() || fid != s.displayFIDLocked() || s.store == nil {
		return errors.New("Wishlist commander changed")
	}
	return s.store.SaveWishlist(ctx, fid, w)
}
