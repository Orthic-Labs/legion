package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const ledgerCompileError = "Exit code 101\nerror[E0308]: mismatched types\n  --> src/lib.rs:12:5\nerror: could not compile `core` (lib) due to 1 previous error"

func ledgerDB(t *testing.T) *sql.DB {
	t.Helper()
	db := loopGuardDB(t)
	if _, err := db.Exec("INSERT INTO tasks (id, title, active, criteria_digest, created_at) VALUES ('t1', 'fix the build', 1, 'd', 1)"); err != nil {
		t.Fatal(err)
	}
	return db
}

// ledgerTry is one failed command, in a turn of its own so that only the count
// across sessions can answer.
func ledgerTry(t *testing.T, db *sql.DB, cfg map[string]any, root, session, id, command, text string) HookResult {
	t.Helper()
	if _, err := db.Exec("INSERT INTO turns (session, turn, fp, ts) VALUES (?, (SELECT COALESCE(MAX(turn), 0) + 1 FROM turns WHERE session = ?), 'fp', 1)", session, session); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM loop_calls"); err != nil {
		t.Fatal(err)
	}
	env := ledgerBatch(t, root, session, id, command, text)
	got, err := liveLoopGuardCfg(context.Background(), db, env, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// ledgerBatch is what Claude Code sends after a Bash call: text only, with an
// "Exit code N" line when it failed and nothing that says it passed
// (testdata/claude_2_1_346_failure_probe.json).
func ledgerBatch(t *testing.T, root, session, id, command, text string) Envelope {
	t.Helper()
	body, err := json.Marshal(map[string]any{"hook_event_name": "PostToolBatch", "session_id": session, "tool_calls": []any{
		map[string]any{"tool_name": "Bash", "tool_use_id": id, "tool_input": map[string]any{"command": command}, "tool_response": text}}})
	if err != nil {
		t.Fatal(err)
	}
	env := mustDecode(t, HostClaude, "post_tool_batch", string(body))
	env.ProjectRoot = root
	return env
}

func ledgerPass(t *testing.T, db *sql.DB, root, session, command, output string) {
	t.Helper()
	if _, err := liveLoopGuard(context.Background(), db, ledgerBatch(t, root, session, "", command, output)); err != nil {
		t.Fatal(err)
	}
}

func ledgerCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COALESCE(SUM(n), 0) FROM failures").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// The same compile error, retried in one chat and then in a new one, warns at
// the fifth time and stops at the eighth. A count that starts at zero in every
// chat never got there.
func TestTheSameFailureAcrossSessionsWarnsThenStops(t *testing.T) {
	root, db, cfg := t.TempDir(), ledgerDB(t), DefaultHookConfig()
	var warned, stopped int
	for i := 1; i <= 8; i++ {
		session := "monday"
		if i > 3 {
			session = "tuesday"
		}
		// Line numbers move between attempts; the failure is the same.
		text := strings.Replace(ledgerCompileError, ":12:5", ":"+string(rune('0'+i))+"7:5", 1)
		got := ledgerTry(t, db, cfg, root, session, "u"+string(rune('0'+i)), "cd "+root+" && gate build .", text)
		switch {
		case got.Decision == "halt":
			stopped = i
			for _, want := range []string{"mismatched types", "8 times", "2 sessions", "gate build .", "reset-failures"} {
				if !strings.Contains(got.Reason, want) {
					t.Fatalf("missing %q in %q", want, got.Reason)
				}
			}
		case got.Context != "":
			if warned == 0 {
				warned = i
			}
			if !strings.Contains(got.Context, "across 2 sessions") {
				t.Fatalf("warning = %q", got.Context)
			}
		}
	}
	if warned != 5 || stopped != 8 {
		t.Fatalf("warned at %d and stopped at %d, want 5 and 8", warned, stopped)
	}
	// The pass of that command ends it, and the next failure starts at one.
	ledgerPass(t, db, root, "tuesday", "gate build .", "workspace root: pass")
	if n := ledgerCount(t, db); n != 0 {
		t.Fatalf("a pass leaves %d failures counted", n)
	}
	if got := ledgerTry(t, db, cfg, root, "tuesday", "u9", "gate build .", ledgerCompileError); got.Decision != "" || got.Context != "" {
		t.Fatalf("after a pass: %+v", got)
	}
}

func TestTheTaskCountLeavesOneSessionAndOtherTasksAlone(t *testing.T) {
	root, db, cfg := t.TempDir(), ledgerDB(t), DefaultHookConfig()
	for i := 0; i < 9; i++ {
		if got := ledgerTry(t, db, cfg, root, "only", "o"+string(rune('0'+i)), "gate build .", ledgerCompileError); got.Decision != "" || got.Context != "" {
			t.Fatalf("one session, attempt %d: %+v", i+1, got)
		}
	}
	if _, err := db.Exec("UPDATE tasks SET active = 0"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO tasks (id, title, active, criteria_digest, created_at) VALUES ('t2', 'another', 1, 'd', 2)"); err != nil {
		t.Fatal(err)
	}
	if got := ledgerTry(t, db, cfg, root, "next", "n1", "gate build .", ledgerCompileError); got.Decision != "" || got.Context != "" {
		t.Fatalf("another task inherits the count: %+v", got)
	}
}

func TestTheTaskCountExpiresAndCanBeTurnedOff(t *testing.T) {
	root, db, cfg := t.TempDir(), ledgerDB(t), DefaultHookConfig()
	for i := 0; i < 7; i++ {
		ledgerTry(t, db, cfg, root, "monday", "e"+string(rune('0'+i)), "gate build .", ledgerCompileError)
	}
	if _, err := db.Exec("UPDATE failures SET last_ts = last_ts - 73 * 3600"); err != nil {
		t.Fatal(err)
	}
	if got := ledgerTry(t, db, cfg, root, "friday", "f1", "gate build .", ledgerCompileError); got.Decision != "" || ledgerCount(t, db) != 1 {
		t.Fatalf("a failure of three days ago still counts: %+v, %d", got, ledgerCount(t, db))
	}
	cfg["loops"].(map[string]any)["enabled"] = false
	ledgerTry(t, db, cfg, root, "friday", "f2", "gate build .", ledgerCompileError)
	if n := ledgerCount(t, db); n != 1 {
		t.Fatalf("a disabled guard counted: %d", n)
	}
}

// What is not an attempt at the problem is not counted: eight unrelated
// commands that end with code 1 are not one failure.
func TestTheTaskCountIgnoresWhatIsNoAttempt(t *testing.T) {
	root, db, cfg := t.TempDir(), ledgerDB(t), DefaultHookConfig()
	for _, c := range []struct{ command, text string }{
		{"test -f missing", "Exit code 1"},
		{"grep -n foo bar.txt", "Exit code 2\ngrep: bar.txt: No such file or directory"},
		{"git push", "PreToolUse:Bash hook error: [legion rule] error: not allowed"},
		{"go test ./...", "Exit code 1\nFAIL\texample.test/app\t0.3s\nFAIL"},
		{"pnpm lint", "Exit code 1\n\u2009ELIFECYCLE\u2009 Command failed with exit code 1."},
		{"./report.sh", "error: 3 rows skipped\na.go:12: note"},
		{"tail -5 build.log; echo done", "error[E0308]: mismatched types"},
		{"zsh show-log.sh", "error[E0308]: mismatched types"},
		{"go run ./report", "a.go:12: note"},
		{"gate status 0179", "Exit code 1\nworkspace root: fail\n  fail     build:1  1.5 s\n./a.go:12:2: undefined: foo"},
		{"cargo build", "Command running in background with ID: b1"},
		{"cargo test", "Exit code 101\ntest result: FAILED. 3 passed; 1 failed; 0 ignored"},
		{"cargo build", "Exit code 143\nCommand timed out after 2m 0s"},
	} {
		ledgerTry(t, db, cfg, root, "s", "", c.command, c.text)
		if n := ledgerCount(t, db); n != 0 {
			t.Fatalf("%q was counted", c.command)
		}
	}
	ledgerTry(t, db, cfg, root, "s", "g1", "go vet ./...", "Exit code 1\n./a.go:12:2: undefined: foo")
	ledgerTry(t, db, cfg, root, "s", "g2", "go vet ./...", "Exit code 1\n./a.go:12:2: undefined: bar")
	var rows int
	if err := db.QueryRow("SELECT COUNT(*) FROM failures").Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("two different compile errors are %d failures, %v", rows, err)
	}
	// Two type errors differ by code or by file.
	for i, text := range []string{ledgerCompileError, strings.Replace(ledgerCompileError, "E0308", "E0309", 1), strings.Replace(ledgerCompileError, "src/lib.rs", "src/main.rs", 1)} {
		ledgerTry(t, db, cfg, root, "s", "r"+string(rune('0'+i)), "gate build .", text)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM failures").Scan(&rows); err != nil || rows != 5 {
		t.Fatalf("three different Rust errors: %d failures in all, want 5, %v", rows, err)
	}
	if _, err := db.Exec("INSERT INTO failures (task_key, sig, attempts_json, first_ts, last_ts) SELECT task_key, 'broken', 'not json', first_ts, last_ts FROM failures LIMIT 1"); err != nil {
		t.Fatal(err)
	}
	// A pipe hides the exit code of a failed build: that is no pass.
	ledgerPass(t, db, root, "s", "go vet ./...", "FAIL\texample.test/app\t0.3s")
	if n := ledgerCount(t, db); n != 6 {
		t.Fatalf("a masked failure cleared the count: %d", n)
	}
	ledgerPass(t, db, root, "s", "go vet ./...", "")
	if n := ledgerCount(t, db); n != 4 {
		t.Fatalf("a pass clears what that command hit and nothing else: %d", n)
	}
}

