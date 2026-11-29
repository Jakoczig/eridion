package history

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestWishlistCompareAndSwapAndReopen(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const key = "daedalus_engineering_wishlist_ship"
	for _, fid := range []string{"A", "B"} {
		if _, err := s.writer.Exec("INSERT INTO commander VALUES(?,?,?)", fid, "Fixture", utc()); err != nil {
			t.Fatal(err)
		}
	}
	first := Wishlist{Data: map[string]json.RawMessage{key: json.RawMessage(`[{"id":"first"}]`)}}
	if err := s.SaveWishlist(ctx, "A", first); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveWishlist(ctx, "A", first); !errors.Is(err, ErrWishlistConflict) {
		t.Fatalf("stale initialization: %v", err)
	}
	b, err := s.Wishlist(ctx, "B")
	if err != nil || b.Revision != 0 || len(b.Data) != 0 {
		t.Fatalf("commander B inherited first wishlist: %+v, %v", b, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, err := s.Wishlist(ctx, "A")
	if err != nil || a.Revision != 1 || string(a.Data[key]) != string(first.Data[key]) {
		t.Fatalf("restarted wishlist: %+v, %v", a, err)
	}
	a.Data = map[string]json.RawMessage{}
	if err := s.SaveWishlist(ctx, "A", a); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveWishlist(ctx, "A", first); !errors.Is(err, ErrWishlistConflict) {
		t.Fatalf("deleted wishlist accepted stale initialization: %v", err)
	}
}
