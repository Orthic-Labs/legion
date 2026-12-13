package audit

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotInventoryBindsAdjacentManifestAndDeletedPaths(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	selected, base := filepath.Join(root, "selected"), filepath.Join(root, "base")
	for _, dir := range []string{selected, base} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(name, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{selected, base} {
		write(filepath.Join(dir, ".git"), []byte("immutable-audit-snapshot\n"))
		write(filepath.Join(dir, ".legion-audit-snapshot"), []byte("1\n"))
	}
	data := []byte(`{"scripts":{"build":"anything"}}`)
	old := []byte("package old")
	write(filepath.Join(selected, "package.json"), data)
	write(filepath.Join(base, "old.go"), old)
	file := func(b []byte) map[string]any {
		return map[string]any{"bytes": len(b), "digest": blobContentDigest(b), "mode": "100644"}
	}
	files := map[string]any{"package.json": file(data)}
	baseline := map[string]any{"old.go": file(old)}
	scope := map[string]any{"schemaVersion": 1, "changedPaths": []any{"old.go"}, "spec": map[string]any{"kind": "repo"}, "sourceRoot": root, "headOid": "head", "headKind": "branch", "selectedOid": "head", "indexDigest": blobContentDigest(nil), "statusDigest": blobContentDigest(nil), "gitVersion": "git", "notices": []any{}, "untrackedPaths": []any{}, "selectedEntries": map[string]any{}, "baselineEntries": map[string]any{}}
	if err := validateResolvedScope(scope); err != nil {
		t.Fatal(err)
	}
	delete(scope, "selectedEntries")
	if validateResolvedScope(scope) == nil {
		t.Fatal("scope missing selected entries accepted")
	}
	scope["selectedEntries"] = map[string]any{}
	gaps := []any{}
	dirty := blobContentDigest(nil)
	key, err := CanonicalEvidenceDigest(marshalRuntimeJSON([]any{1, scope, files, baseline, dirty, gaps, "read-only-no-project-execution"}))
	if err != nil {
		t.Fatal(err)
	}
	manifest := map[string]any{"schemaVersion": 1, "key": key, "scope": scope, "files": files, "baseFiles": baseline, "dirtyDigest": dirty, "gaps": gaps, "executionRoot": selected, "baselineRoot": base, "executionPolicy": "read-only-no-project-execution-without-host-isolation"}
	path := filepath.Join(root, "manifest.json")
	write(path, marshalRuntimeJSON(manifest))
	doc := inventoryDoc{RepositoryID: selected, Generation: "generation", Entries: []inventoryEntryDoc{snapshotEntry("old.go", old, blobContentDigest(old)), snapshotEntry("package.json", data, blobContentDigest(data))}}
	if !contains(doc.Entries[1].PackageScripts, "build") {
		t.Fatal("scripts missing")
	}
	digest := blobContentDigest(canonicalInventoryTuple(&doc))
	plan := marshalRuntimeJSON(map[string]any{"reviewContext": map[string]any{"snapshotKey": key, "snapshotManifest": path}, "nativePlan": map[string]any{"plan": map[string]any{"repositoryId": selected, "inventoryGeneration": "generation", "inventoryDigest": digest}}})
	if _, err := CollectPlanInventory(context.Background(), selected, plan); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(selected, ".git"), []byte("mutable"))
	if _, err := CollectPlanInventory(context.Background(), selected, plan); err == nil {
		t.Fatal("mutable tree accepted")
	}
	write(filepath.Join(selected, ".git"), []byte("immutable-audit-snapshot\n"))
	manifest["dirtyDigest"] = "changed"
	write(path, marshalRuntimeJSON(manifest))
	if _, err := CollectPlanInventory(context.Background(), selected, plan); err == nil {
		t.Fatal("unbound manifest accepted")
	}
	manifest["dirtyDigest"] = dirty
	write(path, marshalRuntimeJSON(manifest))
	delete(manifest, "gaps")
	write(path, marshalRuntimeJSON(manifest))
	if _, err := CollectPlanInventory(context.Background(), selected, plan); err == nil {
		t.Fatal("manifest without gaps accepted")
	}
	manifest["gaps"] = gaps
	delete(manifest, "dirtyDigest")
	write(path, marshalRuntimeJSON(manifest))
	if _, err := CollectPlanInventory(context.Background(), selected, plan); err == nil {
		t.Fatal("manifest without dirty digest accepted")
	}
	manifest["dirtyDigest"] = dirty
	manifest["scope"] = map[string]any{"schemaVersion": 1, "changedPaths": "old.go"}
	write(path, marshalRuntimeJSON(manifest))
	if _, err := CollectPlanInventory(context.Background(), selected, plan); err == nil {
		t.Fatal("manifest with untyped scope accepted")
	}
	manifest["scope"] = scope
	write(path, marshalRuntimeJSON(manifest))
	write(filepath.Join(base, "old.go"), []byte("package bad"))
	if _, err := CollectPlanInventory(context.Background(), selected, plan); err == nil {
		t.Fatal("deleted path changed")
	}
}
