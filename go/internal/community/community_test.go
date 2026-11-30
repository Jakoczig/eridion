package community

import (
	"context"
	"fmt"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestOptInCacheIdentityAndAllowedFields(t *testing.T) {
	var calls atomic.Int32
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.URL.Scheme != "https" || r.URL.Host != "www.edsm.net" || r.URL.Query().Get("systemName") != "Fixture Alpha" || len(r.URL.Query()) != 1 || r.Header.Get("Authorization") != "" {
			t.Error("unsafe outbound request", r.URL)
		}
		payload := `{"name":"Fixture Alpha","id64":9007199254740993,"bodyCount":2,"bodies":[{"id":123,"bodyId":0,"name":"Fixture Alpha","type":"Star","subType":"G star"},{"bodyId":1,"name":"Fixture Alpha 1","type":"Planet","subType":"Rocky body","isLandable":true,"radius":1000,"surfaceTemperature":200,"parents":[{"Star":0}],"commander":"PRIVATE","wasMapped":true}],"stations":[{"name":"Fixture Station","type":"Coriolis Starport","body":{"id":1},"distanceToArrival":42,"updateTime":{"information":"2026-01-01"},"marketId":9007199254740993}]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload)), Header: http.Header{}}, nil
	})}
	m := New("", client)
	if m.Refresh(context.Background(), "Fixture Alpha", "9007199254740993").Status != "disabled" || calls.Load() != 0 {
		t.Fatal("default made a request")
	}
	if err := m.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	v := m.Refresh(context.Background(), "Fixture Alpha", "9007199254740993")
	if v.Status != "cached" || len(v.Bodies) != 2 || len(v.Stations) != 1 || v.Bodies[1].BodyID != "1" || v.Bodies[1].DSSMapped {
		t.Fatalf("bad projection %#v", v)
	}
	m.Refresh(context.Background(), "Fixture Alpha", "9007199254740993")
	if calls.Load() != 2 {
		t.Fatal("TTL cache not shared")
	}
	v.Bodies[1].Name = "PRIVATE_MUTATION"
	if m.View("Fixture Alpha", "9007199254740993").Bodies[1].Name != "Fixture Alpha 1" {
		t.Fatal("mutable cache")
	}
	if len(m.View("Fixture Alpha", "9007199254740994").Bodies) != 0 {
		t.Fatal("wrong system identity shared")
	}
	if err := m.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	if len(m.View("Fixture Alpha", "9007199254740993").Bodies) != 0 {
		t.Fatal("disabled leaked cached data")
	}
}
func TestIdentityMismatchPayloadLimitAndCooldown(t *testing.T) {
	for _, payload := range []string{`{"name":"Wrong","id64":1}`, `{"name":"Fixture Alpha","id64":9007199254740992}`, strings.Repeat("x", (2<<20)+1)} {
		calls := 0
		m := New("", &http.Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
			calls++
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload)), Header: http.Header{}}, nil
		})})
		m.SetEnabled(true)
		v := m.Refresh(context.Background(), "Fixture Alpha", "9007199254740993")
		if v.Status != "unavailable" || len(v.Bodies) != 0 {
			t.Fatal("untrusted response accepted")
		}
		m.Refresh(context.Background(), "Fixture Alpha", "9007199254740993")
		if calls != 1 {
			t.Fatal("failure request storm")
		}
	}
}
func TestDisableCancelsInflightAndNeverRestoresData(t *testing.T) {
	entered := make(chan struct{})
	m := New("", &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		close(entered)
		<-r.Context().Done()
		return nil, r.Context().Err()
	})})
	m.SetEnabled(true)
	done := make(chan View)
	go func() { done <- m.Refresh(context.Background(), "Fixture Alpha", "1") }()
	<-entered
	m.SetEnabled(false)
	select {
	case v := <-done:
		if v.Enabled || len(v.Bodies) != 0 {
			t.Fatal("disabled response restored")
		}
	case <-time.After(time.Second):
		t.Fatal("request not cancelled")
	}
}

func TestCacheExpiryAndBoundedSystems(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	calls := 0
	m := New("", &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		raw := `{"name":"` + r.URL.Query().Get("systemName") + `","id64":1,"bodies":[],"stations":[]}`
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})})
	m.now = func() time.Time { return at }
	m.SetEnabled(true)
	m.Refresh(context.Background(), "Fixture Alpha", "1")
	at = at.Add(6 * time.Hour)
	if m.View("Fixture Alpha", "1").Status != "stale" {
		t.Fatal("TTL never expires")
	}
	m.Refresh(context.Background(), "Fixture Alpha", "1")
	if calls != 4 {
		t.Fatal("expired data not reloaded")
	}
	for i := 0; i < 17; i++ {
		at = at.Add(time.Minute)
		m.Refresh(context.Background(), fmt.Sprintf("Fixture %d", i), "1")
	}
	if len(m.cache) != 16 || len(m.order) != 16 || len(m.addresses) != 16 || m.Named("Fixture Alpha").Status == "cached" || m.Named("FIXTURE 1").Status != "cached" {
		t.Fatal("cache bounds")
	}
}
func TestMalformedPreferencesStayOfflineAndPersistExplicitChoice(t *testing.T) {
	dir := t.TempDir()
	if err := privatefs.Write(dir, "community.json", []byte("broken")); err != nil {
		t.Fatal(err)
	}
	m := New(dir, nil)
	if m.View("Fixture", "1").Enabled || m.View("Fixture", "1").Notice == "" {
		t.Fatal("corrupt preference enabled or no warning")
	}
	raw, _ := privatefs.Read(dir, "community.json")
	if string(raw) != "broken" {
		t.Fatal("damaged setting overwritten")
	}
	if err := m.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	m.Close()
	n := New(dir, nil)
	defer n.Close()
	if !n.View("Fixture", "1").Enabled {
		t.Fatal("explicit choice not restored")
	}
}

func TestDocumentedStationShapeBindsProviderIDNotGameAddress(t *testing.T) {
	for _, id := range []int{77, 78} {
		m := New("", &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
			raw := `{"name":"Fixture Alpha","id":77,"id64":9007199254740993,"bodies":[]}`
			if strings.HasSuffix(r.URL.Path, "/stations") {
				raw = fmt.Sprintf(`{"name":"Fixture Alpha","id":%d,"stations":[{"name":"Documented station","type":"Coriolis Starport"}]}`, id)
			}
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(raw))}, nil
		})})
		m.SetEnabled(true)
		v := m.Refresh(context.Background(), "Fixture Alpha", "9007199254740993")
		if (len(v.Stations) == 1) != (id == 77) {
			t.Fatal("documented provider ID binding", id, v)
		}
	}
}

func TestOwnerNamedLookupIsBoundedAndKeepsExactCoordinates(t *testing.T) {
	calls := 0
	m := New("", &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		raw := `{"id":77,"id64":9007199254740993,"name":"Fixture","bodies":[],"stations":[]}`
		if r.URL.Path == "/api-v1/system" {
			raw = `{"id":77,"id64":9007199254740993,"name":"Fixture","coords":{"x":3,"y":4,"z":5}}`
		}
		if r.URL.Path == "/api-system-v1/stations" {
			raw = `{"id":77,"name":"Fixture","stations":[{"name":"Port"}]}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})})
	if m.Lookup(context.Background(), "Fixture").Enabled || calls != 0 {
		t.Fatal("lookup before opt-in")
	}
	m.SetEnabled(true)
	v := m.Lookup(context.Background(), "Fixture")
	if v.SystemAddress != "9007199254740993" || v.Coordinates == nil || (*v.Coordinates)[1] != 4 || len(v.Stations) != 1 || calls != 3 {
		t.Fatal(v, calls)
	}
	m.Named("Fixture")
	m.Lookup(context.Background(), "Fixture")
	if calls != 3 {
		t.Fatal("cached lookup repeated network")
	}
	if m.Lookup(context.Background(), "Other").Status == "cached" || calls != 3 {
		t.Fatal("global cooldown bypass")
	}
}

