package gamestate

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"github.com/Jakoczig/eridion/go/internal/providers"
)

// countingTransport answers every request locally; nothing leaves the host.
type countingTransport struct{ requests atomic.Int64 }

func (c *countingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	c.requests.Add(1)
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("{}"))}, nil
}

type publicationRig struct {
	t        *testing.T
	dir      string
	profile  string
	startup  string
	svc      *Service
	manager  *providers.Manager
	outbound *countingTransport
	stop     func()
	mu       sync.Mutex
	phases   map[string]journal.Phase // provider phase per FSDJump system
}

func journalHead(at time.Time, fid string) string {
	return fmt.Sprintf(`{"event":"Fileheader","timestamp":%q,"part":1,"gameversion":"4.1.0.0","build":"fixture"}`+"\n"+`{"event":"LoadGame","timestamp":%q,"FID":%q,"Commander":"Fixture"}`+"\n", at.Format(time.RFC3339), at.Format(time.RFC3339), fid)
}

// startPublicationRig runs the durable pipeline with the production provider
// manager, Live publication policy and EDDN travel consent for SYNTHETIC-A.
func startPublicationRig(t *testing.T, dir, profile string, consent bool) *publicationRig {
	t.Helper()
	r := &publicationRig{t: t, dir: dir, profile: profile, outbound: &countingTransport{}, phases: map[string]journal.Phase{}}
	ctx, cancel := context.WithCancel(context.Background())
	r.manager = providers.New(ctx, profile, providers.Options{RequireHistory: true, Client: &http.Client{Transport: r.outbound}})
	ready := make(chan error, 1)
	svc, err := NewService(Options{StorageDir: profile, Directory: dir, Discovery: journal.DiscoveryOptions{Roots: []string{}}, PollInterval: 5 * time.Millisecond,
		OnHistoryReady: func(db *history.Store, seed history.ProviderSeed) { ready <- r.manager.AttachHistory(db, seed) },
		ProviderEvent: func(e journal.Event, phase journal.Phase) {
			if e.Type == "FSDJump" {
				r.mu.Lock()
				r.phases[e.SystemName] = phase
				r.mu.Unlock()
			}
			r.manager.Observe(e, phase)
		},
		ProviderSidecar: r.manager.ObserveSidecar})
	if err != nil {
		t.Fatal(err)
	}
	r.svc = svc
	done := make(chan error, 1)
	go func() { done <- svc.Run(ctx) }()
	r.stop = func() { r.manager.Close(); cancel(); <-done }
	// Opening a fresh profile can take several seconds on a loaded Windows
	// runner; only startup gets the longer budget.
	waitStateWithin(t, svc, 15*time.Second, func(v Summary) bool { return !v.ImportInProgress && v.SourceState == "live" })
	select {
	case err := <-ready:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("history not attached")
	}
	r.manager.PinAccount("SYNTHETIC-A")
	if err := r.manager.ActivateAccount("SYNTHETIC-A", false); err != nil {
		t.Fatal(err)
	}
	if err := r.manager.SetPublicationPolicy("SYNTHETIC-A", "Live"); err != nil {
		t.Fatal(err)
	}
	if err := r.manager.Configure("eddn", providers.Config{Upload: consent, Categories: []string{"travel"}}); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *publicationRig) waitRead(n uint64) {
	r.t.Helper()
	waitState(r.t, r.svc, func(v Summary) bool { return v.EventsRead >= n && !v.ImportInProgress })
}

// phase is the publication phase the providers received for a system's FSDJump.
func (r *publicationRig) phase(system string) journal.Phase {
	r.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		p, ok := r.phases[system]
		r.mu.Unlock()
		if ok {
			return p
		}
		time.Sleep(5 * time.Millisecond)
	}
	return ""
}

func (r *publicationRig) outboundAfter(d time.Duration) int64 {
	until := time.Now().Add(d)
	for time.Now().Before(until) && r.outbound.requests.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	return r.outbound.requests.Load()
}

