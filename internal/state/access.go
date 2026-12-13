package state

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// Row is one result row keyed by column name. TEXT arrives as string,
// INTEGER as int64, REAL as float64 and NULL as nil.
type Row map[string]any

// Str returns the column as text; NULL and absent columns are "".
func (r Row) Str(key string) string {
	switch v := r[key].(type) {
	case nil:
		return ""
	case string:
		return v
	case []byte:
		return string(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	return fmt.Sprint(r[key])
}

// Int returns the column as an integer; NULL and absent columns are 0.
func (r Row) Int(key string) int64 {
	switch v := r[key].(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	case string:
		n, _ := strconv.ParseInt(v, 10, 64)
		return n
	case bool:
		if v {
			return 1
		}
	}
	return 0
}

// Null reports whether the column is NULL or absent.
func (r Row) Null(key string) bool { return r[key] == nil }

// IntPtr returns nil for NULL, else a pointer to the integer.
func (r Row) IntPtr(key string) *int64 {
	if r.Null(key) {
		return nil
	}
	n := r.Int(key)
	return &n
}

// StrPtr returns nil for NULL, else a pointer to the text.
func (r Row) StrPtr(key string) *string {
	if r.Null(key) {
		return nil
	}
	s := r.Str(key)
	return &s
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func queryRows(ctx context.Context, q queryer, query string, args []any) ([]Row, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []Row
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(Row, len(cols))
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				row[c] = string(b)
			} else {
				row[c] = vals[i]
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// Rows runs a read-only query.
func (s *Store) Rows(ctx context.Context, query string, args ...any) ([]Row, error) {
	if s == nil || s.DB == nil {
		return nil, errors.New("state: closed store")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return queryRows(ctx, s.DB, query, args)
}

// One returns the first row or nil when there is none.
func (s *Store) One(ctx context.Context, query string, args ...any) (Row, error) {
	rows, err := s.Rows(ctx, query, args...)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

// ScalarInt returns the first column of the first row as an integer, or def
// when there is no row or the value is NULL.
func (s *Store) ScalarInt(ctx context.Context, def int64, query string, args ...any) (int64, error) {
	rows, err := s.Rows(ctx, query, args...)
	if err != nil || len(rows) == 0 {
		return def, err
	}
	for _, v := range rows[0] {
		if v == nil {
			return def, nil
		}
		return Row{"v": v}.Int("v"), nil
	}
	return def, nil
}

// Tx is one open BEGIN IMMEDIATE transaction. Reads through a Tx see its own
// uncommitted writes because they share the connection.
type Tx struct {
	ctx    context.Context
	conn   *sql.Conn
	writer string
	// Last is the last inserted row id of the latest Exec.
	Last int64
	// Count is the rows affected by the latest Exec.
	Count int64
}

// Writer names the writer this transaction acts for.
func (t *Tx) Writer() string { return t.writer }

// Exec runs one write statement after the writer allow-list check.
func (t *Tx) Exec(query string, args ...any) error {
	if err := CheckWrite(t.writer, query); err != nil {
		return err
	}
	res, err := t.conn.ExecContext(t.ctx, query, args...)
	if err != nil {
		return err
	}
	// SQLite keeps last_insert_rowid per connection, so a DELETE would report
	// a stale id; only INSERT and REPLACE set Last, as in sqlite3's lastrowid.
	t.Last = 0
	if insertStatement.MatchString(query) {
		t.Last, _ = res.LastInsertId()
	}
	t.Count, _ = res.RowsAffected()
	return nil
}

var insertStatement = regexp.MustCompile(`(?i)^\s*(?:INSERT|REPLACE)\b`)

// Rows runs a read-only query on the transaction's connection.
func (t *Tx) Rows(query string, args ...any) ([]Row, error) {
	return queryRows(t.ctx, t.conn, query, args)
}

// One returns the first row or nil.
func (t *Tx) One(query string, args ...any) (Row, error) {
	rows, err := t.Rows(query, args...)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

// Transaction runs fn inside BEGIN IMMEDIATE ... COMMIT for writer. An error
// from fn rolls back and is returned unchanged.
func (s *Store) Transaction(ctx context.Context, writer string, fn func(*Tx) error) error {
	if s == nil || s.DB == nil {
		return errors.New("state: closed store")
	}
	if s.Newer {
		return ErrNewer
	}
	if ctx == nil {
		ctx = context.Background()
	}
	conn, err := s.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		return err
	}
	tx := &Tx{ctx: ctx, conn: conn, writer: writer}
	rollback := func() {
		if _, rbErr := conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK"); rbErr != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}
	if err := fn(tx); err != nil {
		rollback()
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		rollback()
		return err
	}
	return nil
}

// Exec runs one write statement in its own transaction and returns the last
// inserted id, or the affected row count when no row was inserted, like
// Store.execute in store.py.
func (s *Store) Exec(ctx context.Context, writer, query string, args ...any) (int64, error) {
	if err := CheckWrite(writer, query); err != nil {
		return 0, err
	}
	var out int64
	err := s.Transaction(ctx, writer, func(tx *Tx) error {
		if err := tx.Exec(query, args...); err != nil {
			return err
		}
		out = tx.Last
		if out == 0 {
			out = tx.Count
		}
		return nil
	})
	return out, err
}

// AppendEvent writes one row to the events table, like store.append_event.
// A newer or unwritable store drops the event and reports false.
func (s *Store) AppendEvent(ctx context.Context, kind string, data any, session, harness, taskID string) bool {
	if s == nil || s.Newer {
		return false
	}
	if data == nil {
		data = map[string]any{}
	}
	nullable := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	_, err := s.Exec(ctx, "events",
		"INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (?, ?, ?, ?, ?, ?)",
		time.Now().Unix(), kind, nullable(session), nullable(harness), nullable(taskID), Canon(data))
	return err == nil
}

// ApplyRetention deletes rows older than RetentionDays from the retention
// tables of repo and user (either may be nil), like store.apply_retention.
func ApplyRetention(ctx context.Context, repo, user *Store, now int64) int64 {
	if now == 0 {
		now = time.Now().Unix()
	}
	cutoff := now - RetentionDays*86400
	spec := []struct {
		st           *Store
		table, field string
	}{
		{repo, "events", "ts"}, {repo, "loop_calls", "ts"}, {repo, "turns", "ts"}, {user, "prompts", "t"},
	}
	var removed int64
	for _, s := range spec {
		if s.st == nil || s.st.Newer {
			continue
		}
		n, err := s.st.Exec(ctx, RetentionWriter, "DELETE FROM "+s.table+" WHERE "+s.field+" < ?", cutoff)
		if err == nil && n > 0 {
			removed += n
		}
	}
	return removed
}
