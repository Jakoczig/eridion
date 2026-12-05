package community

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
	"github.com/Jakoczig/eridion/go/internal/history"
	"github.com/Jakoczig/eridion/go/internal/privatefs"
)

// Discovery evidence (G4H) records what the community providers held for a
// system the first time ERIDION obtained a conclusive answer. A later record
// (possibly created by the commander's own uploads) never replaces an
// earlier "not recorded": the first answer is the evidence that matters for
// first-logged estimates. Timeouts, refusals, policy limits and missing cache
// entries are never evidence.

const evidenceFile = "community-evidence.json"
const maxEvidence = 4096

// Evidence is the first conclusive provider answer for one system.
type Evidence struct {
	// Status is "recorded" or "not_recorded".
	Status string `json:"status"`
	// Checked maps each consulted provider to "record" or "no_record".
	Checked map[string]string `json:"checked"`
	At      string            `json:"at"`
	// Bodies lists the provider body IDs present in the first record.
	Bodies []string `json:"bodies,omitempty"`
}

func (m *Manager) loadEvidenceLocked() {
	m.evidence = map[string]Evidence{}
	if m.profile == "" {
		return
	}
	raw, err := privatefs.Read(m.profile, evidenceFile)
	if err != nil {
		return
	}
	var stored map[string]Evidence
	if json.Unmarshal(raw, &stored) != nil {
		diaglog.Warn("astronomy.evidence", "Discovery evidence file unreadable; starting empty")
		return
	}
	for k, v := range stored {
		if exactID(k) == k && (v.Status == "recorded" || v.Status == "not_recorded") {
			m.evidence[k] = v
		}
	}
}

func (m *Manager) saveEvidenceLocked() {
	if m.profile == "" {
		return
	}
	if len(m.evidence) > maxEvidence {
		keys := make([]string, 0, len(m.evidence))
		for k := range m.evidence {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return m.evidence[keys[i]].At < m.evidence[keys[j]].At })
		for _, k := range keys[:len(keys)-maxEvidence] {
			delete(m.evidence, k)
		}
	}
	raw, err := json.Marshal(m.evidence)
	if err == nil {
		err = privatefs.Write(m.profile, evidenceFile, raw)
	}
	if err != nil {
		diaglog.Warn("astronomy.evidence", "Discovery evidence could not be saved", "error", err)
	}
}

// recordEvidenceLocked keeps the first conclusive answer. A "recorded"
// answer may still be refined with more checked providers, but never turns
// an earlier "not_recorded" into "recorded".
func (m *Manager) recordEvidenceLocked(address, status string, checked map[string]string, bodies []string) {
	if exactID(address) != address || address == "" || address == "0" {
		return
	}
	if m.evidence == nil {
		m.loadEvidenceLocked()
	}
	if prior, ok := m.evidence[address]; ok {
		if prior.Status == "not_recorded" || prior.Status == status {
			return
		}
	}
	m.evidence[address] = Evidence{Status: status, Checked: checked, At: m.now().UTC().Format(time.RFC3339), Bodies: bodies}
	m.saveEvidenceLocked()
	diaglog.Info("astronomy.evidence", "First conclusive provider evidence recorded", "address", address, "status", status, "checked", checked)
}

// DiscoveryEvidence returns the first conclusive evidence for a system. A
// system with an older cached record and no stored evidence counts as
// recorded by that cache's provider.
func (m *Manager) DiscoveryEvidence(ctx context.Context, name, address string) (Evidence, bool) {
	m.mu.Lock()
	if m.evidence == nil {
		m.loadEvidenceLocked()
	}
	e, ok := m.evidence[address]
	store := m.history
	m.mu.Unlock()
	if ok {
		return e, true
	}
	if store == nil {
		return Evidence{}, false
	}
	record, err := store.Astronomy(ctx, address, name)
	if err != nil || record.FetchedAt == "" || len(record.Bodies) == 0 {
		return Evidence{}, false
	}
	bodies := make([]string, 0, len(record.Bodies))
	for _, b := range record.Bodies {
		bodies = append(bodies, b.BodyID)
	}
	return Evidence{Status: "recorded", Checked: map[string]string{record.Provider: "record"}, At: record.FetchedAt, Bodies: bodies}, true
}

