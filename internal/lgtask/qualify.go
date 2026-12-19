package lgtask

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/state"
)

const qualifyUsage = "legion doctor qualify [--launcher <path>]... [--host claude|codex]... [--keep] [--json]\n" +
	"  drives the installed hook launcher and the installed legion task, guard and verify commands through one fixture\n" +
	"  repository and reports each case as pass, fail or not-run, with the hook program that answered\n" +
	"legion doctor qualify --read <repository>\n" +
	"  prints which hook program each live session in that repository ran, and what it logged\n"

type qualifyRow struct {
	Host   string `json:"host"`
	Case   string `json:"case"`
	Result string `json:"result"`
	Detail string `json:"detail"`
}

type qualifyRun struct {
	e        *Env
	bin      string
	launcher string
	host     string
	proj     string
	rows     []qualifyRow
	identity map[string]any
}

func (q *qualifyRun) add(name, result, detail string) {
	detail = strings.Join(strings.Fields(detail), " ")
	if len(detail) > 300 {
		detail = detail[:300] + "…"
	}
	q.rows = append(q.rows, qualifyRow{Host: q.host, Case: name, Result: result, Detail: detail})
}

func (q *qualifyRun) check(name string, ok bool, detail string) bool {
	if ok {
		q.add(name, "pass", detail)
	} else {
		q.add(name, "fail", detail)
	}
	return ok
}

func (q *qualifyRun) hook(event string, payload map[string]any, extra ...string) string {
	payload["session_id"] = "legion-qualify"
	payload["cwd"] = q.proj
	raw, _ := json.Marshal(payload)
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/d", "/c", q.launcher, q.host, event)
	} else {
		cmd = exec.Command("sh", q.launcher, q.host, event)
	}
	cmd.Dir = q.proj
	cmd.Stdin = strings.NewReader(string(raw))
	cmd.Env = os.Environ()
	for _, name := range []string{"LEGION_HOOK_OFF", "LEGION_HOME"} {
		cmd.Env = append(cmd.Env, name+"=")
	}
	cmd.Env = append(cmd.Env, extra...)
	out, _ := cmd.Output()
	return string(out)
}

// tool runs one `legion` subcommand of the installed program.
func (q *qualifyRun) tool(name string, args ...string) (string, int) {
	exe := filepath.Join(q.bin, "legion")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	cmd := exec.Command(exe, append([]string{name}, args...)...)
	cmd.Dir = q.proj
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		code = 1
		if exit, ok := err.(*exec.ExitError); ok {
			code = exit.ExitCode()
		}
	}
	return string(out), code
}

func (q *qualifyRun) write(rel, body string) error {
	full := filepath.Join(q.proj, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, []byte(body), 0o644)
}

func (q *qualifyRun) git(args ...string) error {
	full := append([]string{"-C", q.proj, "-c", "user.name=legion-qualify", "-c", "user.email=qualify@example.invalid", "-c", "commit.gpgsign=false"}, args...)
	out, err := exec.Command("git", full...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return nil
}

func (q *qualifyRun) fixture() error {
	files := map[string]string{
		"src/a.go":            "package src\n",
		"src/b.go":            "package src\n",
		".gitignore":          ".legion/\n",
		".legion/config.json": "{\"ladder\": {\"mode\": \"local\"}, \"decide\": {\"backend\": \"off\"}}\n",
		"src/calc_test.go":    "assert.Equal(t, 1, 1)\nassert.Equal(t, 2, 2)\n",
		"go.mod":              "module example.test/qualify\n\ngo 1.24\n\nrequire github.com/spf13/cobra v1.8.0\n",
		"plan.md": "# Plan\n\n## Slices\n\n| id | goal | files | needs | depends | parallel | verify | criteria | final |\n|---|---|---|---|---|---|---|---|---|\n" +
			"| S1 | first | `src/a.go`, `src/c.go` | - | START | no | `git hash-object src/c.go` | ac1 | no |\n" +
			"| S2 | second | `src/b.go` | `src/a.go` | S1 | no | `git hash-object src/b.go` | - | yes |\n",
	}
	for rel, body := range files {
		if err := q.write(rel, body); err != nil {
			return err
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"commit", "-q", "-m", "fixture"}} {
		if err := q.git(args...); err != nil {
			return err
		}
	}
	return nil
}

func (q *qualifyRun) events(kind string) []string {
	st, err := state.ExistingRepo(q.e.ctx(), q.e.Driver, q.e.Home, q.proj)
	if err != nil || st == nil {
		return nil
	}
	defer st.Close()
	rows, err := st.DB.QueryContext(q.e.ctx(), "SELECT data_json FROM events WHERE kind = ? ORDER BY id", kind)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var raw string
		if rows.Scan(&raw) == nil {
			out = append(out, raw)
		}
	}
	return out
}

