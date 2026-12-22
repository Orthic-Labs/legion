package hooks

import (
	"context"
	"database/sql"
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
	env := loopFailure(t, root, id, command, text, false)
	env.Session = session
	got, err := liveLoopGuardCfg(context.Background(), db, env, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func ledgerPass(t *testing.T, db *sql.DB, root, session, command, output string) {
	t.Helper()
	ok := 0
	env := loopFailure(t, root, "", command, "", false)
	env.Session = session
	env.Tool.Output, env.Tool.ExitCode, env.Tool.IsError = &output, &ok, nil
	if _, err := liveLoopGuard(context.Background(), db, env); err != nil {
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
	// A pipe hides the exit code of a failed build: that is no pass.
	ledgerPass(t, db, root, "s", "go vet ./...", "./a.go:12:2: undefined: foo")
	if n := ledgerCount(t, db); n != 2 {
		t.Fatalf("a masked failure cleared the count: %d", n)
	}
}
