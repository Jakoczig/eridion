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
)

// SpanshNearestSpacing is ERIDION's own spacing for nearest-system reads.
// Spansh documents no rate limit; like route astronomy, these reads have
// their own budget and share Spansh's HTTP 429 backoff.
const SpanshNearestSpacing = 10 * time.Second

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
	m.mu.Lock()
	p := m.states["spansh"]
	now := m.opts.Now()
	if m.closed || m.blocked || m.history == nil || !p.config.Read || p.config.Paused || p.busy ||
		now.Before(p.backoff) || now.Before(m.hostCooldown["spansh.co.uk"]) {
		m.mu.Unlock()
		return NearestSystem{}, errors.New("Spansh is busy. Try again shortly")
	}
	if err := m.history.AuthorizeReadEvery("spansh-nearest", "spansh", "nearest", now, SpanshNearestSpacing); err != nil {
		m.mu.Unlock()
		return NearestSystem{}, errors.New("Spansh is busy. Try again shortly")
	}
	p.busy = true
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
	req.Header.Set("User-Agent", "ERIDION-Go/2 (nearest known system)")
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
	if res.StatusCode != http.StatusOK {
		return NearestSystem{}, errors.New("Spansh found no known system nearby")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		return NearestSystem{}, err
	}
	return parseSpanshNearest(raw)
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
