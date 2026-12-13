package readonly

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveTreeRemovesRealTreeAndMissingPath(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(filepath.Join(tree, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "nested", "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RemoveTree(tree); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tree); !os.IsNotExist(err) {
		t.Fatalf("tree still exists, stat error=%v", err)
	}
	if err := RemoveTree(tree); err != nil {
		t.Fatal(err)
	}
}
