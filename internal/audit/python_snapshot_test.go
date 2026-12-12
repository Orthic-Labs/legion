package audit

import (
	"errors"
	"testing"
)

func TestSnapshotPythonMatchesSourceStageAndManifest(t *testing.T) {
	data := []byte("x=1")
	digest := blobContentDigest(data)
	inv, expected := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: "main.py", Digest: &digest}})
	_, manifest, err := StagePythonManifest(inv, expected, "/repo", map[string][]byte{"main.py": data})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := SnapshotPython(inv, expected, manifest.Bytes, manifest.Digest, "/repo", map[string][]byte{"main.py": data}, map[string][]byte{"main.py": data})
	if err != nil || snapshot.ManifestDigest != manifest.Digest || snapshot.OriginalFiles["main.py"] != digest || snapshot.StagedFiles["main.py"] != digest {
		t.Fatalf("snapshot=%+v err=%v", snapshot, err)
	}
}

func TestSnapshotPythonRejectsManifestAndPathTampering(t *testing.T) {
	data := []byte("x=1")
	digest := blobContentDigest(data)
	inv, expected := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: "main.py", Digest: &digest}})
	_, manifest, err := StagePythonManifest(inv, expected, "/repo", map[string][]byte{"main.py": data})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SnapshotPython(inv, expected, manifest.Bytes, "sha256:"+string(make([]byte, 64)), "/repo", map[string][]byte{"main.py": data}, map[string][]byte{"main.py": data}); !errors.Is(err, ErrPythonSnapshotDigest) {
		t.Fatalf("manifest digest error=%v", err)
	}
	if _, err := SnapshotPython(inv, expected, manifest.Bytes, manifest.Digest, "/repo", map[string][]byte{"main.py": data}, map[string][]byte{"main.py": []byte("x=2")}); !errors.Is(err, ErrPythonSnapshot) {
		t.Fatalf("staged mismatch error=%v", err)
	}
	if _, err := SnapshotPython(inv, expected, manifest.Bytes, manifest.Digest, "/other", map[string][]byte{"main.py": data}, map[string][]byte{"main.py": data}); !errors.Is(err, ErrPythonSnapshotManifest) {
		t.Fatalf("root mismatch error=%v", err)
	}
}

func TestSnapshotPythonNestedClosure(t *testing.T) {
	const path = "src/main.py"
	source := map[string][]byte{path: []byte("x=1")}
	digest := blobContentDigest(source[path])
	inv, expected := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: path, Digest: &digest}})
	_, m, err := StagePythonManifest(inv, expected, "/repo", source)
	if err != nil {
		t.Fatal(err)
	}
	for _, staged := range []map[string][]byte{nil, {path: source[path], "extra.py": nil}} {
		if _, err := SnapshotPython(inv, expected, m.Bytes, m.Digest, "/repo", source, staged); !errors.Is(err, ErrPythonSnapshot) {
			t.Fatalf("incomplete or extended tree: %v", err)
		}
	}
	changed := map[string][]byte{path: []byte("x=2")}
	if _, err := SnapshotPython(inv, expected, m.Bytes, m.Digest, "/repo", changed, source); !errors.Is(err, ErrPythonSnapshotSource) {
		t.Fatalf("changed nested source: %v", err)
	}
}
