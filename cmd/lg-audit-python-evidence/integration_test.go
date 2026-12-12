package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/audit"
)

func pythonFixture(t *testing.T) (source, stage, inventory, inventoryDigest, manifest, manifestDigest string) {
	t.Helper()
	source, stage = t.TempDir(), t.TempDir()
	data := []byte("x = 1\n")
	if err := os.WriteFile(filepath.Join(source, "main.py"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "main.py"), data, 0600); err != nil {
		t.Fatal(err)
	}
	content := sha256.Sum256(data)
	blob := "sha256:" + hex.EncodeToString(content[:])
	tuple := `[1,"fixture","generation-1",[{"dependencies":[],"digest":"` + blob + `","packageScripts":[],"path":"main.py","sourceFile":true,"symbols":[]}]]`
	invSum := sha256.Sum256([]byte(tuple))
	inventoryDigest = "sha256:" + hex.EncodeToString(invSum[:])
	inventoryBytes := []byte(`{"schemaVersion":1,"repositoryId":"fixture","generation":"generation-1","entries":[{"path":"main.py","symbols":[],"dependencies":[],"packageScripts":[],"sourceFile":true,"digest":"` + blob + `"}],"digest":"` + inventoryDigest + `"}`)
	inventoryPath := filepath.Join(t.TempDir(), "inventory.json")
	if err := os.WriteFile(inventoryPath, inventoryBytes, 0600); err != nil {
		t.Fatal(err)
	}
	_, m, err := audit.StagePythonManifest(inventoryBytes, inventoryDigest, source, map[string][]byte{"main.py": data})
	if err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(manifestPath, m.Bytes, 0600); err != nil {
		t.Fatal(err)
	}
	return source, stage, inventoryPath, inventoryDigest, manifestPath, m.Digest
}

func TestRunOfflinePythonEvidenceFixtures(t *testing.T) {
	source, stage, inventory, invDigest, manifest, manifestDigest := pythonFixture(t)
	stdout := filepath.Join(t.TempDir(), "stdout")
	if err := os.WriteFile(stdout, []byte(`{"done":1,"files":["main.py"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	args := []string{"--inventory", inventory, "--inventory-digest", invDigest, "--manifest", manifest, "--manifest-digest", manifestDigest, "--original-source", source, "--stage-root", stage, "--tool", "compile", "--exit-code", "0", "--stdout", stdout}
	if code := run(args, &out, &errOut); code != exitOK {
		t.Fatalf("compile code=%d stderr=%q", code, errOut.String())
	}
	var result resultJSON
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || result.Status != "clean" || result.CheckedFiles != 1 || result.ExecutionProven || result.CoverageProven {
		t.Fatalf("compile output=%q err=%v", out.String(), err)
	}
	if err := os.WriteFile(stdout, []byte(`[{"filename":"main.py","code":"E501","location":{"row":1,"column":1},"message":"line too long"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	args = []string{"--inventory", inventory, "--inventory-digest", invDigest, "--manifest", manifest, "--manifest-digest", manifestDigest, "--original-source", source, "--stage-root", stage, "--tool", "ruff", "--exit-code", "1", "--stdout", stdout}
	if code := run(args, &out, &errOut); code != exitGaps {
		t.Fatalf("ruff code=%d stderr=%q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "E501") {
		t.Fatalf("ruff output=%q", out.String())
	}
	out.Reset()
	errOut.Reset()
	args[3] = "sha256:" + strings.Repeat("0", 64)
	if code := run(args, &out, &errOut); code != exitInvalid || out.Len() != 0 {
		t.Fatalf("tampered code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
}

func TestMypyNeedsCapturedEmptyStderr(t *testing.T) {
	source, stage, inventory, id, manifest, digest := pythonFixture(t)
	report := filepath.Join(t.TempDir(), "stdout")
	if err := os.WriteFile(report, []byte("Success: no issues found in 1 source file"), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--inventory", inventory, "--inventory-digest", id, "--manifest", manifest, "--manifest-digest", digest, "--original-source", source, "--stage-root", stage, "--tool", "mypy", "--exit-code", "0", "--stdout", report}
	if run(args, &bytes.Buffer{}, &bytes.Buffer{}) != exitInvalid {
		t.Fatal("missing stderr accepted")
	}
	path := filepath.Join(t.TempDir(), "stderr")
	args = append(args, "--stderr", path)
	for _, tc := range []struct {
		data string
		want int
	}{{" ", exitInvalid}, {"", exitOK}} {
		if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
			t.Fatal(err)
		}
		if got := run(args, &bytes.Buffer{}, &bytes.Buffer{}); got != tc.want {
			t.Fatalf("stderr %q: %d", tc.data, got)
		}
	}
}
