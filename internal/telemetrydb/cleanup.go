package telemetrydb

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/bogusyogi/rightkit/rundb"
	"github.com/bogusyogi/rightkit/rundb/store"
)

const keptDays = 14 // of single runs, their details and the journal; daily totals stay

// Cleaned says what a clean-up removed.
type Cleaned struct {
	Before   string `json:"before"` // detail of the days before this one
	Runs     int64  `json:"runs"`
	Problems int64  `json:"recovered_problems"`
	Files    int    `json:"journal_files"`
	Bytes    int64  `json:"journal_bytes"`
}

func firstKept(now time.Time) string {
	return now.UTC().AddDate(0, 0, -keptDays).Format(time.DateOnly)
}

// cleanUp removes what is older than keptDays: journal files that both snapshots
// hold, and the rows of single runs. It removes nothing before there are two
// snapshots, and only files that the journal lists.
func cleanUp(ctx context.Context, db *sql.DB, s *store.Store, homes Homes, now time.Time) (c Cleaned, err error) {
	c.Before = firstKept(now)
	held, two, err := s.OldestSnapshot()
	if err != nil || !two {
		return c, err
	}
	was, err := cursors(ctx, db)
	if err != nil {
		return c, err
	}
	files, err := homes.files()
	if err != nil {
		return c, err
	}
	oldest := c.Before // the first day of which a journal file or a kept run may tell
	for _, f := range files {
		if f.Day >= c.Before {
			continue
		}
		read, err := wholeBefore(f, was[f.key], held)
		if err == nil && read {
			if err = os.Remove(f.key); err == nil {
				c.Files++
				c.Bytes += f.Size
				_ = os.Remove(filepath.Dir(f.key)) // it stays while something is in it
				continue
			}
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return c, err
		}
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
	for path := range was {
		if !left(path, c.Before) {
			continue
		}
		for _, table := range []string{"cursor", "torn"} {
			if _, err := remove("delete from "+table+" where path = ?", path); err != nil {
				return c, err
			}
		}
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

// wholeBefore says whether a file was read to its end well before a snapshot was
// made, and did not change since. The hour is for a sync that was still writing.
func wholeBefore(file journalFile, c rundb.Cursor, snapshot time.Time) (bool, error) {
	if c.At != file.At.UnixNano() || !file.At.Add(time.Hour).Before(snapshot) {
		return false, nil
	}
	f, err := file.in.Open(file.JournalFile)
	if err != nil {
		return false, err
	}
	defer f.Close()
	rest, err := rundb.ReadTail(f, c)
	return err == nil && len(rest.Lines) == 0 && !rest.More && rest.Cursor.Generation == c.Generation, err
}

// left says that a journal file is no longer there and is older than a day. All
// that was read of it is in the totals, so nothing is missing.
func left(path, before string) bool {
	if filepath.Base(filepath.Dir(path)) >= before {
		return false
	}
	_, err := os.Lstat(path)
	return errors.Is(err, os.ErrNotExist)
}

// dayNumber writes the day of a time as 20261225, 0 for none.
func dayNumber(at string) int {
	n, _ := strconv.Atoi(strings.ReplaceAll(at[:min(10, len(at))], "-", ""))
	return n
}
