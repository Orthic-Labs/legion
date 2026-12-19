package hookcli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstalledHostRequiresDispatchReceipt(t *testing.T) {
	for _, host := range []string{"claude", "codex"} {
		t.Run(host, func(t *testing.T) {
			project, home := t.TempDir(), t.TempDir()
			if err := exec.Command("git", "init", "-q", project).Run(); err != nil {
				t.Fatal(err)
			}
			nested := filepath.Join(project, "subdir")
			if err := os.Mkdir(nested, 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("LEGION_HOOK_OFF", "")
			invoke := func(event string, payload map[string]any) map[string]any {
				payload["session_id"] = "dispatch-proof"
				payload["cwd"] = nested
				raw, _ := json.Marshal(payload)
				var out, diag bytes.Buffer
				if code := run([]string{"--home", home, "--project", nested, host, event}, bytes.NewReader(raw), &out, &diag); code != 0 {
					t.Fatalf("%s: %d %s", event, code, diag.String())
				}
				var result map[string]any
				if out.Len() > 0 {
					if err := json.Unmarshal(out.Bytes(), &result); err != nil {
						t.Fatal(err)
					}
				}
				return result
			}
			invoke("prompt", map[string]any{"prompt": "/dispatch validate these files"})
			if _, err := os.Stat(filepath.Join(project, ".git", "legion", "state.db")); err != nil {
				t.Fatal(err)
			}
			result := invoke("stop", map[string]any{"last_assistant_message": "Done."})
			reason, _ := result["reason"].(string)
			if result["decision"] != "block" || !strings.Contains(reason, "No matching run") {
				t.Fatal(result)
			}
			again := invoke("stop", map[string]any{"last_assistant_message": "Done.", "stop_hook_active": true})
			if again["decision"] == "block" {
				t.Fatal(again)
			}
		})
	}
}
