package audit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCollectInventoryLocalSource(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "node_modules"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "node_modules", "file"), []byte("ignored"), 0600); err != nil {
		t.Fatal(err)
	}
	raw, err := CollectAuditInventory(context.Background(), root, "repo", "g")
	if err != nil {
		t.Fatal(err)
	}
	var doc inventoryDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Entries) != 1 || doc.Entries[0].Path != "main.go" || !doc.Entries[0].SourceFile || doc.Digest == "" {
		t.Fatalf("%s", raw)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := CollectAuditInventory(ctx, root, "repo", "g"); err == nil {
		t.Fatal("cancelled inventory accepted")
	}
}

func TestObservedInventoryGenerationTracksContent(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "main.go")
	observe := func(content string) inventoryDoc {
		t.Helper()
		if err := os.WriteFile(source, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		raw, err := ObserveFilesystemInventory(context.Background(), root)
		if err != nil {
			t.Fatal(err)
		}
		var doc inventoryDoc
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		digest, err := CanonicalEvidenceDigest(marshalRuntimeJSON(doc.Entries))
		if err != nil || doc.Generation != "filesystem:"+digest || verifyInventoryDigest(raw, doc.Digest) != nil {
			t.Fatal("inventory not bound to observed entries")
		}
		return doc
	}
	first := observe("package main")
	if observe("package main").Digest != first.Digest || observe("package other").Generation == first.Generation {
		t.Fatal("unstable or stale content identity")
	}
	if err := os.WriteFile(filepath.Join(root, ".legion-audit-snapshot"), []byte("1"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ObserveFilesystemInventory(context.Background(), root); err == nil {
		t.Fatal("unsigned snapshot treated as live project")
	}
}
