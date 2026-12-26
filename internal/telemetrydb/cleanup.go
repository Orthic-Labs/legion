package telemetrydb

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/bogusyogi/rightkit/rundb/store"
)

const keptDays = 14 // of single runs and their details; daily totals and the journal stay

// Cleaned says what a clean-up removed.
type Cleaned struct {
	Before   string `json:"before"` // detail of the days before this one
	Runs     int64  `json:"runs"`
	Problems int64  `json:"recovered_problems"`
}

func firstKept(now time.Time) string {
	return now.UTC().AddDate(0, 0, -keptDays).Format(time.DateOnly)
}

// cleanUp removes the rows of single runs that are older than keptDays, and
// nothing before there are two snapshots. It removes no journal file: one may go
// only once Membrane has confirmed that it can be had back from there (L15).
func cleanUp(ctx context.Context, db *sql.DB, s *store.Store, homes Homes, now time.Time) (c Cleaned, err error) {
	c.Before = firstKept(now)
	if _, two, err := s.OldestSnapshot(); err != nil || !two {
		return c, err
	}
	files, err := homes.files()
	if err != nil {
		return c, err
	}
	oldest := c.Before // the first day of which a journal file or a kept run may tell
	for _, f := range files {
		oldest = min(oldest, f.Day)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return c, err
	}
	defer func() {
		if undo := tx.Rollback(); !errors.Is(undo, sql.ErrTxDone) {
			err = errors.Join(err, undo)
		}
	}()
	remove := func(query string, args ...any) (int64, error) {
		done, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return 0, err
		}
		return done.RowsAffected()
	}
	// A finished run was added to its day when it was read, one without an end not.
	if _, err := remove(`insert into daily select substr(at, 1, 10), 'unended', name, version, repo, outcome, '', 0, count(*), 0
			from runs where end_event_id is null and replaced = 0 and at < ? group by 1, 3, 4, 5, 6
		on conflict do update set count = count + excluded.count`, c.Before); err != nil {
		return c, err
	}
	for _, table := range []string{"actions", "outputs", "model_calls", "handovers"} {
		if _, err := remove("delete from "+table+" where at < ?", c.Before); err != nil {
			return c, err
		}
	}
	if _, err := remove("delete from steps where day < ?", c.Before); err != nil {
		return c, err
	}
	if c.Runs, err = remove("delete from runs where end_event_id is not null and day < ?1 or end_event_id is null and at < ?1", c.Before); err != nil {
		return c, err
	}
	// While a file is there, its records must be known again.
	if _, err := remove("delete from events where day < ?", dayNumber(oldest)); err != nil {
		return c, err
	}
	if c.Problems, err = remove(`delete from faults where signature in
		(select signature from faults group by signature having min(recovered_at) <> '' and max(recovered_at) < ?)`, c.Before); err != nil {
		return c, err
	}
	if _, err := remove("update synced set detail = ?", c.Before); err != nil {
		return c, err
	}
	return c, tx.Commit()
}

// dayNumber writes the day of a time as 20261225, 0 for none.
func dayNumber(at string) int {
	n, _ := strconv.Atoi(strings.ReplaceAll(at[:min(10, len(at))], "-", ""))
	return n
}
