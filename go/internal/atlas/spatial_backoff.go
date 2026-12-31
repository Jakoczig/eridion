package atlas

import (
	"net/http"
	"strconv"
	"time"
)

// Service-wide backoff for the spatial server (21 December). A 429 or 503
// reply stops every spatial request (regional cache, installs and the full
// offline atlas) until the time the server named in Retry-After, or a
// default of 60 s (429) or 30 s (503), at most one hour. Nothing is sent
// while it lasts.

const maxSpatialBackoff = time.Hour

type spatialBackoff struct{ until time.Time }

func (b spatialBackoff) Error() string {
	return "The spatial server asked ERIDION to wait until " + b.until.UTC().Format(time.RFC3339)
}

// retryAfterWait reads a Retry-After header: seconds or an HTTP date.
func retryAfterWait(v string, now time.Time, fallback time.Duration) time.Duration {
	if s, e := strconv.Atoi(v); e == nil && s >= 0 {
		return min(time.Duration(s)*time.Second, maxSpatialBackoff)
	}
	if t, e := http.ParseTime(v); e == nil {
		return min(max(0, t.Sub(now)), maxSpatialBackoff)
	}
	return fallback
}

// backoffLocked returns the wait in force (caller holds mu).
func (m *SpatialManager) backoffLocked() error {
	if m.now().Before(m.backoffUntil) {
		return spatialBackoff{m.backoffUntil}
	}
	return nil
}

// noteBackoff records a wait the server asked for and returns it as an
// error, or nil for any other status.
func (m *SpatialManager) noteBackoff(resp *http.Response) error {
	var fallback time.Duration
	switch resp.StatusCode {
	case http.StatusTooManyRequests:
		fallback = time.Minute
	case http.StatusServiceUnavailable:
		fallback = 30 * time.Second
	default:
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	until := m.now().Add(retryAfterWait(resp.Header.Get("Retry-After"), m.now(), fallback))
	if until.After(m.backoffUntil) {
		m.backoffUntil = until
	}
	return spatialBackoff{m.backoffUntil}
}
