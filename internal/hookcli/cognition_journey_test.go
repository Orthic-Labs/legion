package hookcli

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lgtask"
	"github.com/Orthic-Labs/legion/internal/state"
	"github.com/Orthic-Labs/legion/internal/testkit"
	"modernc.org/sqlite"
)

type journey struct {
	t       *testing.T
	host    string
	home    string
	project string
}

func newJourney(t *testing.T, host string) *journey {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git is not installed: %v", err)
	}
	j := &journey{t: t, host: host, home: realDir(t)}
	t.Setenv("LEGION_HOOK_OFF", "")
	t.Setenv("HOME", j.home)
	t.Setenv("USERPROFILE", j.home)
	t.Setenv("GOMODCACHE", filepath.Join(j.home, "modcache"))
	t.Setenv("GOPATH", "")
	t.Setenv("GOFLAGS", "")
	j.project = testkit.Repo(t, "journey", func(dir string) {
		j.project = dir
		j.git("init", "-q")
		j.write("src/a.go", "package src\n")
		j.write("src/b.go", "package src\n")
		j.write("plan.md", "# Plan\n\n## Slices\n\n| id | goal | files | needs | depends | parallel | verify | criteria | final |\n|---|---|---|---|---|---|---|---|---|\n"+
			"| S1 | first | `src/a.go` | - | START | no | `git --version` | ac1 | no |\n| S2 | second | `src/b.go` | `src/a.go` | S1 | no | `git hash-object src/b.go` | - | yes |\n")
		j.write("go.mod", "module example.test/app\n\ngo 1.24\n\nrequire (\n\tgithub.com/spf13/cobra v1.8.0\n\tgolang.org/x/sync v0.7.0\n)\n")
		j.write(".gitignore", ".legion/\n")
		j.git("add", "-A")
		j.git("commit", "-q", "-m", "start")
	})
	return j
}

func realDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func jsonText(t *testing.T, s string) string {
	t.Helper()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Trim(string(raw), `"`)
}

