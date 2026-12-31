package providers

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// Frontier credential chains (review, 13 December). A token renewal keeps
// its chain's verified commander; a new authorization starts a new chain
// that must verify its own commander through /profile; an outstanding
// renewal never overwrites a newer sign-in; a profile server error keeps a
// legitimately verified chain. Mocked transport only.
type frontierRig struct {
	t                   *testing.T
	m                   *Manager
	now                 time.Time
	mu                  sync.Mutex
	profile             string // the commander name /profile reports; "" answers 500
	block               chan struct{}
	exchanges, renewals int
}

func newFrontierRig(t *testing.T) *frontierRig {
	r := &frontierRig{t: t, now: time.Now(), profile: "Fixture CMDR"}
	r.m = New(context.Background(), t.TempDir(), Options{Manual: true, Vault: &testVault{}, Now: func() time.Time { return r.now }, FrontierClientID: "00000000-0000-0000-0000-000000000000",
		Client: &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
			answer := func(status int, body string) (*http.Response, error) {
				return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
			}
			switch req.URL.Path {
			case "/token":
				raw, _ := io.ReadAll(req.Body)
				form, _ := url.ParseQuery(string(raw))
				r.mu.Lock()
				block := r.block
				if form.Get("grant_type") == "authorization_code" {
					r.exchanges++
					n := r.exchanges
					r.mu.Unlock()
					return answer(200, `{"access_token":"NEW-ACCESS-`+string(rune('0'+n))+`","refresh_token":"NEW-REFRESH-`+string(rune('0'+n))+`","token_type":"Bearer","expires_in":14400}`)
				}
				r.renewals++
				n := r.renewals
				r.mu.Unlock()
				if block != nil && form.Get("refresh_token") == "OLD-REFRESH" {
					<-block // a renewal still outstanding
				}
				return answer(200, `{"access_token":"RENEWED-ACCESS-`+string(rune('0'+n))+`","refresh_token":"RENEWED-REFRESH-`+string(rune('0'+n))+`","token_type":"Bearer","expires_in":14400}`)
			case "/profile":
				r.mu.Lock()
				name := r.profile
				r.mu.Unlock()
				if name == "" {
					return answer(500, "Internal Server Error")
				}
				return answer(200, `{"commander":{"name":"`+name+`","id":1},"ships":{}}`)
			}
			return answer(200, `{"commodities":[]}`)
		})}})
	t.Cleanup(r.m.Close)
	session(t, r.m)
	r.m.PinAccount("SYNTHETIC-A")
	if err := r.m.ActivateAccount("SYNTHETIC-A", false); err != nil {
		t.Fatal(err)
	}
	if err := r.m.Configure("frontier", Config{Read: true}); err != nil {
		t.Fatal(err)
	}
	return r
}

// verified installs a legitimately verified chain whose access token has
// expired.
func (r *frontierRig) verified() {
	r.m.mu.Lock()
	r.m.secrets["frontier"] = Credential{Commander: "Fixture CMDR", JournalFID: r.m.accountFID, AccessToken: "OLD-ACCESS", RefreshToken: "OLD-REFRESH", ExpiresAt: r.now.Add(-time.Minute), Chain: "chain-old"}
	r.m.mu.Unlock()
}

func (r *frontierRig) cred() Credential {
	r.m.mu.Lock()
	defer r.m.mu.Unlock()
	return r.m.secrets["frontier"]
}

func (r *frontierRig) generation() uint64 {
	r.m.mu.Lock()
	defer r.m.mu.Unlock()
	return r.m.states["frontier"].generation
}

// authorize runs the real sign-in completion: a new authorization.
func (r *frontierRig) authorize() {
	r.t.Helper()
	base := "http://127.0.0.1:43210"
	if _, err := r.m.BeginAuthorization(base); err != nil {
		r.t.Fatal(err)
	}
	r.m.mu.Lock()
	state := r.m.oauth.state
	r.m.mu.Unlock()
	if err := r.m.CompleteAuthorization(context.Background(), base+"/owner/frontier-callback", state, "synthetic-code"); err != nil {
		r.t.Fatal(err)
	}
}

