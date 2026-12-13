package hooks

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
)

const pendingApprovalSeconds int64 = 86400

// RequestOrConsume atomically consumes one valid approval for what, or records
// a pending request when no approval exists. Schema creation belongs to caller.
func RequestOrConsume(ctx context.Context, db *sql.DB, event Envelope, what, why string, now int64) (bool, error) {
	if db == nil {
		return false, errors.New("hooks: nil approval database")
	}

	identity := approvalDigestKey(what)
	digest, key := identity.digest, identity.key
	harness := event.Host
	if harness == "" {
		harness = "-"
	}
	session := event.Session
	if session == "" {
		session = "-"
	}

	// Keep BEGIN IMMEDIATE and all statements on one SQLite connection.
	tx, err := db.Conn(ctx)
	if err != nil {
		return false, fmt.Errorf("hooks: approval connection: %w", err)
	}
	defer tx.Close()
	if _, err = tx.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		// A canceled driver call can return after SQLite started the
		// transaction. Do not pool a connection with uncertain state.
		_ = tx.Raw(func(any) error { return driver.ErrBadConn })
		return false, fmt.Errorf("hooks: begin approval transaction: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			if _, err := tx.ExecContext(context.WithoutCancel(ctx), "ROLLBACK"); err != nil {
				// Never return an uncertain transaction to the pool.
				_ = tx.Raw(func(any) error { return driver.ErrBadConn })
			}
		}
	}()
	if _, err = tx.ExecContext(ctx,
		"UPDATE approvals SET status = 'expired' WHERE status = 'approved' AND expires_at < ?", now); err != nil {
		return false, fmt.Errorf("hooks: expire approved approvals: %w", err)
	}
	if _, err = tx.ExecContext(ctx,
		"UPDATE approvals SET status = 'expired' WHERE status = 'pending' AND requested_at < ?", now-pendingApprovalSeconds); err != nil {
		return false, fmt.Errorf("hooks: expire pending approvals: %w", err)
	}

	// The conditional UPDATE makes selection and consumption one SQL operation,
	// so two callers cannot both consume the same approval.
	result, err := tx.ExecContext(ctx, `
UPDATE approvals
SET status = 'used', used_at = ?
WHERE id = (
  SELECT id FROM approvals
  WHERE status = 'approved' AND action_digest = ? AND expires_at >= ?
  ORDER BY id LIMIT 1
)`, now, digest, now)
	if err != nil {
		return false, fmt.Errorf("hooks: consume approval: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("hooks: inspect approval consumption: %w", err)
	}
	if rows < 0 || rows > 1 {
		return false, fmt.Errorf("hooks: approval consumption affected %d rows", rows)
	}

	if rows == 0 {
		_, err = tx.ExecContext(ctx, `
INSERT INTO approvals (key, action_digest, what, why, harness, session, status, requested_at)
SELECT ?, ?, ?, ?, ?, ?, 'pending', ?
WHERE NOT EXISTS (
  SELECT 1 FROM approvals WHERE key = ? AND status IN ('pending', 'approved')
)`, key, digest, limitApprovalText(what), limitApprovalText(why), harness, session, now, key)
		if err != nil {
			return false, fmt.Errorf("hooks: record approval request: %w", err)
		}
	}
	if _, err = tx.ExecContext(ctx, "COMMIT"); err != nil {
		return false, fmt.Errorf("hooks: commit approval transaction: %w", err)
	}
	committed = true
	return rows == 1, nil
}

func limitApprovalText(value string) string {
	runes := []rune(value)
	if len(runes) > 300 {
		return string(runes[:300])
	}
	return value
}

type approvalIdentity struct {
	digest string
	key    string
}

func approvalDigestKey(what string) approvalIdentity {
	digestBytes := sha256.Sum256([]byte(what))
	digest := hex.EncodeToString(digestBytes[:])
	return approvalIdentity{digest: digest, key: digest[:8]}
}
