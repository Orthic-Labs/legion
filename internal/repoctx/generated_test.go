package repoctx

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWhatLegionGeneratesStaysOutOfGit(t *testing.T) {
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.autocrlf=false"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	for _, tc := range []struct {
		name, earlier, status string
		tracked               bool
	}{
		{"a repository Legion is new to", "", "?? .legion/config.json", false},
		{"one with the file of an earlier release", oldGenerated, "?? .legion/config.json", false},
		{"one that tracks that file", oldGenerated, "?? .legion/cache/x\n?? .legion/config.json\n?? .legion/state/x", true},
		{"one with a file of its own", "logs/\n", "?? .legion/.gitignore\n?? .legion/cache/x\n?? .legion/config.json\n?? .legion/handoff/x\n?? .legion/state/x", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			git(dir, "init", "-q")
			own := filepath.Join(dir, StateDir)
			if err := os.Mkdir(own, 0o755); err != nil {
				t.Fatal(err)
			}
			if tc.earlier != "" {
				if err := os.WriteFile(filepath.Join(own, ".gitignore"), []byte(tc.earlier), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tc.tracked {
				git(dir, "add", "-A")
				git(dir, "commit", "-q", "-m", "x")
			}
			for _, sub := range []string{"logs", "handoff", "cache", "state"} {
				made, err := LegionDir(dir, sub)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(made, "x"), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(own, "config.json"), []byte("{}"), 0o644); err != nil {
				t.Fatal(err)
			}
			if got := git(dir, "status", "--porcelain", "--untracked-files=all"); got != tc.status {
				t.Fatalf("git sees:\n%s\nwant:\n%s", got, tc.status)
			}
		})
	}
}