// Task 4 / F05: Resolve fills coordinates for an identity the journal already
// witnessed, through the same consent, cache and cooldown as other lookups,
// and refuses a reply whose ID64 differs from the witnessed address.
func TestAuditSearchResolveBindsIdentity(t *testing.T) {
	fake := func(id64 string, calls *int) *http.Client {
		return &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
			*calls++
			raw := `{"id":77,"id64":` + id64 + `,"name":"Fixture Coordless","bodies":[],"stations":[]}`
			if r.URL.Path == "/api-v1/system" {
				raw = `{"id":77,"id64":` + id64 + `,"name":"Fixture Coordless","coords":{"x":3,"y":4,"z":5}}`
			}
			if r.URL.Path == "/api-system-v1/stations" {
				raw = `{"id":77,"name":"Fixture Coordless","stations":[]}`
			}
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(raw))}, nil
		})}
	}
	calls := 0
	m := New("", fake("9007199254740993", &calls))
	if v := m.Resolve(context.Background(), "Fixture Coordless", "9007199254740993"); v.Coordinates != nil || calls != 0 {
		t.Fatal("resolved without consent", v, calls)
	}
	m.SetEnabled(true)
	v := m.Resolve(context.Background(), "Fixture Coordless", "9007199254740993")
	if v.SystemAddress != "9007199254740993" || v.Coordinates == nil || (*v.Coordinates)[2] != 5 {
		t.Fatalf("matching identity not resolved: %+v (%d calls)", v, calls)
	}
	n := calls
	if again := m.Resolve(context.Background(), "Fixture Coordless", "9007199254740993"); again.Coordinates == nil || calls != n {
		t.Fatal("cached resolution repeated network", calls)
	}

	wrong := 0
	m = New("", fake("123456", &wrong))
	m.SetEnabled(true)
	v = m.Resolve(context.Background(), "Fixture Coordless", "9007199254740993")
	if v.Coordinates != nil || v.SystemAddress == "123456" {
		t.Fatalf("identity mismatch merged: %+v", v)
	}
	if c := m.View("Fixture Coordless", "123456"); c.Coordinates != nil {
		t.Fatal("mismatched identity cached", c)
	}
	if named := m.Named("Fixture Coordless"); named.SystemAddress == "123456" {
		t.Fatal("mismatched identity remembered by name", named)
	}
}

