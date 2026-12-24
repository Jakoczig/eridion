package history

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/explorestate"
	"github.com/Jakoczig/eridion/go/internal/journal"
)

func TestAstronomyRetainsRouteAcrossRestartAndEvictsBySize(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	source := journal.Source{ID: "astronomy-fixture", Path: filepath.Join(dir, "Journal.fixture.log"), Identity: "synthetic", Size: 100}
	checkpoint, err := store.Resume(source)
	if err != nil {
		t.Fatal(err)
	}
	checkpoint.Offset, checkpoint.Sequence = 100, 1
	checkpoint.Head, checkpoint.Anchor = []byte("head"), []byte("anchor")
	event, err := journal.ParseLine([]byte(`{"timestamp":"2026-01-01T00:00:00Z","event":"LoadGame","FID":"SYNTHETIC-CACHE","Commander":"Fixture"}`),
		journal.SourcePosition{FileID: source.ID, Sequence: 1, Offset: 0, Length: 100})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Commit(ctx, checkpoint, []journal.Record{{Event: event, Phase: journal.Replay}}, []byte("private checkpoint")); err != nil {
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
	if err != nil || usage.Systems != 121 || usage.MaxBytes != DefaultAstronomyBytes || usage.UsedBytes == 0 || usage.DatabaseBytes == 0 {
		t.Fatalf("%+v %v", usage, err)
	}
	first, err := store.Astronomy(ctx, "", "fixture 000")
	if err != nil || first.Address != "9007199254740993" || len(first.Bodies) != 1 || first.Bodies[0].BodyID != "0" {
		t.Fatalf("%+v %v", first, err)
	}
	exact, err := store.AstronomyCoverages(ctx, map[string]string{
		first.Address:      "fixture 000",
		"9007199254740994": "wrong name",
	})
	if count := exact[first.Address].Count; err != nil || len(exact) != 1 || count == nil || *count != 1 {
		t.Fatalf("unexpected exact batch: %+v %v", exact, err)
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
	cache, err := store.Cache()
	if err != nil || store.Stats().Events != 1 || string(cache) != "private checkpoint" {
		t.Fatalf("cache eviction or clear changed private data: %q, %v", cache, err)
	}
}
