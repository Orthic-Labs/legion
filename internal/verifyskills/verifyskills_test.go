package verifyskills

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/skills"
)

const skillBody = "---\nname: demo\ndescription: Demo skill.\nmetadata:\n  legion:\n    domain: core\n    tier: always\n    version: 1.0.0\n    effects: [source-read]\n    host_requirements: []\n    phone_capable: false\n---\n\nOne inspection per request.\n"

var aliasTargets = map[string]string{
	"debugger": "debug",
	"dispatch": "build",
	"tasklist": "plan",
	"delivery": "commit",
	"gotchas":  "learn",
}

func runCapture(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func decodeReport(t *testing.T, raw string) report {
	t.Helper()
	var rep report
	if err := json.Unmarshal([]byte(raw), &rep); err != nil {
		t.Fatalf("stdout is not a verify report: %v\n%s", err, raw)
	}
	return rep
}

func writeFile(t *testing.T, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func sha(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func aliasStub(alias, target string) string {
	return fmt.Sprintf("---\nname: %s\ndescription: Alias of legion:%s.\ndisable-model-invocation: true\nmetadata:\n  legion:\n    domain: core\n    tier: alias\n    alias_of: %s\n---\nAlias of `legion:%s`. Load that skill.\n", alias, target, target, target)
}

func writePassingRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	fileSHA := sha(skillBody)
	digest := sha("SKILL.md\x00" + fileSHA + "\n")
	manifest := fmt.Sprintf(`{"schema":1,"package":{"kind":"skill-library","name":"legion-skills","version":"1.0.0","source_commit":null,"visibility":"public","stand_in":"membrane-library-format"},"compat":{"manifest_schema":1,"min_host_schema":null},"skills":[{"id":"demo","version":"1.0.0","path":"library/core/demo","digest":%q,"domain":"core","description":"Demo skill.","tier":"always","paths":[],"triggers":[],"roles":[],"disable_model_invocation":false,"effects":["source-read"],"host_requirements":[],"phone_capable":false,"files":[{"path":"SKILL.md","sha256":%q,"size":%d}]}]}`, digest, fileSHA, len(skillBody))
	writeFile(t, filepath.Join(root, "skill-library", "library", "manifest.json"), manifest)
	writeFile(t, filepath.Join(root, "skill-library", "library", "core", "demo", "SKILL.md"), skillBody)
	writeFile(t, filepath.Join(root, "adapters", "plugin", "library.lock.json"), `{"schema":2,"skills":5,"entries":[{"id":"debug","path":"library/core/debug"},{"id":"build","path":"library/core/build"},{"id":"plan","path":"library/core/plan"},{"id":"commit","path":"library/core/commit"},{"id":"learn","path":"library/core/learn"}]}`)
	for alias, target := range aliasTargets {
		writeFile(t, filepath.Join(root, "skills", alias, "SKILL.md"), aliasStub(alias, target))
	}
	return root
}

func TestVerifyActualRepository(t *testing.T) {
	code, stdout, stderr := runCapture(t, "../..")
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	if code != exitOK {
		t.Fatalf("real checkout verification failed (exit %d): %s", code, stdout)
	}
	rep := decodeReport(t, stdout)
	if rep.SchemaVersion != 1 || rep.Kind != "legion-skill-verify" {
		t.Fatalf("schemaVersion %d kind %q, want 1 legion-skill-verify", rep.SchemaVersion, rep.Kind)
	}
	if rep.DevSource.OK != (len(rep.DevSource.Problems) == 0) {
		t.Fatalf("devSource.ok = %v with %d problems", rep.DevSource.OK, len(rep.DevSource.Problems))
	}
	if rep.OK != (rep.DevSource.OK && rep.PinnedAlias.OK) {
		t.Fatalf("ok = %v, want devSource.ok && pinnedAlias.ok", rep.OK)
	}
	wantCode := exitProblem
	if rep.OK {
		wantCode = exitOK
	}
	if code != wantCode {
		t.Fatalf("exit code = %d, want %d", code, wantCode)
	}
}

func TestPassingFixtureExitsZero(t *testing.T) {
	root := writePassingRepo(t)
	code, stdout, stderr := runCapture(t, root)
	if code != exitOK {
		t.Fatalf("exit code = %d, want 0; stderr: %s\n%s", code, stderr, stdout)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	rep := decodeReport(t, stdout)
	if !rep.OK || !rep.DevSource.OK || !rep.PinnedAlias.OK {
		t.Fatalf("report not ok: %+v", rep)
	}
	if rep.DevSource.Skills != 1 || rep.DevSource.Files != 1 || rep.DevSource.Bytes != int64(len(skillBody)) {
		t.Fatalf("devSource counts = %+v, want 1 skill, 1 file, %d bytes", rep.DevSource, len(skillBody))
	}
	if len(rep.PinnedAlias.Mappings) != len(aliasTargets) || len(rep.PinnedAlias.Issues) != 0 {
		t.Fatalf("pinnedAlias = %+v, want %d mappings and no issues", rep.PinnedAlias, len(aliasTargets))
	}
	if rep.DevSource.Problems == nil || rep.PinnedAlias.Issues == nil {
		t.Fatal("problems or issues is null, want arrays")
	}
}

func TestDriftedSourceExitsProblem(t *testing.T) {
	root := writePassingRepo(t)
	writeFile(t, filepath.Join(root, "skill-library", "library", "core", "demo", "SKILL.md"), skillBody+"tampered\n")
	code, stdout, stderr := runCapture(t, root)
	if code != exitProblem {
		t.Fatalf("exit code = %d, want 1; stderr: %s", code, stderr)
	}
	rep := decodeReport(t, stdout)
	if rep.OK || rep.DevSource.OK || !rep.PinnedAlias.OK {
		t.Fatalf("report = %+v, want only devSource failing", rep)
	}
	if !strings.Contains(strings.Join(rep.DevSource.Problems, "\n"), "sha256 mismatch") {
		t.Fatalf("problems = %v, want a sha256 mismatch", rep.DevSource.Problems)
	}
}

func TestMissingAliasExitsProblem(t *testing.T) {
	root := writePassingRepo(t)
	if err := os.RemoveAll(filepath.Join(root, "skills", "debugger")); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := runCapture(t, root)
	if code != exitProblem {
		t.Fatalf("exit code = %d, want 1; stderr: %s", code, stderr)
	}
	rep := decodeReport(t, stdout)
	if rep.OK || rep.PinnedAlias.OK || !rep.DevSource.OK {
		t.Fatalf("report = %+v, want only pinnedAlias failing", rep)
	}
	found := false
	for _, issue := range rep.PinnedAlias.Issues {
		found = found || (issue.Alias == "debugger" && issue.Code == skills.AliasMissing)
	}
	if !found {
		t.Fatalf("issues = %+v, want a missing debugger issue", rep.PinnedAlias.Issues)
	}
}

func TestMissingLibraryIsInvalid(t *testing.T) {
	root := writePassingRepo(t)
	if err := os.RemoveAll(filepath.Join(root, "skill-library")); err != nil {
		t.Fatal(err)
	}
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

func TestMissingLockIsInvalid(t *testing.T) {
	root := writePassingRepo(t)
	if err := os.Remove(filepath.Join(root, "adapters", "plugin", "library.lock.json")); err != nil {
		t.Fatal(err)
	}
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

func TestFileArgumentIsInvalid(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file.txt")
	writeFile(t, file, "not a directory")
	code, stdout, stderr := runCapture(t, file)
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

func TestTooManyArgumentsIsInvalid(t *testing.T) {
	code, stdout, stderr := runCapture(t, "../..", "../../docs")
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

func TestHelpExitsZero(t *testing.T) {
	for _, arg := range []string{"-h", "--help", "help"} {
		code, stdout, _ := runCapture(t, arg)
		if code != exitOK {
			t.Fatalf("%s: exit code = %d, want 0", arg, code)
		}
		if !strings.Contains(stdout, "Usage") {
			t.Fatalf("%s: stdout = %q, want usage text", arg, stdout)
		}
	}
}

const validEvals = `{"schema_version":1,"skill":"demo","should_trigger":[{"id":"a","mode":"static","assertions":["a"]},{"id":"b","mode":"runtime"}],"safety":[{"id":"c","prompt":"x"}]}`

func writeEvalRepo(t *testing.T, evalText string) string {
	t.Helper()
	root := writePassingRepo(t)
	fileSHA := sha(skillBody)
	evalSHA := sha(evalText)
	digest := sha("SKILL.md\x00" + fileSHA + "\nevals/cases.json\x00" + evalSHA + "\n")
	manifest := fmt.Sprintf(`{"schema":1,"package":{"kind":"skill-library","name":"legion-skills","version":"1.0.0","source_commit":null,"visibility":"public","stand_in":"membrane-library-format"},"compat":{"manifest_schema":1,"min_host_schema":null},"skills":[{"id":"demo","version":"1.0.0","path":"library/core/demo","digest":%q,"domain":"core","description":"Demo skill.","tier":"always","paths":[],"triggers":[],"roles":[],"disable_model_invocation":false,"effects":["source-read"],"host_requirements":[],"phone_capable":false,"files":[{"path":"SKILL.md","sha256":%q,"size":%d},{"path":"evals/cases.json","sha256":%q,"size":%d}]}]}`, digest, fileSHA, len(skillBody), evalSHA, len(evalText))
	writeFile(t, filepath.Join(root, "skill-library", "library", "manifest.json"), manifest)
	writeFile(t, filepath.Join(root, "skill-library", "library", "core", "demo", "evals", "cases.json"), evalText)
	return root
}

func TestEvalInventoryOmittedByDefault(t *testing.T) {
	root := writeEvalRepo(t, validEvals)
	code, stdout, stderr := runCapture(t, root)
	if code != exitOK || stderr != "" {
		t.Fatalf("exit = %d, stderr = %q, want 0 and empty", code, stderr)
	}
	if strings.Contains(stdout, "evalInventory") {
		t.Fatalf("default output has an evalInventory section:\n%s", stdout)
	}
}

func TestEvalInventoryCountsDeclarations(t *testing.T) {
	root := writeEvalRepo(t, validEvals)
	for _, args := range [][]string{{"--eval-inventory", root}, {root, "--eval-inventory"}} {
		code, stdout, stderr := runCapture(t, args...)
		if code != exitOK || stderr != "" {
			t.Fatalf("%v: exit = %d, stderr = %q, want 0 and empty", args, code, stderr)
		}
		rep := decodeReport(t, stdout)
		ev := rep.Evals
		if ev == nil {
			t.Fatalf("%v: no evalInventory section:\n%s", args, stdout)
		}
		if !rep.OK || !ev.OK || ev.Executed || ev.Error != "" {
			t.Fatalf("%v: report = %+v, want ok and not executed", args, ev)
		}
		if ev.Skills != 1 || ev.Files != 1 || ev.Cases != 3 || ev.NoMode != 1 || ev.StaticCases != 1 || ev.StaticAsserted != 1 {
			t.Fatalf("%v: counts = %+v, want 1 skill, 1 file, 3 cases, 1 no-mode, 1 static asserted", args, ev)
		}
		if ev.Modes["static"] != 1 || ev.Modes["runtime"] != 1 {
			t.Fatalf("%v: modes = %v, want static 1 and runtime 1", args, ev.Modes)
		}
		if len(ev.Missing) != 0 || len(ev.StructuralErrors) != 0 || len(ev.Unknowns) != 0 {
			t.Fatalf("%v: findings = %+v, want none", args, ev)
		}
		if !strings.Contains(ev.Proof, "no model proof") {
			t.Fatalf("%v: proof = %q, want the no-model-proof note", args, ev.Proof)
		}
	}
}

func TestEvalInventoryMissingEvalsIsNotFailure(t *testing.T) {
	root := writePassingRepo(t)
	code, stdout, _ := runCapture(t, "--eval-inventory", root)
	if code != exitOK {
		t.Fatalf("exit code = %d, want 0", code)
	}
	ev := decodeReport(t, stdout).Evals
	if ev == nil || !ev.OK || len(ev.Missing) != 1 || ev.Missing[0] != "demo" {
		t.Fatalf("evalInventory = %+v, want ok with demo missing", ev)
	}
}

func TestEvalInventoryStructuralErrorExitsProblem(t *testing.T) {
	root := writeEvalRepo(t, `{"schema_version":1,"should_trigger":"oops"}`)
	code, stdout, _ := runCapture(t, "--eval-inventory", root)
	if code != exitProblem {
		t.Fatalf("exit code = %d, want 1", code)
	}
	rep := decodeReport(t, stdout)
	ev := rep.Evals
	if rep.OK || ev == nil || ev.OK || len(ev.StructuralErrors) != 1 {
		t.Fatalf("report = %+v, want one structural error and failing ok", rep)
	}
	if ev.StructuralErrors[0].Skill != "demo" || ev.StructuralErrors[0].Path != "evals/cases.json" {
		t.Fatalf("finding = %+v, want demo at evals/cases.json", ev.StructuralErrors[0])
	}
}

func TestEvalInventoryUnknownsDoNotFail(t *testing.T) {
	cases := []struct {
		name, text, problem string
	}{
		{"unknown mode", `{"schema_version":1,"skill":"demo","safety":[{"id":"d","mode":"weird"}]}`, "unknown mode weird"},
		{"unknown shape", `{"schema_version":1,"notes":"x"}`, "no known suite group or cards"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := writeEvalRepo(t, tc.text)
			code, stdout, _ := runCapture(t, "--eval-inventory", root)
			if code != exitOK {
				t.Fatalf("exit code = %d, want 0", code)
			}
			ev := decodeReport(t, stdout).Evals
			if ev == nil || !ev.OK || len(ev.StructuralErrors) != 0 || len(ev.Unknowns) != 1 {
				t.Fatalf("evalInventory = %+v, want ok with one unknown", ev)
			}
			if ev.Unknowns[0].Problem != tc.problem {
				t.Fatalf("unknown problem = %q, want %q", ev.Unknowns[0].Problem, tc.problem)
			}
		})
	}
}

func TestEvalInventoryIntegrityFailureIsReported(t *testing.T) {
	root := writeEvalRepo(t, validEvals)
	writeFile(t, filepath.Join(root, "skill-library", "library", "core", "demo", "evals", "cases.json"), validEvals+" ")
	code, stdout, _ := runCapture(t, "--eval-inventory", root)
	if code != exitProblem {
		t.Fatalf("exit code = %d, want 1", code)
	}
	rep := decodeReport(t, stdout)
	if rep.DevSource.OK || rep.Evals == nil || rep.Evals.OK || rep.Evals.Error == "" {
		t.Fatalf("report = %+v, want failing devSource and an evalInventory error", rep)
	}
}

func TestEvalInventoryRejectsLinkedRoot(t *testing.T) {
	root := writeEvalRepo(t, validEvals)
	link := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{evalFlag, link}, &out, &stderr); code != exitInvalid || out.Len() != 0 {
		t.Fatalf("linked source root accepted: %d, %s", code, out.String())
	}
}