func (j *journey) git(args ...string) {
	j.t.Helper()
	full := append([]string{"-C", j.project, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
	if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
		j.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (j *journey) write(rel, body string) {
	j.t.Helper()
	full := filepath.Join(j.project, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		j.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		j.t.Fatal(err)
	}
}

func (j *journey) hook(event string, payload map[string]any) string {
	j.t.Helper()
	payload["session_id"] = "journey"
	payload["cwd"] = j.project
	raw, err := json.Marshal(payload)
	if err != nil {
		j.t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := run([]string{"--home", j.home, "--project", j.project, j.host, event}, bytes.NewReader(raw), &out, &diag); code != 0 {
		j.t.Fatalf("%s %s: exit %d: %s", j.host, event, code, diag.String())
	}
	return out.String()
}

func (j *journey) guard(key, value string) {
	j.t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(j.project, ".git", "legion", "state.db")+stateWaits)
	if err != nil {
		j.t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("INSERT INTO guards (key,value,set_by,ts) VALUES (?,?,'test',1) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value); err != nil {
		j.t.Fatal(err)
	}
}

func (j *journey) cli(fn func(*lgtask.Env, []string) int, args ...string) (int, string) {
	j.t.Helper()
	var out, diag bytes.Buffer
	env := lgtask.DefaultEnv(&sqlite.Driver{})
	env.Cwd, env.Home, env.Stdout, env.Stderr = j.project, j.home, &out, &diag
	env.Ladder = ladder.GitEnv{HomeDir: j.home}
	env.Terminal = func() bool { return false }
	code := fn(env, args)
	return code, out.String() + diag.String()
}

func (j *journey) must(fn func(*lgtask.Env, []string) int, args ...string) string {
	j.t.Helper()
	code, out := j.cli(fn, args...)
	if code != 0 {
		j.t.Fatalf("%v: exit %d: %s", args, code, out)
	}
	return out
}

func (j *journey) edit(rel string) string {
	return j.hook("pre_tool", map[string]any{"tool_name": "Edit", "tool_input": map[string]any{
		"file_path": filepath.Join(j.project, filepath.FromSlash(rel)), "old_string": "package src\n", "new_string": "package src\n\nvar x = 1\n"}})
}

func (j *journey) edited(rel, text string) string {
	return j.hook("post_tool", map[string]any{"tool_name": "Edit", "tool_input": map[string]any{
		"file_path": filepath.Join(j.project, filepath.FromSlash(rel)), "old_string": "package src\n", "new_string": text},
		"tool_response": map[string]any{"filePath": rel}})
}

func (j *journey) notes() []string {
	j.t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(j.project, ".git", "legion", "state.db")+stateWaits)
	if err != nil {
		j.t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query("SELECT data_json FROM events WHERE kind = 'cognition' ORDER BY id")
	if err != nil {
		j.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			j.t.Fatal(err)
		}
		out = append(out, raw)
	}
	return out
}

func has(t *testing.T, what, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Fatalf("%s: missing %q in:\n%s", what, want, text)
		}
	}
}

func lacks(t *testing.T, what, text string, bans ...string) {
	t.Helper()
	for _, ban := range bans {
		if strings.Contains(text, ban) {
			t.Fatalf("%s: unexpected %q in:\n%s", what, ban, text)
		}
	}
}

func TestCognitionV1Journey(t *testing.T) {
	for _, host := range []string{"claude", "codex"} {
		t.Run(host, func(t *testing.T) {
			j := newJourney(t, host)
			source := filepath.Join(j.home, "modcache", "github.com", "spf13", "cobra@v1.8.0")
			if err := os.MkdirAll(source, 0o755); err != nil {
				t.Fatal(err)
			}

			lacks(t, "a routine prompt is left alone", j.hook("prompt", map[string]any{"prompt": "list the files in src"}), "legion ground:")
			lacks(t, "a dependency without a version cue is left alone", j.hook("prompt", map[string]any{"prompt": "explain how cobra parses a flag"}), "legion ground:")
			out := j.hook("prompt", map[string]any{"prompt": "Upgrade cobra to the latest release and fix the handlers"})
			has(t, "a named dependency with a version cue is grounded", out, "legion ground: github.com/spf13/cobra v1.8.0 (go.mod); installed source "+jsonText(t, source))
			lacks(t, "once per package per session", j.hook("prompt", map[string]any{"prompt": "Upgrade cobra to the latest release"}), "legion ground:")

			j.must(lgtask.RunTask, "new", "work", "--accept", "it holds :: true")
			j.must(lgtask.RunGuard, "plan", "plan.md")

			has(t, "a waiting slice's file is noted with its prerequisite", j.edit("src/b.go"), "belongs to slice S2", "S1 (ready; legion verify --slice S1, which runs `git --version`)", "Ready now: S1")
			lacks(t, "a ready slice's file is editable", j.edit("src/a.go"), "belongs to slice")
			lacks(t, "a path no slice covers behaves as before", j.edit("README.md"), "belongs to slice")
			if code, out := j.cli(lgtask.RunVerify, "--slice", "S2"); code == 0 || !strings.Contains(out, "S1 has no current pass") {
				t.Fatalf("a waiting slice's entry is not recorded as proof: %d %s", code, out)
			}

			j.write("src/b.go", "package src\n\nvar viaShell = 1\n")
			out = j.hook("stop", map[string]any{"last_assistant_message": "I could not verify this change; the checks were not run."})
			has(t, "a shell edit to a waiting slice's file is noted at the stop", out,
				"Changed out of plan order", "`src/b.go` (slice S2, which waits for S1)")
			lacks(t, "and the turn is not reopened", out, `"decision":"block"`)
			j.write("src/b.go", "package src\n")

			has(t, "the prerequisite is verified", j.must(lgtask.RunVerify, "--slice", "S1"), "slice S1: pass", "ready now: S2")
			lacks(t, "the dependent opens when its prerequisite is proven", j.edit("src/b.go"), "belongs to slice")
			if host == "claude" {
				j.hook("post_tool", map[string]any{"hook_event_name": "PostToolUseFailure", "tool_name": "Edit", "tool_use_id": "failed-edit", "error": "String to replace not found in file.",
					"tool_input": map[string]any{"file_path": filepath.Join(j.project, "src", "a.go"), "old_string": "nothing", "new_string": "import \"golang.org/x/sync/errgroup\"\n"}})
				lacks(t, "an edit that failed changed nothing, so it unproves nothing", j.edit("src/b.go"), "belongs to slice")
			}
			j.write("src/a.go", "package src\n\nvar x = 1\n")
			j.edited("src/a.go", "package src\n\nvar x = 1\n")
			has(t, "an edit to a proven slice's file unproves it at once", j.edit("src/b.go"), "belongs to slice S2")
			j.must(lgtask.RunVerify, "--slice", "S1")
			lacks(t, "and its dependent opens again when it is verified again", j.edit("src/b.go"), "belongs to slice")

			j.hook("prompt", map[string]any{"prompt": "now wire the worker pool"})
			out = j.edited("src/a.go", "package src\n\nimport \"golang.org/x/sync/errgroup\"\n\nvar g errgroup.Group\n")
			has(t, "a newly imported dependency is grounded, and a source that is not on disk is not claimed", out,
				"legion ground: golang.org/x/sync v0.7.0 (go.mod); its source is not installed on this machine")
			lacks(t, "an import of a package already grounded is left alone", j.edited("src/b.go", "package src\n\nimport \"github.com/spf13/cobra\"\n"), "legion ground:")

			if host == "claude" {
				failed := func(id, text string) string {
					return j.hook("post_tool_batch", map[string]any{"tool_calls": []map[string]any{{
						"tool_name": "Bash", "tool_input": map[string]any{"command": "go build ./..."}, "tool_use_id": id, "tool_response": text}}})
				}
				lacks(t, "an undefined symbol in the repository's own code is left alone", failed("toolu_own", "Exit code 1\n./src/a.go:9:2: undefined: helper"), "legion ground:")
				out = failed("toolu_api", "Exit code 1\n./src/a.go:12:9: undefined: cobra.NewCommand")
				has(t, "an API-shaped failure that names a dependency is grounded with the symbol", out,
					"legion ground: github.com/spf13/cobra v1.8.0 (go.mod)", "The failure names cobra.NewCommand", "a possible cause, not a diagnosis")
				lacks(t, "once per package and signature per turn", failed("toolu_api2", "Exit code 1\n./src/a.go:12:9: undefined: cobra.NewCommand"), "legion ground:")
				j.hook("post_tool_batch", map[string]any{"tool_calls": []map[string]any{{
					"tool_name": "Read", "tool_input": map[string]any{"file_path": filepath.Join(source, "command.go")}, "tool_use_id": "toolu_read", "tool_response": "package cobra"}}})
			}

			j.hook("pre_compact", map[string]any{"trigger": "auto"})
			handoffs, _ := filepath.Glob(filepath.Join(j.project, ".legion", "handoff", "*.md"))
			if len(handoffs) == 0 {
				t.Fatal("compaction must leave a snapshot")
			}
			snapshot, _ := os.ReadFile(handoffs[len(handoffs)-1])
			has(t, "the snapshot carries what is open", string(snapshot), "## Open at compaction", "unproven criteria: ac1 \"it holds\"",
				"plan `plan.md` slices: ready: S1; waiting: S2", "no lookup followed: legion ground: golang.org/x/sync v0.7.0")
			if host == "claude" {
				if out := j.hook("post_compact", map[string]any{"trigger": "auto"}); out != "" {
					t.Fatalf("Claude Code rejects output on PostCompact, so none is written: %s", out)
				}
				has(t, "the session after compaction is told what is open", j.hook("session_start", map[string]any{"source": "compact"}), "context was just compacted", "unproven criteria: ac1", "plan `plan.md` slices: ready: S1; waiting: S2")
				lacks(t, "a grounding line a lookup followed is not carried", string(snapshot), "no lookup followed: legion ground: github.com/spf13/cobra")
			}

			notes := strings.Join(j.notes(), "\n")
			has(t, "every intervention is one logged row", notes,
				`{"handler":"ground","type":"retrieve","trigger":"prompt","package":"github.com/spf13/cobra","version":"v1.8.0"}`,
				`{"handler":"edit_guard","type":"check","trigger":"waiting_slice","slice":"S2","plan":"`,
				`{"handler":"stop_verify","type":"check","trigger":"waiting_slice_changed","slice":"S2","plan":"`,
				`"trigger":"import","package":"golang.org/x/sync","version":"v0.7.0"`)
			if host == "claude" {
				has(t, "what followed is recorded from later events", notes, `"trigger":"api_failure","package":"github.com/spf13/cobra"`, `"outcome":"lookup"`)
			}
			lacks(t, "no prompt text, file content or output is logged", notes, "Upgrade", "handlers", "var x", "undefined:")
		})
	}
}

func TestFailureFeedbackNamesTheFactsOnTheThirdSameFailure(t *testing.T) {
	j := newJourney(t, "claude")
	j.hook("prompt", map[string]any{"prompt": "make the build pass"})
	const command = "make check"
	const text = "Exit code 2\nError: cannot find module parser"
	var messages []string
	note := func(out string) {
		if strings.Contains(out, "legion loop-guard:") {
			messages = append(messages, out)
		}
	}
	failed := func(id string) {
		note(j.hook("post_tool", map[string]any{"hook_event_name": "PostToolUseFailure", "tool_name": "Bash", "tool_input": map[string]any{"command": command},
			"tool_use_id": id, "error": text, "is_interrupt": false}))
		note(j.hook("post_tool_batch", map[string]any{"tool_calls": []map[string]any{{
			"tool_name": "Bash", "tool_input": map[string]any{"command": command}, "tool_use_id": id, "tool_response": text}}}))
	}
	edited := func(id, rel string) {
		note(j.hook("post_tool_batch", map[string]any{"tool_calls": []map[string]any{{
			"tool_name": "Edit", "tool_input": map[string]any{"file_path": filepath.Join(j.project, filepath.FromSlash(rel)), "old_string": "a", "new_string": "b"},
			"tool_use_id": id, "tool_response": map[string]any{"filePath": rel}}}}))
	}
	failed("toolu_1")
	edited("toolu_e1", "src/a.go")
	failed("toolu_2")
	if len(messages) != 0 {
		t.Fatalf("two failures are below the threshold: %q", messages)
	}
	edited("toolu_e2", "src/b.go")
	failed("toolu_3")
	if len(messages) != 1 {
		t.Fatalf("one failed call is one record and the third failure is one message, got %d: %q", len(messages), messages)
	}
	for _, want := range []string{"3 attempts in this turn hit the same failure (error signature ", "Command: make check.", "Edited between them: src/a.go, src/b.go."} {
		if !strings.Contains(messages[0], want) {
			t.Fatalf("missing %q in %s", want, messages[0])
		}
	}
	if strings.Contains(messages[0], "shared assumption") {
		t.Fatalf("the message states facts only: %s", messages[0])
	}

	quiet := newJourney(t, "claude")
	quiet.hook("prompt", map[string]any{"prompt": "make the build pass"})
	for i := 0; i < 4; i++ {
		out := quiet.hook("post_tool", map[string]any{"hook_event_name": "PostToolUseFailure", "tool_name": "Bash", "tool_input": map[string]any{"command": "sleep 99"},
			"tool_use_id": "toolu_i" + string(rune('a'+i)), "error": "Exit code 130\nError: interrupted", "is_interrupt": true})
		out += quiet.hook("post_tool_batch", map[string]any{"tool_calls": []map[string]any{{
			"tool_name": "Bash", "tool_input": map[string]any{"command": "sleep 99"}, "tool_use_id": "toolu_i" + string(rune('a'+i)),
			"tool_response": map[string]any{"stdout": "", "stderr": "Error: interrupted", "interrupted": true}}}})
		if strings.Contains(out, "legion loop-guard:") {
			t.Fatalf("an interrupted call is not a failure and gets no message: %s", out)
		}
	}
}

func TestFailingSubmissionIsRecordedAsFailed(t *testing.T) {
	j := newJourney(t, "claude")
	j.write(".legion/config.json", `{"run_halt": {"submit": [{"match": "^sh \\./submit\\.sh", "kind": "probe"}]}}`)
	j.write("submit.sh", "#!/bin/sh\necho 'rustright-result {\"requestId\":\"req-1\",\"exit\":3,\"signal\":null}'\nexit 3\n")
	j.git("add", "-A")
	j.git("commit", "-q", "-m", "submit script")
	command := "sh ./submit.sh"
	gitOut := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", j.project}, args...)...).Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	commit := gitOut("rev-parse", "HEAD")
	common := gitOut("rev-parse", "--git-common-dir")
	if !filepath.IsAbs(common) {
		common = filepath.Join(j.project, common)
	}
	repoKey, err := state.RepoKey(state.HostPlatform(), common)
	if err != nil {
		t.Fatal(err)
	}
	j.hook("prompt", map[string]any{"prompt": "run the probe"})
	db, err := sql.Open("sqlite", filepath.Join(j.project, ".git", "legion", "state.db")+stateWaits)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("INSERT INTO run_records (type, repo_key, kind, commit_sha, purpose, status, created_at) VALUES ('intent', ?, 'probe', ?, 'compile', 'open', 1)", repoKey, commit); err != nil {
		t.Fatal(err)
	}
	if out := j.hook("pre_tool", map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": command}}); strings.Contains(out, "deny") {
		t.Fatalf("the submission is allowed with an intent: %s", out)
	}
	if out, err := exec.Command("sh", filepath.Join(j.project, "submit.sh")).Output(); err == nil || !strings.Contains(string(out), "rustright-result") {
		t.Fatalf("the script prints its result line and exits non-zero: %q %v", out, err)
	}
	j.hook("post_tool", map[string]any{"hook_event_name": "PostToolUseFailure", "tool_name": "Bash", "tool_input": map[string]any{"command": command},
		"tool_use_id": "toolu_s1", "error": "Exit code 3\nrustright-result {\"requestId\":\"req-1\",\"exit\":3,\"signal\":null}", "is_interrupt": false})
	var status, outcome string
	var exit int
	if err := db.QueryRow("SELECT status, outcome, exit_code FROM runs WHERE kind = 'probe'").Scan(&status, &outcome, &exit); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || outcome != "code-failure" || exit != 3 {
		t.Fatalf("a failing submission is recorded failed: %s %s %d", status, outcome, exit)
	}
}

func TestCognitionCanBeTurnedOff(t *testing.T) {
	j := newJourney(t, "claude")
	j.must(lgtask.RunTask, "new", "work", "--accept", "it holds :: true")
	j.must(lgtask.RunGuard, "plan", "plan.md")
	j.write(".legion/config.json", `{"cognition": {"enabled": false}}`)
	lacks(t, "cognition.enabled false silences grounding", j.hook("prompt", map[string]any{"prompt": "Upgrade cobra to the latest release"}), "legion ground:")
	lacks(t, "and lifts the plan-order refusal", j.edit("src/b.go"), "belongs to slice")
}