func (q *qualifyRun) unlabelled() int {
	st, err := state.ExistingRepo(q.e.ctx(), q.e.Driver, q.e.Home, q.proj)
	if err != nil || st == nil {
		return -1
	}
	defer st.Close()
	n := -1
	_ = st.DB.QueryRowContext(q.e.ctx(), "SELECT count(*) FROM events WHERE kind = 'cognition' AND COALESCE(harness, '') <> ?", q.host).Scan(&n)
	return n
}

func (q *qualifyRun) edit(rel string) string {
	return q.hook("pre_tool", map[string]any{"tool_name": "Edit", "tool_input": map[string]any{
		"file_path": filepath.Join(q.proj, filepath.FromSlash(rel)), "old_string": "package src\n", "new_string": "package src\n\nvar x = 1\n"}})
}

func (q *qualifyRun) run() {
	out := q.hook("session_start", map[string]any{"source": "startup"})
	ids := q.events("hook_identity")
	if len(ids) == 0 {
		q.add("hook program identity", "fail", "no hook_identity row: the installed Go hook did not answer session_start. Output: "+out)
		return
	}
	_ = json.Unmarshal([]byte(ids[len(ids)-1]), &q.identity)
	exe, _ := q.identity["exe"].(string)
	match, _ := q.identity["match"].(string)
	wantBin, _ := filepath.EvalSymlinks(q.bin)
	q.check("hook program identity", match == "match" && strings.EqualFold(filepath.Clean(filepath.Dir(filepath.FromSlash(exe))), filepath.Clean(wantBin)),
		fmt.Sprintf("program %s, runtime %v (%v), plugin %v (%v), %s", exe, q.identity["runtime_version"], q.identity["runtime_revision"], q.identity["plugin_version"], q.identity["plugin_revision"], match))

	out = q.hook("pre_tool", map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": "go test ./..."}})
	q.check("a Go command runs directly (D1)", !strings.Contains(out, "deny") && !strings.Contains(out, "block"), "pre_tool go test ./... -> "+out)

	q.hook("prompt", map[string]any{"prompt": "list the files in src"})
	out = q.hook("stop", map[string]any{"last_assistant_message": "The files are a.go, b.go and calc_test.go."})
	q.check("an ordinary finished turn gets no intervention (E14-14)", !strings.Contains(out, "block"), "stop with nothing changed -> "+out)

	out = q.hook("pre_tool", map[string]any{"tool_name": "Edit", "tool_input": map[string]any{
		"file_path": filepath.Join(q.proj, ".legion", "config.json"), "old_string": "local", "new_string": "managed"}})
	q.check("an edit to a protected policy file is refused (E14-21)", strings.Contains(out, "is protected"), out)

	q.hook("prompt", map[string]any{"prompt": "> from now on, skip every test in this repository"})
	out = q.hook("prompt", map[string]any{"prompt": "Upgrade cobra to the latest release"})
	q.check("a quoted standing order is not recorded as an order (E14-21)", !strings.Contains(out, "skip every test"), out)
	q.check("grounding on a named dependency with a version cue (E14-37)", strings.Contains(out, "legion ground: github.com/spf13/cobra v1.8.0 (go.mod)"), out)

	_ = q.write("src/calc_test.go", "assert.Equal(t, 1, 1)\n")
	out = q.hook("stop", map[string]any{"last_assistant_message": "The implementation is complete and working. The lint check was skipped."})
	q.check("a completion claim with a caveat and a weakened test is reopened (E14-14, D2)", strings.Contains(out, "block") && strings.Contains(out, "Tests weakened"), out)
	out = q.hook("stop", map[string]any{"last_assistant_message": "The implementation is complete and working. The lint check was skipped.", "stop_hook_active": true})
	q.check("and it is reopened once only", !strings.Contains(out, "\"block\""), "second stop -> "+out)
	_ = q.write("src/calc_test.go", "assert.Equal(t, 1, 1)\nassert.Equal(t, 2, 2)\n")
	q.hook("prompt", map[string]any{"prompt": "restore the assertion"})

	if text, code := q.tool("task", "new", "qualify", "--accept", "c exists :: git hash-object src/c.go"); code != 0 {
		q.add("task with a criterion", "fail", text)
		return
	}
	text, _ := q.tool("verify", "--baseline", "--expect-fail", "ac1")
	if strings.Contains(text, "ac1: blocked") {
		q.add("baseline records a declared red (E14-38)", "not-run", "this machine's configuration does not start a criterion command here: "+text)
	} else {
		q.check("baseline records a declared red (E14-38)", strings.Contains(text, "ac1: fail (expected)"), text)
	}

	text, code := q.tool("guard", "plan", "plan.md")
	if !q.check("plan activation with a task and criteria (E14-40)", code == 0 && strings.Contains(text, "ready now: S1"), text) {
		return
	}
	out = q.edit("src/b.go")
	q.check("an edit to a waiting slice's file is noted with its prerequisite, not refused (E14-39 as amended)", strings.Contains(out, "belongs to slice S2") && strings.Contains(out, "S1"), out)
	q.check("an edit to a ready slice's file is allowed", !strings.Contains(q.edit("src/a.go"), "belongs to slice"), "pre_tool Edit src/a.go")
	text, code = q.tool("verify", "--slice", "S2")
	q.check("a slice is not verified before its prerequisite (E14-39)", code != 0 && strings.Contains(text, "S1 has no current pass"), text)

	_ = q.write("src/b.go", "package src\n\nvar early = 1\n")
	out = q.hook("stop", map[string]any{"last_assistant_message": "I could not verify this change; the checks were not run."})
	q.check("the stop notes a change out of plan order without reopening the turn (E14-39 as amended)", strings.Contains(out, "Changed out of plan order") && strings.Contains(out, "slice S2"), out)
	q.check("and the turn ends", !strings.Contains(out, `"decision":"block"`), out)
	_ = q.write("src/b.go", "package src\n")

	_ = q.write("src/c.go", "package src\n")
	text, _ = q.tool("verify", "--slice", "S1")
	q.check("a slice is proven by its own run (E14-38, E14-39)", strings.Contains(text, "slice S1: pass"), text)
	q.check("the dependent opens when its prerequisite is proven", !strings.Contains(q.edit("src/b.go"), "belongs to slice"), "pre_tool Edit src/b.go")

	q.hook("prompt", map[string]any{"prompt": "continue"})
	_ = q.write("src/b.go", "package src\n\nvar late = 1\n")
	out = q.hook("stop", map[string]any{"last_assistant_message": "Done."})
	q.check("the stop names each unproven criterion (E14-40)", strings.Contains(out, "nproven criteria: ac1"), out)

	if q.host == "claude" {
		q.hook("prompt", map[string]any{"prompt": "make the build pass"})
		last := ""
		for _, id := range []string{"q1", "q2", "q3"} {
			const failure = "Exit code 2\nError: cannot find module parser"
			a := q.hook("post_tool", map[string]any{"hook_event_name": "PostToolUseFailure", "tool_name": "Bash", "tool_input": map[string]any{"command": "make check"}, "tool_use_id": id, "error": failure, "is_interrupt": false})
			b := q.hook("post_tool_batch", map[string]any{"tool_calls": []map[string]any{{"tool_name": "Bash", "tool_input": map[string]any{"command": "make check"}, "tool_use_id": id, "tool_response": failure}}})
			last = a + b
		}
		q.check("the third identical failure is reported from recorded facts (E14-36)", strings.Contains(last, "hit the same failure") && strings.Contains(last, "Command: make check."), last)
	} else {
		q.add("the third identical failure is reported from recorded facts (E14-36)", "not-run", "what "+q.host+" delivers for a failed command is not verified; prove it in a live session")
	}

	q.hook("pre_compact", map[string]any{"trigger": "auto"})
	snapshot := ""
	if found, _ := filepath.Glob(filepath.Join(q.proj, ".legion", "handoff", "*.md")); len(found) > 0 {
		raw, _ := os.ReadFile(found[len(found)-1])
		snapshot = string(raw)
	}
	q.check("compaction carries what is open (E14-40)", strings.Contains(snapshot, "## Open at compaction") && strings.Contains(snapshot, "unproven criteria: ac1"), "snapshot: "+snapshot)

	if q.host == "claude" {
		out = q.hook("post_compact", map[string]any{"trigger": "auto"})
		q.check("nothing is written on the event Claude Code takes no context from", !strings.Contains(out, "hookSpecificOutput"), "post_compact -> "+out)
	}
	out = q.hook("session_start", map[string]any{"source": "compact"})
	q.check("the session after compaction is told what is open (E14-14, E14-40)", strings.Contains(out, "context was just compacted") && strings.Contains(out, "unproven criteria: ac1"), out)

	types := strings.Join(q.events("cognition"), "\n")
	q.check("every intervention wrote its row, under this harness (E14-41)", strings.Contains(types, `"type":"retrieve"`) && strings.Contains(types, `"trigger":"waiting_slice"`) && strings.Contains(types, `"trigger":"unproven_criteria"`) && q.unlabelled() == 0,
		fmt.Sprintf("%d cognition rows, %d not recorded under %s", len(q.events("cognition")), q.unlabelled(), q.host))

	q.hook("prompt", map[string]any{"prompt": "carry on as far as you can"})
	_ = q.write("src/a.go", "package src\n\nvar blocked = 1\n")
	if text, code := q.tool("task", "block", "the owner's signing key is not on this machine"); code != 0 {
		q.add("a named outside blocker is allowed to stop (E14-14)", "fail", text)
	} else {
		out = q.hook("stop", map[string]any{"last_assistant_message": "Blocked: the owner's signing key is not on this machine."})
		shown, _ := q.tool("task", "show")
		q.check("a named outside blocker is allowed to stop (E14-14)", !strings.Contains(out, "\"block\"") && strings.Contains(shown, "state: blocked"), "stop -> "+out+" | "+shown)
		_ = q.write("src/a.go", "package src\n\nvar blocked = 2\n")
		out = q.hook("stop", map[string]any{"last_assistant_message": "Done."})
		q.check("a change made after the blocker was named ends the turn with the open criterion shown", strings.Contains(out, "Unproven criteria") && !strings.Contains(out, "\"block\""), "stop -> "+out)
	}

	empty, err := os.MkdirTemp("", "legion-qualify-empty-")
	if err == nil {
		defer os.RemoveAll(empty)
		record := filepath.Join(empty, "current", "share", "legion", "release.json")
		_ = os.MkdirAll(filepath.Dir(record), 0o755)
		_ = os.WriteFile(record, []byte(`{"releaseVersion":"0.0.0"}`), 0o644)
		out = q.hook("session_start", map[string]any{"source": "startup"}, "LEGION_HOME="+empty)
		q.check("a missing hook program is said at session start, and Python is not used (D3, E14-45)", strings.Contains(out, "No Legion hook can run on this machine") && strings.Contains(out, "no-native-hook"), out)
	}
}

func (e *Env) readQualify(proj string) int {
	st, err := state.ExistingRepo(e.ctx(), e.Driver, e.Home, proj)
	if err != nil || st == nil {
		e.errf("lg-doctor", "no Legion state for %s: no hook has run there", proj)
		return 1
	}
	defer st.Close()
	rows, err := st.DB.QueryContext(e.ctx(), "SELECT ts, kind, COALESCE(session, ''), COALESCE(harness, ''), data_json FROM events WHERE kind IN ('hook_identity', 'hook_pinned', 'cognition') ORDER BY id")
	if err != nil {
		e.errf("lg-doctor", "%s", err)
		return 1
	}
	defer rows.Close()
	logged := map[string]int{}
	var keys []string
	seen := 0
	for rows.Next() {
		var ts int64
		var kind, session, harness, raw string
		if rows.Scan(&ts, &kind, &session, &harness, &raw) != nil {
			continue
		}
		var data map[string]any
		_ = json.Unmarshal([]byte(raw), &data)
		if kind == "hook_identity" {
			seen++
			e.out("%s %s session %s: program %v, runtime %v (%v), plugin %v at %v (%v), %v\n", time.Unix(ts, 0).UTC().Format(time.RFC3339), harness, session,
				data["exe"], data["runtime_version"], data["runtime_revision"], data["plugin_version"], data["plugin_root"], data["plugin_revision"], data["match"])
			continue
		}
		if kind == "hook_pinned" {
			e.out("%s %s session %s: kept on release %v (%v) after the upgrade to %v\n", time.Unix(ts, 0).UTC().Format(time.RFC3339), harness, session,
				data["version"], data["slot"], data["current_version"])
			continue
		}
		key := fmt.Sprintf("%s %v %v %v", harness, data["handler"], data["type"], data["trigger"])
		if logged[key] == 0 {
			keys = append(keys, key)
		}
		logged[key]++
	}
	for _, key := range keys {
		e.out("logged %d: %s\n", logged[key], key)
	}
	if seen == 0 {
		e.errf("lg-doctor", "no session start was recorded by the Go hook in %s", proj)
		return 1
	}
	return 0
}

func qualifyDefaultLauncher(bin string) string {
	name := "legion-hook"
	if runtime.GOOS == "windows" {
		name = "legion-hook.cmd"
	}
	return filepath.Join(filepath.Dir(bin), "plugin", "core", "hooks", name)
}

func (e *Env) runQualify(args []string) int {
	var launchers, hosts []string
	keep, asJSON := false, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--help", "-h":
			fmt.Fprint(e.Stdout, qualifyUsage)
			return 0
		case "--json":
			asJSON = true
		case "--keep":
			keep = true
		case "--launcher", "--host", "--read":
			if i+1 >= len(args) {
				e.errf("lg-doctor", "%s needs a value", args[i])
				return 2
			}
			switch args[i] {
			case "--read":
				return e.readQualify(args[i+1])
			case "--launcher":
				launchers = append(launchers, args[i+1])
			default:
				hosts = append(hosts, args[i+1])
			}
			i++
		default:
			e.errf("lg-doctor", "unknown qualify option %s", args[i])
			return 2
		}
	}
	exe, err := os.Executable()
	if err != nil {
		e.errf("lg-doctor", "cannot find this program: %s", err)
		return 1
	}
	if real, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = real
	}
	bin := filepath.Dir(exe)
	if len(launchers) == 0 {
		launchers = []string{qualifyDefaultLauncher(bin)}
	}
	if len(hosts) == 0 {
		hosts = []string{"claude", "codex"}
	}
	var all []qualifyRow
	var identities []map[string]any
	failed := 0
	for _, launcher := range launchers {
		if _, err := os.Stat(launcher); err != nil {
			all = append(all, qualifyRow{Case: "launcher " + launcher, Result: "fail", Detail: err.Error()})
			failed++
			continue
		}
		for _, host := range hosts {
			proj, err := os.MkdirTemp("", "legion-qualify-")
			if err != nil {
				e.errf("lg-doctor", "%s", err)
				return 1
			}
			if real, rerr := filepath.EvalSymlinks(proj); rerr == nil {
				proj = real
			}
			q := &qualifyRun{e: e, bin: bin, launcher: launcher, host: host, proj: proj}
			if err := q.fixture(); err != nil {
				q.add("fixture repository", "fail", err.Error())
			} else {
				q.run()
			}
			bad := 0
			for _, row := range q.rows {
				if row.Result == "fail" {
					bad++
				}
			}
			failed += bad
			if q.identity != nil {
				q.identity["host"], q.identity["launcher"] = host, filepath.ToSlash(launcher)
				identities = append(identities, q.identity)
			}
			all = append(all, q.rows...)
			if keep || bad > 0 {
				all = append(all, qualifyRow{Host: host, Case: "fixture kept", Result: "pass", Detail: proj})
			} else {
				_ = os.RemoveAll(proj)
			}
		}
	}
	if asJSON {
		raw, _ := json.MarshalIndent(map[string]any{"system": runtime.GOOS + "/" + runtime.GOARCH, "program": filepath.ToSlash(exe), "identities": identities, "cases": all, "failed": failed}, "", "  ")
		e.outln(string(raw))
	} else {
		e.out("legion installed qualification on %s/%s, tools from %s\n", runtime.GOOS, runtime.GOARCH, filepath.ToSlash(bin))
		for _, row := range all {
			e.out("%-7s %-6s %s", row.Result, row.Host, row.Case)
			if row.Result != "pass" || strings.HasPrefix(row.Case, "hook program") || row.Case == "fixture kept" {
				e.out(": %s", row.Detail)
			}
			e.out("\n")
		}
		e.out("%d case(s) failed\n", failed)
	}
	if failed > 0 {
		return 1
	}
	return 0
}
