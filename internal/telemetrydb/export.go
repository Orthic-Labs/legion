package telemetrydb

import (
	"context"
	"database/sql"
	"fmt"
	"iter"
	"time"

	"github.com/bogusyogi/rightkit/rundb"

	"github.com/Orthic-Labs/legion/internal/productstatus"
)

// export writes the journal's records of a scope into a new folder. The journal
// has them as they were recorded; the database only what questions need.
func export(ctx context.Context, db *sql.DB, homes Homes, s Scope, folder string) (rundb.Manifest, error) {
	torn := 0
	m := rundb.Manifest{Producer: "legion", ProducerVersion: productstatus.Version, MadeAt: rundb.Stamp(time.Now()),
		Scope: map[string]any{"since": s.Since, "repo": rundb.HidePaths(s.Repo, s.Repo)}}
	missing, err := gaps(ctx, db)
	if err != nil {
		return m, err
	}
	detail, err := detailFrom(ctx, db)
	if err != nil {
		return m, err
	}
	if detail != "" && s.Since < detail {
		missing = append(missing, "runs before "+detail+": only their daily totals are kept")
	}
	return rundb.Export(folder, m, homes.records(ctx, s, &torn), func() []string {
		if torn > 0 {
			missing = append(missing, fmt.Sprintf("%d lines of the journal cannot be read", torn))
		}
		return missing
	})
}

func (h Homes) records(ctx context.Context, s Scope, torn *int) iter.Seq2[rundb.Record, error] {
	return func(yield func(rundb.Record, error) bool) {
		files, err := h.files()
		if err != nil {
			yield(rundb.Record{}, err)
			return
		}
		for _, file := range files {
			if file.Day < s.Since[:min(10, len(s.Since))] {
				continue
			}
			if !file.records(ctx, s, torn, yield) {
				return
			}
		}
	}
}

func (file journalFile) records(ctx context.Context, s Scope, torn *int, yield func(rundb.Record, error) bool) bool {
	f, err := file.in.Open(file.JournalFile)
	if err != nil {
		return yield(rundb.Record{}, err)
	}
	defer f.Close()
	var c rundb.Cursor
	for more := true; more; {
		got, err := rundb.ReadTail(f, c)
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			return yield(rundb.Record{}, err)
		}
		for _, line := range got.Lines {
			r, err := rundb.Decode(line.Text)
			if err != nil {
				*torn++
			} else if r.At >= s.Since && (s.Repo == "" || s.Repo == r.Repo) && !yield(r, nil) {
				return false
			}
		}
		c, more = got.Cursor, got.More
	}
	return true
}