func TestGameplaySchedulerSharesAFlightAndSkipsObsoleteWork(t *testing.T) {
	var requests atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	manager := New("", &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		switch r.URL.Path {
		case "/api-system-v1/bodies":
			close(started)
			<-release
		case "/api-system-v1/stations":
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"name":"Fixture","id64":101,"bodyCount":1,"bodies":[],"stations":[]}`))}, nil
	})})
	defer manager.Close()
	if err := manager.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	first := manager.Schedule(ctx, "main", "Fixture", "101", false, nil)
	<-started
	second := manager.Schedule(ctx, "paired", "Fixture", "101", false, nil)
	stale := manager.Schedule(ctx, "paired", "Other", "102", false, func() bool { return false })
	<-stale.Done
	close(release)
	<-first.Done
	<-second.Done
	if n, ok := manager.CachedBodyCount("Fixture", "101"); !ok || n != 1 || requests.Load() != 2 {
		t.Fatalf("cache did not share a single lookup: count=%d ok=%v requests=%d", n, ok, requests.Load())
	}
}

func TestGameplaySchedulerGivesEachDisplayItsQueuedTurn(t *testing.T) {
	firstBody, release := make(chan struct{}), make(chan struct{})
	bodyReads := make(chan string, 3)
	addr := map[string]string{"First": "101", "Obsolete": "102", "Second": "103", "Latest": "104"}
	manager := New("", &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		name := r.URL.Query().Get("systemName")
		if r.URL.Path == "/api-system-v1/bodies" {
			bodyReads <- name
			if name == "First" {
				close(firstBody)
				<-release
			}
		}
		data := fmt.Sprintf(`{"name":%q,"id64":%s,"bodyCount":1,"bodies":[],"stations":[]}`, name, addr[name])
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})})
	defer manager.Close()
	manager.cooldown = 20 * time.Millisecond
	if err := manager.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	manager.Schedule(ctx, "main", "First", addr["First"], false, nil)
	<-firstBody
	manager.Schedule(ctx, "paired", "Second", addr["Second"], false, nil)
	manager.Schedule(ctx, "main", "Obsolete", addr["Obsolete"], false, nil)
	latest := manager.Schedule(ctx, "main", "Latest", addr["Latest"], false, nil)
	close(release)
	select {
	case <-latest.Done:
	case <-ctx.Done():
		t.Fatal("lookups did not complete")
	}
	for _, want := range []string{"First", "Second", "Latest"} {
		select {
		case got := <-bodyReads:
			if got != want {
				t.Fatalf("request order got %q, want %q", got, want)
			}
		case <-ctx.Done():
			t.Fatalf("missing request %q", want)
		}
	}
	if old := manager.View("First", addr["First"]); old.Status == "cached" {
		t.Fatal("an active lookup replaced by its only display entered the cache")
	}
}

func TestG4EScheduledNameSharesProviderAndCache(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	manager := New("", &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		call := calls.Add(1)
		if r.URL.Scheme != "https" || r.URL.Host != "www.edsm.net" || r.URL.Query().Get("systemName") != "Fixture Uncharted" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected provider request %s", r.URL)
		}
		if r.URL.Path == "/api-v1/system" && call == 1 {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		raw := `{"name":"Fixture Uncharted","id64":9007199254740993,"id":77,"coords":{"x":3,"y":4,"z":5},"bodies":[],"stations":[]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})})
	defer manager.Close()
	<-manager.Schedule(ctx, "main", "Fixture Uncharted", "", true, nil).Done
	if calls.Load() != 0 {
		t.Fatal("provider called without consent")
	}
	if err := manager.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	first := manager.Schedule(ctx, "main", "Fixture Uncharted", "", true, nil)
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("explicit name did not enter the shared scheduler")
	}
	paired := manager.Schedule(ctx, "paired", "fixture uncharted", "", true, nil)
	close(release)
	for _, done := range []<-chan struct{}{first.Done, paired.Done} {
		select {
		case <-done:
		case <-ctx.Done():
			t.Fatal("shared lookup did not complete")
		}
	}
	point := manager.Named("Fixture Uncharted")
	if point.Coordinates == nil || *point.Coordinates != [3]float64{3, 4, 5} || point.SystemAddress != "9007199254740993" || calls.Load() != 3 {
		t.Fatalf("unshared or unverified result: %+v (%d requests)", point, calls.Load())
	}
	<-manager.Schedule(ctx, "paired", "fixture uncharted", "", true, nil).Done
	if calls.Load() != 3 {
		t.Fatal("cached result made another request")
	}
}