// read performs one CAPI read after ERIDION's one-per-minute spacing.
func (r *frontierRig) read(kind string) error {
	r.now = r.now.Add(2 * time.Minute)
	_, err := r.m.Read(context.Background(), "frontier", kind, "")
	return err
}

func (r *frontierRig) otherReadsBlocked() bool {
	err := r.read("market")
	return err != nil && strings.Contains(err.Error(), "verify the selected commander")
}

func TestFrontierRenewalKeepsVerification(t *testing.T) {
	r := newFrontierRig(t)
	r.verified()
	renewed, err := r.m.frontierAccess(context.Background(), r.generation())
	if err != nil || renewed.Commander != "Fixture CMDR" || renewed.Chain != "chain-old" || renewed.RefreshToken != "RENEWED-REFRESH-1" {
		t.Fatalf("renewal: %+v %v", renewed, err)
	}
	if r.otherReadsBlocked() {
		t.Fatal("a renewal lost the verified commander")
	}
}

func TestFrontierNewAuthorizationMustVerifyAgain(t *testing.T) {
	r := newFrontierRig(t)
	r.verified()
	r.authorize()
	c := r.cred()
	if c.Commander != "" || c.Chain == "" || c.Chain == "chain-old" || c.AccessToken != "NEW-ACCESS-1" {
		t.Fatalf("new authorization inherited verification: %+v", c)
	}
	if !r.otherReadsBlocked() {
		t.Fatal("a new sign-in read account data before its own verification")
	}
	// Its own profile verifies it.
	if err := r.read("profile"); err != nil {
		t.Fatal(err)
	}
	if c := r.cred(); c.Commander != "Fixture CMDR" || r.otherReadsBlocked() {
		t.Fatalf("after its profile: %+v", c)
	}
}

func TestFrontierDifferentAccountIsNotVerified(t *testing.T) {
	r := newFrontierRig(t)
	r.verified()
	r.authorize()
	r.mu.Lock()
	r.profile = "Somebody Else"
	r.mu.Unlock()
	if err := r.read("profile"); err == nil {
		t.Fatal("another Frontier account's profile was accepted")
	}
	if c := r.cred(); c.Commander != "" || !r.otherReadsBlocked() {
		t.Fatalf("another account was associated: %+v", c)
	}
}

func TestFrontierOutstandingRenewalCannotOverwriteNewAuthorization(t *testing.T) {
	r := newFrontierRig(t)
	r.verified()
	r.mu.Lock()
	r.block = make(chan struct{})
	r.mu.Unlock()
	done := make(chan Credential, 1)
	go func() {
		c, _ := r.m.frontierAccess(context.Background(), r.generation())
		done <- c
	}()
	// Wait until the renewal is at the token endpoint.
	for deadline := time.Now().Add(2 * time.Second); ; {
		r.mu.Lock()
		started := r.renewals
		r.mu.Unlock()
		if started == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("renewal did not start")
		}
		time.Sleep(time.Millisecond)
	}
	r.authorize()
	close(r.block)
	got := <-done
	c := r.cred()
	if c.AccessToken != "NEW-ACCESS-1" || c.RefreshToken != "NEW-REFRESH-1" || c.Commander != "" {
		t.Fatalf("the outstanding renewal overwrote the new sign-in: %+v", c)
	}
	if got.AccessToken != "NEW-ACCESS-1" {
		t.Fatalf("the caller was given the superseded token: %+v", got)
	}
}

func TestFrontierProfileServerErrorKeepsVerifiedChain(t *testing.T) {
	r := newFrontierRig(t)
	r.verified()
	r.mu.Lock()
	r.profile = ""
	r.mu.Unlock()
	if err := r.read("profile"); err == nil {
		t.Fatal("a 500 was accepted as a profile")
	}
	c := r.cred()
	if c.Commander != "Fixture CMDR" || c.Chain != "chain-old" || c.RefreshToken == "" {
		t.Fatalf("a server error cost the verified chain: %+v", c)
	}
	if r.otherReadsBlocked() {
		t.Fatal("a server error blocked the verified chain's reads")
	}
}
