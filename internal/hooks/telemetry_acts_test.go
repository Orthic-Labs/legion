package hooks

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bogusyogi/rightkit/rundb"
	"modernc.org/sqlite"

	"github.com/Orthic-Labs/legion/internal/telemetry"
)

// One session through the real entry point: the store's events and telemetry's
// actions have to be the same ones, and telemetry has none of the words.
func TestTelemetryHasEveryEventOfTheStoreAndNoWords(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if out, err := exec.Command("git", "init", "-q", project).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	common := filepath.Join(project, ".git")
	call := func(hook string, fields map[string]any) string {
		t.Helper()
		fields["session_id"], fields["cwd"] = "s1", project
		raw, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		var out, diag bytes.Buffer
		deps := LiveDependencies()
		deps.Telemetry = telemetry.New(home, time.Now())
		if code := RunHost(t.Context(), []string{HostClaude, hook}, bytes.NewReader(raw), &out, &diag, deps, &sqlite.Driver{}, home, project, common); code != 0 {
			t.Fatalf("%s: exit %d: %s", hook, code, diag.String())
		}
		return out.String()
	}
	tool := func(id, name string, input map[string]any, response any, more map[string]any) map[string]any {
		all := map[string]any{"tool_name": name, "tool_use_id": id, "tool_input": input, "tool_response": response}
		maps.Copy(all, more)
		return all
	}
	call("prompt", map[string]any{"hook_event_name": "UserPromptSubmit", "prompt": "fix the failing zebra test in the parser"})
	long := strings.Repeat("a line of zebra output that says nothing in particular\n", 900) + "--- FAIL: TestZebraCrossing (0.00s)\n    zebra_test.go:7: got 1, want 2\nFAIL\n"
	failed := "Exit code 1\n" + long
	hinted := call("post_tool", tool("t1", "Bash", map[string]any{"command": "go test ./zebra"}, nil, map[string]any{"hook_event_name": "PostToolUseFailure", "error": failed}))
	call("post_tool", tool("t2", "Bash", map[string]any{"command": "go test ./zebra"}, nil, map[string]any{"hook_event_name": "PostToolUseFailure", "error": failed}))
	call("post_tool", tool("t3", "Bash", map[string]any{"command": "printf zebra"}, map[string]any{"stdout": long, "stderr": ""}, map[string]any{"hook_event_name": "PostToolUse"}))
	call("post_tool", tool("t4", "Skill", map[string]any{"skill": "legion:debug"}, "ok", map[string]any{"hook_event_name": "PostToolUse"}))

	db, err := sql.Open("sqlite", filepath.Join(common, "legion", "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query("SELECT kind, COUNT(*) FROM events GROUP BY kind")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	stored := map[string]int{}
	for rows.Next() {
		var kind string
		var n int
		if err := rows.Scan(&kind, &n); err != nil {
			t.Fatal(err)
		}
		stored[kind] = n
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	recorded, outputs := map[string]int{}, []telemetry.Output{}
	files, err := telemetry.Journal(home).Files()
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	for _, file := range files {
		f, err := os.Open(filepath.Join(telemetry.Journal(home).Dir, filepath.FromSlash(file.Path)))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(f)
		if err = errors.Join(err, f.Close()); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte("excerpt")) {
			t.Error("the text of an output is in the journal")
		}
		for _, line := range bytes.Split(raw, []byte("\n")) {
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			r, err := rundb.Decode(line)
			if err != nil {
				t.Fatal(err)
			}
			var end telemetry.Ended
			if err := json.Unmarshal(r.Data, &end); err != nil {
				t.Fatal(err)
			}
			for _, a := range end.Actions {
				recorded[a.Kind]++
				if text := fmt.Sprint(a); strings.Contains(strings.ToLower(text), "zebra") {
					t.Errorf("an action has words of the session: %s", text)
				}
			}
			outputs = append(outputs, end.Outputs...)
		}
	}

	if want := strings.Contains(hinted, liveDebuggerNudge); want != (recorded[telemetry.SkillSuggested] == 1) || !want {
		t.Errorf("hint sent: %v, recorded %d times", want, recorded[telemetry.SkillSuggested])
	}
	if recorded[telemetry.SkillSuppressed] != 1 {
		t.Errorf("the second hint of a turn was held back, and recorded %d times", recorded[telemetry.SkillSuppressed])
	}
	delete(recorded, telemetry.SkillSuggested)
	delete(recorded, telemetry.SkillSuppressed)
	delete(stored, "debug_nudged")
	if n, ok := stored["skill_call"]; ok {
		stored[telemetry.SkillCalled] = n
		delete(stored, "skill_call")
	}
	if len(stored) < 3 || !maps.Equal(stored, recorded) {
		t.Errorf("the store has %v, telemetry %v", stored, recorded)
	}
	if stored["squeeze"] != len(outputs) || len(outputs) == 0 {
		t.Fatalf("%d outputs were shortened, %d recorded", stored["squeeze"], len(outputs))
	}
	for _, o := range outputs {
		if o.Program == "" || strings.Contains(o.Program, "zebra") || o.Bytes < len(long) || len(o.SHA256) != 64 || o.Ref == "" {
			t.Errorf("%+v", o)
		}
	}
}
