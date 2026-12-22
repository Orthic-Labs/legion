package devcli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRetirementGlobEscapesRegexMetacharacters(t *testing.T) {
	for _, pattern := range []string{"docs/[old].md", "docs/(old).md", "docs/old+.md"} {
		if !retirementGlob(pattern, pattern) {
			t.Errorf("retirementGlob(%q, %q) = false, want true", pattern, pattern)
		}
	}
}

func TestRetirementGlobKeepsSingleStarSegmentBounded(t *testing.T) {
	if retirementGlob("skills/*/old.md", "skills/a/b/old.md") {
		t.Fatal("single-star glob crossed a path segment")
	}
}

// The gate forbids compiling in a Class A check, so the ledger check runs here.
func TestRepositoryRetirementsHaveLedgerRows(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := CheckRetirements("../..", &out, &errOut); code != 0 {
		t.Fatalf("check-retirements exit %d:\n%s%s", code, out.String(), errOut.String())
	}
	t.Log(strings.TrimSpace(out.String()))
}

func TestARenameIsNotADeletion(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q")
	for name, body := range map[string]string{"moved": "one\ntwo\nthree\nfour\n", "gone": "five\nsix\nseven\neight\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run("add", "-A")
	run("commit", "-qm", "start")
	start := run("rev-parse", "HEAD")
	run("mv", "moved", "elsewhere")
	run("rm", "-q", "gone")
	run("commit", "-qm", "move one, delete one")
	left, ok := retirementNotRenamed(dir, start+"..HEAD", []string{"gone", "moved"})
	if !ok || len(left) != 1 || left[0] != "gone" {
		t.Fatalf("want only the deleted file, got %v %v", left, ok)
	}
}
