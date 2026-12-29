package hooks

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"testing"
)

// scratchSample is an absolute path inside the sanctioned scratch root of the
// host platform.
func scratchSample(name string) string {
	if runtime.GOOS == "windows" {
		return `D:\scratch\lane\` + name
	}
	return "/Volumes/D/scratch/lane/" + name
}

func TestScratchResolvesInsideForNewFiles(t *testing.T) {
	if !scratchResolvesInside(scratchSample("new.txt")) {
		t.Fatal("a scratch file that does not exist yet must resolve inside scratch")
	}
	if scratchResolvesInside(scratchSample("../../outside.txt")) {
		t.Fatal("a path that leaves scratch must not resolve inside it")
	}
}

func TestNormalizedEditPathsSkipsOnlyScratchPaths(t *testing.T) {
	root := t.TempDir()
	only := hgEditEnv(root, "write", "Write", map[string]any{"file_path": scratchSample("a.txt")})
	paths, err := NormalizedEditPaths(only, root)
	if err != nil || len(paths) != 0 {
		t.Fatalf("a scratch-only edit has no project paths: %v %v", paths, err)
	}
	if !scratchOnlyEdit(only) {
		t.Fatal("scratchOnlyEdit must recognise a scratch-only call")
	}
	if got, err := ClassifyOperation(only, root, ClassificationPolicy{ProtectedPath: func(string) bool { return false }}); err != nil || got != OpEdit {
		t.Fatalf("a scratch-only edit classifies as an ordinary edit, got %q %v", got, err)
	}
	patch := "*** Begin Patch\n*** Add File: " + scratchSample("p.txt") + "\n+x\n*** Add File: src/real.go\n+y\n*** End Patch"
	mixed := hgEditEnv(root, "patch", "apply_patch", map[string]any{"input": patch})
	paths, err = NormalizedEditPaths(mixed, root)
	if err != nil || len(paths) != 1 || paths[0] != "src/real.go" {
		t.Fatalf("only the repository path is kept: %v %v", paths, err)
	}
	if scratchOnlyEdit(mixed) {
		t.Fatal("a mixed patch is not scratch-only")
	}
	outside := hgEditEnv(root, "write", "Write", map[string]any{"file_path": outsideSample(root)})
	if _, err := NormalizedEditPaths(outside, root); err == nil {
		t.Fatal("a non-scratch outside path must still be an error")
	}
	if scratchOnlyEdit(outside) {
		t.Fatal("an outside path is not a scratch path")
	}
}

// A sibling of t.TempDir can itself be an approved scratch path. Supply
// a path outside both roots without touching anything there.
func outsideSample(root string) string {
	return filepath.Join(filepath.VolumeName(root)+string(filepath.Separator), "legion-outside-test", "x.txt")
}

func TestScratchOnlyEditRejectsMalformedInput(t *testing.T) {
	for _, env := range []Envelope{
		{},
		{Tool: &Tool{Kind: "edit"}},
		{Tool: &Tool{Kind: "shell", Input: map[string]json.RawMessage{}}},
		hgEditEnv("", "edit", "Edit", map[string]any{"file_path": scratchSample("a"), "path": scratchSample("b")}),
		hgEditEnv("", "patch", "apply_patch", map[string]any{"input": "no files"}),
	} {
		if scratchOnlyEdit(env) {
			t.Errorf("malformed call accepted: %+v", env)
		}
	}
}
