package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOrdinaryPythonNeedsDistinctGateEvidenceForEveryPhase(t *testing.T) {
	const config = "[build-system]\nrequires=['hatchling']\nbuild-backend='hatchling.build'\n[project]\nname='sample'\nversion='1'\n[tool.pytest.ini_options]\n"
	inputs := map[string]string{"pyproject.toml": config, "main.py": "answer = 42\n", "lib.py": "pass\n"}
	root := repoFixture(t, inputs)
	var entries []inventoryEntryDoc
	digests := map[string]string{}
	for p, text := range inputs {
		d := bytesDigest([]byte(text))
		entries = append(entries, inventoryEntryDoc{Path: p, Digest: &d})
		digests[p] = d
	}
	inv, digest := sortedPythonInventory(t, entries)
	facts := ReadPythonConfigFacts(root, inv, digest)
	_, plan, missing, err := PlanPythonFromInventory(inv, digest, facts)
	if err != nil || len(missing) > 0 || !plan.Runnable || !plan.Tools["test"].Planned || !plan.Tools["package"].Planned {
		t.Fatalf("plan %v %v %v", plan, missing, err)
	}
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "audit"), 0700); err != nil {
		t.Fatal(err)
	}
	report := targetReport{SchemaVersion: 1, Kind: "legion-target-report", Workspace: "root", Check: PythonProviderID, Commit: "a", Tree: "b"}
	zero := 0
	for _, phase := range []string{"compile", "type", "package", "test"} {
		report.Required = append(report.Required, phase)
		report.Results = append(report.Results, targetResult{ID: phase, Target: "pkg", Variant: "python3", Phase: phase, Tool: "python", Version: "3.12", Configuration: "default", EnvironmentDigest: bytesDigest([]byte("venv")), Status: "complete", Command: []string{"python", "-m", phase}, Inputs: digests, ExitCode: &zero, TestStatus: "pass", Diagnostics: []targetDiagnostic{}})
	}
	report.Results[1].Diagnostics = []targetDiagnostic{{Rule: "type", Path: "main.py", Line: 1, Message: "unexpected type", Severity: "medium"}}
	examine := func() PythonTargetEvidence {
		t.Helper()
		raw, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		const p = "audit/code.python.json"
		if err := os.WriteFile(filepath.Join(folder, p), raw, 0600); err != nil {
			t.Fatal(err)
		}
		gate := GateFacts{commit: "a", Tree: "b", reads: map[string][]string{"root": {"."}}, Workspaces: map[string]GateWorkspace{"root": {}}, reports: map[string][]gateReport{PythonProviderID: {{folder, p, bytesDigest(raw), "root", "b:1"}}}}
		return ImportPythonTargets(gate, inv, digest, plan)
	}
	if e := examine(); len(e.Gaps) != 0 || len(e.Findings) != 1 || e.Accepted != 4 {
		t.Fatalf("complete evidence: %+v", e)
	}
	report.Results[1].Inputs = map[string]string{"main.py": digests["main.py"]}
	if e := examine(); !contains(e.Gaps, "python-type-result-required") {
		t.Fatalf("compile or test credited as type: %v", e.Gaps)
	}
	report.Results[1].Inputs = digests
	report.Results[2].EnvironmentDigest = ""
	if e := examine(); !contains(e.Gaps, "python-package-result-required") {
		t.Fatalf("unbound package result: %v", e.Gaps)
	}
	report.Results[3].TestStatus = "failed"
	if e := examine(); !contains(e.Gaps, "python-test-result-required") {
		t.Fatalf("test failure credited: %v", e.Gaps)
	}
	if err := os.WriteFile(filepath.Join(root, "pyproject.toml"), []byte("[project]"), 0600); err != nil {
		t.Fatal(err)
	}
	changed := ReadPythonConfigFacts(root, inv, digest)
	if len(changed.Manifests) > 0 || len(changed.PytestConfigMentions) > 0 {
		t.Fatal("changed config accepted")
	}
}
