package desktop

import "testing"

func TestReleasePageAddress(t *testing.T) {
	if ReleasePage != "https://eridion.org/releases/" {
		t.Fatal(ReleasePage)
	}
}

// The browser is opened for Frontier's sign-in page only, never for an
// address that merely mentions it.
func TestOnlyFrontierAuthorizationIsOpened(t *testing.T) {
	for _, raw := range []string{
		"http://auth.frontierstore.net/auth", "https://auth.frontierstore.net/token", "https://auth.frontierstore.net.evil.invalid/auth",
		"https://user@auth.frontierstore.net/auth", "https://auth.frontierstore.net/auth#x", "https://eridion.org/auth/frontier/callback", "",
	} {
		if OpenAuthorizationURL(raw) == nil {
			t.Errorf("opened %q", raw)
		}
	}
}
