package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOrdinaryEvidenceRejectsAlteredAndEscapingOutputs(t *testing.T) {
	run := t.TempDir()
	name := "tools/example.json"
	writeTree(t, run, map[string]string{name: "[]"})
	facts := OrdinaryFacts{OutputIndex: OrdinaryEvidenceIndex, Tools: []ToolRecord{{Name: "one", Output: name}}}
	if err := WriteOutputIndex(run, map[string][]byte{name: []byte("[]")}); err != nil {
		t.Fatal(err)
	}
	if problems := checkOutputIndex(run, facts); len(problems) != 0 {
		t.Fatal(problems)
	}
	if err := os.WriteFile(filepath.Join(run, name), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if problems := checkOutputIndex(run, facts); len(problems) != 1 || !strings.Contains(problems[0], "changed") {
		t.Fatal(problems)
	}
	for _, p := range []string{"../outside", "tools/../outside", "tools/", "checks/..", "tools/a/b", `tools/a\b`} {
		if outputName(p) {
			t.Errorf("nonlocal output accepted: %s", p)
		}
	}
}

func TestOrdinaryReportChecksBodyAndReplacesEntries(t *testing.T) {
	root := t.TempDir()
	run := filepath.Join(root, ".audit", "review")
	if err := os.MkdirAll(run, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTree(t, root, map[string]string{"main.py": "print('hello world')\n"})
	files := frozenOf(t, root)
	if err := WriteFrozenFiles(run, files); err != nil {
		t.Fatal(err)
	}
	facts := NewOrdinaryFacts(GitFacts{}, files, GateFacts{}, nil, []CheckRow{{ID: "one", Status: CheckChecked, Evidence: "checks/one.json"}}, nil)
	facts.OutputIndex = OrdinaryEvidenceIndex
	writeTree(t, run, map[string]string{"checks/one.json": "{}"})
	if err := WriteOutputIndex(run, map[string][]byte{"checks/one.json": []byte("{}")}); err != nil {
		t.Fatal(err)
	}
	if err := WriteOrdinaryFacts(run, facts); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteOrdinaryReport(run); err != nil {
		t.Fatal(err)
	}
	if v, err := VerifyOrdinaryRun(run); err != nil || !v.Intact {
		t.Fatalf("initial report: %+v %v", v, err)
	}
	path := filepath.Join(run, "report.md")
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "(checks/one.json)") {
		t.Fatalf("no evidence link: %v", err)
	}
	if err := os.WriteFile(path, append(data, []byte("\nInvented finding.\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	if v, err := VerifyOrdinaryRun(run); err != nil || v.Intact || len(v.Problems) != 1 {
		t.Fatalf("edited report: %+v %v", v, err)
	}
	if _, err := WriteOrdinaryReport(run); err != nil {
		t.Fatal(err)
	}
	if v, err := VerifyOrdinaryRun(run); err != nil || !v.Intact {
		t.Fatalf("repaired report: %+v %v", v, err)
	}
}
