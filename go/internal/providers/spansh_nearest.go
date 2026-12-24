package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/history"

	"github.com/Jakoczig/eridion/go/internal/buildinfo"
)

// SpanshNearestSpacing is ERIDION's own spacing for nearest-system reads.
// Spansh documents no rate limit; like route astronomy, these reads have
// their own budget and share Spansh's HTTP 429 backoff. 16 December: 2 s
// (was 10 s), and a lookup inside the spacing waits its turn instead of
// being refused, so that the second unknown endpoint of a recalculation
// is never held back by a hidden local restriction.
const SpanshNearestSpacing = 2 * time.Second

// spanshNearestWait bounds how long a lookup waits for its turn (the
// spacing, or the single in-flight Spansh request of another read).
const spanshNearestWait = SpanshNearestSpacing + 8*time.Second

// NearestSystem is the known system Spansh reports nearest a point
// (GET /api/nearest, API 3.5.0).
type NearestSystem struct {
	Name     string  `json:"name"`
	Address  string  `json:"address"`
	Distance float64 `json:"distance"`
}

// NearestSpanshSystem asks Spansh for the known system nearest the given
// galactic coordinates. Only the three coordinates are sent.
func (m *Manager) NearestSpanshSystem(ctx context.Context, x, y, z float64) (NearestSystem, error) {
	for _, v := range []float64{x, y, z} {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1e6 {
			return NearestSystem{}, errors.New("invalid coordinates")
		}
	}
	p, err := m.admitSpanshNearest(ctx)
	if err != nil {
		return NearestSystem{}, err
	}
	m.mu.Lock()
	providerCtx := p.ctx
	m.mu.Unlock()
	defer func() { m.mu.Lock(); p.busy = false; m.mu.Unlock() }()

	reqCtx, cancel := context.WithTimeout(providerCtx, 8*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, cancel)
	defer stop()
	coordinate := func(v float64) string { return strconv.FormatFloat(v, 'f', 5, 64) }
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, spanshPlannerHost+"/api/nearest?x="+coordinate(x)+"&y="+coordinate(y)+"&z="+coordinate(z), nil)
	if err != nil {
		return NearestSystem{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", buildinfo.UserAgent("nearest known system"))
	started := m.opts.Now()
	req, connected := traceConnection(req)
	res, err := m.client.Do(req)
	if err != nil {
		failure := classifyTransport(reqCtx, err, connected.Load())
		m.logRequest(req, 0, started, &failure)
		return NearestSystem{}, errors.New("Spansh could not be reached")
	}
	defer res.Body.Close()
	m.logRequest(req, res.StatusCode, started, nil)
	if res.StatusCode == http.StatusTooManyRequests || (res.StatusCode == http.StatusServiceUnavailable && res.Header.Get("Retry-After") != "") {
		until := m.recordSpanshBackoff(res.Header.Get("Retry-After"))
		return NearestSystem{}, errors.New("Spansh asked ERIDION to wait. Try again in " + waitText(until.Sub(m.opts.Now())))
	}
	if res.StatusCode != http.StatusOK {
		return NearestSystem{}, errors.New("Spansh found no known system nearby")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		return NearestSystem{}, err
	}
	return parseSpanshNearest(raw)
}

// admitSpanshNearest takes the single in-flight Spansh request slot for a
// nearest-system read on its own budget. ERIDION's spacing and another
// read in flight are waited out (bounded); a wait Spansh imposed (HTTP 429,
// in memory or durable) refuses at once with its time.
func (m *Manager) admitSpanshNearest(ctx context.Context) (*providerState, error) {
	deadline := time.Now().Add(spanshNearestWait)
	for {
		m.mu.Lock()
		p := m.states["spansh"]
		now := m.opts.Now()
		if m.closed || m.blocked || m.history == nil || !p.config.Read || p.config.Paused {
			m.mu.Unlock()
			return nil, errors.New("Spansh reads are off")
		}
		until := m.hostCooldown["spansh.co.uk"]
		if p.backoff.After(until) {
			until = p.backoff
		}
		at, reason, err := m.history.ReadAvailabilityEvery("spansh-nearest", "spansh", now, SpanshNearestSpacing)
		if err == nil && reason == history.WaitProviderBackoff && at.After(until) {
			until = at
		}
		if now.Before(until) {
			m.mu.Unlock()
			return nil, errors.New("Spansh asked ERIDION to wait. Try again in " + waitText(until.Sub(now)))
		}
		if err == nil && !p.busy && !at.After(now) {
			if err = m.history.AuthorizeReadEvery("spansh-nearest", "spansh", "nearest", now, SpanshNearestSpacing); err == nil {
				p.busy = true
				m.mu.Unlock()
				return p, nil
			}
		}
		m.mu.Unlock()
		if time.Now().After(deadline) {
			return nil, errors.New("Spansh is busy. Try again shortly")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// parseSpanshNearest accepts only the documented shape: a system with an
// id64, a printable name, finite coordinates and a distance.
func parseSpanshNearest(raw []byte) (NearestSystem, error) {
	var reply struct {
		System *struct {
			ID64     *uint64  `json:"id64"`
			Name     string   `json:"name"`
			X        *float64 `json:"x"`
			Y        *float64 `json:"y"`
			Z        *float64 `json:"z"`
			Distance *float64 `json:"distance"`
		} `json:"system"`
	}
	invalid := errors.New("Spansh returned an invalid nearest system")
	if json.Unmarshal(raw, &reply) != nil || reply.System == nil {
		return NearestSystem{}, invalid
	}
	s := reply.System
	name := strings.TrimSpace(s.Name)
	if s.ID64 == nil || *s.ID64 == 0 || name == "" || len(name) > 64 || s.X == nil || s.Y == nil || s.Z == nil || s.Distance == nil {
		return NearestSystem{}, invalid
	}
	for _, v := range []float64{*s.X, *s.Y, *s.Z, *s.Distance} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return NearestSystem{}, invalid
		}
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return NearestSystem{}, invalid
		}
	}
	if *s.Distance < 0 {
		return NearestSystem{}, invalid
	}
	diaglog.Info("spansh.plan", "Known system nearest the position found", "distanceLY", math.Round(*s.Distance*100)/100)
	return NearestSystem{Name: name, Address: strconv.FormatUint(*s.ID64, 10), Distance: *s.Distance}, nil
}

// recordSpanshBackoff keeps a wait Spansh asked for (Retry-After in seconds
// or as a date, at least a minute, at most a day) in memory and durably, so
// that every Spansh budget (lookups, nearest, planner, astronomy) honours it.
func (m *Manager) recordSpanshBackoff(retryAfter string) time.Time {
	now := m.opts.Now()
	wait := time.Minute
	if seconds, err := strconv.ParseUint(retryAfter, 10, 31); err == nil {
		wait = max(wait, min(24*time.Hour, time.Duration(seconds)*time.Second))
	} else if at, err := http.ParseTime(retryAfter); err == nil {
		wait = max(wait, min(24*time.Hour, at.Sub(now)))
	}
	until := now.Add(wait)
	m.mu.Lock()
	p := m.states["spansh"]
	if p.backoff.Before(until) {
		p.backoff = until
	}
	if m.hostCooldown == nil {
		m.hostCooldown = map[string]time.Time{}
	}
	if m.hostCooldown["spansh.co.uk"].Before(until) {
		m.hostCooldown["spansh.co.uk"] = until
	}
	store := m.history
	m.mu.Unlock()
	if store != nil {
		_ = store.RecordReadBackoff("spansh", until)
	}
	return until
}
