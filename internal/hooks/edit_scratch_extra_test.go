package hooks

import (
	"encoding/json"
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

func TestInScratchRootWindowsPathForms(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skipf("Windows path forms are not meaningful on %s", runtime.GOOS)
	}
	for _, tc := range []struct {
		name, path string
		want       bool
	}{
		{"verbatim prefix", `\\?\D:\scratch\x`, true},
		{"git bash drive form", "/d/scratch/x", true},
		{"wsl drive form", "/mnt/d/scratch/x", true},
		{"inner dot-dot stays inside", `D:\scratch\a\..\b`, true},
		{"dot-dot out and back in", `D:\scratch\..\scratch\x`, true},
		{"stream suffix on a file", `D:\scratch\x.txt:stream`, true},
		{"trailing dot on the root segment", `D:\scratch.\x`, true},
		{"unc path never qualifies", `\\server\share\scratch\x`, false},
		{"unc verbatim never qualifies", `\\?\UNC\D\scratch\x`, false},
		{"drive relative form", `D:scratch\x`, false},
		{"other directory on the same drive", `D:\Claude\legion\AGENTS.md`, false},
		{"root with a trailing separator", `D:\scratch\`, false},
		{"sibling with the root as a prefix", `D:\scratch2\x`, false},
	} {
		if got := inScratchRoot(tc.path); got != tc.want {
			t.Errorf("%s: inScratchRoot(%q) = %v, want %v", tc.name, tc.path, got, tc.want)
		}
	}
}

func TestInScratchRootPosixPathForms(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skipf("POSIX path forms are checked on POSIX hosts")
	}
	for _, tc := range []struct {
		name, path string
		want       bool
	}{
		{"file in scratch", "/Volumes/D/scratch/run/out.log", true},
		{"root itself", "/Volumes/D/scratch", false},
		{"traversal out of scratch", "/Volumes/D/scratch/../etc/passwd", false},
		{"sibling with the root as a prefix", "/Volumes/D/scratch2/x", false},
		{"relative path never qualifies", "scratch/x", false},
	} {
		if got := inScratchRoot(tc.path); got != tc.want {
			t.Errorf("%s: inScratchRoot(%q) = %v, want %v", tc.name, tc.path, got, tc.want)
		}
	}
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
	outside := hgEditEnv(root, "write", "Write", map[string]any{"file_path": filepathSibling(root)})
	if _, err := NormalizedEditPaths(outside, root); err == nil {
		t.Fatal("a non-scratch outside path must still be an error")
	}
	if scratchOnlyEdit(outside) {
		t.Fatal("an outside path is not a scratch path")
	}
}

func filepathSibling(root string) string {
	if runtime.GOOS == "windows" {
		return root + `-sibling\x.txt`
	}
	return root + "-sibling/x.txt"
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
