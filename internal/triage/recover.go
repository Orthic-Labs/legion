package triage

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// RecoverSavedReceipts accepts receipts a worker saved before its coordinator died. It must run before
// leases are expired. Only rows still leased under the same attempt are submitted, and SubmitBatch
// validates them as usual; anything unmatched or unreadable is left to be leased again.
func (s *Store) RecoverSavedReceipts(ctx context.Context, nowMs int64) error {
	rows, err := s.ListItems(ctx)
	if err != nil {
		return err
	}
	leased := map[int64]AssignedItem{}
	for _, r := range rows {
		if r.State == StateLeased {
			leased[r.AttemptID] = AssignedItem{Repo: r.Repo, IssueNumber: r.IssueNumber, AttemptID: r.AttemptID}
		}
	}
	if len(leased) == 0 {
		return nil
	}
	files, err := filepath.Glob(filepath.Join(s.dir, "batches", "*.out.json"))
	if err != nil {
		return err
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var saved []Receipt
		if json.Unmarshal(raw, &saved) != nil {
			continue
		}
		var items []AssignedItem
		var receipts []Receipt
		for _, r := range saved {
			if it, ok := leased[r.AttemptID]; ok && it.Repo == r.Repo && it.IssueNumber == r.IssueNumber {
				items = append(items, it)
				receipts = append(receipts, r)
				delete(leased, r.AttemptID)
			}
		}
		if len(receipts) == 0 {
			continue
		}
		if _, err := s.SubmitBatch(ctx, items, receipts, nowMs); err != nil {
			return err
		}
	}
	return nil
}

// RecoverDeadLeases accepts saved receipts and frees the remaining leases of a coordinator that is gone.
// It holds coordinator ownership while it changes rows, so it returns ErrCoordinatorActive and touches
// nothing while another coordinator is live.
func (s *Store) RecoverDeadLeases(ctx context.Context, ownerID string, nowMs int64) error {
	epoch, err := s.AcquireCoordinator(ctx, ownerID, time.Minute, nowMs)
	if err != nil {
		return err
	}
	defer func() { _ = s.ReleaseCoordinator(context.Background(), ownerID, epoch) }()
	if err := s.RecoverSavedReceipts(ctx, nowMs); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE items SET lease_expires_at = 1 WHERE state = 'leased'`); err != nil {
		return err
	}
	_, err = s.ReclaimExpiredLeases(ctx, nowMs)
	return err
}

// QuotaPause returns the persisted pause: when model calls may resume and the last pause length.
func (s *Store) QuotaPause(ctx context.Context) (time.Time, time.Duration, error) {
	var resumeMs, pauseMs int64
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(resume_at_ms), 0), COALESCE(MAX(pause_ms), 0) FROM quota_pause`).Scan(&resumeMs, &pauseMs)
	if err != nil {
		return time.Time{}, 0, err
	}
	return time.UnixMilli(resumeMs), time.Duration(pauseMs) * time.Millisecond, nil
}

// SetQuotaPause persists the pause so a restarted coordinator honours it.
func (s *Store) SetQuotaPause(ctx context.Context, resumeAt time.Time, pause time.Duration) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO quota_pause (id, resume_at_ms, pause_ms) VALUES (1, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET resume_at_ms = excluded.resume_at_ms, pause_ms = excluded.pause_ms`,
		resumeAt.UnixMilli(), pause.Milliseconds())
	return err
}
