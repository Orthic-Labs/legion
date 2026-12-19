package hookcli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Orthic-Labs/legion/internal/state"
)

// foreignDir is a working directory from the other platform: a Windows path
// on a POSIX host, a POSIX path on Windows. Neither is absolute here.
func foreignDir() string {
	if runtime.GOOS == "windows" {
		return "/Volumes/D/claude/legion"
	}
	return `D:\claude\legion`
}

// A working directory from the other platform is not a local repository. Nothing resolves it, so there is no project: no repository store
// is created for it, none for the process directory standing in for it, and no
// directory named after the foreign path appears.
func TestRunTreatsAForeignPlatformDirectoryAsNoProject(t *testing.T) {
	t.Setenv("LEGION_HOOK_OFF", "")
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	t.Setenv("LEGION_PROJECT_DIR", "")
	t.Chdir(t.TempDir()) // the hook's own directory: it must not become the project
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	raw, _ := json.Marshal(map[string]any{"session_id": "s1", "cwd": foreignDir(), "tool_name": "Bash", "tool_input": map[string]any{"command": "pwd"}})
	var out, diag bytes.Buffer
	if code := run([]string{"--home", home, "claude", "pre_tool"}, bytes.NewReader(raw), &out, &diag); code != 0 {
		t.Fatalf("a foreign directory must not fail the hook, exit %d: %s", code, diag.String())
	}
	for _, project := range []string{cwd, foreignDir(), filepath.ToSlash(foreignDir())} {
		if db, err := state.RepoDBPath(state.HostPlatform(), home, project, ""); err == nil {
			if _, statErr := os.Stat(db); statErr == nil {
				t.Fatalf("no repository store may exist for %q: %s", project, db)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".legion", "nogit")); !os.IsNotExist(err) {
		t.Fatalf("no repository state directory may be created: %v", err)
	}
	if entries, _ := os.ReadDir(cwd); len(entries) != 0 {
		t.Fatalf("nothing may be created in the hook's own directory: %v", entries)
	}
	if _, err := os.Stat(filepath.Join(home, ".legion", "user.db")); err != nil {
		t.Fatalf("the user store still opens without a project: %v", err)
	}
}
