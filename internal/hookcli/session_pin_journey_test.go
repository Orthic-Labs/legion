package hookcli

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/hooks"
)

type pinJourney struct {
	t       *testing.T
	root    string
	home    string
	project string
	built   string
	exe     string
}

func newPinJourney(t *testing.T) *pinJourney {
	t.Helper()
	for _, tool := range []string{"git", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed: %v", tool, err)
		}
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	j := &pinJourney{t: t, root: filepath.Join(base, "Legion"), home: filepath.Join(base, "home"), project: filepath.Join(base, "project"), exe: "legion"}
	if runtime.GOOS == "windows" {
		j.exe = "legion.exe"
	}
	j.built = filepath.Join(base, "built", j.exe)
	for _, dir := range []string{j.home, j.project} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("go", "build", "-o", j.built, "../../cmd/legion").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "start"}} {
		if out, err := exec.Command("git", append([]string{"-C", j.project}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return j
}

func (j *pinJourney) release(slot, version, digest string, schema int) {
	j.t.Helper()
	dir := filepath.Join(j.root, slot)
	identity, _ := json.Marshal(map[string]any{"releaseVersion": version, "sourceRevision": "", "stateSchemaVersion": schema, "runtime": map[string]any{"sha256": digest}, "declarativeAssetsSha256": "assets-" + version})
	plugin, _ := json.Marshal(map[string]any{"schemaVersion": 1, "releaseVersion": version})
	program, err := os.ReadFile(j.built)
	if err != nil {
		j.t.Fatal(err)
	}
	files := map[string][]byte{
		filepath.Join(dir, "share", "legion", "release.json"):  identity,
		filepath.Join(dir, "plugin", hooks.PluginIdentityFile): plugin,
		filepath.Join(dir, "bin", j.exe):                       program,
	}
	for path, body := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			j.t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0o755); err != nil {
			j.t.Fatal(err)
		}
	}
}

func (j *pinJourney) fire(session, event, source string) {
	j.t.Helper()
	payload := map[string]any{"session_id": session, "cwd": j.project}
	switch event {
	case "session_start":
		payload["hook_event_name"] = "SessionStart"
		payload["source"] = source
	case "pre_tool":
		payload["hook_event_name"] = "PreToolUse"
		payload["tool_name"] = "Bash"
		payload["tool_input"] = map[string]any{"command": "true"}
	default:
		payload["hook_event_name"] = "UserPromptSubmit"
		payload["prompt"] = "carry on"
	}
	raw, _ := json.Marshal(payload)
	cmd := exec.Command(filepath.Join(j.root, "current", "bin", j.exe), "hook", "--home", j.home, "claude", event)
	cmd.Dir = j.project
	cmd.Stdin = bytes.NewReader(raw)
	cmd.Env = append(os.Environ(), "HOME="+j.home, "USERPROFILE="+j.home, hooks.PluginRootEnv+"="+filepath.Join(j.root, "current", "plugin"))
	var diag strings.Builder
	cmd.Stderr = &diag
	if err := cmd.Run(); err != nil {
		j.t.Fatalf("%s %s for %s: %v\n%s", event, source, session, err, diag.String())
	}
}

func (j *pinJourney) rows(kind, session string) []string {
	j.t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(j.project, ".git", "legion", "state.db")+stateWaits)
	if err != nil {
		j.t.Fatal(err)
	}
	defer db.Close()
	found, err := db.Query("SELECT data_json FROM events WHERE kind = ? AND session = ? ORDER BY id", kind, session)
	if err != nil {
		j.t.Fatal(err)
	}
	defer found.Close()
	var out []string
	for found.Next() {
		var raw string
		if err := found.Scan(&raw); err != nil {
			j.t.Fatal(err)
		}
		out = append(out, raw)
	}
	return out
}

func (j *pinJourney) lastIdentity(session string) hooks.HookIdentity {
	j.t.Helper()
	rows := j.rows("hook_identity", session)
	if len(rows) == 0 {
		j.t.Fatalf("no hook_identity row for %s", session)
	}
	var id hooks.HookIdentity
	if err := json.Unmarshal([]byte(rows[len(rows)-1]), &id); err != nil {
		j.t.Fatal(err)
	}
	return id
}

