package hooks

import (
	"encoding/json"
	"strings"
	"testing"
)

func editEnv(kind, name string, input map[string]json.RawMessage) Envelope {
	return Envelope{Tool: &Tool{Kind: kind, Name: name, Input: input}}
}

func TestNormalizedEditPathsKindsAndPatchMultipath(t *testing.T) {
	q := func(s string) json.RawMessage { b, _ := json.Marshal(s); return b }
	got, err := NormalizedEditPaths(editEnv("edit", "Edit", map[string]json.RawMessage{"file_path": q("src\\b.go")}), `C:\repo`)
	if err != nil || len(got) != 1 || got[0] != "src/b.go" {
		t.Fatalf("edit: %#v, %v", got, err)
	}
	patch := "*** Begin Patch\n*** Update File: a.go\n*** Add File: dir/b.go\n*** End Patch"
	got, err = NormalizedEditPaths(editEnv("patch", "apply_patch", map[string]json.RawMessage{"input": q(patch)}), `C:\repo`)
	if err != nil || strings.Join(got, ",") != "a.go,dir/b.go" {
		t.Fatalf("patch: %#v, %v", got, err)
	}
}

func TestNormalizedEditPathsRejectsAmbiguousAndOutside(t *testing.T) {
	q := func(s string) json.RawMessage { b, _ := json.Marshal(s); return b }
	if _, err := NormalizedEditPaths(editEnv("edit", "edit", map[string]json.RawMessage{"path": q("a"), "file_path": q("b")}), `C:\repo`); err == nil {
		t.Fatal("expected ambiguous path error")
	}
	if _, err := NormalizedEditPaths(editEnv("edit", "edit", map[string]json.RawMessage{"path": q(`..\secret`)}), `C:\repo`); err == nil {
		t.Fatal("expected outside path error")
	}
	if _, err := NormalizedEditPaths(editEnv("patch", "apply_patch", map[string]json.RawMessage{"command": q("not a patch")}), `C:\repo`); err == nil {
		t.Fatal("expected unsupported patch error")
	}
}

func TestApprovalPathMultiplicity(t *testing.T) {
	raw := json.RawMessage(`[{"path":"b"},{"path":"a"},{"path":"b"}]`)
	env := Envelope{Host: HostCodeRight, Native: map[string]json.RawMessage{"edits": raw}}
	paths, err := NormalizedEditPaths(env, t.TempDir())
	if err != nil || askWhat(env, paths) != "edit:a|b|b" {
		t.Fatalf("got %v %v", paths, err)
	}
}

func TestRelativeEditPathCrossPlatformLexicalRules(t *testing.T) {
	tests := []struct{ name, path, root, platform, want string }{
		{"unix rejects foreign drive", `C:\repo\x.go`, `/work/repo`, "linux", ""},
		{"darwin folds root", `/WORK/Repo/src/x.go`, `/work/repo`, "darwin", "src/x.go"},
		{"windows mounted drive", "/mnt/C/repo/src/x.go", "C:/repo", "windows", "src/x.go"},
		{"windows shell drive", "/c/repo/x.go", "C:/repo", "windows", "x.go"},
		{"windows other drive", "/mnt/d/repo/x.go", "C:/repo", "windows", ""},
		{"windows drive folds", `C:\REPO\src\x.go`, `c:\repo`, "windows", "src/x.go"},
		{"windows stream strips suffix", `C:\repo\x.go:stream`, `C:\repo`, "windows", "x.go"},
		{"windows trailing dot strips", `C:\repo\dir. \x.go...`, `C:\repo`, "windows", "dir/x.go"},
		{"windows UNC", `\\server\share\src\x.go`, `\\SERVER\SHARE`, "windows", "src/x.go"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := relativeEditPathFor(tc.path, tc.root, tc.platform)
			if tc.want == "" {
				if err == nil {
					t.Fatalf("expected outside error, got %q", got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestWriteExcludesNotebookPath(t *testing.T) {
	q := func(s string) json.RawMessage { b, _ := json.Marshal(s); return b }
	_, err := NormalizedEditPaths(editEnv("write", "write", map[string]json.RawMessage{"notebook_path": q("x.ipynb")}), `C:\repo`)
	if err == nil {
		t.Fatal("expected notebook_path to be ignored for write")
	}
}

func TestEquivalentEditAliases(t *testing.T) {
	first, _ := json.Marshal("a/../x")
	second, _ := json.Marshal("x")
	paths, err := NormalizedEditPaths(editEnv("edit", "Edit", map[string]json.RawMessage{"file_path": first, "path": second}), t.TempDir())
	if err != nil || len(paths) != 1 || paths[0] != "x" {
		t.Fatalf("paths=%v err=%v", paths, err)
	}
}
