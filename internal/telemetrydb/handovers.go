package telemetrydb

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/bogusyogi/rightkit/rundb"

	"github.com/Orthic-Labs/legion/internal/telemetry"
	"github.com/Orthic-Labs/legion/internal/updatecheck"
)

// What a release keeps of a hook call that is handed to it.
const (
	keepsNothing = "nothing"
	keepsRun     = "run"  // a run that does not say whose call it was
	keepsLink    = "link" // a run with the id of the one that handed it over
)

func keeps(version string) string {
	since := func(first string) bool {
		order, known := updatecheck.Compare(version, first)
		return known && order >= 0
	}
	switch {
	case since("1.0.30"):
		return keepsLink
	case since("1.0.24"):
		return keepsRun
	}
	return keepsNothing
}

func (s statements) handedOver(ctx context.Context, r rundb.Record, digest [16]byte, took *Took) error {
	var h telemetry.Handover
	if err := json.Unmarshal(r.Data, &h); err != nil || r.RunID == "" {
		return s.refuse(ctx, r.EventID, digest, "its data cannot be read", took)
	}
	answered := ""
	if h.Answered != nil {
		answered = map[bool]string{true: "yes", false: "no"}[*h.Answered]
	}
	_, err := s.handover.ExecContext(ctx, r.RunID, r.OriginID, r.At, h.Name, h.To, answered, keeps(h.To), r.Repo, r.SessionID)
	return err
}

// countOnce takes the run of an older release out of the totals when the current
// one ran in its place. Its checks ran, so they stay in theirs.
func countOnce(ctx context.Context, db *sql.DB) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if undo := tx.Rollback(); !errors.Is(undo, sql.ErrTxDone) {
			err = errors.Join(err, undo)
		}
	}()
	type run struct {
		id    int64
		ended bool
		day
		ms float64
	}
	pairs, err := collect(ctx, tx, func(rows *sql.Rows) (r run, err error) {
		return r, rows.Scan(&r.id, &r.ended, &r.Day, &r.Name, &r.Version, &r.Repo, &r.Outcome, &r.Decision, &r.ms)
	}, `select id, end_event_id is not null, day, name, version, repo, outcome, decision, coalesce(duration_ms, 0) from runs as older
		where parent <> '' and replaced = 0 and exists (select 1 from runs where run_id = older.parent and origin_id = older.origin_id and name = older.name)`)
	if err != nil {
		return err
	}
	for _, r := range pairs {
		if _, err := tx.ExecContext(ctx, "update runs set replaced = 1 where id = ?", r.id); err != nil {
			return err
		}
		if !r.ended {
			continue
		}
		if _, err := tx.ExecContext(ctx, `update daily set count = count - 1 where what = 'run' and day = ? and name = ? and version = ? and repo = ? and outcome = ? and decision = ? and bucket = ?`,
			r.Day, r.Name, r.Version, r.Repo, r.Outcome, r.Decision, bucketOf(r.ms)); err != nil {
			return err
		}
	}
	if len(pairs) > 0 {
		if _, err := tx.ExecContext(ctx, "delete from daily where count <= 0"); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func handedOver(ctx context.Context, db *sql.DB, s Scope) (h Handovers, err error) {
	return h, db.QueryRowContext(ctx, `select count(*), count(*) filter (where answered = 'no'), count(*) filter (where answered = ''),
			count(*) filter (where answered = 'yes' and (keeps = '`+keepsNothing+`' or keeps = '`+keepsLink+`' and not exists (select 1 from runs where parent <> '' and parent = handovers.run_id))),
			count(*) filter (where answered = 'no' and keeps = '`+keepsRun+`') from handovers where`+inScope, s.args()...).
		Scan(&h.Count, &h.NoAnswer, &h.Unknown, &h.NoRecord, &h.MaybeTwice)
}
