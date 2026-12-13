package providers

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// 13 December: Frontier's /profile has answered HTTP 500 since 11
// December (the same code and token chain answered 200 two hours earlier).
// ERIDION renews the sign-in once for concurrent callers (Frontier rotates
// the refresh token on every renewal), keeps the verified commander across
// a renewal, and reports a 5xx as Frontier's service failing, keeping the
// credentials. Mocked transport.
func TestFrontierRenewalAndServerErrors(t *testing.T) {
	now := time.Now()
	var renewals, profiles atomic.Int32
	m := New(context.Background(), t.TempDir(), Options{Manual: true, Vault: &testVault{}, Now: func() time.Time { return now }, FrontierClientID: "fixture-client", Client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/token":
			n := renewals.Add(1)
			time.Sleep(20 * time.Millisecond)
			body := `{"access_token":"ACCESS-` + string(rune('0'+n)) + `","refresh_token":"REFRESH-` + string(rune('0'+n)) + `","token_type":"Bearer","expires_in":14400}`
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
		case "/profile":
			profiles.Add(1)
			return &http.Response{StatusCode: 500, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("Internal Server Error"))}, nil
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"commodities":[]}`))}, nil
	})}})
	defer m.Close()
	session(t, m)
	m.PinAccount("SYNTHETIC-A")
	if err := m.ActivateAccount("SYNTHETIC-A", false); err != nil {
		t.Fatal(err)
	}
	if e := m.Configure("frontier", Config{Read: true}); e != nil {
		t.Fatal(e)
	}
	m.mu.Lock()
	m.secrets["frontier"] = Credential{Commander: "Fixture CMDR", JournalFID: m.accountFID, AccessToken: "EXPIRED", RefreshToken: "REFRESH-0", ExpiresAt: now.Add(-time.Minute)}
	generation := m.states["frontier"].generation
	m.mu.Unlock()

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := m.frontierAccess(context.Background(), generation); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	m.mu.Lock()
	cred := m.secrets["frontier"]
	m.mu.Unlock()
	if renewals.Load() != 1 || cred.RefreshToken != "REFRESH-1" || cred.Commander != "Fixture CMDR" {
		t.Fatalf("renewals %d, credential %+v", renewals.Load(), cred)
	}

	test := m.TestService(context.Background(), "frontier", "Fixture CMDR")
	if test.Status != TestProviderError || test.HTTPCode != 500 || !strings.Contains(test.Message, "sign-in is valid") {
		t.Fatalf("500: %+v", test)
	}
	m.mu.Lock()
	kept := m.secrets["frontier"]
	m.mu.Unlock()
	if kept.AccessToken == "" || kept.RefreshToken == "" || renewals.Load() != 1 {
		t.Fatalf("a server error cost the sign-in: %+v (renewals %d)", kept, renewals.Load())
	}
	// Market reads still work with the kept commander association.
	if _, err := m.Read(context.Background(), "frontier", "market", ""); err != nil && strings.Contains(err.Error(), "verify the selected commander") {
		t.Fatalf("the renewal dropped the verified commander: %v", err)
	}
}
