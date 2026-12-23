package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// InvocationDB is the stateful pre_invocation adapter. db must already be
// opened for project; this type never opens a connection or selects a path.
type InvocationDB struct {
	db      *sql.DB
	project string
}

const invocationSchemaVersion int64 = 1

// NewInvocationDB binds an existing project-scoped database to the adapter.
func NewInvocationDB(db *sql.DB, project string) *InvocationDB {
	return &InvocationDB{db: db, project: project}
}

// NewPreInvocationHandler returns a GenericHandler for one project database.
func NewPreInvocationHandler(db *sql.DB, project string) GenericHandler {
	return NewInvocationDB(db, project).Handle
}

// Handle ports core/hooks/pre_invocation.py's handle function. fresh reports
// only whether this invocation contains a prompt newer than that session's
// latest recorded turn; queued nudge delivery does not affect fresh.
func (d *InvocationDB) Handle(ctx context.Context, name string, env Envelope) (HookResult, bool, error) {
	if name != "pre_invocation" {
		return HookResult{}, false, nil
	}
	if d == nil || d.db == nil {
		return HookResult{}, env.Prompt != nil && *env.Prompt != "", nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	session := env.Session
	if session == "" {
		session = "default"
	}
	// A future store is read-only in Python and this handler must not infer
	// prompt state or acknowledge events from it.
	var version int64
	err := d.db.QueryRowContext(ctx, "SELECT version FROM schema_version WHERE id = 1").Scan(&version)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return HookResult{}, false, fmt.Errorf("hooks: read invocation schema: %w", err)
	}
	if version > invocationSchemaVersion {
		return HookResult{}, false, nil
	}
	if version != invocationSchemaVersion {
		return HookResult{}, false, fmt.Errorf("hooks: unsupported invocation schema version %d (want %d)", version, invocationSchemaVersion)
	}

	fresh, err := d.newPrompt(ctx, session, env)
	if err != nil {
		return HookResult{}, false, err
	}
	rows, err := d.pending(ctx, session)
	if err != nil {
		return HookResult{}, fresh, err
	}
	if len(rows) == 0 {
		return HookResult{}, fresh, nil
	}

	result := HookResult{}
	var contexts []string
	for _, row := range rows {
		var item struct {
			Decision string `json:"decision"`
			Reason   string `json:"reason"`
			Context  string `json:"context"`
		}
		if json.Unmarshal([]byte(row.data), &item) != nil {
			continue
		}
		if item.Decision == "halt" {
			result = HookResult{Decision: "halt", Reason: item.Reason}
			if result.Reason == "" {
				result.Reason = "halted by the loop guard"
			}
			break
		}
		if item.Context != "" {
			contexts = append(contexts, item.Context)
		}
	}
	if result.Decision == "" && len(contexts) > 0 {
		result.Context = joinInvocationContext(contexts)
	}
	if err := d.ack(ctx, session, rows[len(rows)-1].id); err != nil {
		return result, fresh, err
	}
	return result, fresh, nil
}

type invocationEvent struct {
	id   int64
	data string
}

func (d *InvocationDB) newPrompt(ctx context.Context, session string, env Envelope) (bool, error) {
	if env.Prompt == nil || *env.Prompt == "" {
		return false, nil
	}
	if env.InvocationNum != nil {
		return *env.InvocationNum == 0, nil
	}
	var prompt string
	err := d.db.QueryRowContext(ctx, "SELECT prompt FROM turns WHERE session = ? ORDER BY turn DESC LIMIT 1", session).Scan(&prompt)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("hooks: read latest invocation turn: %w", err)
	}
	return TransitionInvocation(env, InvocationState{Session: session, HasPrompt: true, Prompt: prompt}).NewPrompt, nil
}

func (d *InvocationDB) pending(ctx context.Context, session string) ([]invocationEvent, error) {
	var raw string
	after := int64(0)
	err := d.db.QueryRowContext(ctx, "SELECT data_json FROM events WHERE kind = 'agy_nudge_seen' AND session = ? ORDER BY id DESC LIMIT 1", session).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("hooks: read nudge watermark: %w", err)
	}
	if raw != "" {
		var mark struct {
			Upto int64 `json:"upto"`
		}
		if json.Unmarshal([]byte(raw), &mark) == nil && mark.Upto > 0 {
			after = mark.Upto
		}
	}
	rows, err := d.db.QueryContext(ctx, "SELECT id, data_json FROM events WHERE kind = 'agy_nudge' AND session = ? AND id > ? ORDER BY id", session, after)
	if err != nil {
		return nil, fmt.Errorf("hooks: read queued nudges: %w", err)
	}
	defer rows.Close()
	var out []invocationEvent
	for rows.Next() {
		var item invocationEvent
		if err := rows.Scan(&item.id, &item.data); err != nil {
			return nil, fmt.Errorf("hooks: scan queued nudge: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("hooks: read queued nudges: %w", err)
	}
	return out, nil
}

func (d *InvocationDB) ack(ctx context.Context, session string, upto int64) error {
	payload, _ := json.Marshal(map[string]int64{"upto": upto})
	return withImmediateWrite(ctx, d.db, func(conn *sql.Conn) error {
		_, err := conn.ExecContext(ctx, "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (?, 'agy_nudge_seen', ?, 'agy', NULL, ?)", time.Now().Unix(), session, string(payload))
		if err != nil {
			return fmt.Errorf("hooks: acknowledge queued nudges: %w", err)
		}
		return nil
	})
}

func joinInvocationContext(parts []string) string {
	result := ""
	for _, part := range parts {
		if result != "" {
			result += "\n"
		}
		result += part
	}
	return result
}
