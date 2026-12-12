package audit

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotPythonTreeClosureAndTamper(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	stage := filepath.Join(root, "stage")
	if err := os.MkdirAll(filepath.Join(source, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(stage, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	data := []byte("x=1\n")
	for _, p := range []string{filepath.Join(source, "pkg", "main.py"), filepath.Join(stage, "pkg", "main.py")} {
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	digest := blobContentDigest(data)
	inv, expected := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: "pkg/main.py", Digest: &digest}})
	_, manifest, err := StagePythonManifest(inv, expected, source, map[string][]byte{"pkg/main.py": data})
	if err != nil {
		t.Fatal(err)
	}
	got, err := SnapshotPythonTree(inv, expected, manifest.Bytes, manifest.Digest, stage)
	if err != nil || got.StagedFiles["pkg/main.py"] != digest {
		t.Fatalf("snapshot=%+v err=%v", got, err)
	}
	if err := os.WriteFile(filepath.Join(stage, "extra.py"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := SnapshotPythonTree(inv, expected, manifest.Bytes, manifest.Digest, stage); !errors.Is(err, ErrPythonSnapshotSource) {
		t.Fatalf("extra=%v", err)
	}
	if err := os.Remove(filepath.Join(stage, "extra.py")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "pkg", "main.py"), []byte("x=2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := SnapshotPythonTree(inv, expected, manifest.Bytes, manifest.Digest, stage); !errors.Is(err, ErrPythonSnapshotSource) {
		t.Fatalf("tamper=%v", err)
	}
}

func TestPythonTreeRejectsSameSizeReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.py")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := openPythonTree(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	before, err := r.Lstat("x.py")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".orig"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readPythonFile(r, "x.py", before, 3); !errors.Is(err, ErrPythonTreeType) {
		t.Fatalf("replacement: %v", err)
	}
}
