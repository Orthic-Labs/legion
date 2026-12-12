package audit

import (
	"bytes"
	"errors"
	"testing"
)

func TestBuildPythonInputManifestExactLiteral(t *testing.T) {
	stage := PythonStage{Files: []PythonStagedFile{
		{Path: "pkg/b.py", Size: 1, Digest: blobContentDigest([]byte("b"))},
		{Path: "a.py", Size: 1, Digest: blobContentDigest([]byte("a"))},
	}, TotalBytes: 2}
	got, err := BuildPythonInputManifest("/repo", stage)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"schema":"legion-python-frozen-inputs/1","originalRoot":"/repo","files":{"a.py":"sha256:ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb","pkg/b.py":"sha256:3e23e8160039594a33894f6564e1b1348bbd7a0088d42c4acb73eeaed59c009d"}}`
	if string(got.Bytes) != want {
		t.Fatalf("manifest=%s want=%s", got.Bytes, want)
	}
	if got.Digest != blobContentDigest(got.Bytes) {
		t.Fatal("manifest digest mismatch")
	}
}

func TestStagePythonManifestTampering(t *testing.T) {
	data := []byte("x=1")
	digest := blobContentDigest(data)
	inv, expected := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: "main.py", Digest: &digest}})
	stage, manifest, err := StagePythonManifest(inv, expected, "/repo", map[string][]byte{"main.py": data})
	if err != nil || stage.TotalBytes != 3 || len(manifest.Bytes) == 0 {
		t.Fatalf("stage=%+v manifest=%+v err=%v", stage, manifest, err)
	}
	data[0] = 'y'
	if _, _, err := StagePythonManifest(inv, expected, "/repo", map[string][]byte{"main.py": data}); !errors.Is(err, ErrPythonStageDigest) {
		t.Fatalf("tampering: %v", err)
	}
	if _, _, err := StagePythonManifest(inv, expected, "/secret/root", map[string][]byte{"main.py": []byte("x=1")}); err != nil {
		t.Fatalf("root should be opaque: %v", err)
	}
	if bytes.Contains(manifest.Bytes, []byte("x=1")) {
		t.Fatal("manifest leaked source bytes")
	}
}

func TestManifestSerdePathEscapingAndBounds(t *testing.T) {
	stage := PythonStage{Files: []PythonStagedFile{{Path: "a&b.py", Digest: blobContentDigest(nil)}}}
	m, err := BuildPythonInputManifest("/a&b\u2028", stage)
	if err != nil || !bytes.Contains(m.Bytes, []byte("\"originalRoot\":\"/a&b\u2028\"")) || !bytes.Contains(m.Bytes, []byte("a&b.py")) {
		t.Fatalf("unexpected serde encoding: %q %v", m.Bytes, err)
	}
	if _, err := BuildPythonInputManifest(string(bytes.Repeat([]byte{'a'}, PythonManifestMaxBytes)), stage); !errors.Is(err, ErrPythonManifestLimit) {
		t.Fatal("oversize manifest not rejected")
	}
	stage.TotalBytes = 1
	if _, err := BuildPythonInputManifest("/repo", stage); !errors.Is(err, ErrPythonManifest) {
		t.Fatal("inconsistent byte count not rejected")
	}
}
