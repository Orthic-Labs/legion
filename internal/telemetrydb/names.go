package telemetrydb

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"

	"github.com/bogusyogi/rightkit/rundb"
)

// nameOf gives the name of the repository at a path of this machine, which is how
// Legion named it before 1.0.30. "" is a folder in no repository. What is no path,
// or is gone, stays as it is.
func nameOf(repo string) string {
	if !filepath.IsAbs(repo) {
		return repo
	}
	if _, err := os.Stat(repo); err != nil {
		return repo
	}
	return rundb.NameRepo(repo)
}

func (s statements) repoName(repo string) string {
	name, known := s.names[repo]
	if !known {
		name = nameOf(repo)
		s.names[repo] = name
	}
	return name
}

// nameAll brings version 3 to version 4: repositories get their names, and rows
// that then belong together become one. Version 3 read only this machine's files.
func nameAll(ctx context.Context, tx *sql.Tx) error {
	paths, err := collect(ctx, tx, func(rows *sql.Rows) (path string, err error) { return path, rows.Scan(&path) },
		"select repo from daily union select repo from runs union select repo from faults union select repo from passes")
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "create temp table named (path text primary key, name text not null)"); err != nil {
		return err
	}
	for _, path := range paths {
		if _, err := tx.ExecContext(ctx, "insert into named values (?, ?)", path, nameOf(path)); err != nil {
			return err
		}
	}
	const rename = " set repo = (select name from named where path = repo) where repo in (select path from named where path <> name);"
	_, err = tx.ExecContext(ctx, `
		alter table runs add column parent text not null default '';
		alter table runs add column replaced integer not null default 0;`+schemaHandovers+`
		update runs`+rename+`update steps`+rename+`update actions`+rename+`update outputs`+rename+`update model_calls`+rename+`
		drop view problems;
		alter table daily rename to daily3;
		alter table faults rename to faults3;
		alter table passes rename to passes3;`+schemaTotals+`
		create view problems as `+eachFault+` group by signature;
		insert into daily select day, what, d.name, version, n.name, outcome, decision, bucket, sum(count), max(longest)
			from daily3 d join named n on path = repo group by 1, 2, 3, 4, 5, 6, 7, 8;
		insert into passes select module, name, '', max(last_at) from passes3 join named on path = repo group by 1, 2;
		insert into faults select signature, name, '', max(module), max(example), min(first_at), max(last_at), sum(count), iif(count(*) = 1, max(recovered_at), '')
			from faults3 join named on path = repo group by 1, 2;
		update faults set recovered_at = coalesce((select last_at from passes p where p.module = faults.module and p.repo = faults.repo and p.last_at > faults.last_at), '')
			where recovered_at = '';
		drop table daily3; drop table faults3; drop table passes3; drop table named;`)
	return err
}
