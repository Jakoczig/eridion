package history

import (
	"database/sql"
	"errors"
	"github.com/Jakoczig/eridion/go/internal/journal"
	"strconv"
	"time"
)

type Candidate struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Reason string `json:"reason"`
}

// PublicationPolicy is a commander's publication summary. 13 December
// (maintainer): Live is the standard and only publication timing; there is
// no separate Never or After sale setting. What decides an upload is the
// recipient's upload consent and categories, its credentials, the active
// commander, the owner's sharing of the current game session and a fresh,
// eligible live observation.
type PublicationPolicy struct {
	Mode   string           `json:"mode"`
	Counts map[string]int64 `json:"counts"`
}

// LiveTiming is the publication timing of every commander.
const LiveTiming = "Live"

func (s *Store) PublicationPolicy(fid string) (PublicationPolicy, error) {
	v := PublicationPolicy{Mode: LiveTiming, Counts: map[string]int64{}}
	if fid == "" {
		return v, nil
	}
	rows, err := s.reader.Query("SELECT status,count(*) FROM publication_candidates WHERE commander_fid=? GROUP BY status", fid)
	if err != nil {
		return v, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var count int64
		if err = rows.Scan(&key, &count); err != nil {
			return v, err
		}
		v.Counts[key] = count
	}
	return v, rows.Err()
}

// SetPublicationPolicy records Live for a commander (the only timing).
// Pending candidates are held: they are never released by a change.
func (s *Store) SetPublicationPolicy(fid, mode string) error {
	if len(fid) == 0 || len(fid) > 128 || mode != LiveTiming {
		return errors.New("Publication timing is Live; there is no other setting")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.writer.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("INSERT INTO publication_policy VALUES(?,?,?) ON CONFLICT(commander_fid) DO UPDATE SET mode=excluded.mode,updated_at=excluded.updated_at", fid, mode, utc()); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE publication_candidates SET status='held',reason='Policy changed; review and authorize again' WHERE commander_fid=? AND status IN ('queued','eligible')", fid); err != nil {
		return err
	}
	return tx.Commit()
}

// heldStatuses are kept when a record is evaluated again: a candidate held
// or sent before is never released or reset by a later evaluation.
const heldStatuses = "'queued','confirmed','no_new_observations','unknown_delivery','failed','rejected','accepted_for_later','held','ineligible_delayed','ambiguous'"

// Candidate only evaluates already committed, exactly attributed source records.
// Historical eligibility does not enqueue anything; the owner wizard is separate.
func (s *Store) Candidate(fid, provider, category string, e journal.Event, phase journal.Phase, historical bool, now time.Time) (Candidate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := Candidate{Status: "held", Reason: "Historical replay and catch-up never publish automatically"}
	if fid == "" || provider == "" || category == "" || len(provider) > 32 || len(category) > 32 {
		return v, errors.New("Invalid publication recipient")
	}
	var eventID int64
	var owner sql.NullString
	if err := s.writer.QueryRow("SELECT event_id,commander_fid FROM journal_events WHERE source_id=? AND byte_offset=? AND line_hash=?", e.Position.FileID, e.Position.Offset, digest(e.Raw)).Scan(&eventID, &owner); err != nil || !owner.Valid || owner.String != fid {
		return v, errors.New("Publication event is not attributed to this commander")
	}
	age := now.Sub(e.Timestamp)
	fresh := phase == journal.Live && !e.Timestamp.IsZero() && age >= -5*time.Second && age <= 2*time.Minute
	if fresh {
		v.Status = "eligible"
		v.Reason = "Fresh live event; recipient consent, categories and a shared session still required"
	}
	if historical {
		if provider == "inara" && !e.Timestamp.IsZero() && age >= 0 && age <= 30*24*time.Hour {
			v.Status = "eligible"
			v.Reason = "Explicit historical Inara selection within 30-day limit"
		} else {
			v.Status = "ineligible_delayed"
			v.Reason = "Recipient historical contract unavailable or event too old"
		}
	}
	_, err := s.writer.Exec("INSERT INTO publication_candidates(source_event_id,commander_fid,provider,category,status,reason,created_at) VALUES(?,?,?,?,?,?,?) ON CONFLICT(source_event_id,provider,category) DO UPDATE SET status=CASE WHEN status IN ("+heldStatuses+") THEN status ELSE excluded.status END,reason=CASE WHEN status IN ("+heldStatuses+") THEN reason ELSE excluded.reason END", eventID, fid, provider, category, v.Status, v.Reason, utc())
	if err != nil {
		return v, err
	}
	err = s.writer.QueryRow("SELECT cast(id AS TEXT),status,reason FROM publication_candidates WHERE source_event_id=? AND provider=? AND category=?", eventID, provider, category).Scan(&v.ID, &v.Status, &v.Reason)
	return v, err
}
func (s *Store) CandidateOutcome(id, status, reason string) error {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n < 1 || strconv.FormatInt(n, 10) != id {
		return errors.New("Invalid candidate")
	}
	switch status {
	case "queued", "confirmed", "no_new_observations", "failed", "unknown_delivery", "held", "rejected", "accepted_for_later":
	default:
		return errors.New("Invalid publication outcome")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.writer.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE publication_candidates SET status=?,reason=? WHERE id=?", status, reason, n); err != nil {
		return err
	}
	// The ledger keeps the record's latest outcome; its claim stays.
	if _, err = tx.Exec("UPDATE publication_ledger SET status=?,updated_at=? WHERE candidate_id=?", status, utc(), n); err != nil {
		return err
	}
	if status != "queued" && status != "held" {
		if _, err = tx.Exec("INSERT INTO publication_attempts(candidate_id,attempted_at,receipt_hash,outcome) VALUES(?,?,?,?)", n, utc(), digest([]byte(reason)), status); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (s *Store) CancelCandidates(fid, provider string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.writer.Exec("UPDATE publication_candidates SET status='held',reason='Consent cancelled; no retry without review' WHERE commander_fid=? AND provider=? AND status IN ('queued','eligible')", fid, provider)
	return err
}

func (s *Store) HoldPending(reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.writer.Exec("UPDATE publication_candidates SET status='held',reason=? WHERE status IN ('queued','eligible')", reason); err != nil {
		return err
	}
	// A record queued in an earlier run stays claimed and is never sent.
	_, err := s.writer.Exec("UPDATE publication_ledger SET status='held',updated_at=? WHERE status='queued'", utc())
	return err
}
