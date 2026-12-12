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
