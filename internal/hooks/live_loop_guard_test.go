package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/state"
)

func TestLiveLoopSignatureClassifiesRefusal(t *testing.T) {
	base, passed, family := liveLoopSignature(liveLoopCall{output: "[legion rule]\nWhy: blocked"}, "repo")
	if base == "" || passed || family != "" {
		t.Fatalf("signature = %q, passed=%v, family=%q", base, passed, family)
	}
}

func TestLiveLoopSignatureIgnoresCleanCall(t *testing.T) {
	exit := 0
	base, passed, family := liveLoopSignature(liveLoopCall{output: "ok", exitCode: &exit}, "repo")
	if base != "" || !passed || family != "" {
		t.Fatalf("signature = %q, passed=%v, family=%q", base, passed, family)
	}
}

func TestLiveLoopCallsUsesBatchAndSingleTool(t *testing.T) {
	env := Envelope{Event: "post_tool_batch", Calls: []Call{{Name: "x", Input: []byte(`{"a":1}`), Output: "out"}}}
	if got := liveLoopCalls(env); len(got) != 1 || got[0].name != "x" || got[0].input != `{"a":1}` {
		t.Fatalf("batch calls = %+v", got)
	}
	out := "single"
	env = Envelope{Event: "post_tool", Tool: &Tool{Name: "x", Input: map[string]json.RawMessage{"a": []byte(`1`)}, Output: &out}}
	if got := liveLoopCalls(env); len(got) != 1 || got[0].name != "x" || got[0].output != out {
		t.Fatalf("single call = %+v", got)
	}
}

func loopGuardDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err = state.PrepareRepoSchema(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO turns (session, turn, fp, ts) VALUES ('s1', 1, 'fp', 1)"); err != nil {
		t.Fatal(err)
	}
	return db
}

func loopFailure(t *testing.T, root, id, command, text string, interrupt bool) Envelope {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"hook_event_name": "PostToolUseFailure", "session_id": "s1", "tool_name": "Bash",
		"tool_input": map[string]any{"command": command}, "tool_use_id": id, "error": text, "is_interrupt": interrupt})
	env := mustDecode(t, HostClaude, "post_tool", string(body))
	env.ProjectRoot = root
	return env
}

func loopEdit(root, rel string) Envelope {
	return Envelope{Host: HostClaude, Event: "post_tool", Session: "s1", ProjectRoot: root,
		Tool: &Tool{Name: "Edit", Kind: "edit", Input: map[string]json.RawMessage{"file_path": json.RawMessage(strconv.Quote(filepath.Join(root, rel)))}}}
}

func loopRows(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM loop_calls").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestLiveLoopGuardFailureFeedbackJourney(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	db := loopGuardDB(t)
	text := "Exit code 2\nError: cannot find module parser"
	var messages []string
	step := func(env Envelope) {
		t.Helper()
		got, err := liveLoopGuard(ctx, db, env)
		if err != nil {
			t.Fatal(err)
		}
		if got.Context != "" {
			messages = append(messages, got.Context)
		}
	}
	step(loopFailure(t, root, "toolu_1", "make check", text, false))
	step(loopFailure(t, root, "toolu_1", "make check", text, false))
	if loopRows(t, db) != 1 {
		t.Fatalf("the same tool_use_id is one record, got %d rows", loopRows(t, db))
	}
	step(loopEdit(root, "a.go"))
	step(loopFailure(t, root, "toolu_2", "make check", text, false))
	step(loopEdit(root, "pkg/b.go"))
	step(loopFailure(t, root, "toolu_3", "make check", text, false))
	if len(messages) != 1 {
		t.Fatalf("one message for three identical failures, got %d: %q", len(messages), messages)
	}
	for _, want := range []string{"legion loop-guard: 3 attempts in this turn hit the same failure (error signature ", "Command: make check.", "Edited between them: a.go, pkg/b.go."} {
		if !strings.Contains(messages[0], want) {
			t.Fatalf("missing %q in %q", want, messages[0])
		}
	}
	if strings.Contains(messages[0], "shared assumption") || strings.Contains(messages[0], "Expected against observed") {
		t.Fatalf("facts only: %q", messages[0])
	}
	var data string
	if err := db.QueryRow("SELECT data_json FROM events WHERE kind = 'cognition'").Scan(&data); err != nil {
		t.Fatal(err)
	}
	var row map[string]string
	if err := json.Unmarshal([]byte(data), &row); err != nil || row["handler"] != "loop_guard" || row["type"] != "correct" || row["trigger"] != "repeat_failure" || row["signature"] == "" || strings.Contains(data, "make check") {
		t.Fatalf("cognition row %s: %v", data, err)
	}
	var descr string
	if err := db.QueryRow("SELECT descr FROM loop_calls WHERE tool = 'Edit' ORDER BY seq LIMIT 1").Scan(&descr); err != nil || liveLoopDescBody(descr) != "edit a.go" {
		t.Fatalf("an edit keeps its path: %q %v", descr, err)
	}
}