// Final verification B4: only a verified append to an established source is
// publishable (providers see Live); initial contents of any file reach them
// as Replay. The physical gameplay preview adds a fail-closed boundary, so no
// scenario sends anything. All transports are mocked.
func TestAutomaticPublicationRequiresVerifiedAppend(t *testing.T) {
	for _, tc := range []struct {
		name, system string
		live         bool
		act          func(r *publicationRig, now time.Time)
	}{
		{"restored newest-name journal with fresh timestamps", "Restored Newest", false, func(r *publicationRig, now time.Time) {
			read := r.svc.Snapshot().EventsRead
			tmp := filepath.Join(r.t.TempDir(), "restored.log")
			if err := os.WriteFile(tmp, []byte(journalHead(now, "SYNTHETIC-A")+jump("Restored Newest", now)+"\n"), 0600); err != nil {
				r.t.Fatal(err)
			}
			raw, _ := os.ReadFile(tmp)
			target := filepath.Join(r.dir, "Journal."+now.Add(time.Hour).Format("2006-01-02T150405")+".01.log")
			if err := os.WriteFile(target+".tmp", raw, 0600); err != nil {
				r.t.Fatal(err)
			}
			if err := os.Rename(target+".tmp", target); err != nil {
				r.t.Fatal(err)
			}
			r.waitRead(read + 3)
		}},
		{"genuine rollover initial contents", "Rollover First", false, func(r *publicationRig, now time.Time) {
			read := r.svc.Snapshot().EventsRead
			next := filepath.Join(r.dir, "Journal."+now.Add(time.Minute).Format("2006-01-02T150405")+".01.log")
			if err := os.WriteFile(next, []byte(journalHead(now, "SYNTHETIC-A")+jump("Rollover First", now)+"\n"), 0600); err != nil {
				r.t.Fatal(err)
			}
			r.waitRead(read + 3)
		}},
		{"verified append after rollover registration", "Rollover Append", true, func(r *publicationRig, now time.Time) {
			read := r.svc.Snapshot().EventsRead
			next := filepath.Join(r.dir, "Journal."+now.Add(time.Minute).Format("2006-01-02T150405")+".01.log")
			if err := os.WriteFile(next, []byte(journalHead(now, "SYNTHETIC-A")), 0600); err != nil {
				r.t.Fatal(err)
			}
			r.waitRead(read + 2)
			appendTo(r.t, next, jump("Rollover Append", now))
		}},
		{"verified append, game clock 30 s behind", "Append Behind", true, func(r *publicationRig, now time.Time) {
			appendTo(r.t, r.startup, jump("Append Behind", now.Add(-30*time.Second)))
		}},
		{"verified append, game clock 30 s ahead (outside freshness)", "Append Ahead", true, func(r *publicationRig, now time.Time) {
			read := r.svc.Snapshot().EventsRead
			appendTo(r.t, r.startup, jump("Append Ahead", now.Add(30*time.Second)))
			r.waitRead(read + 1)
		}},
		{"copied older journal", "Copied Older", false, func(r *publicationRig, now time.Time) {
			read := r.svc.Snapshot().EventsRead
			old := filepath.Join(r.dir, "Journal."+now.Add(-48*time.Hour).Format("2006-01-02T150405")+".01.log")
			if err := os.WriteFile(old, []byte(journalHead(now, "SYNTHETIC-A")+jump("Copied Older", now)+"\n"), 0600); err != nil {
				r.t.Fatal(err)
			}
			r.waitRead(read + 3)
		}},
		{"duplicate of the startup journal", "Startup", false, func(r *publicationRig, now time.Time) {
			raw, _ := os.ReadFile(r.startup)
			dup := filepath.Join(r.dir, "Journal."+now.Add(2*time.Hour).Format("2006-01-02T150405")+".01.log")
			if err := os.WriteFile(dup, raw, 0600); err != nil {
				r.t.Fatal(err)
			}
			time.Sleep(300 * time.Millisecond)
		}},
		{"commander change in a live append", "Other Commander", true, func(r *publicationRig, now time.Time) {
			read := r.svc.Snapshot().EventsRead
			appendTo(r.t, r.startup, strings.TrimSuffix(journalHead(now, "SYNTHETIC-B"), "\n"))
			r.waitRead(read + 2)
			appendTo(r.t, r.startup, jump("Other Commander", now))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, profile := t.TempDir(), t.TempDir()
			now := time.Now().UTC().Truncate(time.Second)
			startup := filepath.Join(dir, "Journal."+now.Add(-time.Minute).Format("2006-01-02T150405")+".01.log")
			if err := os.WriteFile(startup, []byte(journalHead(now.Add(-time.Minute), "SYNTHETIC-A")+jump("Startup", now.Add(-time.Minute))+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			r := startPublicationRig(t, dir, profile, true)
			defer r.stop()
			r.startup = startup
			tc.act(r, now)
			if got := r.phase(tc.system); (got == journal.Live) != tc.live {
				t.Fatalf("%s reached providers as %q, want live=%v", tc.system, got, tc.live)
			}
			if got := r.outboundAfter(700 * time.Millisecond); got != 0 {
				t.Fatalf("outbound requests = %d in the physical gameplay preview, want 0", got)
			}
		})
	}
}

// Consent and restart: a verified append is publishable, records written
// while closed catch up as Replay, and a new append after the restart is
// publishable again. With the preview boundary nothing is sent at any point,
// including from the previously enabled profile after the restart.
func TestAutomaticPublicationConsentAndRestart(t *testing.T) {
	dir, profile := t.TempDir(), t.TempDir()
	now := time.Now().UTC().Truncate(time.Second)
	startup := filepath.Join(dir, "Journal."+now.Add(-time.Minute).Format("2006-01-02T150405")+".01.log")
	if err := os.WriteFile(startup, []byte(journalHead(now.Add(-time.Minute), "SYNTHETIC-A")), 0600); err != nil {
		t.Fatal(err)
	}
	r := startPublicationRig(t, dir, profile, false)
	appendTo(t, startup, jump("Without Consent", now))
	if r.phase("Without Consent") != journal.Live {
		t.Fatal("verified append not publishable")
	}
	if got := r.outboundAfter(700 * time.Millisecond); got != 0 {
		t.Fatalf("published without consent: %d", got)
	}
	r.stop()
	appendTo(t, startup, jump("Written While Closed", time.Now().UTC()))
	r = startPublicationRig(t, dir, profile, true)
	defer r.stop()
	if r.phase("Written While Closed") != journal.Replay {
		t.Fatal("restart catch-up publishable")
	}
	if got := r.outboundAfter(700 * time.Millisecond); got != 0 {
		t.Fatalf("restart catch-up published: %d", got)
	}
	appendTo(t, startup, jump("After Restart", time.Now().UTC()))
	if r.phase("After Restart") != journal.Live {
		t.Fatal("verified append after restart not publishable")
	}
	if got := r.outboundAfter(2 * time.Second); got != 0 {
		t.Fatalf("verified append after restart: %d requests in the preview, want 0", got)
	}
}
