package audit

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyPythonEvidenceBindsRuffAndValidatesBeforeTruncation(t *testing.T) {
	root := t.TempDir()
	data := []byte("x = 1\n")
	if err := os.WriteFile(filepath.Join(root, "a.py"), data, 0600); err != nil {
		t.Fatal(err)
	}
	d := blobContentDigest(data)
	inv, id := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: "a.py", Digest: &d}})
	_, manifest, err := StagePythonManifest(inv, id, root, map[string][]byte{"a.py": data})
	if err != nil {
		t.Fatal(err)
	}
	report := []byte(`[{"filename":"a.py","code":"E1","location":{"row":1,"column":1},"message":"bad"}]`)
	exit := 1
	out, err := VerifyPythonEvidence(PythonEvidenceInput{Inventory: inv, ExpectedInventoryDigest: id, RawManifest: manifest.Bytes, ExpectedManifestDigest: manifest.Digest, StageRoot: root, Tool: PythonEvidenceRuff, ExitCode: &exit, Stdout: report, MaxFindings: 0})
	if err != nil || out.Status != string(PythonRuffFindings) || out.FindingsTruncated != 1 || len(out.Findings) != 0 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestVerifyPythonEvidenceRejectsOutOfStageAndStderr(t *testing.T) {
	root := t.TempDir()
	data := []byte("x = 1\n")
	if err := os.WriteFile(filepath.Join(root, "a.py"), data, 0600); err != nil {
		t.Fatal(err)
	}
	d := blobContentDigest(data)
	inv, id := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: "a.py", Digest: &d}})
	_, manifest, err := StagePythonManifest(inv, id, root, map[string][]byte{"a.py": data})
	if err != nil {
		t.Fatal(err)
	}
	exit := 1
	report := []byte(`[{"filename":"b.py","code":"E1","location":{"row":1,"column":1},"message":"bad"}]`)
	_, err = VerifyPythonEvidence(PythonEvidenceInput{Inventory: inv, ExpectedInventoryDigest: id, RawManifest: manifest.Bytes, ExpectedManifestDigest: manifest.Digest, StageRoot: root, Tool: PythonEvidenceRuff, ExitCode: &exit, Stdout: report})
	if !errors.Is(err, ErrPythonEvidenceFinding) {
		t.Fatalf("path err=%v", err)
	}
	_, err = VerifyPythonEvidence(PythonEvidenceInput{Inventory: inv, ExpectedInventoryDigest: id, RawManifest: manifest.Bytes, ExpectedManifestDigest: manifest.Digest, StageRoot: root, Tool: PythonEvidenceMypy, ExitCode: &exit, Stdout: []byte("[]"), Stderr: []byte("warning")})
	if !errors.Is(err, ErrPythonEvidenceStderr) {
		t.Fatalf("stderr err=%v", err)
	}
}

func TestVerifyPythonEvidenceRejectsInvalidExitAndTraversalAlias(t *testing.T) {
	root := t.TempDir()
	data := []byte("x = 1\n")
	if err := os.WriteFile(filepath.Join(root, "a.py"), data, 0600); err != nil {
		t.Fatal(err)
	}
	d := blobContentDigest(data)
	inv, id := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: "a.py", Digest: &d}})
	_, manifest, err := StagePythonManifest(inv, id, root, map[string][]byte{"a.py": data})
	if err != nil {
		t.Fatal(err)
	}
	report := []byte(`[{"filename":"a.py","code":"E1","location":{"row":1,"column":1},"message":"bad"}]`)
	badExit := 2
	if _, err = VerifyPythonEvidence(PythonEvidenceInput{Inventory: inv, ExpectedInventoryDigest: id, RawManifest: manifest.Bytes, ExpectedManifestDigest: manifest.Digest, StageRoot: root, Tool: PythonEvidenceRuff, ExitCode: &badExit, Stdout: report}); !errors.Is(err, ErrPythonEvidenceReport) {
		t.Fatalf("exit err=%v", err)
	}
	exit := 1
	traversal := []byte(`[{"filename":"sub/../a.py","code":"E1","location":{"row":1,"column":1},"message":"bad"}]`)
	if _, err = VerifyPythonEvidence(PythonEvidenceInput{Inventory: inv, ExpectedInventoryDigest: id, RawManifest: manifest.Bytes, ExpectedManifestDigest: manifest.Digest, StageRoot: root, Tool: PythonEvidenceRuff, ExitCode: &exit, Stdout: traversal}); !errors.Is(err, ErrPythonEvidenceFinding) {
		t.Fatalf("traversal err=%v", err)
	}
}