func TestLiveLoopGuardDoesNotCountInterruptedExpectedOrPendingFailures(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	db := loopGuardDB(t)
	run := func(env Envelope) {
		t.Helper()
		if got, err := liveLoopGuard(ctx, db, env); err != nil || got.Context != "" || got.Decision != "" {
			t.Fatalf("no message expected: %+v %v", got, err)
		}
	}
	for i := 0; i < 4; i++ {
		run(loopFailure(t, root, "", "sleep 99", "Exit code 130\nError: interrupted", true))
	}
	if loopRows(t, db) != 0 {
		t.Fatalf("interrupted calls are not recorded, got %d", loopRows(t, db))
	}
	command := "go test ./pkg/red"
	if _, err := db.Exec("INSERT INTO tasks (id, title, active, criteria_digest, created_at) VALUES ('t','red first',1,'d',1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO evidence_entries (owner, kind, entry, phase, command_sha, result, exit_code, inputs_sha, issuer, expected_fail, ts) VALUES ('t','criterion','c1','baseline',?, 'fail', 1, 'x','legion',1,1)", loopCommandSHA(command)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		run(loopFailure(t, root, "", command, "Exit code 1\nFAIL pkg/red", false))
	}
	if loopRows(t, db) != 0 {
		t.Fatalf("a declared expected red is not counted, got %d", loopRows(t, db))
	}
	got, err := liveLoopGuard(ctx, db, loopFailure(t, root, "", command, "Exit code 127\ngo: command not found", false))
	if err != nil || loopRows(t, db) != 1 {
		t.Fatalf("a broken harness is not the declared failure: %+v %v rows=%d", got, err, loopRows(t, db))
	}
	if _, err := db.Exec("INSERT INTO evidence_entries (owner, kind, entry, phase, command_sha, result, exit_code, inputs_sha, issuer, expected_fail, ts) VALUES ('t','criterion','c1','verify',?, 'pass', 0, 'x','legion',0,2)", loopCommandSHA(command)); err != nil {
		t.Fatal(err)
	}
	if got, err = liveLoopGuard(ctx, db, loopFailure(t, root, "", command, "Exit code 1\nFAIL pkg/red", false)); err != nil || loopRows(t, db) != 2 {
		t.Fatalf("once the criterion has passed, a failure of its command is a real one: %+v %v rows=%d", got, err, loopRows(t, db))
	}
}

func TestLiveLoopGuardPendingAndInfrastructureRuns(t *testing.T) {
	ctx := context.Background()
	submit := "rustright cargo build"
	db, env, _ := liveRunResultDB(t, submit, "s1")
	if _, err := db.Exec("INSERT INTO turns (session, turn, fp, ts) VALUES ('s1', 1, 'fp', 1)"); err != nil {
		t.Fatal(err)
	}
	failure := func(id string) Envelope {
		return loopFailure(t, env.ProjectRoot, id, submit, "Exit code 1\nError: remote build failed", false)
	}
	for i := 0; i < 4; i++ {
		if got, err := liveLoopGuard(ctx, db, failure("p"+strconv.Itoa(i))); err != nil || got.Context != "" {
			t.Fatalf("pending run: %+v %v", got, err)
		}
	}
	if loopRows(t, db) != 0 {
		t.Fatalf("a submission without a result is pending and not counted, got %d rows", loopRows(t, db))
	}
	if _, err := db.Exec("UPDATE runs SET status = 'failed', outcome = 'infrastructure'"); err != nil {
		t.Fatal(err)
	}
	var message string
	for i := 0; i < 3; i++ {
		got, err := liveLoopGuard(ctx, db, failure("i"+strconv.Itoa(i)))
		if err != nil {
			t.Fatal(err)
		}
		message += got.Context
	}
	if !strings.Contains(message, "same infrastructure failure (run outcome infrastructure") {
		t.Fatalf("infrastructure is reported as such: %q", message)
	}
}

