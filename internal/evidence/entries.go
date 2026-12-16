package evidence

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"regexp"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/lifecycle"
)

const (
	EntryCriterion = "criterion"
	EntrySlice     = "slice"
	PhaseBaseline  = "baseline"
	PhaseVerify    = "verify"

	ResultPass    = "pass"
	ResultFail    = "fail"
	ResultBlocked = "blocked"
	ResultNotRun  = "not-run"
)

type Entry struct {
	ID           int64
	EvidenceID   *int64
	Owner        string
	Kind         string
	Name         string
	Phase        string
	CommandSHA   string
	Result       string
	Exit         *int
	Reason       string
	InputsSHA    string
	Issuer       string
	ExpectedFail bool
	Stale        bool
	TS           int64
}

func CommandSHA(cmd string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(cmd)))
	return hex.EncodeToString(sum[:])
}

var noTestsRan = regexp.MustCompile(`(?m)\[no tests to run\]|^\?\s+\S+\s+\[no test files\]|no test files\s*$|^running 0 tests\s*$|collected 0 items|no tests ran|^Ran 0 tests\b`)

var someTestsRan = regexp.MustCompile(`(?m)^ok\s+\S+\s+(?:[\d.]+s|\(cached\))(?:\s+coverage:.*)?\s*$|^(?:=== RUN|--- PASS|--- FAIL)\b|^running [1-9]\d* tests?\s*$|collected [1-9]\d* items?|^Ran [1-9]\d* tests?\b|\b[1-9]\d* passed\b`)

func NoTestsRan(output string) bool {
	return noTestsRan.MatchString(output) && !someTestsRan.MatchString(output)
}

func InsertEntry(st *lifecycle.Store, e Entry) error {
	if e.Issuer == "" {
		e.Issuer = "legion"
	}
	if e.TS == 0 {
		e.TS = time.Now().Unix()
	}
	row := map[string]any{
		"owner": e.Owner, "kind": e.Kind, "entry": e.Name, "phase": e.Phase, "command_sha": e.CommandSHA,
		"result": e.Result, "exit_code": nil, "reason": nil, "inputs_sha": e.InputsSHA, "issuer": e.Issuer,
		"expected_fail": 0, "evidence_id": nil, "ts": e.TS,
	}
	if e.Exit != nil {
		row["exit_code"] = *e.Exit
	}
	if e.Reason != "" {
		row["reason"] = e.Reason
	}
	if e.ExpectedFail {
		row["expected_fail"] = 1
	}
	if e.EvidenceID != nil {
		row["evidence_id"] = *e.EvidenceID
	}
	_, err := st.Insert("evidence_entries", row)
	return err
}

func LatestEntries(ctx context.Context, db *sql.DB, kind, owner, phase string) map[string]Entry {
	out := map[string]Entry{}
	if db == nil {
		return out
	}
	if ctx == nil {
		ctx = context.Background()
	}
	rows, err := db.QueryContext(ctx, `SELECT id, evidence_id, entry, command_sha, result, exit_code, COALESCE(reason,''), inputs_sha, issuer, expected_fail, stale_at, ts
		FROM evidence_entries WHERE id IN (SELECT max(id) FROM evidence_entries WHERE kind = ? AND owner = ? AND phase = ? GROUP BY entry)`, kind, owner, phase)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		e := Entry{Owner: owner, Kind: kind, Phase: phase}
		var evID, exit, stale sql.NullInt64
		var expected int
		if rows.Scan(&e.ID, &evID, &e.Name, &e.CommandSHA, &e.Result, &exit, &e.Reason, &e.InputsSHA, &e.Issuer, &expected, &stale, &e.TS) != nil {
			continue
		}
		if _, seen := out[e.Name]; seen {
			continue
		}
		if evID.Valid {
			v := evID.Int64
			e.EvidenceID = &v
		}
		if exit.Valid {
			v := int(exit.Int64)
			e.Exit = &v
		}
		e.ExpectedFail = expected == 1
		e.Stale = stale.Valid
		out[e.Name] = e
	}
	return out
}

func MarkStale(st *lifecycle.Store, kind, owner string, names []string) error {
	for _, name := range names {
		if _, err := st.Update("evidence_entries", map[string]any{"stale_at": time.Now().Unix()},
			"kind = ? AND owner = ? AND entry = ? AND phase = 'verify' AND stale_at IS NULL", kind, owner, name); err != nil {
			return err
		}
	}
	return nil
}
