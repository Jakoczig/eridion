//go:build !updatetest

package update

import (
	"embed"
	"errors"
	"net/http"
	"testing"
)

type noNetwork struct{ t testing.TB }

func (n noNetwork) RoundTrip(*http.Request) (*http.Response, error) {
	n.t.Error("contacted the network")
	return nil, errors.New("refused")
}

// A production build without a trust root has no update source at all. The
// source may have its root by now, so the test takes it away.
func TestWithoutTrustRootNothingIsContacted(t *testing.T) {
	embedded := trustFiles
	trustFiles = embed.FS{}
	defer func() { trustFiles = embedded }()
	m, err := New(Options{Version: "1.0.0", Profile: t.TempDir(), Client: &http.Client{Transport: noNetwork{t}}})
	if err != nil {
		t.Fatal(err)
	}
	m.CheckAtStart()
	if s := m.State(); s.Configured || s.Phase != PhaseIdle || m.Check() == nil {
		t.Fatalf("%+v", s)
	}
}
