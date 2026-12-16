package state

import (
	"context"
	"database/sql"
	"database/sql/driver"
	_ "embed"
	"fmt"
	"strings"
	"time"
)

//go:embed repo_v1.sql
var repoV1DDL string

const repoSchemaVersion int64 = 1

// evidenceEntriesDDL is the per-entry child of evidence (C05, amendment of
// 15 December 2026). It is created on every prepare, as runs.outcome is.
const evidenceEntriesDDL = `
CREATE TABLE IF NOT EXISTS evidence_entries (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  evidence_id INTEGER REFERENCES evidence(id) ON DELETE CASCADE,
  owner TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('criterion','slice')),
  entry TEXT NOT NULL,
  phase TEXT NOT NULL CHECK (phase IN ('baseline','verify')),
  command_sha TEXT NOT NULL,
  result TEXT NOT NULL CHECK (result IN ('pass','fail','blocked','not-run')),
  exit_code INTEGER,
  reason TEXT,
  inputs_sha TEXT NOT NULL,
  issuer TEXT NOT NULL CHECK (issuer IN ('legion','gate','broker','ci','self')),
  expected_fail INTEGER NOT NULL DEFAULT 0 CHECK (expected_fail IN (0,1)),
  stale_at INTEGER,
  ts INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS evidence_entries_entry ON evidence_entries(kind, owner, entry, id);
`

// PrepareRepoSchema upgrades a repository store without changing a newer schema.
func PrepareRepoSchema(ctx context.Context, db *sql.DB) (bool, error) {
	return prepareSchema(ctx, db, repoV1DDL, true)
}

// PrepareUserSchema upgrades the user-wide store containing hook errors.
func PrepareUserSchema(ctx context.Context, db *sql.DB) (bool, error) {
	return prepareSchema(ctx, db, userSchemaV1, false)
}

func prepareSchema(ctx context.Context, db *sql.DB, ddl string, repo bool) (bool, error) {
	if db == nil {
		return false, fmt.Errorf("state: nil database")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	version, err := repoSchemaVersionOf(ctx, conn)
	if err != nil {
		return false, err
	}
	if version > repoSchemaVersion {
		return true, nil
	}
	if version == repoSchemaVersion && !repo {
		return false, nil
	}

	// Recheck after taking the writer lock. Another process may have migrated first.
	if _, err = conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		// A canceled driver call can return after SQLite started the
		// transaction. Do not pool a connection with uncertain state.
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		return false, err
	}
	committed := false
	defer func() {
		if !committed {
			if _, rollbackErr := conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK"); rollbackErr != nil {
				_ = conn.Raw(func(any) error { return driver.ErrBadConn })
			}
		}
	}()
	version, err = repoSchemaVersionOf(ctx, conn)
	if err != nil {
		return false, err
	}
	if version > repoSchemaVersion {
		return true, nil
	}
	if version < repoSchemaVersion {
		for _, stmt := range repoSQLStatements(ddl) {
			if _, err = conn.ExecContext(ctx, stmt); err != nil {
				return false, err
			}
		}
		if _, err = conn.ExecContext(ctx, "INSERT OR REPLACE INTO schema_version (id, version, applied_at) VALUES (1, ?, ?)", repoSchemaVersion, time.Now().Unix()); err != nil {
			return false, err
		}
	}
	if repo {
		if err = ensureRunsOutcome(ctx, conn); err != nil {
			return false, err
		}
		for _, stmt := range repoSQLStatements(evidenceEntriesDDL) {
			if _, err = conn.ExecContext(ctx, stmt); err != nil {
				return false, err
			}
		}
	}
	if _, err = conn.ExecContext(ctx, "COMMIT"); err != nil {
		return false, err
	}
	committed = true
	return false, nil
}

func repoSchemaVersionOf(ctx context.Context, tx *sql.Conn) (int64, error) {
	var exists int64
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_version'").Scan(&exists); err != nil {
		return 0, err
	}
	if exists == 0 {
		return 0, nil
	}
	var version int64
	err := tx.QueryRowContext(ctx, "SELECT version FROM schema_version WHERE id = 1").Scan(&version)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return version, err
}

func ensureRunsOutcome(ctx context.Context, tx *sql.Conn) error {
	rows, err := tx.QueryContext(ctx, "PRAGMA table_info(runs)")
	if err != nil {
		return err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var cid int64
		var name, typ string
		var notNull, pk int64
		var defaultValue any
		if err := rows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &pk); err != nil {
			return err
		}
		seen[name] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, col := range []struct{ name, ddl string }{
		{"outcome", "ALTER TABLE runs ADD COLUMN outcome TEXT CHECK (outcome IS NULL OR outcome IN ('pass','code-failure','infrastructure','refused','cancelled'))"},
		{"reason", "ALTER TABLE runs ADD COLUMN reason TEXT"},
	} {
		if !seen[col.name] {
			if _, err := tx.ExecContext(ctx, col.ddl); err != nil {
				return err
			}
		}
	}
	return nil
}

// repoSQLStatements is a static splitter for this checked-in schema. Trigger
// bodies contain semicolons, so they end only at their END; terminator.
func repoSQLStatements(ddl string) []string {
	var out []string
	start, quote := 0, byte(0)
	trigger := false
	for i := 0; i < len(ddl); i++ {
		c := ddl[i]
		if quote != 0 {
			if c == quote {
				if i+1 < len(ddl) && ddl[i+1] == quote {
					i++
					continue
				}
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			continue
		}
		if c != ';' {
			continue
		}
		part := strings.TrimSpace(ddl[start : i+1])
		upper := strings.ToUpper(part)
		if !trigger && strings.HasPrefix(upper, "CREATE TRIGGER") {
			trigger = true
		}
		if trigger && !strings.HasSuffix(upper, "END;") {
			continue
		}
		if part != "" {
			out = append(out, part)
		}
		start, trigger = i+1, false
	}
	if tail := strings.TrimSpace(ddl[start:]); tail != "" {
		out = append(out, tail)
	}
	return out
}
