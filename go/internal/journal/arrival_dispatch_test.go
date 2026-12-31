package journal

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

// BenchmarkArrivalDispatch isolates journal scheduling and parsing from SQLite,
// native windows and rendering. Vary arrival phase relative to the polling tick.
func BenchmarkArrivalDispatch(b *testing.B) {
	for _, test := range []struct {
		name            string
		notify          bool
		closeAfterWrite bool
	}{{"poll-500ms", false, false}, {"native-open-handle", true, false}, {"native-close-handle", true, true}} {
		b.Run(test.name, func(b *testing.B) {
			dir := b.TempDir()
			path := filepath.Join(dir, "Journal.20260101.01.log")
			if err := os.WriteFile(path, []byte(`{"event":"Fileheader","timestamp":"2026-01-01T00:00:00Z","gameversion":"4.1"}`+"\n"), 0600); err != nil {
				b.Fatal(err)
			}
			reader, err := NewReader(dir, ReaderOptions{PollInterval: 500 * time.Millisecond, NotifyChanges: test.notify})
			if err != nil {
				b.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			initial := make(chan struct{}, 1)
			delivered := make(chan time.Time, 1)
			done := make(chan error, 1)
			go func() {
				done <- reader.Run(ctx, func(event Event, phase Phase) error {
					if event.Type == "Fileheader" {
						initial <- struct{}{}
					}
					if event.Type == "FSDJump" && phase == Live {
						delivered <- time.Now()
					}
					return nil
				})
			}()
			select {
			case <-initial:
			case err := <-done:
				b.Fatalf("reader stopped: %v", err)
			case <-time.After(5 * time.Second):
				b.Fatal("initial journal replay did not start")
			}
			var f *os.File
			if !test.closeAfterWrite {
				f, err = os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
				if err != nil {
					b.Fatal(err)
				}
				defer f.Close()
			}
			measurements := make([]time.Duration, 0, b.N)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				time.Sleep(time.Duration(17+(i*67)%439) * time.Millisecond)
				at := time.Now()
				b.StartTimer()
				writer := f
				if test.closeAfterWrite {
					writer, err = os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
					if err != nil {
						b.Fatal(err)
					}
				}
				if _, err := fmt.Fprintf(writer, "{\"event\":\"FSDJump\",\"timestamp\":%q,\"StarSystem\":\"Fixture %d\",\"SystemAddress\":%d}\n", at.UTC().Format(time.RFC3339Nano), i, 12345+i); err != nil {
					b.Fatal(err)
				}
				if test.closeAfterWrite {
					if err := writer.Close(); err != nil {
						b.Fatal(err)
					}
				}
				select {
				case observed := <-delivered:
					measurements = append(measurements, observed.Sub(at))
				case err := <-done:
					b.Fatalf("reader stopped: %v", err)
				case <-time.After(5 * time.Second):
					b.Fatal("live FSDJump was not delivered")
				}
			}
			b.StopTimer()
			sort.Slice(measurements, func(i, j int) bool { return measurements[i] < measurements[j] })
			ms := func(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
			b.ReportMetric(ms(measurements[0]), "min-ms")
			b.ReportMetric(ms(measurements[len(measurements)/2]), "median-ms")
			b.ReportMetric(ms(measurements[len(measurements)-1]), "max-ms")
			cancel()
			if err := <-done; err != nil {
				b.Fatal(err)
			}
		})
	}
}
