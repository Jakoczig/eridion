package providers

import (
	"context"
	"errors"
	"github.com/Jakoczig/eridion/go/internal/history"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/Jakoczig/eridion/go/internal/buildinfo"
)

const maxAstronomyPayload = 4 << 20

// SpanshAstronomySpacing is ERIDION's own spacing for route astronomy reads
// (/api/dump). Spansh documents no rate limit (docs/api-reference/spansh).
const SpanshAstronomySpacing = 6 * time.Second

// ReadSpanshAstronomy shares Spansh consent, rate-limit backoff and the
// single in-flight request with named lookups and native planner jobs. Route
// astronomy has its own short request spacing (G4I: every route stop is
// looked up automatically), so it neither waits for nor delays the
// one-minute spacing of planner jobs. It accepts a host-verified system
// address only.
func (m *Manager) ReadSpanshAstronomy(ctx context.Context, address string) ([]byte, error) {
	n, err := strconv.ParseUint(address, 10, 64)
	if err != nil || n == 0 || strconv.FormatUint(n, 10) != address {
		return nil, errors.New("invalid system address")
	}
	m.mu.Lock()
	p := m.states["spansh"]
	now := m.opts.Now()
	if m.closed || m.blocked || m.history == nil || !p.config.Read || p.config.Paused || p.busy ||
		now.Before(p.backoff) || now.Before(m.hostCooldown["spansh.co.uk"]) {
		m.mu.Unlock()
		return nil, errors.New("Spansh reference lookup unavailable")
	}
	if err := m.history.AuthorizeReadEvery("spansh-astronomy", "spansh", "astronomy", now, SpanshAstronomySpacing); err != nil {
		m.mu.Unlock()
		return nil, err
	}
	p.busy = true
	providerCtx, generation, store := p.ctx, p.generation, m.history
	m.mu.Unlock()
	defer func() { m.mu.Lock(); p.busy = false; m.mu.Unlock() }()

	reqCtx, cancel := context.WithTimeout(providerCtx, 8*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, cancel)
	defer stop()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, spanshPlannerHost+"/api/dump/"+address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", buildinfo.UserAgent("bounded astronomy lookup"))
	started := m.opts.Now()
	req, connected := traceConnection(req)
	res, err := m.client.Do(req)
	if err != nil {
		failure := classifyTransport(reqCtx, err, connected.Load())
		m.logRequest(req, 0, started, &failure)
		return nil, err
	}
	defer res.Body.Close()
	m.logRequest(req, res.StatusCode, started, nil)
	if res.StatusCode == http.StatusTooManyRequests {
		wait := time.Minute
		if seconds, err := strconv.ParseUint(res.Header.Get("Retry-After"), 10, 31); err == nil {
			wait = max(wait, min(24*time.Hour, time.Duration(seconds)*time.Second))
		} else if until, err := http.ParseTime(res.Header.Get("Retry-After")); err == nil {
			wait = max(wait, min(24*time.Hour, until.Sub(m.opts.Now())))
		}
		until := m.opts.Now().Add(wait)
		_ = store.RecordReadBackoff("spansh", until)
		m.mu.Lock()
		p.next = until
		p.backoff = until
		m.mu.Unlock()
	}
	if res.StatusCode == http.StatusNotFound {
		return nil, history.ErrAstronomyNotRecorded
	}
	if res.StatusCode != http.StatusOK {
		return nil, errors.New("Spansh astronomy reply unavailable")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAstronomyPayload+1))
	if err != nil || len(raw) > maxAstronomyPayload {
		return nil, errors.New("Spansh astronomy response exceeds local budget")
	}
	m.mu.Lock()
	current := !m.closed && !m.blocked && p.generation == generation && p.config.Read && !p.config.Paused
	m.mu.Unlock()
	if !current || reqCtx.Err() != nil {
		return nil, context.Canceled
	}
	return raw, nil
}
