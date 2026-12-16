package history

import (
	"database/sql"
	"errors"
	"strconv"
)

// Durable publication ledger (12 December, final round). One row per
// recipient, recipient account and logical record, claimed before a record
// is queued and kept after it is acknowledged. A record is identified by its
// content, not by the file or byte offset it was read from, so a copy of a
// journal under another name, a rebuilt history, a second terminal, a
// restart or a duplicated callback cannot claim it again. Rows are never
// deleted: an acknowledged, refused or uncertain record is never sent twice.
const publicationLedgerSchema = `CREATE TABLE IF NOT EXISTS publication_ledger(
	provider TEXT NOT NULL,
	account TEXT NOT NULL,
	logical_key TEXT NOT NULL,
	candidate_id INTEGER,
	status TEXT NOT NULL,
	claimed_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	PRIMARY KEY(provider,account,logical_key)
);
CREATE INDEX IF NOT EXISTS publication_ledger_candidate ON publication_ledger(candidate_id);`

// ClaimPublication records that a logical record is about to be queued for a
// recipient account. It reports false when the record was claimed before, by
// any candidate, in any run.
func (s *Store) ClaimPublication(provider, account, logical, candidateID string) (bool, error) {
	if provider == "" || account == "" || len(logical) != 64 || len(provider) > 32 || len(account) > 128 {
		return false, errors.New("Invalid publication identity")
	}
	var candidate any
	if candidateID != "" {
		n, err := strconv.ParseInt(candidateID, 10, 64)
		if err != nil || n < 1 {
			return false, errors.New("Invalid candidate")
		}
		candidate = n
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := utc()
	r, err := s.writer.Exec("INSERT INTO publication_ledger(provider,account,logical_key,candidate_id,status,claimed_at,updated_at) VALUES(?,?,?,?,'queued',?,?) ON CONFLICT(provider,account,logical_key) DO NOTHING", provider, account, logical, candidate, now, now)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}

// PublicationClaim returns a logical record's ledger status ("" when never
// claimed).
func (s *Store) PublicationClaim(provider, account, logical string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var status string
	err := s.writer.QueryRow("SELECT status FROM publication_ledger WHERE provider=? AND account=? AND logical_key=?", provider, account, logical).Scan(&status)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return status, err
}
