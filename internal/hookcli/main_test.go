package hookcli

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/Orthic-Labs/legion/internal/state"
)

const stateWaits = "?_pragma=busy_timeout(5000)"

func TestRunReopensSQLiteForClaudeAndCodex(t *testing.T) {
	t.Setenv("LEGION_HOOK_OFF", "")
	home, project := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path, err := state.RepoDBPath(state.HostPlatform(), home, project, "")
	if err != nil {
		t.Fatal(err)
	}
	invoke := func(host, command string) string {
		t.Helper()
		var out, diag bytes.Buffer
		raw, err := json.Marshal(map[string]any{"session_id": "2f3c9e58", "tool_name": "Bash", "tool_input": map[string]any{"command": command}})
		if err != nil {
			t.Fatal(err)
		}
		if code := run([]string{"--home", home, "--project", project, host, "pre_tool"}, bytes.NewReader(raw), &out, &diag); code != 0 {
			t.Fatalf("%s exit %d: %s", host, code, diag.String())
		}
		if out.Len() == 0 && host == "claude" {
			return ""
		}
		var response struct {
			HookSpecificOutput struct{ PermissionDecision string }
		}
		if err := json.Unmarshal(out.Bytes(), &response); err != nil {
			t.Fatalf("%s invalid output %q: %v", host, out.String(), err)
		}
		return response.HookSpecificOutput.PermissionDecision
	}
	if decision := invoke("claude", "pwd"); decision != "" {
		t.Fatalf("read refused: %q", decision)
	}
	db, err := sql.Open("sqlite", path+stateWaits)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO guards (key,value,set_by,ts) VALUES ('persistence_probe','original','test',1)"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"claude", "codex"} {
		if decision := invoke(host, "legion guard unfreeze"); decision != "deny" {
			t.Fatalf("%s decision on loosening Legion %q", host, decision)
		}
		for _, command := range []string{"cargo build", "go build ./... && go test ./...", "rm -rf /", "git push --force origin main"} {
			if decision := invoke(host, command); decision != "" && decision != "allow" {
				t.Fatalf("%s: the harness decides %q, not Legion (C04 22D-1): %q", host, command, decision)
			}
		}
		if decision := invoke(host, "pwd"); decision != "" {
			t.Fatalf("%s read decision %q", host, decision)
		}
		db, err := sql.Open("sqlite", path+stateWaits)
		if err != nil {
			t.Fatal(err)
		}
		var value string
		err = db.QueryRow("SELECT value FROM guards WHERE key='persistence_probe'").Scan(&value)
		if closeErr := db.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if err != nil || value != "original" {
			t.Fatalf("%s reopened state %q, err %v", host, value, err)
		}
	}
}
