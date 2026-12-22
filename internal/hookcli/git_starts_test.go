package hookcli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Through the host entry, no moment of a turn starts more git programs because
// more files changed: a hook has seconds, and on Windows each start costs.
func TestATurnStartsAsManyGitProgramsForSixtyFilesAsForTwo(t *testing.T) {
	counts := func(files int) map[string]int {
		j := newJourney(t, "claude")
		for i := range files {
			j.write(fmt.Sprintf("src/f%02d.go", i), "package src\n\nvar before = 1\n")
		}
		j.git("add", "-A")
		j.git("commit", "-q", "-m", "files")
		out := map[string]int{}
		hook := func(event string, payload map[string]any) {
			t.Helper()
			trace := filepath.Join(t.TempDir(), "trace")
			t.Setenv("GIT_TRACE2_EVENT", trace)
			j.hook(event, payload)
			os.Unsetenv("GIT_TRACE2_EVENT")
			raw, _ := os.ReadFile(trace)
			out[event] = strings.Count(string(raw), `"event":"start"`)
		}
		hook("session_start", map[string]any{"source": "startup"})
		hook("prompt", map[string]any{"prompt": "change the files"})
		for i := range files {
			j.write(fmt.Sprintf("src/f%02d.go", i), fmt.Sprintf("package src\n\nvar after = %d\n", i))
		}
		hook("stop", map[string]any{"last_assistant_message": "Done."})
		hook("prompt", map[string]any{"prompt": "and again"})
		return out
	}
	few, many := counts(2), counts(60)
	t.Logf("git programs started: 2 files %v, 60 files %v", few, many)
	for event, n := range few {
		if many[event] != n {
			t.Errorf("%s: %d git programs for 2 changed files, %d for 60", event, n, many[event])
		}
	}
	if few["stop"] == 0 {
		t.Error("the stop read no file: the count proves nothing")
	}
}
