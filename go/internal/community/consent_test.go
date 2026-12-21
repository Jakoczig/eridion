package community

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/providers"
)

type consentVault struct {
	mu sync.Mutex
	v  map[string]providers.Credential
}

func (v *consentVault) Load() (map[string]providers.Credential, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.v, nil
}
func (v *consentVault) Save(c map[string]providers.Credential) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.v = c
	return nil
}

// consentFixture wires a real provider manager to a community manager the
// way the host does (webapp.wireEDSMConsent). The transport holds the first
// request of a lookup until released and counts every request.
type consentFixture struct {
	providers *providers.Manager
	community *Manager
	dir       string
	calls     atomic.Int32
	hold      chan struct{}
	held      chan struct{}
	holding   bool
	clock     time.Time
	mu        sync.Mutex
}

func newConsentFixture(t *testing.T) *consentFixture {
	t.Helper()
	f := &consentFixture{dir: t.TempDir(), clock: time.Now()}
	f.providers = providers.New(context.Background(), f.dir, providers.Options{Vault: &consentVault{}, Manual: true})
	t.Cleanup(f.providers.Close)
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		f.calls.Add(1)
		f.mu.Lock()
		hold, held, first := f.hold, f.held, f.hold != nil && !f.holding
		if first {
			f.holding = true
		}
		f.mu.Unlock()
		if first {
			close(held)
			<-hold
		}
		payload := `{"name":"Fixture Alpha","id64":9007199254740993,"bodyCount":1,"bodies":[{"id":123,"bodyId":0,"name":"Fixture Alpha","type":"Star","subType":"G star"}],"stations":[]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload)), Header: http.Header{}}, nil
	})}
	f.community = NewWithClock("", client, func() time.Time { f.mu.Lock(); defer f.mu.Unlock(); return f.clock })
	t.Cleanup(f.community.Close)
	f.community.SetConsentGate(func() (string, bool) { return f.providers.ReadConsentKey(providers.EDSMReferenceID) })
	f.providers.OnConsentChange(f.community.ConsentChanged)
	if err := f.community.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *consentFixture) allow(t *testing.T, fid string) {
	t.Helper()
	if err := f.providers.ActivateAccount(fid, false); err != nil {
		t.Fatal(err)
	}
	if err := f.providers.Configure(providers.EDSMReferenceID, providers.Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	f.settle(t)
}

// settle waits until the manager accepted the current consent key (the
// change notification is asynchronous).
func (f *consentFixture) settle(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		key, _ := f.providers.ReadConsentKey(providers.EDSMReferenceID)
		f.community.mu.Lock()
		accepted := f.community.consentKey
		f.community.mu.Unlock()
		if key == accepted {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("consent key not accepted")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// lookup runs one lookup (two requests: bodies, then stations) with the
// first request held; change runs while it is held.
func (f *consentFixture) lookup(t *testing.T, change func()) int32 {
	t.Helper()
	f.mu.Lock()
	f.clock = f.clock.Add(2 * time.Minute) // past the one-minute cooldown
	f.hold, f.held, f.holding = make(chan struct{}), make(chan struct{}), false
	hold, held := f.hold, f.held
	f.mu.Unlock()
	before := f.calls.Load()
	done := make(chan struct{})
	go func() { f.community.Refresh(context.Background(), "Fixture Alpha", "9007199254740993"); close(done) }()
	select {
	case <-held:
	case <-done:
		f.mu.Lock()
		f.hold = nil
		f.mu.Unlock()
		return f.calls.Load() - before
	case <-time.After(5 * time.Second):
		t.Fatal("lookup did not start")
	}
	change()
	close(hold)
	<-done
	f.mu.Lock()
	f.hold = nil
	f.mu.Unlock()
	f.community.mu.Lock()
	f.community.cache = map[string]entry{}
	f.community.mu.Unlock()
	return f.calls.Load() - before
}

// 21 December (review finding 6): a lookup admitted under a permission
// never sends another request after the permission is withdrawn, and no new
// lookup is admitted; the check does not wait for the periodic follow-up.
func TestEDSMLookupsStopWhenThePermissionIsWithdrawn(t *testing.T) {
	f := newConsentFixture(t)
	f.allow(t, "SYNTHETIC-A")
	if n := f.lookup(t, func() {}); n != 2 {
		t.Fatalf("allowed lookup sent %d requests", n)
	}
	n := f.lookup(t, func() {
		if err := f.providers.Configure(providers.EDSMReferenceID, providers.Config{}); err != nil {
			t.Fatal(err)
		}
	})
	if n != 1 {
		t.Fatalf("a lookup sent %d requests after the permission was withdrawn mid-lookup", n)
	}
	if n := f.lookup(t, func() {}); n != 0 {
		t.Fatalf("a new lookup sent %d requests without the permission", n)
	}
}

// A commander change during a lookup stops it even when the new commander
// allows lookups too; new lookups then run under the new commander.
func TestEDSMLookupsStopOnACommanderChange(t *testing.T) {
	f := newConsentFixture(t)
	f.allow(t, "SYNTHETIC-B")
	f.allow(t, "SYNTHETIC-A")
	n := f.lookup(t, func() {
		if err := f.providers.ActivateAccount("SYNTHETIC-B", false); err != nil {
			t.Fatal(err)
		}
	})
	if n != 1 {
		t.Fatalf("a lookup admitted for commander A sent %d requests after the change to B", n)
	}
	f.settle(t)
	if n := f.lookup(t, func() {}); n != 2 {
		t.Fatalf("commander B's own lookup sent %d requests", n)
	}
	// A commander without the permission: nothing.
	if err := f.providers.ActivateAccount("SYNTHETIC-C", false); err != nil {
		t.Fatal(err)
	}
	f.settle(t)
	if n := f.lookup(t, func() {}); n != 0 {
		t.Fatalf("commander C (no permission) sent %d requests", n)
	}
}

// A permission whose saving fails is not in force: the in-flight lookup
// stops and no new lookup is admitted.
func TestEDSMLookupsStopWhenAPermissionCannotBeSaved(t *testing.T) {
	f := newConsentFixture(t)
	f.allow(t, "SYNTHETIC-A")
	// The permission file cannot be replaced: a directory takes its name.
	consent := filepath.Join(f.dir, "providers.json")
	if err := os.Remove(consent); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(consent, 0o700); err != nil {
		t.Fatal(err)
	}
	n := f.lookup(t, func() {
		if err := f.providers.Configure(providers.EDSMReferenceID, providers.Config{Read: true}); err == nil {
			t.Fatal("the permission was saved")
		}
	})
	if n != 1 {
		t.Fatalf("a lookup sent %d requests after the permission could not be saved", n)
	}
	if _, ok := f.providers.ReadConsentKey(providers.EDSMReferenceID); ok {
		t.Fatal("an unsaved permission is in force")
	}
	if n := f.lookup(t, func() {}); n != 0 {
		t.Fatalf("a new lookup sent %d requests", n)
	}
}
