package main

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

const skillBody = "---\nname: demo\ndescription: Demo skill.\n---\n\nOne inspection per request.\n"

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
	return fmt.Sprintf("---\nname: %s\ndescription: Alias of legion:%s.\ndisable-model-invocation: true\nmetadata:\n  legion:\n    tier: alias\n    alias_of: %s\n---\nAlias of `legion:%s`. Load that skill.\n", alias, target, target, target)
}

func writePassingRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	fileSHA := sha(skillBody)
	digest := sha("SKILL.md\x00" + fileSHA + "\n")
	manifest := fmt.Sprintf(`{"schema":1,"package":{"kind":"skill-library"},"skills":[{"id":"demo","version":"1.0.0","path":"library/core/demo","digest":%q,"domain":"core","files":[{"path":"SKILL.md","sha256":%q,"size":%d}]}]}`, digest, fileSHA, len(skillBody))
	writeFile(t, filepath.Join(root, "skill-library", "library", "manifest.json"), manifest)
	writeFile(t, filepath.Join(root, "skill-library", "library", "core", "demo", "SKILL.md"), skillBody)
	writeFile(t, filepath.Join(root, "adapters", "plugin", "library.lock.json"), `{"entries":[{"id":"debug"},{"id":"build"},{"id":"plan"},{"id":"commit"},{"id":"learn"}]}`)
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