// Other harnesses say how a call ended in their own way, or do not say.
func TestTheTaskCountReadsHowEachHarnessReportsTheEnd(t *testing.T) {
	zero, two, yes := 0, 2, true
	for name, c := range map[string]struct {
		host, event   string
		call          liveLoopCall
		failed, known bool
	}{
		"exit code":            {HostCodex, "post_tool", liveLoopCall{exitCode: &two}, true, true},
		"exit zero":            {HostCodex, "post_tool", liveLoopCall{exitCode: &zero}, false, true},
		"error flag":           {HostClaude, "post_tool", liveLoopCall{isError: &yes}, true, true},
		"codex text":           {HostCodex, "post_tool", liveLoopCall{output: "Exit code: 1\nWall time: 2 seconds\nOutput:\nx"}, true, true},
		"codex text, passed":   {HostCodex, "post_tool", liveLoopCall{output: "Wall time: 2 seconds\nProcess exited with code 0\nOutput:\nx"}, false, true},
		"codex, not said":      {HostCodex, "post_tool", liveLoopCall{output: "error: x"}, false, false},
		"claude batch, passed": {HostClaude, "post_tool_batch", liveLoopCall{output: "ok-probe"}, false, true},
		"claude, not run":      {HostClaude, "post_tool_batch", liveLoopCall{output: "The user doesn't want to proceed with this tool use."}, false, false},
	} {
		if failed, known := ledgerExit(c.host, c.event, c.call); failed != c.failed || known != c.known {
			t.Errorf("%s: failed %v, known %v", name, failed, known)
		}
	}
}