func TestVerifyPythonEvidenceMypyPositiveNormalizesWindowsPath(t *testing.T) {
	root := t.TempDir()
	data := []byte("x = 1\n")
	if err := os.MkdirAll(filepath.Join(root, "pkg"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pkg", "a.py"), data, 0600); err != nil {
		t.Fatal(err)
	}
	d := blobContentDigest(data)
	inv, id := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: "pkg/a.py", Digest: &d}})
	_, manifest, err := StagePythonManifest(inv, id, root, map[string][]byte{"pkg/a.py": data})
	if err != nil {
		t.Fatal(err)
	}
	exit := 1
	report := []byte("pkg\\a.py:1: error: bad [misc]\nFound 1 error in 1 file (checked 1 source file)\n")
	out, err := VerifyPythonEvidence(PythonEvidenceInput{Inventory: inv, ExpectedInventoryDigest: id, RawManifest: manifest.Bytes, ExpectedManifestDigest: manifest.Digest, StageRoot: root, Tool: PythonEvidenceMypy, ExitCode: &exit, Stdout: report, Stderr: []byte{}, MaxFindings: 10})
	if err != nil || out.CheckedFiles != 1 || out.AffectedFiles != 1 || len(out.Findings) != 1 || out.Findings[0].Path != "pkg/a.py" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestPythonEvidenceSeparatesConfigFromSource(t *testing.T) {
	root := t.TempDir()
	files := map[string][]byte{"a.py": []byte("x=1"), "pyproject.toml": []byte("[tool.mypy]")}
	for path, data := range files {
		if err := os.WriteFile(filepath.Join(root, path), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	a, b := blobContentDigest(files["a.py"]), blobContentDigest(files["pyproject.toml"])
	inv, id := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: "a.py", Digest: &a}, {Path: "pyproject.toml", Digest: &b}})
	_, m, err := StagePythonManifest(inv, id, root, files)
	if err != nil {
		t.Fatal(err)
	}
	exit := 0
	in := PythonEvidenceInput{Inventory: inv, ExpectedInventoryDigest: id, RawManifest: m.Bytes, ExpectedManifestDigest: m.Digest, StageRoot: root, Tool: PythonEvidenceCompile, ExitCode: &exit, Stdout: []byte(`{"done":1,"files":["a.py"]}`)}
	out, err := VerifyPythonEvidence(in)
	if err != nil || out.CheckedFiles != 1 || out.CoverageProven {
		t.Fatalf("compile: %+v %v", out, err)
	}
	in.Tool = PythonEvidenceMypy
	in.Stderr = []byte{}
	in.Stdout = []byte("Success: no issues found in 1 source file")
	out, err = VerifyPythonEvidence(in)
	if err != nil || len(out.Gaps) != 0 || out.CheckedFiles != 1 {
		t.Fatalf("mypy: %+v %v", out, err)
	}
	in.Tool = PythonEvidenceRuff
	in.Stdout = []byte("[]")
	in.Stderr = []byte("warning")
	out, err = VerifyPythonEvidence(in)
	if err != nil || len(out.Gaps) == 0 || out.CheckedFiles != 0 {
		t.Fatalf("ruff: %+v %v", out, err)
	}
}
