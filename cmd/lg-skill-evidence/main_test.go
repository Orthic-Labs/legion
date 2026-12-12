package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCapture(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func decodeInventory(t *testing.T, raw string) map[string]json.RawMessage {
	t.Helper()
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatalf("stdout is not a JSON object: %v\n%s", err, raw)
	}
	return doc
}

func TestInventoryOfRealRepository(t *testing.T) {
	code, stdout, stderr := runCapture(t, "../..")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr: %s", code, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	doc := decodeInventory(t, stdout)

	var schemaVersion int
	if err := json.Unmarshal(doc["schemaVersion"], &schemaVersion); err != nil || schemaVersion != 1 {
		t.Fatalf("schemaVersion = %s, want 1", doc["schemaVersion"])
	}
	var kind string
	if err := json.Unmarshal(doc["kind"], &kind); err != nil || kind != "legion-skill-evidence-inventory" {
		t.Fatalf("kind = %s, want legion-skill-evidence-inventory", doc["kind"])
	}
	var proof string
	if err := json.Unmarshal(doc["proof"], &proof); err != nil || !strings.Contains(proof, "specification only") || !strings.Contains(proof, "no execution proof") {
		t.Fatalf("proof = %s, want a specification-only, no-execution-proof statement", doc["proof"])
	}
	if !strings.HasPrefix(string(doc["skills"]), "[") {
		t.Fatalf("skills = %s, want a JSON array", doc["skills"])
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
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	codeDefault, outDefault, _ := runCapture(t)
	codeExplicit, outExplicit, _ := runCapture(t, wd)
	if codeDefault != codeExplicit || outDefault != outExplicit {
		t.Fatalf("default root differs from explicit cwd: codes %d/%d", codeDefault, codeExplicit)
	}
}
