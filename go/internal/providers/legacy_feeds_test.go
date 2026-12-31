package providers

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Jakoczig/eridion/go/internal/history"
)

func TestGalnetFixedPublicFeedAndRefreshCooldown(t *testing.T) {
	now := time.Now()
	calls := 0
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.String() != galnetEndpoint || r.Header.Get("Authorization") != "" {
			t.Fatalf("request: %s %s", r.Method, r.URL)
		}
		if calls == 2 {
			return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"fixture-1","type":"node--galnet_article","attributes":{"title":"Fixture","body":{"value":"<p>Test</p>"},"field_galnet_date":"01 Jan 3312","field_galnet_image":"../outside"}}]}`))}, nil
	})}
	m := New(context.Background(), t.TempDir(), Options{Manual: true, Vault: &testVault{}, Client: client, Now: func() time.Time { return now }})
	defer m.Close()
	for _, refresh := range []bool{false, false, true} {
		a, err := m.Galnet(context.Background(), refresh)
		if err != nil || len(a) != 1 || a[0].Image != "" || a[0].Title != "Fixture" || calls != 1 {
			t.Fatalf("feed: %+v %v (%d)", a, err, calls)
		}
	}
	now = now.Add(time.Minute)
	if _, err := m.Galnet(context.Background(), true); err == nil || calls != 2 {
		t.Fatalf("unavailable refresh: %v (%d)", err, calls)
	}
}

func TestPowerplaySearchUsesConsentAndRejectsUnwitnessedResults(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		b, _ := io.ReadAll(r.Body)
		if r.Method != "POST" || r.URL.String() != powerplayEndpoint || r.Header.Get("Authorization") != "" || !strings.Contains(string(b), `"reference_system":"Fixture"`) || !strings.Contains(string(b), `"controlling_power":{"value":["A. Lavigny-Duval"]}`) {
			t.Fatalf("search: %s %s %s", r.Method, r.URL, b)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"results":[{"name":"Fixture","distance":1,"power_state":"Fortified","controlling_power":"A. Lavigny-Duval"},{"name":"Too Far","distance":20.001,"power_state":"Fortified","controlling_power":"A. Lavigny-Duval"},{"name":"Foreign","distance":2,"power_state":"Fortified","controlling_power":"Other","power":["A. Lavigny-Duval","Other"]},{"name":"Match","distance":29,"power_state":"Stronghold","controlling_power":"A. Lavigny-Duval","stations":[{"has_large_pad":true}]}]}`))}, nil
	})}
	m := New(context.Background(), t.TempDir(), Options{Manual: true, Vault: &testVault{}, Client: client})
	defer m.Close()
	db, err := history.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := m.AttachHistory(db, history.ProviderSeed{}); err != nil {
		t.Fatal(err)
	}
	q := `{"System":"Fixture","Power":"Arissa Lavigny-Duval"}`
	if _, err := m.Read(context.Background(), "spansh", "powerplay-nearby", q); err == nil || calls != 0 {
		t.Fatal("read without consent")
	}
	if err := m.Configure("spansh", Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	a, err := m.Read(context.Background(), "spansh", "powerplay-nearby", q)
	if err != nil || len(a.PowerplaySystems) != 1 || a.PowerplaySystems[0].Name != "Match" || !a.PowerplaySystems[0].HasLargePad || calls != 1 {
		t.Fatalf("lookup: %+v %v (%d)", a, err, calls)
	}
	cached, err := m.Read(context.Background(), "spansh", "powerplay-nearby", q)
	if err != nil || len(cached.PowerplaySystems) != 1 || calls != 1 {
		t.Fatalf("cached search: %+v %v (%d)", cached, err, calls)
	}

}
