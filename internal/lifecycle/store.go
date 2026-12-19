package lifecycle

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/state"
)

// Now is the clock of the package, in Unix seconds. Tests replace it.
var Now = func() int64 { return time.Now().Unix() }

// Task is one row of the tasks table with its JSON columns decoded.
type Task struct {
	ID             string
	Title          string
	Status         string
	Active         bool
	Implicit       bool
	Criteria       []Criterion
	Scope          []string
	CriteriaDigest string
	Depth          int
	CreatedAt      int64
	ClosedAt       *int64
	ClosedState    *string
}

// Store is the lifecycle view of a repository state store for one writer,
// like lifecycle.Store: reads and the guarded inserts and updates of the
// task tables, with nestable transactions.
type Store struct {
	S      *state.Store
	Writer string
	Ctx    context.Context
	// Proj is the project root, used by supervision to validate its evidence.
	Proj string

	depth int
	tx    *state.Tx
	// WaitingJob, when set, names why a supervised job must not start: its
	// criterion is covered only by plan slices that wait for a prerequisite.
	WaitingJob func(jobID string) string
}

// Open opens (creating when absent) the repository store of proj for writer.
func Open(ctx context.Context, drv driver.Driver, home, proj, writer string) (*Store, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	st, err := state.OpenRepo(ctx, drv, home, proj)
	if err != nil {
		return nil, &StoreError{Message: "cannot open the state store: " + err.Error()}
	}
	if st.Newer {
		st.Close()
		return nil, &StoreError{Message: "the state database is newer than this code"}
	}
	return &Store{S: st, Writer: writer, Ctx: ctx, Proj: proj}, nil
}

// Wrap adapts an already open state store.
func Wrap(ctx context.Context, st *state.Store, writer string) *Store {
	if ctx == nil {
		ctx = context.Background()
	}
	return &Store{S: st, Writer: writer, Ctx: ctx}
}

// Close closes the underlying store.
func (s *Store) Close() error {
	if s == nil || s.S == nil {
		return nil
	}
	return s.S.Close()
}

// Path is the database file.
func (s *Store) Path() string { return s.S.Path }

// Tx runs fn in a transaction; nested calls join the outer one.
func (s *Store) Tx(fn func() error) error {
	if s.depth > 0 {
		s.depth++
		defer func() { s.depth-- }()
		return fn()
	}
	return s.S.Transaction(s.Ctx, s.Writer, func(tx *state.Tx) error {
		s.tx, s.depth = tx, 1
		defer func() { s.tx, s.depth = nil, 0 }()
		return fn()
	})
}

// Rows runs a read query, inside the open transaction when there is one.
func (s *Store) Rows(query string, args ...any) ([]state.Row, error) {
	if s.tx != nil {
		return s.tx.Rows(query, args...)
	}
	return s.S.Rows(s.Ctx, query, args...)
}

