package hooks

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"
)

var supervisedPrompt = regexp.MustCompile(`(?is)^\s*/(?:legion:)?(dispatch|build)(?:\s+(.*)|$)`)
var parallelBuild = regexp.MustCompile(`(?i)\b(parallel|supervised)\b`)
var dispatchGuide = regexp.MustCompile(`(?i)^guide\b`)

const supervisedPrefix = "supervised task created/"

func supervisionRequested(prompt string) bool {
	m := supervisedPrompt.FindStringSubmatch(prompt)
	if m == nil {
		return false
	}
	if strings.EqualFold(m[1], "build") {
		return parallelBuild.MatchString(m[2])
	}
	return !dispatchGuide.MatchString(m[2])
}

func supervisionMarker(session string, turn int64) string {
	b, _ := json.Marshal([]any{session, turn})
	return fmt.Sprintf("%s%x", supervisedPrefix, sha256.Sum256(b))
}

type supervisorReceipt struct {
	Task, Criteria, Root, State string
	Scope                       json.RawMessage
	IDs                         []string
	Deadline                    float64
	Proof                       map[string]struct{ Artifact, SHA256 string }
}

func proofFile(base, name string, limit int64) ([]byte, error) {
	if !filepath.IsLocal(name) || strings.Contains(name, ":") {
		return nil, os.ErrInvalid
	}
	path := base
	for _, part := range strings.Split(filepath.ToSlash(name), "/") {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") {
			return nil, os.ErrInvalid
		}
		path = filepath.Join(path, part)
		info, e := os.Lstat(path)
		if e != nil {
			return nil, e
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, os.ErrInvalid
		}
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return nil, os.ErrInvalid
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil || int64(len(b)) != st.Size() || len(bytes.TrimSpace(b)) == 0 {
		return nil, os.ErrInvalid
	}
	return b, nil
}

func supervisionState(ctx context.Context, db *sql.DB, root, task, criteria, scope, items string) string {
	var dbPath string
	if db.QueryRowContext(ctx, "SELECT file FROM pragma_database_list WHERE name='main'").Scan(&dbPath) != nil || !filepath.IsAbs(dbPath) {
		return "unavailable"
	}
	file := filepath.Join("supervision", fmt.Sprintf("%x", sha256.Sum256([]byte(task))), "status.json")
	data, e := proofFile(filepath.Dir(dbPath), file, 16<<20)
	if errors.Is(e, os.ErrNotExist) {
		return "pending"
	}
	var r supervisorReceipt
	var want, got any
	var specs []struct{ ID string }
	if e != nil || json.Unmarshal(data, &r) != nil || r.Task != task || r.Criteria != criteria || criteria == "" ||
		json.Unmarshal(r.Scope, &got) != nil || json.Unmarshal([]byte(scope), &want) != nil || !reflect.DeepEqual(want, got) ||
		json.Unmarshal([]byte(items), &specs) != nil || len(specs) == 0 || len(specs) != len(r.IDs) {
		return "stale"
	}
	for i, v := range specs {
		if v.ID == "" || r.IDs[i] != v.ID {
			return "stale"
		}
	}
	switch r.State {
	case "running":
		if float64(time.Now().UnixMilli())/1000 >= r.Deadline {
			return "expired"
		}
		return r.State
	case "paused", "failed", "expired", "stopped":
		return r.State
	case "passed":
	default:
		return "stale"
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil || !filepath.IsAbs(root) || !sameProject(root, r.Root) || len(r.Proof) != len(specs) {
		return "stale"
	}
	seen := map[string]bool{}
	for _, key := range r.IDs {
		p, ok := r.Proof[key]
		path := strings.ToLower(filepath.Clean(p.Artifact))
		if !ok || seen[path] || ctx.Err() != nil {
			return "stale"
		}
		seen[path] = true
		b, e := proofFile(root, p.Artifact, 4<<20)
		if e != nil || fmt.Sprintf("%x", sha256.Sum256(b)) != p.SHA256 {
			return "stale"
		}
	}
	return "passed"
}

func sameProject(a, b string) bool {
	if !filepath.IsAbs(b) {
		return false
	}
	x, err := os.Stat(a)
	y, e := os.Stat(b)
	return err == nil && e == nil && os.SameFile(x, y)
}

// supervisionNote says at the end of a turn that a supervised dispatch has not
// passed. It is a note: unverified work does not reopen a turn (C04 22D-3).
func supervisionNote(ctx context.Context, db *sql.DB, env Envelope) string {
	if db == nil {
		return ""
	}
	session := sanitizeSession(env.Session)
	var turn int64
	var prompt string
	err := db.QueryRowContext(ctx, "SELECT turn,coalesce(prompt,'') FROM turns WHERE session=? ORDER BY turn DESC LIMIT 1", session).Scan(&turn, &prompt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ""
	}
	var task, criteria, scope, items string
	q := "SELECT t.id,t.criteria_digest,t.scope_json,t.criteria_json FROM tasks t JOIN lifecycle l ON t.id=l.task_id WHERE l.from_state IS NULL AND "
	missing := false
	if supervisionRequested(prompt) {
		err = db.QueryRowContext(ctx, q+"l.reason=? AND (t.active=1 OR t.closed_state='complete') ORDER BY l.id DESC LIMIT 1", supervisionMarker(session, turn)).Scan(&task, &criteria, &scope, &items)
		missing = errors.Is(err, sql.ErrNoRows)
	} else {
		// Only the chat that started a supervised task hears about it: a task
		// left open by another chat is not this one's unfinished work.
		mine, e := sessionMarkers(ctx, db, session)
		if e != nil || len(mine) == 0 {
			return ""
		}
		err = db.QueryRowContext(ctx, q+"t.active=1 AND l.reason IN (?"+strings.Repeat(",?", len(mine)-1)+") ORDER BY l.id DESC LIMIT 1", mine...).Scan(&task, &criteria, &scope, &items)
		if errors.Is(err, sql.ErrNoRows) {
			return ""
		}
	}
	reason := "Supervision unavailable. Completion cannot be verified."
	if missing {
		reason = "Dispatch requires a new supervised task. No matching run was registered."
	} else if err == nil {
		state := supervisionState(ctx, db, env.ProjectRoot, task, criteria, scope, items)
		if state == "passed" {
			return ""
		}
		reason = "Supervision of task " + task + " is " + state + ", so that work is not complete. Inspect legion task supervision."
	}
	return reason
}

// sessionMarkers is the creation reason a supervised task carries for each turn
// of this session.
func sessionMarkers(ctx context.Context, db *sql.DB, session string) ([]any, error) {
	rows, err := db.QueryContext(ctx, "SELECT turn FROM turns WHERE session=?", session)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []any
	for rows.Next() {
		var turn int64
		if err := rows.Scan(&turn); err != nil {
			return nil, err
		}
		out = append(out, supervisionMarker(session, turn))
	}
	return out, rows.Err()
}
