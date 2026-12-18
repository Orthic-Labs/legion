package ladder

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestUnpushedDepthCountsCommittedWorkWithACleanTree(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		full := append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(rel, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	write("README.md", "start\n")
	git("add", "-A")
	git("commit", "-q", "-m", "start")
	write("release/gate-pin.mjs", "export const pin = 1;\n")
	git("add", "-A")
	git("commit", "-q", "-m", "change")
	env := GitEnv{HomeDir: t.TempDir()}
	cfg := map[string]any{"depth": map[string]any{"critical_paths": []any{"release/**"}}}
	if got := UnpushedDepth(env, cfg, dir); got != 0 {
		t.Fatalf("UnpushedDepth = %d with no remote, want 0: there is nothing to push", got)
	}
	git("remote", "add", "origin", filepath.Join(dir, "absent.git"))
	cfg = map[string]any{"depth": map[string]any{"critical_paths": []any{"release/**"}}}
	if got := Unpushed(env, dir, "HEAD"); len(got) != 2 {
		t.Fatalf("Unpushed = %v, want both commits, none of which is on a remote", got)
	}
	if got := UnpushedDepth(env, cfg, dir); got != 3 {
		t.Fatalf("UnpushedDepth = %d, want 3 for a committed change on a critical path with a clean tree", got)
	}
	if got := DepthOf(env, cfg, DiffFacts(env, dir, cfg, "", "HEAD"), 0); got != 0 {
		t.Fatalf("the uncommitted diff of a clean tree has depth %d, want 0", got)
	}
}

func TestNumstatLinesSkipsBinaryRows(t *testing.T) {
	if got := NumstatLines("3\t4\ta.go\n-\t-\timg.png\n10\t0\tb.go\n"); got != 17 {
		t.Fatalf("NumstatLines = %d, want 17", got)
	}
}

func TestLadderAndHooksSizeTwoPackagesAlike(t *testing.T) {
	env := GitEnv{}
	paths := []string{"packages/release/recipe-build.mjs", "packages/release/package.json", "packages/build-control-policy/src/versions.json"}
	facts := Facts{Paths: paths, ChangedLines: 42}
	if got := DepthOf(env, map[string]any{}, facts, 0); got < 2 {
		t.Fatalf("a change across two packages with a manifest has depth %d, want at least 2, as the push rule sizes it", got)
	}
}
