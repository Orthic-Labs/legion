package legioncli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/audit"
)

func TestIsolatedFilesRemainOutstandingWithoutStrandingOtherFiles(t *testing.T) {
	root := copyFixture(t, "service")
	for _, name := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("review this text\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := newRun(t, root, noShellCheck(t)...)
	if code, _, _ := auditJSON(t, "units", run, "--isolate-file", "../not-here"); code != 2 {
		t.Fatal("unknown isolation path accepted")
	}
	planUnits(t, run, "--lens", "reasoning.ai-slop", "--isolate-file", "b.txt", "--isolate-file", "d.txt")
	p, err := audit.ReadReviewPlan(run)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, u := range p.Units {
		for _, name := range u.Files {
			if name == "b.txt" || name == "d.txt" {
				if len(u.Files) != 1 {
					t.Fatal("sensitive text shared a unit")
				}
				n++
			}
		}
	}
	r, err := audit.ComputeOrdinaryRun(run)
	if err != nil || n != 2 || r.Sampled || r.Reviewed != 0 || r.Scope != r.Judged || r.Whole == audit.VerdictPass {
		t.Fatalf("lost outstanding work %d, %v", n, err)
	}
}

func TestReviewBudgetsQuestionsAndExactResume(t *testing.T) {
	root := copyFixture(t, "service")
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("CONTRIBUTING.md", "Document all exported functions.\n")
	write("notes.txt", "Additional text needs review.\n")
	a := newRun(t, root, noShellCheck(t)...)
	flags := []string{"--lens", "reasoning.ai-slop", "--unit-files", "1", "--unit-bytes", "4096"}
	if code, _, _ := auditJSON(t, "units", a, "--unit-files", "999"); code == 0 {
		t.Fatal("unbounded unit")
	}
	p := planUnits(t, a, flags...)
	units := p["units"].([]any)
	if len(p["standards"].([]any)) == 0 || len(p["lenses"].([]any)[0].(map[string]any)["questions"].([]any)) < 3 {
		t.Fatal("missing written standards or code/prose prompts")
	}
	for _, raw := range units {
		if len(raw.(map[string]any)["files"].([]any)) != 1 {
			t.Fatal("ignored file limit")
		}
	}
	unitHolding(t, p, "notes.txt")
	reviewEverything(t, a, p, nil)
	write("notes.txt", "This file changed.\n")
	b := newRun(t, root, noShellCheck(t)...)
	args := append([]string{"units", b, "--resume", a}, flags...)
	code, out, diag := auditJSON(t, args...)
	if code != 0 || out["resumed"] != float64(len(units)-1) {
		t.Fatalf("resume: %d %v %s", code, out["resumed"], diag)
	}
	records, err := audit.ReadReviewRecords(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range records {
		if r.ResumedFrom == "" || r.Files[0] == "notes.txt" {
			t.Fatalf("invalid reuse %+v", r)
		}
	}
	write("CONTRIBUTING.md", "Changed coding standards.\n")
	c := newRun(t, root, noShellCheck(t)...)
	args[1] = c
	if code, out, diag := auditJSON(t, args...); code != 0 || out["resumed"] != float64(0) {
		t.Fatalf("standards changed: %v %s", out["resumed"], diag)
	}
}

func TestBugNeedsReproducerAndChallengeBindsClaim(t *testing.T) {
	root := copyFixture(t, "service")
	run := newRun(t, root, noShellCheck(t)...)
	lens := "reasoning.correctness"
	plan := planUnits(t, run, "--lens", lens)
	unit := unitHolding(t, plan, "main.go")
	line, text := lineOf(t, root, "main.go", "value := compute(41)")
	good := findingJSON("good", "medium", "increment", "main.go", line, text)
	good["reproduction"] = "TestComputeFortyOne"
	bad := findingJSON("bad", "medium", "increment", "main.go", line, text)
	if code, _, diag := ingestResult(t, run, lens, writeLensResult(t, t.TempDir(), lens, plan, unit, good, bad)); code != 2 {
		t.Fatalf("a bug without a reproducer was stored: %d %s", code, diag)
	}
	code, _, diag := ingestResult(t, run, lens, writeLensResult(t, t.TempDir(), lens, plan, unit, good))
	records, err := audit.ReadReviewRecords(run)
	if code != 0 || err != nil || len(records) != 1 || len(records[0].Findings) != 1 {
		t.Fatalf("%s %v %+v", diag, err, records)
	}
	group := audit.GroupFindings(records)[0]
	if !strings.Contains(group.Members[0].Reproduction, "TestCompute") {
		t.Fatal("lost test")
	}
	records[0].Findings[0].Claim = "different claim"
	if audit.GroupFindings(records)[0].Digest == group.Digest {
		t.Fatal("changed claim kept its challenge")
	}
}

func TestResumeSurvivesNewFileAheadOfFrozenUnits(t *testing.T) {
	root := copyFixture(t, "service")
	for _, name := range []string{"a.txt", "b.txt", "c.txt", "d.txt", "e.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("frozen text\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	flags := []string{"--lens", "reasoning.ai-slop", "--unit-files", "2"}
	a := newRun(t, root, noShellCheck(t)...)
	plan := planUnits(t, a, flags...)
	reviewEverything(t, a, plan, nil)
	before, err := audit.ReadReviewRecords(a)
	if err != nil || len(before) < 3 {
		t.Fatal(err, len(before))
	}
	if err := os.WriteFile(filepath.Join(root, "000.txt"), []byte("new file\n"), 0600); err != nil {
		t.Fatal(err)
	}
	b := newRun(t, root, noShellCheck(t)...)
	args := append([]string{"units", b, "--resume", a}, flags...)
	code, out, diag := auditJSON(t, args...)
	if code != 0 || out["resumed"] != float64(len(before)) {
		t.Fatalf("shifted units lost coverage %d %v %s", code, out["resumed"], diag)
	}
	r, err := audit.ComputeOrdinaryRun(b)
	if err != nil || r.Reviewed != r.Judged-1 {
		t.Fatalf("new file credited or skipped %v %+v", err, r)
	}
}
