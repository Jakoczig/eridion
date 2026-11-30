package history

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/explorestate"
)

func TestAstronomyRetainsRouteAcrossRestartAndEvictsBySize(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	count := 1
	for i := 0; i < 121; i++ {
		r := AstronomyRecord{Address: fmt.Sprintf("%d", 9007199254740993+i), Name: fmt.Sprintf("Fixture %03d", i),
			Provider: "edsm", FetchedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339), BodyCount: &count,
			Bodies: []explorestate.BodyView{{BodyID: "0", Name: fmt.Sprintf("Fixture %03d A", i)}}}
		if err := store.SaveAstronomy(ctx, r, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	usage, err := store.AstronomyUsage(ctx)
	if err != nil || usage.Systems != 121 || usage.MaxBytes != DefaultAstronomyBytes || usage.UsedBytes == 0 {
		t.Fatalf("%+v %v", usage, err)
	}
	first, err := store.Astronomy(ctx, "", "fixture 000")
	if err != nil || first.Address != "9007199254740993" || len(first.Bodies) != 1 || first.Bodies[0].BodyID != "0" {
		t.Fatalf("%+v %v", first, err)
	}
	limit := usage.UsedBytes / 2
	if err := store.ChangeAstronomy(ctx, limit, false, []string{first.Address}); err != nil {
		t.Fatal(err)
	}
	limited, err := store.AstronomyUsage(ctx)
	if err != nil || limited.UsedBytes > limit || limited.Systems >= 121 {
		t.Fatalf("%+v %v", limited, err)
	}
	if _, err := store.Astronomy(ctx, first.Address, first.Name); err != nil {
		t.Fatal("active route entry evicted", err)
	}
	if err := store.ChangeAstronomy(ctx, 0, true, nil); err != nil {
		t.Fatal(err)
	}
	cleared, err := store.AstronomyUsage(ctx)
	if err != nil || cleared.UsedBytes != 0 || cleared.Systems != 0 || cleared.MaxBytes != limit {
		t.Fatalf("%+v %v", cleared, err)
	}
}
