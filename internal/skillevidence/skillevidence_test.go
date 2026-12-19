package skillevidence

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/skills"
)

const (
	demoDoc        = "---\nname: demo\n---\n\nOne inspection per request.\n"
	modelFreeEntry = `"model_free":[{"id":"m1","expected":"reads literal text","proof":"static"}]`
	passEntry      = `{"id":"s1","mode":"static","assertions":[{"type":"required_text","value":"One inspection"}]}`
	failEntry      = `{"id":"s2","mode":"static","assertions":[{"type":"required_text","value":"Missing phrase"}]}`
	unverifiedRow  = `{"id":"s3","mode":"static","assertions":[{"type":"model_judge"}]}`
)

type evidenceDoc struct {
	SchemaVersion int               `json:"schemaVersion"`
	Kind          string            `json:"kind"`
	Proof         string            `json:"proof"`
	Skills        []json.RawMessage `json:"skills"`
	StaticChecks  []skills.Check    `json:"staticChecks"`
	Counts        counts            `json:"counts"`
}

func runCapture(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func decodeEvidence(t *testing.T, raw string) evidenceDoc {
	t.Helper()
	var doc evidenceDoc
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatalf("stdout is not an evidence document: %v\n%s", err, raw)
	}
	return doc
}

func staticEvals(static string) string {
	return `{` + modelFreeEntry + `,"static":[` + static + `]}`
}

func writeRepo(t *testing.T, doc, evals string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "skills", "demo")
	if err := os.MkdirAll(filepath.Join(dir, "evals"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "evals", "evals.json"), []byte(evals), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestInventoryOfRealRepository(t *testing.T) {
	code, stdout, stderr := runCapture(t, "../..")
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	doc := decodeEvidence(t, stdout)
	if doc.SchemaVersion != 1 {
		t.Fatalf("schemaVersion = %d, want 1", doc.SchemaVersion)
	}
	if doc.Kind != "legion-skill-evidence-inventory" {
		t.Fatalf("kind = %q, want legion-skill-evidence-inventory", doc.Kind)
	}
	if !strings.Contains(doc.Proof, "literal text assertions") || !strings.Contains(doc.Proof, "no model execution proof") {
		t.Fatalf("proof = %q, want a literal-text, no-model-execution-proof statement", doc.Proof)
	}
	if len(doc.Skills) == 0 {
		t.Fatal("skills is empty, want the repository inventory")
	}
	if doc.StaticChecks == nil {
		t.Fatal("staticChecks is null, want an array")
	}

	tallies := map[string]int{}
	for _, check := range doc.StaticChecks {
		if check.Skill == "" || check.CaseID == "" {
			t.Fatalf("check %+v has an empty skill or caseId", check)
		}
		switch check.Status {
		case skills.StatusPassed, skills.StatusFailed, skills.StatusUnverified:
		default:
			t.Fatalf("check %s/%s has status %q", check.Skill, check.CaseID, check.Status)
		}
		tallies[check.Status]++
	}
	if doc.Counts.Passed != tallies[skills.StatusPassed] ||
		doc.Counts.Failed != tallies[skills.StatusFailed] ||
		doc.Counts.Unverified != tallies[skills.StatusUnverified] {
		t.Fatalf("counts = %+v, tallies from staticChecks = %v", doc.Counts, tallies)
	}

	wantCode := exitOK
	switch {
	case doc.Counts.Failed > 0:
		wantCode = exitFailed
	case doc.Counts.Unverified > 0 || doc.Counts.Passed == 0:
		wantCode = exitInvalid
	}
	if code != wantCode {
		t.Fatalf("exit code = %d, want %d for counts %+v", code, wantCode, doc.Counts)
	}
}

func TestStaticEvidenceExitCodes(t *testing.T) {
	tests := []struct {
		name       string
		evals      string
		wantCode   int
		wantCounts counts
	}{
		{"passed", staticEvals(passEntry), exitOK, counts{Passed: 1}},
		{"failed", staticEvals(failEntry), exitFailed, counts{Failed: 1}},
		{"unverified", staticEvals(unverifiedRow), exitInvalid, counts{Unverified: 1}},
		{"passed and unverified", staticEvals(passEntry + "," + unverifiedRow), exitInvalid, counts{Passed: 1, Unverified: 1}},
		{"failed wins over unverified", staticEvals(failEntry + "," + unverifiedRow), exitFailed, counts{Failed: 1, Unverified: 1}},
		{"no static checks", "{" + modelFreeEntry + "}", exitInvalid, counts{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := writeRepo(t, demoDoc, tt.evals)
			code, stdout, stderr := runCapture(t, root)
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d; stderr: %s", code, tt.wantCode, stderr)
			}
			if stderr != "" {
				t.Fatalf("stderr = %q, want empty", stderr)
			}
			doc := decodeEvidence(t, stdout)
			if doc.Counts != tt.wantCounts {
				t.Fatalf("counts = %+v, want %+v", doc.Counts, tt.wantCounts)
			}
			if doc.StaticChecks == nil {
				t.Fatal("staticChecks is null, want an array")
			}
			want := tt.wantCounts.Passed + tt.wantCounts.Failed + tt.wantCounts.Unverified
			if len(doc.StaticChecks) != want {
				t.Fatalf("len(staticChecks) = %d, want %d", len(doc.StaticChecks), want)
			}
		})
	}
}

func TestStaticEvidenceInvalidInputIsInvalid(t *testing.T) {
	root := writeRepo(t, demoDoc, staticEvals(`{"mode":"static","assertions":[{"type":"required_text","value":"One inspection"}]}`))
	code, stdout, stderr := runCapture(t, root)
	if code != exitInvalid {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
	if strings.TrimSpace(stderr) == "" {
		t.Fatal("stderr is empty, want an error message")
	}
}

func TestMissingRepositoryIsInvalid(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	code, stdout, stderr := runCapture(t, missing)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
	if strings.TrimSpace(stderr) == "" {
		t.Fatal("stderr is empty, want an error message")
	}
}

func TestHelpExitsZero(t *testing.T) {
	for _, arg := range []string{"-h", "--help", "help"} {
		code, stdout, _ := runCapture(t, arg)
		if code != 0 {
			t.Fatalf("%s: exit code = %d, want 0", arg, code)
		}
		if !strings.Contains(stdout, "Usage") {
			t.Fatalf("%s: stdout = %q, want usage text", arg, stdout)
		}
		if !strings.Contains(stdout, "literal text assertions, no model execution proof") {
			t.Fatalf("%s: stdout = %q, want the literal-text, no-model-execution-proof statement", arg, stdout)
		}
	}
}

func TestTooManyArgumentsIsInvalid(t *testing.T) {
	code, stdout, stderr := runCapture(t, "../..", "../../docs")
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
	if strings.TrimSpace(stderr) == "" {
		t.Fatal("stderr is empty, want an error message")
	}
}

func TestDefaultRootIsWorkingDirectory(t *testing.T) {
	root := writeRepo(t, demoDoc, staticEvals(passEntry))
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	codeDefault, outDefault, errDefault := runCapture(t)
	codeExplicit, outExplicit, errExplicit := runCapture(t, root)
	if codeDefault != codeExplicit || outDefault != outExplicit || errDefault != errExplicit {
		t.Fatalf("default root differs from explicit root: codes %d/%d", codeDefault, codeExplicit)
	}
}
