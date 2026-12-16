package state

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Ported from core/lib/store.py: WRITERS, RETENTION_*, _WRITE_RE and
// Store._check. Every statement run through Store.Exec or a Tx names its
// writer; only the writers below may change a table.

// ErrNewer is returned for a write against a database written by a later release.
var ErrNewer = errors.New("database is newer than this code; opened read-only")

// WriterError reports a statement refused by the writer allow-list.
type WriterError struct{ Message string }

func (e *WriterError) Error() string { return e.Message }

// RetentionWriter may delete from RetentionTables.
const RetentionWriter = "retention"

// RetentionDays is the retention window applied by ApplyRetention.
const RetentionDays = 30

// RetentionTables are the tables RetentionWriter may delete from.
var RetentionTables = []string{"events", "loop_calls", "turns", "prompts"}

// anyWriter marks a table every writer may insert into (events).
var anyWriter = []string(nil)

var tableWriters = map[string][]string{
	"schema_version":    {"store"},
	"tasks":             {"lg-task", "stop_verify", "edit_guard"},
	"lifecycle":         {"lg-task", "lg-verify", "stop_verify", "post_tool", "loop_guard", "run_halt", "record_turn", "lg-guard"},
	"lifecycle_allowed": {"store"},
	"evidence":          {"lg-verify"},
	"rungs":             {"lg-verify"},
	"evidence_entries":  {"lg-verify", "post_tool", "lg-guard"},
	"failures":          {"loop_guard", "lg-guard"},
	"approvals":         {"pre_tool", "lg-guard", "lg-verify"},
	"findings":          {"lg-task"},
	"events":            anyWriter,
	"runs":              {"run_halt"},
	"run_records":       {"lg-task", "run_halt"},
	"signatures":        {"lg-guard", "lg-task"},
	"guards":            {"lg-guard"},
	"turns":             {"record_turn", "stop_arbiter", "loop_guard"},
	"loop_calls":        {"loop_guard"},
	"orders":            {"orders", "lg-orders"},
	"orders_seen":       {"orders", "lg-orders"},
	"prompts":           {"orders"},
	"hook_errors":       {"dispatcher"},
	"blueprint_events":  {"blueprint_status"},
}

var (
	writeStatement = regexp.MustCompile(`(?i)^\s*(?:INSERT(?:\s+OR\s+\w+)?\s+INTO|REPLACE\s+INTO|UPDATE(?:\s+OR\s+\w+)?|DELETE\s+FROM)\s+([A-Za-z_]\w*)`)
	firstWord      = regexp.MustCompile(`^\s*(\w+)`)
)

// CheckWrite applies the writer allow-list to one SQL statement. Statements
// that are not writes are refused for every writer except "store".
func CheckWrite(writer, query string) error {
	m := writeStatement.FindStringSubmatch(query)
	if m == nil {
		if writer == "store" {
			return nil
		}
		verb := ""
		if v := firstWord.FindStringSubmatch(query); v != nil {
			verb = v[1]
		}
		return &WriterError{fmt.Sprintf("statement refused for writer %s: %s", writer, verb)}
	}
	table := strings.ToLower(m[1])
	allowed, known := tableWriters[table]
	if !known {
		return &WriterError{"unknown table " + table}
	}
	isDelete := strings.HasPrefix(strings.ToUpper(strings.TrimLeft(query, " \t\r\n")), "DELETE")
	if allowed == nil {
		if isDelete && writer != RetentionWriter {
			return &WriterError{fmt.Sprintf("%s may not delete from %s", writer, table)}
		}
		return nil
	}
	for _, w := range allowed {
		if w == writer {
			return nil
		}
	}
	if writer == RetentionWriter && isDelete {
		for _, t := range RetentionTables {
			if t == table {
				return nil
			}
		}
	}
	return &WriterError{fmt.Sprintf("%s may not write %s", writer, table)}
}