// Row returns the first row of a read query, or nil.
func (s *Store) Row(query string, args ...any) (state.Row, error) {
	rows, err := s.Rows(query, args...)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

var columnName = regexp.MustCompile(`^[a-z_]+$`)

// Insert writes one row after the writer check and returns its row id.
func (s *Store) Insert(table string, row map[string]any) (int64, error) {
	cols := make([]string, 0, len(row))
	for c := range row {
		if !columnName.MatchString(c) {
			return 0, &StoreError{Message: "bad column " + c}
		}
		cols = append(cols, c)
	}
	sort.Strings(cols)
	marks := make([]string, len(cols))
	args := make([]any, len(cols))
	for i, c := range cols {
		marks[i] = "?"
		args[i] = row[c]
	}
	query := "INSERT INTO " + table + " (" + strings.Join(cols, ",") + ") VALUES (" + strings.Join(marks, ",") + ")"
	if err := s.checkTable(table, query); err != nil {
		return 0, err
	}
	var id int64
	err := s.Tx(func() error {
		if err := s.tx.Exec(query, args...); err != nil {
			return err
		}
		id = s.tx.Last
		return nil
	})
	return id, err
}

// Update changes rows after the writer check and returns the row count.
func (s *Store) Update(table string, sets map[string]any, where string, whereArgs ...any) (int64, error) {
	cols := make([]string, 0, len(sets))
	for c := range sets {
		if !columnName.MatchString(c) {
			return 0, &StoreError{Message: "bad column " + c}
		}
		cols = append(cols, c)
	}
	sort.Strings(cols)
	parts := make([]string, len(cols))
	args := make([]any, 0, len(cols)+len(whereArgs))
	for i, c := range cols {
		parts[i] = c + " = ?"
		args = append(args, sets[c])
	}
	args = append(args, whereArgs...)
	query := "UPDATE " + table + " SET " + strings.Join(parts, ",") + " WHERE " + where
	if err := s.checkTable(table, query); err != nil {
		return 0, err
	}
	var n int64
	err := s.Tx(func() error {
		if err := s.tx.Exec(query, args...); err != nil {
			return err
		}
		n = s.tx.Count
		return nil
	})
	return n, err
}

func (s *Store) checkTable(table, query string) error {
	if err := state.CheckWrite(s.Writer, query); err != nil {
		return &StoreError{Message: err.Error()}
	}
	return nil
}

func decodeCriteria(raw string) []Criterion {
	if raw == "" {
		return []Criterion{}
	}
	v, err := state.DecodeJSON(raw)
	if err != nil {
		return []Criterion{}
	}
	list, _ := v.([]any)
	out := make([]Criterion, 0, len(list))
	for _, item := range list {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func decodeScope(raw string) []string {
	out := []string{}
	if raw == "" {
		return out
	}
	var list []string
	if json.Unmarshal([]byte(raw), &list) == nil {
		out = append(out, list...)
	}
	return out
}

func taskOf(r state.Row) *Task {
	if r == nil {
		return nil
	}
	return &Task{
		ID: r.Str("id"), Title: r.Str("title"), Status: r.Str("status"),
		Active: r.Int("active") != 0, Implicit: r.Int("implicit") != 0,
		Criteria: decodeCriteria(r.Str("criteria_json")), Scope: decodeScope(r.Str("scope_json")),
		CriteriaDigest: r.Str("criteria_digest"), Depth: int(r.Int("depth")), CreatedAt: r.Int("created_at"),
		ClosedAt: r.IntPtr("closed_at"), ClosedState: r.StrPtr("closed_state"),
	}
}

// GetTask returns the task or nil.
func (s *Store) GetTask(id string) (*Task, error) {
	r, err := s.Row("SELECT * FROM tasks WHERE id = ?", id)
	return taskOf(r), err
}

// ActiveTask returns the active task or nil.
func (s *Store) ActiveTask() (*Task, error) {
	r, err := s.Row("SELECT * FROM tasks WHERE active = 1")
	return taskOf(r), err
}

// ListTasks returns every task, oldest first.
func (s *Store) ListTasks() ([]*Task, error) {
	rows, err := s.Rows("SELECT * FROM tasks ORDER BY created_at, id")
	if err != nil {
		return nil, err
	}
	out := make([]*Task, 0, len(rows))
	for _, r := range rows {
		out = append(out, taskOf(r))
	}
	return out, nil
}

// StateOf returns the current lifecycle state, or "" when there is none.
func (s *Store) StateOf(tid string) (string, error) {
	r, err := s.Row("SELECT to_state FROM lifecycle_now WHERE task_id = ?", tid)
	if err != nil || r == nil {
		return "", err
	}
	return r.Str("to_state"), nil
}

// History returns the lifecycle rows of the task, oldest first.
func (s *Store) History(tid string) ([]state.Row, error) {
	return s.Rows("SELECT * FROM lifecycle WHERE task_id = ? ORDER BY id", tid)
}

// Supervised reports whether the task was created under supervision.
func (s *Store) Supervised(tid string) (bool, error) {
	rows, err := s.Rows("SELECT 1 FROM lifecycle WHERE task_id = ? AND from_state IS NULL AND reason LIKE ?",
		tid, SupervisedPrefix+"%")
	return len(rows) > 0, err
}

// RequireSupervision refuses completion of a supervised task whose
// supervision did not pass.
func (s *Store) RequireSupervision(tid string) error {
	ok, err := s.Supervised(tid)
	if err != nil || !ok {
		return err
	}
	st, err := s.SupervisionStatus(tid)
	if err != nil {
		return err
	}
	if st.State != "passed" {
		return refuse("supervision %s prevents completion. Inspect legion task supervision.", st.State)
	}
	return nil
}

// TransitionOpts carries the optional columns of a lifecycle row.
// BlockedAtTree prefixes the reason of a block that names the tree it was
// declared on, so a stop can tell an edit made before the block from one made
// after it.
const BlockedAtTree = "blocked at tree "

type TransitionOpts struct {
	Blocker    string
	EvidenceID *int64
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Transition moves the task to a new state and returns the state it left
// ("" for none). The legal moves are the lifecycle table; moves to
// verified, pending-acceptance and complete also need supervision to pass.
func (s *Store) Transition(tid, to, reason string, opts TransitionOpts) (string, error) {
	var from string
	err := s.Tx(func() error {
		cur, err := s.StateOf(tid)
		if err != nil {
			return err
		}
		from = cur
		if !Allowed(from, to) {
			none := from
			if none == "" {
				none = "none"
			}
			return refuse("lifecycle transition refused: %s to %s", none, to)
		}
		if to == "verified" || to == "pending-acceptance" || to == "complete" {
			if err := s.RequireSupervision(tid); err != nil {
				return err
			}
		}
		if to == "blocked" && opts.Blocker == "" {
			return refuse("blocked needs a named blocker")
		}
		var evidence any
		if opts.EvidenceID != nil {
			evidence = *opts.EvidenceID
		}
		if _, err := s.Insert("lifecycle", map[string]any{
			"task_id": tid, "from_state": nilIfEmpty(from), "to_state": to, "reason": reason,
			"blocker": nilIfEmpty(opts.Blocker), "evidence_id": evidence, "writer": s.Writer, "ts": Now(),
		}); err != nil {
			if IsRefused(err) {
				return err
			}
			if _, isStore := err.(*StoreError); isStore {
				return err
			}
			return &Refused{Message: err.Error()}
		}
		return nil
	})
	return from, err
}

// CreateParams are the arguments of CreateTask.
type CreateParams struct {
	ID         string
	Title      string
	Criteria   []Criterion
	Scope      []string
	Implicit   bool
	Depth      int
	Supervised bool
}

func dispatchMarker(session string, turn int64, haveTurn bool) string {
	if !haveTurn {
		return SupervisedPrefix + "cli"
	}
	return SupervisedPrefix + state.SHA256Hex(state.Canon([]any{session, turn}))
}

// CreateTask inserts an active task and its first lifecycle row.
func (s *Store) CreateTask(p CreateParams) (*Task, error) {
	criteria := p.Criteria
	if criteria == nil {
		criteria = []Criterion{}
	}
	scope := p.Scope
	if scope == nil {
		scope = []string{}
	}
	err := s.Tx(func() error {
		reason := "task created"
		if p.Implicit {
			reason = "implicit task"
		} else {
			turn, err := s.Row("SELECT session, turn, prompt FROM turns ORDER BY rowid DESC LIMIT 1")
			if err != nil {
				return err
			}
			if p.Supervised || (turn != nil && DispatchRequested(turn.Str("prompt"))) {
				if len(criteria) == 0 {
					return refuse("supervision requires an --accept criterion for each job")
				}
				reason = dispatchMarker(turn.Str("session"), turn.Int("turn"), turn != nil)
			}
		}
		implicit := 0
		if p.Implicit {
			implicit = 1
		}
		if _, err := s.Insert("tasks", map[string]any{
			"id": p.ID, "title": p.Title, "status": "open", "active": 1, "implicit": implicit,
			"criteria_json": state.Canon(criteria), "criteria_digest": CriteriaDigest(criteria),
			"scope_json": state.Canon(scope), "depth": p.Depth, "created_at": Now(),
		}); err != nil {
			return err
		}
		_, err := s.Insert("lifecycle", map[string]any{
			"task_id": p.ID, "from_state": nil, "to_state": "active", "reason": reason,
			"blocker": nil, "evidence_id": nil, "writer": s.Writer, "ts": Now(),
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetTask(p.ID)
}

// ImplicitKey names the next implicit task of a branch.
func (s *Store) ImplicitKey(branch string) (string, error) {
	if branch == "" {
		branch = "detached"
	}
	prefix := fmt.Sprintf("branch:%s#", branch)
	rows, err := s.Rows("SELECT id FROM tasks WHERE substr(id, 1, ?) = ?", len([]rune(prefix)), prefix)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%d", prefix, len(rows)+1), nil
}

// EnsureImplicitTask returns the active task or creates an implicit one.
func (s *Store) EnsureImplicitTask(branch string, depth int) (*Task, error) {
	cur, err := s.ActiveTask()
	if err != nil || cur != nil {
		return cur, err
	}
	key, err := s.ImplicitKey(branch)
	if err != nil {
		return nil, err
	}
	return s.CreateTask(CreateParams{ID: key, Title: key, Implicit: true, Depth: depth})
}

// Deactivate clears the active flag of a task.
func (s *Store) Deactivate(tid string) error {
	_, err := s.Update("tasks", map[string]any{"active": 0}, "id = ?", tid)
	return err
}

// CloseTask closes a task with a closed_state.
func (s *Store) CloseTask(tid, closedState string) error {
	_, err := s.Update("tasks", map[string]any{
		"status": "closed", "active": 0, "closed_at": Now(), "closed_state": closedState,
	}, "id = ?", tid)
	return err
}

// SetCriteria replaces the criteria and scope of a task.
func (s *Store) SetCriteria(tid string, criteria []Criterion, scope []string) error {
	if criteria == nil {
		criteria = []Criterion{}
	}
	if scope == nil {
		scope = []string{}
	}
	_, err := s.Update("tasks", map[string]any{
		"criteria_json": state.Canon(criteria), "criteria_digest": CriteriaDigest(criteria),
		"scope_json": state.Canon(scope),
	}, "id = ?", tid)
	return err
}

// Move is checks.move: a best-effort transition that never refuses. It
// returns false when the task is already in the state or the row was
// rejected by the database.
func (s *Store) Move(tid, to, reason string) bool {
	cur, err := s.StateOf(tid)
	if err != nil || cur == to {
		return false
	}
	err = s.Tx(func() error {
		_, err := s.Insert("lifecycle", map[string]any{
			"task_id": tid, "from_state": nilIfEmpty(cur), "to_state": to, "reason": reason,
			"blocker": nil, "evidence_id": nil, "writer": s.Writer, "ts": Now(),
		})
		return err
	})
	return err == nil
}