// Failures that differ are separate, and the same one is the same whatever
// moves around it.
func TestTheTaskCountTellsRustFailuresApart(t *testing.T) {
	sig := func(text string) string {
		t.Helper()
		entry, ok := ledgerOf(ledgerBatch(t, "/r", "s", "u", "cargo test", text), liveLoopCall{kind: "shell", input: `{"command":"cargo test"}`, output: text, exitCode: exitCodeFromText(text)})
		if !ok || entry.passed || entry.sig == "" {
			t.Fatalf("not counted: %q", text)
		}
		return entry.sig
	}
	failing := func(name, took string) string {
		return "Exit code 101\ntest " + name + " ... FAILED\n\nthread '" + name + "' panicked\ntest result: FAILED. 3 passed; 1 failed; finished in " + took + "\nerror: test failed, to rerun pass `--lib`"
	}
	if sig(failing("tests::parses_v1", "0.1s")) == sig(failing("tests::parses_v2", "0.1s")) {
		t.Fatal("two failing tests are one failure")
	}
	if sig(failing("tests::parses_v1", "0.1s")) != sig(failing("tests::parses_v1", "7.4s")) {
		t.Fatal("one failing test is two failures")
	}
	mismatch := func(found string) string {
		return "Exit code 101\nerror[E0308]: mismatched types\n  --> src/lib.rs:12:5\n   |\n12 |     x\n   |     ^ expected `u32`, found `" + found + "`"
	}
	if sig(mismatch("String")) == sig(mismatch("bool")) {
		t.Fatal("two type mismatches in one file are one failure")
	}
	link := func(symbol string) string {
		return "Exit code 101\nerror: linking with `cc` failed: exit status: 1\n  |\n  = note: Undefined symbols for architecture arm64:\n            \"_" + symbol + "\", referenced from:\n          ld: symbol(s) not found for architecture arm64\n          clang: error: linker command failed with exit code 1 (use -v to see invocation)\n\nerror: could not compile `app` (bin \"app\") due to 1 previous error"
	}
	if sig(link("open_db")) == sig(link("close_db")) {
		t.Fatal("two missing symbols are one failure")
	}
	if sig("Exit code 1\nFAILED tests/a.py::test_a - assert 1 == 2") == sig("Exit code 1\nFAILED tests/a.py::test_b - assert 1 == 2") {
		t.Fatal("two failing Python tests are one failure")
	}
}

