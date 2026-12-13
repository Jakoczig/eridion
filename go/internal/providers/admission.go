package providers

import (
	"sort"
	"strings"

	"github.com/Jakoczig/eridion/go/internal/diaglog"
)

// Publication admission diagnostics (13 December). The physical session of
// 13 December shared the game session and read EDSM successfully, yet no
// upload request was ever made and nothing said why: several gates return
// silently. Every gate now names its reason for each recipient that has
// upload consent and a category for the event. Counters are bounded (a
// fixed set of reasons per recipient); a log line is written only when a
// recipient's reason changes. Never a key, token, payload or journal line.
const (
	AdmitUnavailable        = "publication_unavailable"
	AdmitBlocked            = "account_blocked"
	AdmitNoHistory          = "history_unavailable"
	AdmitCommanderMismatch  = "commander_mismatch"
	AdmitNoCommander        = "no_commander"
	AdmitGameVersion        = "unsupported_game_version"
	AdmitNoSharedSession    = "no_shared_session"
	AdmitNotFresh           = "not_fresh"
	AdmitPaused             = "paused"
	AdmitOtherCommander     = "consent_for_other_commander"
	AdmitPolicyGate         = "blocked_by_application_policy"
	AdmitUnsupported        = "event_not_supported_by_recipient"
	AdmitCategory           = "category_not_selected"
	AdmitDiscarded          = "discarded_by_recipient"
	AdmitAttribution        = "attribution_failed"
	AdmitPolicyNever        = "commander_policy_never"
	AdmitPolicyAfterSale    = "commander_policy_after_sale"
	AdmitPolicyHold         = "commander_policy_hold"
	AdmitCredentials        = "credentials_missing_or_mismatched"
	AdmitPayload            = "payload_invalid"
	AdmitDuplicate          = "duplicate_suppressed"
	AdmitQueueFull          = "queue_full"
	AdmitLedger             = "ledger_unavailable"
	AdmitQueued             = "queued"
	DispatchWaiting         = "waiting_for_request_budget"
	DispatchExpired         = "expired_before_dispatch"
	DispatchSessionEnded    = "session_ended_before_dispatch"
	DispatchAccepted        = "submitted_accepted"
	DispatchNoNew           = "submitted_no_new_observations"
	DispatchRejected        = "submitted_rejected"
	DispatchUncertain       = "delivery_uncertain"
	DispatchNetwork         = "recipient_unreachable"
	DispatchRecipientFailed = "recipient_server_error"
)

type admissionState struct {
	counts map[string]map[string]uint64
	last   map[string]string
}

// noteAdmissionLocked counts n observations of one reason for a recipient
// and logs a change of reason. event is the journal event type (public).
func (m *Manager) noteAdmissionLocked(provider, reason, event string, n int) {
	if n <= 0 || provider == "" || reason == "" {
		return
	}
	a := &m.admission
	if a.counts == nil {
		a.counts, a.last = map[string]map[string]uint64{}, map[string]string{}
	}
	c := a.counts[provider]
	if c == nil {
		c = map[string]uint64{}
		a.counts[provider] = c
	}
	if _, known := c[reason]; !known && len(c) >= 48 {
		return
	}
	c[reason] += uint64(n)
	if a.last[provider] != reason {
		a.last[provider] = reason
		diaglog.Info("publication.admission", "Publication state changed", "provider", provider, "reason", reason, "event", event)
	}
}

// AdmissionSummary is a recipient's counters, "reason=n" sorted, for the
// diagnostics export.
func (m *Manager) AdmissionSummary() map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]string{}
	for provider, counts := range m.admission.counts {
		parts := make([]string, 0, len(counts))
		for reason, n := range counts {
			parts = append(parts, reason+"="+uitoa(n))
		}
		sort.Strings(parts)
		out[provider] = strings.Join(parts, " ")
	}
	return out
}

func uitoa(n uint64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// policyReason maps a held candidate's reason to an admission reason.
func policyReason(reason string) string {
	switch {
	case strings.HasPrefix(reason, "Never"):
		return AdmitPolicyNever
	case strings.HasPrefix(reason, "Historical replay"):
		return AdmitNotFresh
	case strings.HasPrefix(reason, "Unsold") || strings.HasPrefix(reason, "After sale"):
		return AdmitPolicyAfterSale
	}
	return AdmitPolicyHold
}
