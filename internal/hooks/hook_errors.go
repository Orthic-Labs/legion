package hooks

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

// FailureRecorder writes hook failures to the caller-owned user store. Newer
// stores are read-only; Log is the bounded last-resort diagnostic sink.
type FailureRecorder struct {
	DB    *sql.DB
	Newer bool
	Log   func(string) error
}

// HandlerFailure is the metadata persisted for one failed hook handler. It
// deliberately contains no host payload or envelope input.
type HandlerFailure struct {
	Module string
	Error  string
}

// HandlerFailures flattens joined handler errors in their original order.
// A non-HandlerError is retained as a dispatcher failure so no failure is
// silently lost when a caller passes a plain error.
func HandlerFailures(err error) []HandlerFailure {
	if err == nil {
		return nil
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var out []HandlerFailure
		for _, child := range joined.Unwrap() {
			out = append(out, HandlerFailures(child)...)
		}
		return out
	}
	var handler HandlerError
	if errors.As(err, &handler) {
		return []HandlerFailure{{Module: handler.Name, Error: failureText(handler.Err)}}
	}
	return []HandlerFailure{{Module: "dispatcher", Error: failureText(err)}}
}

// Record ports run.py's _record_failure. It records one row per flattened
// handler failure, deriving outcome from event, module and operation class.
func (r FailureRecorder) Record(ctx context.Context, env Envelope, opClass OperationClass, result HookResult, err error) error {
	if err == nil {
		return nil
	}
	if r.Newer {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if r.DB == nil {
		return r.recordFallback(errors.New("hooks: missing hook-error database"), env, opClass, result, err)
	}
	var moduleOp string
	harness, event := env.Host, env.Event
	if harness == "" {
		harness = "-"
	}
	if event == "" {
		event = "-"
	}
	if writeErr := withImmediateWrite(ctx, r.DB, func(conn *sql.Conn) error {
		for _, failure := range HandlerFailures(err) {
			outcome := failureOutcome(event, failure.Module, opClass)
			if failure.Module == "dispatcher" && result.Decision == "deny" {
				outcome = "denied"
			}
			// A stop check that ran out of time is incomplete, not passed,
			// whichever check it was.
			if event == "stop" && strings.HasPrefix(failure.Error, "StopTimeoutError:") {
				outcome = "unverified"
			}
			moduleOp = operationName(opClass)
			if failure.Module == "squeeze" {
				moduleOp = "squeeze"
			}
			if _, execErr := conn.ExecContext(ctx,
				"INSERT INTO hook_errors (ts, harness, event, module, repo, op_class, error, outcome) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
				time.Now().Unix(), harness, event, failure.Module, canonicalRepo(env.ProjectRoot), moduleOp, failure.Error, outcome,
			); execErr != nil {
				return execErr
			}
		}
		return nil
	}); writeErr != nil {
		return r.recordFallback(writeErr, env, opClass, result, err)
	}
	return nil
}

// recorded reports whether the user store already holds a row for this module,
// repository and exact error text. It reads only; an unavailable or newer
// store reads as "not recorded".
func (r FailureRecorder) recorded(ctx context.Context, repo, module, text string) bool {
	if r.DB == nil || r.Newer {
		return false
	}
	var one int
	return r.DB.QueryRowContext(ctx, "SELECT 1 FROM hook_errors WHERE module = ? AND repo = ? AND error = ? LIMIT 1", module, repo, text).Scan(&one) == nil
}

// withImmediateWrite keeps BEGIN IMMEDIATE and all statements on one SQLite
// connection. Cancellation never leaves an uncertain transaction in the pool.
func withImmediateWrite(ctx context.Context, db *sql.DB, fn func(*sql.Conn) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		// A canceled driver call can return after SQLite started the
		// transaction. Do not pool a connection with uncertain state.
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		return err
	}
	committed := false
	defer func() {
		if !committed {
			if _, rollbackErr := conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK"); rollbackErr != nil {
				_ = conn.Raw(func(any) error { return driver.ErrBadConn })
			}
		}
	}()
	if err = fn(conn); err != nil {
		return err
	}
	if _, err = conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	committed = true
	return nil
}

func (r FailureRecorder) recordFallback(cause error, env Envelope, op OperationClass, result HookResult, failure error) error {
	if r.Log != nil {
		message := fmt.Sprintf("hook error write failed: %v; event=%s op=%s result=%s failure=%s", cause, env.Event, operationName(op), result.Decision, failureText(failure))
		if logErr := r.Log(limitRunes(strings.NewReplacer("\n", " ", "\r", " ").Replace(message), 300)); logErr != nil {
			return errors.Join(cause, logErr)
		}
	}
	return cause
}

func failureText(err error) string {
	if err == nil {
		return "<nil>"
	}
	text := fmt.Sprintf("%s: %s", errorTypeName(err), strings.TrimSpace(err.Error()))
	return limitRunes(text, 2000)
}

func errorTypeName(err error) string {
	t := reflect.TypeOf(err)
	for t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	if t.Name() != "" {
		return t.Name()
	}
	return fmt.Sprintf("%T", err)
}

func limitRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) > n {
		return string(runes[:n])
	}
	return s
}

func operationName(op OperationClass) string {
	switch op {
	case OpProtectedEdit:
		return "protected-edit"
	case OpClaim, OpClassA:
		return "verify"
	case OpRead, OpEdit, OpBuild, OpDestructive:
		return string(op)
	default:
		return "other"
	}
}

func failureOutcome(event, module string, op OperationClass) string {
	if event == "stop" {
		if module == "stop_verify" || module == "stop_arbiter" {
			return "unverified"
		}
		return "allowed"
	}
	// Python records a failed mandatory check as denied even when the
	// separate operation fallback allows the caller to proceed.
	if event == "pre_tool" && IsMandatoryModule(module) {
		return "denied"
	}
	if event == "pre_tool" && module == "dispatcher" {
		switch op {
		case OpProtectedEdit, OpBuild, OpDestructive:
			return "denied"
		}
	}
	return "allowed"
}

func canonicalRepo(path string) string {
	if path == "" {
		return ""
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.ToSlash(filepath.Clean(path))
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	return filepath.ToSlash(filepath.Clean(abs))
}
