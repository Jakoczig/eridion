package webapp

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

// The advisories of the unsupported Next.js 12 concern its server. ERIDION
// has none: what they are about is not there (docs/release/security-review.md).
func TestNoNextServerFeatures(t *testing.T) {
	h := NewStaticHandler(fstest.MapFS{"index.html": {Data: []byte("home")}, "404.html": {Data: []byte("none")}})
	for _, path := range []string{"/_next/image?url=%2Feridion-logo.svg&w=64&q=75", "/_next/image", "/_next/data/x/index.json", "/api/anything"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1"+path, nil)
		r.Header.Set("X-Middleware-Subrequest", "middleware")
		h.ServeHTTP(w, r)
		if w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}
