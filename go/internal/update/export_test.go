package update

import (
	"context"
	"net/http"
	"time"
)

// For the tests in update_test, which use the signing library (it imports
// this package).
var (
	NewSource   = newSource
	ReadPackage = readPackage
)

func (o *Options) SetSource(s *Source)                      { o.source = s }
func (o *Options) SetFree(free func(string) (int64, error)) { o.free = free }
func (r *Runner) SetStep(step func(string))                 { r.step = step }
func (r *Runner) SetSource(s *Source)                       { r.source = s }
func (l Layout) Refused() map[string]string                 { return l.refused() }
func (l Layout) Transaction() (Transaction, error)          { return l.transaction() }
func (l Layout) Next() string                               { return l.next() }
func SetStall(d time.Duration) (restore func()) {
	old := defaultStall
	defaultStall = d
	return func() { defaultStall = old }
}
func Client(rt http.RoundTripper) *http.Client { return &http.Client{Transport: rt} }

// Check reads the repository as a check for updates does.
func (s *Source) Check() error {
	_, err := s.refresh(context.Background(), &fetch{client: s.client}, false)
	return err
}
