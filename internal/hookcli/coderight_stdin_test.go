package hookcli

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestACodeRightHookDoesNotWaitForAPipeThatStaysOpen(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	t.Setenv("LEGION_PROJECT_DIR", "")
	t.Setenv("LEGION_HOOK_OFF", "")
	t.Setenv("CODERIGHT_HOOK_EVENT", "PreToolUse")
	t.Setenv("CODERIGHT_HOOK_SESSION", "cr-1")
	t.Setenv("CODERIGHT_HOOK_TOOL", "shell")
	t.Setenv("CODERIGHT_HOOK_ARGS_JSON", `{"command":"git push --force origin main"}`)
	open, writer := io.Pipe()
	defer writer.Close()
	home := t.TempDir()
	done := make(chan string, 1)
	go func() {
		var out, diag strings.Builder
		run([]string{"--home", home, "coderight", "pre_tool"}, open, &out, &diag)
		done <- out.String() + diag.String()
	}()
	select {
	case got := <-done:
		if !strings.Contains(got, `"decision":"deny"`) {
			t.Fatalf("a force push to main is not refused: %s", got)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the hook waits for a pipe CodeRight never closes")
	}
}