func TestLiveLoopGuardAnOldRepeatDoesNotFailANewTurn(t *testing.T) {
	ctx := context.Background()
	db, root := loopGuardDB(t), t.TempDir()
	for i := 0; i < 3; i++ {
		if _, err := liveLoopGuard(ctx, db, loopFailure(t, root, "old"+strconv.Itoa(i), "make check", "Exit code 2\nmake: *** [check] Error 2", false)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec("INSERT INTO turns (session, turn, fp, ts, turn_calls) VALUES ('s1', 2, 'fp2', 2, 0)"); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"hook_event_name": "PostToolUse", "session_id": "s1", "tool_name": "Bash", "tool_use_id": "new1",
		"tool_input": map[string]any{"command": "ls"}, "tool_response": map[string]any{"stdout": "a", "stderr": "", "interrupted": false}})
	env := mustDecode(t, HostClaude, "post_tool", string(body))
	env.ProjectRoot = root
	got, err := liveLoopGuard(ctx, db, env)
	if err != nil || strings.Contains(got.Context, "attempts in this turn") {
		t.Fatalf("a repeat from the turn before is neither an error nor this turn's count: %+v %v", got, err)
	}
}

func TestALookupIsRecognisedInAWindowsToolInput(t *testing.T) {
	source := `C:\Users\dev\go\pkg\mod\github.com\spf13\cobra@v1.8.0`
	for input, want := range map[string]bool{
		`{"file_path":"C:\\Users\\dev\\go\\pkg\\mod\\github.com\\spf13\\cobra@v1.8.0\\command.go"}`:    true,
		`{"file_path":"C:/Users/dev/go/pkg/mod/github.com/spf13/cobra@v1.8.0/command.go"}`:             true,
		`{"paths":["src/a.go",{"p":"C:\\Users\\dev\\go\\pkg\\mod\\github.com\\spf13\\cobra@v1.8.0"}]}`: true,
		`{"file_path":"C:\\Users\\dev\\project\\src\\a.go"}`:                                           false,
		`rg NewCommand C:\Users\dev\go\pkg\mod\github.com\spf13\cobra@v1.8.0`:                          true,
	} {
		if got := inputNamesPath(input, source); got != want {
			t.Errorf("inputNamesPath(%s) = %v, want %v", input, got, want)
		}
	}
	if !inputNamesPath(`{"file_path":"/home/dev/go/pkg/mod/github.com/spf13/cobra@v1.8.0/command.go"}`, "/home/dev/go/pkg/mod/github.com/spf13/cobra@v1.8.0") {
		t.Error("a POSIX path is not recognised")
	}
}

func TestLiveLoopGuardCountsEachSubagentSeparately(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	db := loopGuardDB(t)
	read := func(agent string) Envelope {
		body, _ := json.Marshal(map[string]any{"session_id": "s1", "agent_id": agent, "tool_name": "Read",
			"tool_input": map[string]any{"file_path": "/shared/protocol.md"}, "tool_use_id": "toolu_" + agent, "tool_response": "same text"})
		env := mustDecode(t, HostClaude, "post_tool", string(body))
		env.ProjectRoot = root
		return env
	}
	for _, agent := range []string{"a1", "a2", "a3", "a4", "a5", "a6"} {
		got, err := liveLoopGuard(ctx, db, read(agent))
		if err != nil || got.Context != "" || got.Decision != "" {
			t.Fatalf("agent %s reading a shared file was stopped: %+v %v", agent, got, err)
		}
	}
	var stopped bool
	for i := 0; i < 6; i++ {
		env := read("a7")
		env.Tool.ToolUseID = "toolu_a7_" + strconv.Itoa(i)
		got, err := liveLoopGuard(ctx, db, env)
		if err != nil {
			t.Fatal(err)
		}
		stopped = stopped || got.Context != "" || got.Decision != ""
	}
	if !stopped {
		t.Fatal("one subagent repeating the same read was never stopped")
	}
}
