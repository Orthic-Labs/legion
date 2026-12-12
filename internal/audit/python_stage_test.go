package audit

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func stageScope(files map[string][]byte, order ...string) PythonScope {
	s := PythonScope{DigestVerified: true}
	for _, p := range order {
		s.Entries = append(s.Entries, PythonEntry{Path: p, Digest: blobContentDigest(files[p])})
	}
	return s
}

func TestStagePythonBytesAccepts(t *testing.T) {
	files := map[string][]byte{"a.py": []byte("x=1\n"), "pkg/b.py": []byte("y=2\n"), "empty.py": {}}
	got, err := stagePythonBytes(stageScope(files, "a.py", "pkg/b.py", "empty.py"), files)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != 3 || got.TotalBytes != 8 || got.Files[2].Size != 0 {
		t.Fatalf("unexpected result %+v", got)
	}
}

func TestStagePythonBytesEmptyVersusMissing(t *testing.T) {
	scope := stageScope(map[string][]byte{"e.py": nil}, "e.py")
	if _, err := stagePythonBytes(scope, map[string][]byte{"e.py": nil}); err != nil {
		t.Fatalf("nil bytes under a present key is an empty file: %v", err)
	}
	if _, err := stagePythonBytes(scope, map[string][]byte{}); !errors.Is(err, ErrPythonStageMissing) {
		t.Fatalf("absent key must be missing: %v", err)
	}
	if _, err := stagePythonBytes(scope, map[string][]byte{"e.py": []byte("x")}); !errors.Is(err, ErrPythonStageDigest) {
		t.Fatalf("non-empty bytes for empty digest must fail: %v", err)
	}
}

func TestStagePythonBytesRefusals(t *testing.T) {
	files := map[string][]byte{"a.py": []byte("x")}
	good := stageScope(files, "a.py")
	unverified := good
	unverified.DigestVerified = false
	dup := good
	dup.Entries = append(append([]PythonEntry{}, good.Entries...), good.Entries[0])
	oversizeDigest := PythonScope{DigestVerified: true, Entries: []PythonEntry{{Path: "a.py", Digest: "oversize:33554433:sha1:" + strings.Repeat("0", 40)}}}
	noDigest := PythonScope{DigestVerified: true, Entries: []PythonEntry{{Path: "a.py"}}}
	cases := []struct {
		name  string
		scope PythonScope
		files map[string][]byte
		want  error
	}{
		{"unverified scope", unverified, files, ErrPythonStageScope},
		{"empty scope", PythonScope{DigestVerified: true}, files, ErrPythonStageCount},
		{"duplicate path", dup, files, ErrPythonStageDuplicate},
		{"unknown supplied path", good, map[string][]byte{"a.py": []byte("x"), "z.py": nil}, ErrPythonStageUnknown},
		{"tampered bytes", good, map[string][]byte{"a.py": []byte("y")}, ErrPythonStageDigest},
		{"oversize digest", oversizeDigest, files, ErrPythonStageDigest},
		{"missing digest", noDigest, files, ErrPythonStageDigest},
	}
	for _, c := range cases {
		got, err := stagePythonBytes(c.scope, c.files)
		if !errors.Is(err, c.want) || len(got.Files) != 0 || got.TotalBytes != 0 {
			t.Errorf("%s: err=%v result=%+v", c.name, err, got)
		}
	}
}

func TestStagePythonBytesPaths(t *testing.T) {
	for _, p := range []string{"", "/abs.py", "../x.py", "a/../x.py", "a//b.py", "./a.py", "a/", "a\\b.py", "a\x00b.py"} {
		scope := PythonScope{DigestVerified: true, Entries: []PythonEntry{{Path: p, Digest: blobContentDigest(nil)}}}
		if _, err := stagePythonBytes(scope, map[string][]byte{p: nil}); !errors.Is(err, ErrPythonStagePath) {
			t.Errorf("path %q: %v", p, err)
		}
	}
}

func TestPythonStagePathsPOSIXPolicy(t *testing.T) {
	for _, p := range []string{"a:b.py", "a\nb.py"} {
		if !pythonStagePathOKForHost(p, false) {
			t.Errorf("POSIX path %q was rejected", p)
		}
	}
}

func TestPythonStagePathsWindowsPolicy(t *testing.T) {
	for _, p := range []string{"a:b.py", "a\\b.py", "a\x00b.py", "a\nb.py", "a\x7fb.py"} {
		if pythonStagePathOKForHost(p, true) {
			t.Errorf("Windows path %q was accepted", p)
		}
	}
}

func TestStagePythonBytesCountLimit(t *testing.T) {
	files := map[string][]byte{}
	var order []string
	for i := 0; i <= PythonStageMaxFiles; i++ {
		p := fmt.Sprintf("f%d.py", i)
		files[p] = nil
		order = append(order, p)
	}
	if _, err := stagePythonBytes(stageScope(files, order...), files); !errors.Is(err, ErrPythonStageCount) {
		t.Fatalf("4097 files: %v", err)
	}
	if _, err := stagePythonBytes(stageScope(files, order[:PythonStageMaxFiles]...), mapSubset(files, order[:PythonStageMaxFiles])); err != nil {
		t.Fatalf("4096 files: %v", err)
	}
}

func mapSubset(m map[string][]byte, keys []string) map[string][]byte {
	out := make(map[string][]byte, len(keys))
	for _, k := range keys {
		out[k] = m[k]
	}
	return out
}

func TestStagePythonBytesTotalBudget(t *testing.T) {
	half := make([]byte, PythonStageMaxBytes/2)
	files := map[string][]byte{"a.py": half, "b.py": half}
	got, err := stagePythonBytes(stageScope(files, "a.py", "b.py"), files)
	if err != nil || got.TotalBytes != PythonStageMaxBytes {
		t.Fatalf("exactly at budget must pass: %v", err)
	}
	files["c.py"] = []byte("x")
	if _, err := stagePythonBytes(stageScope(files, "a.py", "b.py", "c.py"), files); !errors.Is(err, ErrPythonStageLimit) {
		t.Fatalf("one byte over budget: %v", err)
	}
}

func TestStagePythonBytesErrorsRedacted(t *testing.T) {
	secret := "secret/dir/token.py"
	scope := PythonScope{DigestVerified: true, Entries: []PythonEntry{{Path: secret, Digest: blobContentDigest([]byte("a"))}}}
	for _, files := range []map[string][]byte{{}, {secret: []byte("b")}, {secret: []byte("a"), "other/leak.py": nil}} {
		_, err := stagePythonBytes(scope, files)
		if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "leak") || strings.Contains(err.Error(), "sha256:") {
			t.Errorf("error not redacted: %v", err)
		}
	}
}

func TestStagePythonBindsInventory(t *testing.T) {
	data := []byte("x=1")
	digest := blobContentDigest(data)
	inv, expected := kotlinScopeInventory(t, []inventoryEntryDoc{{Path: "main.py", Digest: &digest}})
	files := map[string][]byte{"main.py": data}
	if result, err := StagePythonBytes(inv, expected, files); err != nil || result.TotalBytes != 3 {
		t.Fatalf("bound stage: %+v %v", result, err)
	}
	if _, err := StagePythonBytes(inv, digest, files); !errors.Is(err, ErrPythonStageScope) {
		t.Fatalf("file digest substituted for inventory: %v", err)
	}
	data[2] = '2'
	if _, err := StagePythonBytes(inv, expected, files); !errors.Is(err, ErrPythonStageDigest) {
		t.Fatalf("changed bytes: %v", err)
	}
}
