package hookcli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func init() {
	if os.Getenv("LEGION_TEST_AS_HUNG_GIT") != "" {
		// A killed hook can leave its git child alive on Windows. Let the
		// journey release that child & wait for its executable to close.
		if dir := os.Getenv("LEGION_TEST_HUNG_GIT_DIR"); dir != "" {
			pid := strconv.Itoa(os.Getpid())
			if os.WriteFile(filepath.Join(dir, pid), nil, 0o600) != nil {
				os.Exit(2)
			}
			for until := time.Now().Add(time.Minute); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
				if _, err := os.Stat(filepath.Join(dir, "release")); err == nil {
					_ = os.WriteFile(filepath.Join(dir, pid+".done"), nil, 0o600)
					os.Exit(1)
				}
			}
			os.Exit(1)
		}
		time.Sleep(time.Minute)
		os.Exit(1)
	}
}

// Claude Code stops the edit hook after 5 seconds and lets the edit go on. With
// a git that never answers, the hook still answers before that, by its own
// default limit: a protected edit is refused, an ordinary one goes on and says
// that it was not checked, and a request that never came is not called checked.
func TestAHungGitDoesNotLetAProtectedEditThrough(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	bin, name := t.TempDir(), "git"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(bin, name), program, 0o755); err != nil {
		t.Fatal(err)
	}
	home, project := realDir(t), realDir(t)
	for _, dir := range []string{".git", "sub"} {
		if err := os.Mkdir(filepath.Join(project, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(project, "frozen-paths.json"), []byte(`{"frozen":[{"path":"gen/*","why":"it is generated"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LEGION_HOOK_OFF", "")
	t.Setenv("LEGION_TEST_AS_HUNG_GIT", "1")
	t.Setenv("PATH", bin)
	edit := func(path string) io.Reader {
		raw, err := json.Marshal(map[string]any{"session_id": "s", "cwd": filepath.Join(project, "sub"), "tool_name": "Write",
			"tool_input": map[string]any{"file_path": filepath.Join(project, filepath.FromSlash(path)), "content": "x"}})
		if err != nil {
			t.Fatal(err)
		}
		return bytes.NewReader(raw)
	}
	never, writer := io.Pipe()
	defer writer.Close()
	var all sync.WaitGroup
	for _, tc := range []struct {
		name  string
		stdin io.Reader
		deny  bool
		says  string
	}{
		{"Legion's policy", edit(".legion/config.json"), true, "protected file"},
		{"a frozen path", edit("gen/a.go"), true, "protected file"},
		{"an ordinary file", edit("docs/a.md"), false, "did not run"},
		{"a request that never came", never, false, "nothing was checked"},
	} {
		all.Go(func() {
			var out, diag bytes.Buffer
			started := time.Now()
			code := run([]string{"--home", home, "claude", "pre_tool"}, tc.stdin, &out, &diag)
			took := time.Since(started)
			if code != 0 || strings.Contains(out.String(), `"permissionDecision":"deny"`) != tc.deny || !strings.Contains(out.String(), tc.says) {
				t.Errorf("%s: exit %d, %q, %q", tc.name, code, out.String(), diag.String())
			}
			if took >= 5*time.Second {
				t.Errorf("%s: answered after %s; the host waits 5 seconds", tc.name, took)
			}
		})
	}
	all.Wait()
}