// backoffLocked returns the next retry delay for a transient failure:
// 30 s, 1, 2, 4, 8 and then 15 minutes.
func (m *Manager) backoffLocked(key string) time.Duration {
	if m.attempts == nil {
		m.attempts = map[string]int{}
	}
	n := m.attempts[key]
	if n < 8 {
		n++
	}
	m.attempts[key] = n
	if len(m.attempts) > 4096 {
		m.attempts = map[string]int{key: n}
	}
	return min(15*time.Minute, 30*time.Second<<(n-1))
}

// classifyLookup maps a lookup error to a route status and retry delay.
func (m *Manager) classifyLookupLocked(key string, err error) (string, time.Duration) {
	var failure providerFailure
	switch {
	case errors.Is(err, history.ErrAstronomyNotRecorded):
		return "not_recorded", 24 * time.Hour
	case errors.As(err, &failure):
		switch failure.status {
		case http.StatusNotFound, http.StatusNoContent:
			return "not_recorded", 24 * time.Hour
		case http.StatusTooManyRequests:
			delay := failure.retry
			if delay <= 0 {
				delay = time.Minute
			}
			return "rate_limited", delay
		}
		return "failed", m.backoffLocked(key)
	}
	var dns *net.DNSError
	var op *net.OpError
	if errors.As(err, &dns) || errors.As(err, &op) || errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Client.Timeout") {
		return "offline", m.backoffLocked(key)
	}
	return "failed", m.backoffLocked(key)
}

// ActiveAstronomy is the address of the lookup in progress, if any.
func (m *Manager) ActiveAstronomy() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeLookup == nil || !m.activeLookup.astronomy {
		return ""
	}
	return m.activeLookup.address
}

// ConnectionTest is one owner-initiated check of the public EDSM system API
// with a constant system (Sol), never journal data.
type ConnectionTest struct {
	Status    string `json:"status"`
	Message   string `json:"message"`
	Action    string `json:"action,omitempty"`
	Identity  string `json:"identity,omitempty"`
	LatencyMS int64  `json:"latencyMs,omitempty"`
	At        string `json:"at"`
}

func (m *Manager) TestConnection(ctx context.Context) ConnectionTest {
	at := m.now().UTC().Format(time.RFC3339)
	m.mu.Lock()
	enabled, store := m.enabled, m.history
	m.mu.Unlock()
	if !enabled {
		return ConnectionTest{Status: "missing_consent", Message: "Community system information (EDSM) is turned off.", Action: "Enable community system information in External Services.", At: at}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ctx = context.WithValue(ctx, lookupRequestsKey{}, &lookupRequests{db: store})
	var reply struct {
		Name string
		ID64 json.Number
	}
	started := m.now()
	err := m.get(ctx, "api-v1/system", "Sol", &reply)
	latency := m.now().Sub(started).Milliseconds()
	var failure providerFailure
	switch {
	case errors.As(err, &failure) && failure.status == http.StatusTooManyRequests:
		return ConnectionTest{Status: "rate_limited", Message: "EDSM was contacted less than a minute ago or asked ERIDION to wait.", Action: "Wait a minute, then test again.", LatencyMS: latency, At: at}
	case errors.As(err, &failure):
		return ConnectionTest{Status: "provider_error", Message: "EDSM answered with HTTP " + itoa(failure.status) + ".", Action: "EDSM may be down; test again later.", LatencyMS: latency, At: at}
	case err != nil:
		return ConnectionTest{Status: "network_unavailable", Message: "EDSM could not be reached.", Action: "Check the internet connection, firewall or proxy, then test again.", LatencyMS: latency, At: at}
	case reply.ID64.String() != "10477373803" || !strings.EqualFold(reply.Name, "Sol"):
		return ConnectionTest{Status: "provider_error", Message: "EDSM returned an unexpected system identity.", Action: "Test again later.", LatencyMS: latency, At: at}
	}
	return ConnectionTest{Status: "success", Message: "EDSM system lookups work; Sol resolved to its exact system address.", Identity: "exact system address matched", LatencyMS: latency, At: at}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
