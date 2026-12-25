package telemetrydb

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bogusyogi/rightkit/rundb/store"
)

// A database of version 3 keeps its rows. Two checkouts of one repository become
// that repository, and what was read stays read.
func TestVersion3KeepsItsRowsAndGetsNames(t *testing.T) {
	home, one, two, plain := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	for _, dir := range []string{one, two} {
		if err := os.Mkdir(filepath.Join(dir, ".git"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".git", "config"), []byte("[remote \"origin\"]\n\turl = git@github.com:Some/Thing.git\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gone := filepath.Join(plain, "gone")
	schema, err := os.ReadFile("testdata/version3.sql")
	if err != nil {
		t.Fatal(err)
	}
	old := &store.Store{Path: Open(Homes{home}, nil).Path, Version: 3, Schema: string(schema), Fill: func(ctx context.Context, db *sql.DB) error {
		for _, repo := range []string{one, two, plain, gone} {
			for _, query := range []string{
				`insert into runs (origin_id, run_id, start_event_id, end_event_id, at, duration_ms, source, name, repo, session, agent, harness, model, tool, tool_call_id, outcome, decision, code, version, gate_run_id, pid, process_start, day)
					values ('o', 'r' || ?1, 'a', 'b', '2026-12-25T10:00:00.000Z', 5, 'hook', 'stop', ?1, 's', '', '', '', '', '', 'fail', 'none', '', '1.0.29', '', 1, 1, '2026-12-25')`,
				`insert into daily values ('2026-12-25', 'run', 'stop', '1.0.29', ?1, 'fail', 'none', 10, 1, 5)`,
				`insert into faults values ('x', ?1, 'gate', 'it broke', '2026-12-25T10:00:00.000Z', '2026-12-25T10:00:00.000Z', 1, '')`,
			} {
				if _, err := db.ExecContext(ctx, query, repo); err != nil {
					return err
				}
			}
		}
		_, err := db.ExecContext(ctx, "insert into passes values ('gate', ?, '2026-12-25T11:00:00.000Z')", two)
		return err
	}}
	s, _, err := old.Sync(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("update faults set recovered_at = '2026-12-25T11:00:00.000Z' where repo = ?", two); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	ask1(t, home, 0, "sync")
	if got := ask1(t, home, 0, "--since", "all"); !strings.Contains(got, "4 runs in all: 4 fail") {
		t.Error(got)
	}
	if got := ask1(t, home, 0, "--since", "all", "--repo", one); !strings.Contains(got, "2 runs in all: 2 fail") || !strings.Contains(got, "No open problems") {
		t.Error(got)
	}
	if got := ask1(t, home, 0, "problems", "--all", "--repo", "github.com/some/thing"); !strings.Contains(got, "2 x gate, recovered") {
		t.Error(got)
	}
	if got := ask1(t, home, 0, "problems", "--repo", gone); !strings.Contains(got, "1 x gate, open") {
		t.Error(got)
	}
	fresh := t.TempDir()
	ask1(t, fresh, 0, "sync")
	var made [2]string
	for i, h := range []string{home, fresh} {
		s, err := Open(Homes{h}, &Took{}).Read(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		all, err := collect(t.Context(), s.DB, func(rows *sql.Rows) (line string, err error) { return line, rows.Scan(&line) },
			"select m.type || ' ' || m.name || ' ' || coalesce(p.name || ' ' || p.type || p.pk, '') from sqlite_master m left join pragma_table_info(m.name) p order by 1")
		if closed := s.Close(); err != nil || closed != nil {
			t.Fatal(err, closed)
		}
		made[i] = strings.Join(all, "\n")
	}
	if made[0] != made[1] {
		t.Errorf("an upgraded database\n%s\nis no new one\n%s", made[0], made[1])
	}
}
