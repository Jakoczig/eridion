package history

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/explorestate"
)

func BenchmarkAstronomyRouteCache(b *testing.B) {
	ctx := context.Background()
	db, err := Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	before, err := db.AstronomyUsage(ctx)
	if err != nil {
		b.Fatal(err)
	}
	const systems, bodies = 105, 40
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	route := make(map[string]string, systems)
	for i := 0; i < systems; i++ {
		address := fmt.Sprint(9007199254740993 + uint64(i))
		name := fmt.Sprintf("Fixture route %03d", i)
		route[address] = name
		coverage := bodies
		record := AstronomyRecord{Address: address, Name: name, Provider: "spansh", FetchedAt: at, BodyCount: &coverage}
		radius, temperature := 1234.5, 245.0
		for j := 0; j < bodies; j++ {
			record.Bodies = append(record.Bodies, explorestate.BodyView{
				BodyID: fmt.Sprint(j), Name: fmt.Sprintf("%s B %02d", name, j),
				Details: &explorestate.BodyDetails{
					Provider: "spansh", RadiusKM: &radius, TemperatureK: &temperature,
					AtmosphereComposition: []explorestate.FractionView{{Name: "CarbonDioxide", Percent: 96}},
				},
			})
		}
		if err := db.SaveAstronomy(ctx, record, nil); err != nil {
			b.Fatal(err)
		}
	}
	after, err := db.AstronomyUsage(ctx)
	if err != nil {
		b.Fatal(err)
	}
	b.Logf("%d systems, %d bodies, %d logical bytes, DB %d → %d bytes, WAL %d → %d bytes, %d reusable bytes",
		systems, systems*bodies, after.UsedBytes, before.DatabaseBytes, after.DatabaseBytes, before.WALBytes, after.WALBytes, after.ReusablePageBytes)
	b.Run("one-query-per-stop", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			for address, name := range route {
				if _, err := db.AstronomyCoverage(ctx, address, name); err != nil {
					b.Fatal(err)
				}
			}
		}
	})
	b.Run("one-query-per-route", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, err := db.AstronomyCoverages(ctx, route)
			if err != nil || len(got) != systems {
				b.Fatalf("got %d systems: %v", len(got), err)
			}
		}
	})
	b.Run("full-system-cache-hit", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, err := db.Astronomy(ctx, "9007199254740993", "Fixture route 000")
			if err != nil || len(got.Bodies) != bodies {
				b.Fatalf("got %d bodies: %v", len(got.Bodies), err)
			}
		}
	})
}
