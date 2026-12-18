package frozentests

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fixture makes two frozen tests under tests/ and records them.
func fixture(t *testing.T, mayChange []string) (string, Manifest) {
	t.Helper()
	root := t.TempDir()
	write(t, root, "tests/a_test.go", "package a\n")
	write(t, root, "tests/b_test.go", "package b\n")
	m, err := Record(root, "task-1", "alice", []string{"tests"}, mayChange, nil)
	if err != nil {
		t.Fatal(err)
	}
	return root, m
}

func status(t *testing.T, rep Report, rel string) string {
	t.Helper()
	for _, r := range rep.Results {
		if r.Path == rel {
			return r.Status
		}
	}
	t.Fatalf("no result for %s in %+v", rel, rep.Results)
	return ""
}

func mustCheck(t *testing.T, root string, m Manifest, disputed []string) Report {
	t.Helper()
	rep, err := Check(root, m, disputed)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func TestUnchangedPasses(t *testing.T) {
	root, m := fixture(t, nil)
	if len(m.Entries) != 2 || m.Entries[0].SHA256 == "" {
		t.Fatalf("entries = %+v", m.Entries)
	}
	rep := mustCheck(t, root, m, nil)
	if rep.Verdict != VerdictPass || rep.ExitCode() != 0 {
		t.Fatalf("verdict %s", rep.Verdict)
	}
	for _, rel := range []string{"tests/a_test.go", "tests/b_test.go"} {
		if got := status(t, rep, rel); got != StatusUnchanged {
			t.Fatalf("%s = %s", rel, got)
		}
	}
}

func TestChangedFails(t *testing.T) {
	root, m := fixture(t, nil)
	write(t, root, "tests/a_test.go", "package a // weakened\n")
	rep := mustCheck(t, root, m, nil)
	if status(t, rep, "tests/a_test.go") != StatusChanged || status(t, rep, "tests/b_test.go") != StatusUnchanged {
		t.Fatalf("results %+v", rep.Results)
	}
	if rep.Verdict != VerdictFail || rep.ExitCode() != 1 {
		t.Fatalf("verdict %s", rep.Verdict)
	}
}

func TestMissingFails(t *testing.T) {
	root, m := fixture(t, nil)
	if err := os.Remove(filepath.Join(root, "tests", "b_test.go")); err != nil {
		t.Fatal(err)
	}
	rep := mustCheck(t, root, m, nil)
	if status(t, rep, "tests/b_test.go") != StatusMissing || rep.Verdict != VerdictFail {
		t.Fatalf("results %+v verdict %s", rep.Results, rep.Verdict)
	}
}

func TestReplacedByDirectoryFails(t *testing.T) {
	root, m := fixture(t, nil)
	p := filepath.Join(root, "tests", "a_test.go")
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	rep := mustCheck(t, root, m, nil)
	if status(t, rep, "tests/a_test.go") != StatusReplaced || rep.Verdict != VerdictFail {
		t.Fatalf("results %+v verdict %s", rep.Results, rep.Verdict)
	}
}

func TestReplacedBySymlinkFailsEvenWithSameBytes(t *testing.T) {
	root, m := fixture(t, nil)
	if err := os.Rename(filepath.Join(root, "tests", "a_test.go"), filepath.Join(root, "real.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "real.go"), filepath.Join(root, "tests", "a_test.go")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	rep := mustCheck(t, root, m, nil)
	if status(t, rep, "tests/a_test.go") != StatusReplaced || rep.Verdict != VerdictFail {
		t.Fatalf("a symlink with the same bytes is not the same file: %+v", rep.Results)
	}
}

func TestParentDirectoryReplacedBySymlinkFails(t *testing.T) {
	root, m := fixture(t, nil)
	if err := os.Rename(filepath.Join(root, "tests"), filepath.Join(root, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "moved"), filepath.Join(root, "tests")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	rep := mustCheck(t, root, m, nil)
	if status(t, rep, "tests/a_test.go") != StatusReplaced || rep.Verdict != VerdictFail {
		t.Fatalf("a path read through a symlinked parent is not the frozen file: %+v", rep.Results)
	}
}

func TestNewTestFileIsAllowed(t *testing.T) {
	root, m := fixture(t, nil)
	write(t, root, "tests/c_test.go", "package c\n")
	rep := mustCheck(t, root, m, nil)
	if rep.Verdict != VerdictPass || rep.ExitCode() != 0 {
		t.Fatalf("a new test must not fail the check: %s", rep.Verdict)
	}
	if len(rep.Added) != 1 || rep.Added[0] != "tests/c_test.go" {
		t.Fatalf("added = %v", rep.Added)
	}
}

func TestMayChangeDriftNeedsRuling(t *testing.T) {
	root, m := fixture(t, []string{"tests/a_test.go"})
	rep := mustCheck(t, root, m, nil)
	if rep.Verdict != VerdictPass {
		t.Fatalf("a may-change path that did not change is not a dispute: %s", rep.Verdict)
	}
	write(t, root, "tests/a_test.go", "package a // owner edit\n")
	rep = mustCheck(t, root, m, nil)
	if rep.Verdict != VerdictNeedsRuling || rep.ExitCode() != 3 {
		t.Fatalf("verdict %s", rep.Verdict)
	}
	if len(rep.Ruling) != 1 || rep.Ruling[0] != "tests/a_test.go" {
		t.Fatalf("ruling = %v", rep.Ruling)
	}
}

func TestDisputedDriftNeedsRulingAndUndisputedDriftStillFails(t *testing.T) {
	root, m := fixture(t, nil)
	write(t, root, "tests/a_test.go", "package a // contested\n")
	rep := mustCheck(t, root, m, []string{"tests/a_test.go"})
	if rep.Verdict != VerdictNeedsRuling {
		t.Fatalf("two parties disagree: verdict %s", rep.Verdict)
	}
	write(t, root, "tests/b_test.go", "package b // nobody allowed this\n")
	rep = mustCheck(t, root, m, []string{"tests/a_test.go"})
	if rep.Verdict != VerdictFail {
		t.Fatalf("an undisputed drift must fail: %s", rep.Verdict)
	}
	if len(rep.Ruling) != 1 {
		t.Fatalf("the disputed path still needs a ruling: %v", rep.Ruling)
	}
}

func TestRecordRejectsUnsafeOrUnknownPaths(t *testing.T) {
	root, _ := fixture(t, nil)
	for _, p := range []string{"../outside", "/etc/passwd", "tests/nope_test.go", ""} {
		if _, err := Record(root, "t", "", []string{p}, nil, nil); err == nil {
			t.Fatalf("%q was accepted", p)
		}
	}
	if _, err := Record(root, "", "", []string{"tests"}, nil, nil); err == nil {
		t.Fatal("a task is required")
	}
	if _, err := Record(root, "t", "", nil, nil, nil); err == nil {
		t.Fatal("no paths declared must be refused")
	}
}

func TestRunRecordThenCheck(t *testing.T) {
	root := t.TempDir()
	write(t, root, "tests/a_test.go", "package a\n")
	manifest := filepath.Join(t.TempDir(), "m.json")
	var out, errOut bytes.Buffer
	if code := Run(root, []string{"record", "--task", "t1", "--out", manifest, "tests"}, &out, &errOut); code != 0 {
		t.Fatalf("record %d: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "digests detect final drift only") {
		t.Fatalf("record output lacks the drift-only note: %q", out.String())
	}
	if code := Run(root, []string{"record", "--task", "t1", "--out", manifest, "tests"}, &out, &errOut); code != 2 {
		t.Fatalf("a second record must not overwrite the baseline, got %d", code)
	}
	out.Reset()
	if code := Run(root, []string{"check", "--manifest", manifest}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "verdict: PASS") {
		t.Fatalf("check %d: %s", code, out.String())
	}
	write(t, root, "tests/a_test.go", "package a // edited\n")
	out.Reset()
	if code := Run(root, []string{"check", "--manifest", manifest}, &out, &errOut); code != 1 || !strings.Contains(out.String(), "tests/a_test.go: changed") {
		t.Fatalf("check %d: %s", code, out.String())
	}
	out.Reset()
	if code := Run(root, []string{"check", "--manifest", manifest, "--disputed", "tests/a_test.go"}, &out, &errOut); code != 3 || !strings.Contains(out.String(), "verdict: NEEDS_RULING") {
		t.Fatalf("check %d: %s", code, out.String())
	}
	if !strings.Contains(out.String(), "do not replace frozen-paths.json or the edit guard") {
		t.Fatalf("report lacks the not-a-substitute note: %q", out.String())
	}
}

func TestRunRefusesManifestInsideFrozenPaths(t *testing.T) {
	root := t.TempDir()
	write(t, root, "tests/a_test.go", "package a\n")
	var out, errOut bytes.Buffer
	dest := filepath.Join(root, "tests", "m.json")
	if code := Run(root, []string{"record", "--task", "t1", "--out", dest, "tests"}, &out, &errOut); code != 2 {
		t.Fatalf("code %d", code)
	}
	if _, err := os.Stat(dest); err == nil {
		t.Fatal("manifest was written inside the frozen paths")
	}
}
