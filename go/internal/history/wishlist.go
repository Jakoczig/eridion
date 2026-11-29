package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

type Wishlist struct {
	Revision int64                      `json:"revision"`
	Data     map[string]json.RawMessage `json:"data"`
}

var ErrWishlistConflict = errors.New("Wishlist was changed on another display")

func (s *Store) Wishlist(ctx context.Context, fid string) (Wishlist, error) {
	w := Wishlist{Data: map[string]json.RawMessage{}}
	var raw []byte
	err := s.reader.QueryRowContext(ctx, "SELECT revision,data_json FROM engineering_wishlist WHERE commander_fid=?", fid).Scan(&w.Revision, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return w, nil
	}
	if err != nil {
		return w, err
	}
	return w, json.Unmarshal(raw, &w.Data)
}

// SaveWishlist uses the same serialized SQLite writer as journal history.
// An empty snapshot is retained with its revision to prevent stale recreation.
func (s *Store) SaveWishlist(ctx context.Context, fid string, w Wishlist) error {
	if fid == "" || w.Revision < 0 || w.Data == nil || len(w.Data) > 256 {
		return errors.New("Invalid wishlist snapshot")
	}
	for key := range w.Data {
		if len(key) > 128 || !(key == "daedalus_active_ship_id" || key == "daedalus_known_ships" ||
			strings.HasPrefix(key, "daedalus_engineering_wishlist_") || strings.HasPrefix(key, "daedalus_module_goals_")) {
			return errors.New("Invalid wishlist key")
		}
	}
	raw, err := json.Marshal(w.Data)
	if err != nil || len(raw) > 128*1024 {
		return errors.New("Invalid wishlist data")
	}
	var r sql.Result
	if w.Revision == 0 {
		r, err = s.writer.ExecContext(ctx, "INSERT INTO engineering_wishlist VALUES(?,1,?) ON CONFLICT(commander_fid) DO NOTHING", fid, string(raw))
	} else {
		r, err = s.writer.ExecContext(ctx, "UPDATE engineering_wishlist SET revision=revision+1,data_json=? WHERE commander_fid=? AND revision=?", string(raw), fid, w.Revision)
	}
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return ErrWishlistConflict
	}
	return nil
}