// Only a command that ran to its end and shows no failure clears the count.
func TestOnlyARealPassClearsTheTaskCount(t *testing.T) {
	root, db, cfg := t.TempDir(), ledgerDB(t), DefaultHookConfig()
	long := strings.Repeat("compiling a crate\n", 60)
	for _, text := range []string{
		"Command was manually backgrounded by user with ID: b1",
		long + "The command was moved to the background with ID b2.",
		"error: could not compile `app` (lib) due to 2 previous errors",
		"workspace root: fail\n  fail     test:2  3.0 s",
		"FAIL\texample.test/app\t0.3s",
	} {
		ledgerTry(t, db, cfg, root, "s", "", "cargo build", ledgerCompileError)
		before := ledgerCount(t, db)
		ledgerPass(t, db, root, "s", "cargo build", text)
		if n := ledgerCount(t, db); n != before {
			t.Fatalf("%q changed the count from %d to %d", text[max(0, len(text)-60):], before, n)
		}
	}
	ledgerPass(t, db, root, "s", "cargo build", long+"src/a.c:3:1: warning: unused variable\nfoo.py:12: DeprecationWarning: old call\nld: warning: object file built for a newer version\ntest result: ok. 4 passed; 0 failed\nserver interrupted a request that timed out; exited with code 0")
	if n := ledgerCount(t, db); n != 0 {
		t.Fatalf("a pass left %d", n)
	}
}

// Agents pipe their builds, and the pipe reports a pass. The build's own errors
// still count, and the stop comes at the eighth time.
func TestAPipedBuildThatFailsIsCounted(t *testing.T) {
	logFile := filepath.Join(t.TempDir(), "02-test-2.log")
	if err := os.WriteFile(logFile, []byte("$ cargo test\nerror[E0308]: mismatched types\n  --> src/lib.rs:12:5\n"+strings.Repeat("ok line\n", 40)), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, command, text string }{
		{"cargo", "cd app && cargo build 2>&1 | tail -40", "error[E0308]: mismatched types\n  --> src/lib.rs:12:5"},
		{"hidden by true", "cargo test; true", "test tests::a ... FAILED\ntest result: FAILED. 0 passed; 1 failed"},
		{"go", "go build ./... 2>&1 | head", "# example.test/app\n./a.go:12:2: undefined: foo"},
		{"typescript", "pnpm tsc --noEmit | tail", "src/a.ts(3,5): error TS2322: Type 'string' is not assignable"},
		{"gate, then its status", "gate build . --workspace root; gate status 0179", "workspace root: fail\n  fail     build:1  1.5 s\n# example.test/app\n./a.go:12:2: undefined: foo"},
		{"gate, from its log", "gate build . --workspace root | tail -20", "workspace root: fail\n  pass     build:1  1.7 s\n  fail     test:2  9.1 s\n           log: " + logFile + "\n           ok line"},
	} {
		root, db, cfg := t.TempDir(), ledgerDB(t), DefaultHookConfig()
		var last HookResult
		for i := 1; i <= 8; i++ {
			session := "monday"
			if i > 3 {
				session = "tuesday"
			}
			last = ledgerTry(t, db, cfg, root, session, "", c.command, c.text)
			if i < 8 && last.Decision != "" {
				t.Fatalf("%s: stopped at %d", c.name, i)
			}
		}
		if last.Decision != "halt" {
			t.Fatalf("%s: eight failures, %+v", c.name, last)
		}
	}
}