func TestARunningTurnKeepsItsReleaseAndTheNextPromptMovesTheSession(t *testing.T) {
	j := newPinJourney(t)
	j.release("current", "1.0.11", "aaaa", 1)
	j.fire("before", "session_start", "startup")
	if id := j.lastIdentity("before"); id.RuntimeVersion != "1.0.11" || id.RuntimeSHA256 != "aaaa" {
		t.Fatalf("the first session start recorded %+v", id)
	}

	if err := os.Rename(filepath.Join(j.root, "current"), filepath.Join(j.root, "previous")); err != nil {
		t.Fatal(err)
	}
	j.release("current", "1.0.12", "bbbb", 1)

	j.fire("before", "pre_tool", "")
	pinned := j.rows("hook_pinned", "before")
	if len(pinned) != 1 || !strings.Contains(pinned[0], `"slot":"previous"`) || !strings.Contains(pinned[0], `"version":"1.0.11"`) || !strings.Contains(pinned[0], `"current_version":"1.0.12"`) {
		t.Fatalf("hook_pinned rows = %v", pinned)
	}
	if id := j.lastIdentity("before"); id.RuntimeVersion != "1.0.11" {
		t.Fatalf("the running turn moved the session: %+v", id)
	}
	j.fire("before", "prompt", "")
	id := j.lastIdentity("before")
	if id.RuntimeVersion != "1.0.12" || id.PluginVersion != "1.0.12" || id.Match != "match" || !strings.Contains(id.Exe, "/current/bin/") {
		t.Fatalf("after the upgrade the next prompt was answered by %+v", id)
	}
	j.fire("before", "pre_tool", "")
	if again := j.rows("hook_pinned", "before"); len(again) != 1 {
		t.Fatalf("the pin is recorded once per session, got %d rows", len(again))
	}

	j.fire("after", "session_start", "startup")
	if id := j.lastIdentity("after"); id.RuntimeVersion != "1.0.12" || !strings.Contains(id.Exe, "/current/bin/") {
		t.Fatalf("a new session must run the new release, got %+v", id)
	}
	j.fire("after", "prompt", "")
	if rows := j.rows("hook_pinned", "after"); len(rows) != 0 {
		t.Fatalf("a session started on the current release is not pinned: %v", rows)
	}

	j.fire("before", "session_start", "clear")
	if id := j.lastIdentity("before"); id.RuntimeVersion != "1.0.12" {
		t.Fatalf("a cleared session starts again on the current release, got %+v", id)
	}
}

func TestASessionWhoseReleaseIsGoneRunsTheCurrentOne(t *testing.T) {
	j := newPinJourney(t)
	// This journey deletes the running release between requests. Keep its
	// temporary home offline so an unrelated updater cannot hold the EXE open.
	config := filepath.Join(j.home, ".legion", "config.json")
	if err := os.MkdirAll(filepath.Dir(config), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte(`{"update":{"check":false}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	j.release("current", "1.0.11", "aaaa", 1)
	j.fire("gone", "session_start", "startup")
	j.fire("schema", "session_start", "startup")
	for _, session := range []string{"gone", "schema"} {
		if id := j.lastIdentity(session); id.RuntimeVersion != "1.0.11" {
			t.Fatalf("session %s must start on the original release, got %+v", session, id)
		}
	}
	if err := os.RemoveAll(filepath.Join(j.root, "current")); err != nil {
		t.Fatal(err)
	}
	j.release("current", "1.0.12", "bbbb", 1)
	j.fire("gone", "pre_tool", "")
	if rows := j.rows("hook_pinned", "gone"); len(rows) != 0 {
		t.Fatalf("a release that is gone cannot answer: %v", rows)
	}
	j.fire("gone", "session_start", "compact")
	if id := j.lastIdentity("gone"); id.RuntimeVersion != "1.0.12" {
		t.Fatalf("with no older release on disk the current one answers, got %+v", id)
	}

	j.release("previous", "1.0.11", "aaaa", 0)
	j.fire("schema", "pre_tool", "")
	j.fire("schema", "session_start", "compact")
	if id := j.lastIdentity("schema"); id.RuntimeVersion != "1.0.12" {
		t.Fatalf("a release with another state schema is never started, got %+v", id)
	}
	if rows := j.rows("hook_pinned", "schema"); len(rows) != 0 {
		t.Fatalf("no pin may be recorded: %v", rows)
	}
}
