package hooks

import (
	"context"
	"testing"
)

func TestLiveSkillCommandClassification(t *testing.T) {
	if !liveIsCommit([]string{"git", "commit", "-m", "x"}) {
		t.Fatal("commit command not recognized")
	}
	if liveIsCommit([]string{"git", "push"}) {
		t.Fatal("push treated as commit")
	}
}

// The debug hint follows a build or test that failed, once in a turn.
func TestDebugHintFollowsAFailedCheckOnly(t *testing.T) {
	const (
		goFail     = "--- FAIL: TestX (0.00s)\n    x_test.go:9: got 1, want 2\nFAIL\nFAIL\texample.com/x\t0.01s\n"
		cargoFail  = "test tests::adds ... FAILED\ntest result: FAILED. 0 passed; 1 failed\n"
		vitestFail = " FAIL  src/a.test.ts > adds\nAssertionError: expected 1 to be 2\n"
		cdFail     = "Exit code 1\n(eval):cd:1: no such file or directory: /missing\n"
	)
	cases := []struct {
		name, command, output string
		exit                  int
		want                  bool
	}{
		{"go test", "go test ./...", goFail, 1, true},
		{"go test in another folder", "go -C sub test ./...", goFail, 1, true},
		{"vitest", "vitest run", vitestFail, 1, true},
		{"npx vitest", "npx vitest run", vitestFail, 1, true},
		{"pnpm exec tsc", "pnpm exec tsc --noEmit", "a.ts(1,2): error TS2322: no\n", 2, true},
		{"npm run typecheck", "npm run typecheck", "", 1, true},
		{"pnpm build", "pnpm build", "", 1, true},
		{"pytest", "CI=1 pytest -q", "", 1, true},
		{"make test", "make -C sub test", "", 2, true},
		{"xcodebuild", "xcodebuild -scheme App test", "", 65, true},
		{"gradle task", "./gradlew :app:testDebugUnitTest", "", 1, true},
		{"gate", "gate build . --workspace root", "", 1, true},
		{"toolchain", "cargo +nightly --config x=1 clippy", "", 101, true},
		{"after cd", "cd sub && cargo test", cargoFail, 101, true},
		{"piped", "cargo test 2>&1 | legion squeeze", cargoFail, 101, true},
		{"pipefail", "set -o pipefail; go test ./... 2>&1 | legion squeeze", "", 1, true},

		{"passing", "go test ./...", "ok  \texample.com/x\t0.01s\n", 0, false},
		{"go env", "go env NOPE", "", 1, false},
		{"npm install", "npm install", "npm ERR! code E404\n", 1, false},
		{"printed", `echo "cargo test" && false`, "cargo test\n", 1, false},
		{"cd failed", "cd /missing && cargo test", cdFail, 1, false},
		{"other command failed", "cargo test && cp a b", "test result: ok. 1 passed\ncp: a: No such file or directory\n", 1, false},
		{"obscured pipe", "go test ./... | grep -c nothing", "0\n", 1, false},
		{"help", "cargo build --help", "", 1, false},
		{"gate help", "gate preflight -h", "", 2, false},
		{"gate status", "gate status r1", "", 1, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db := installDB(t)
			env := Envelope{Host: HostClaude, Event: "post_tool", Session: "s", ProjectRoot: t.TempDir(),
				Tool: &Tool{Kind: "shell", Name: "Bash", Command: &c.command, Output: &c.output, ExitCode: &c.exit}}
			run := func() string {
				got, err := liveSkillRecords(context.Background(), db, env)
				if err != nil {
					t.Fatal(err)
				}
				return got.Context
			}
			first, again := run(), run()
			if (first == liveDebuggerNudge) != c.want {
				t.Errorf("%q: hint = %q, want one: %v", c.command, first, c.want)
			}
			if again != "" {
				t.Errorf("%q: a second hint in the same turn: %q", c.command, again)
			}
		})
	}
}

func TestAShellCommandIsNotRefusedWhenItsClassIsUnknown(t *testing.T) {
	shell := classifyFailure(Envelope{Event: "pre_tool", Tool: &Tool{Kind: "shell"}}, "deadline exceeded")
	if shell.Decision == "deny" || shell.Reason != "" {
		t.Fatalf("a build was refused: %+v", shell)
	}
	edit := classifyFailure(Envelope{Event: "pre_tool", Tool: &Tool{Kind: "edit"}}, "deadline exceeded")
	if edit.Decision != "deny" || edit.Code != "operation_classification" {
		t.Fatalf("an edit that was not checked went on: %+v", edit)
	}
}
