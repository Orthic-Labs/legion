package state

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestEnsurePrivateStoreFileUsesAnchoredRootAfterParentRename(t *testing.T) {
	base := t.TempDir()
	oldParent := filepath.Join(base, ".legion")
	if err := os.Mkdir(oldParent, 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := openCreationRoot(filepath.Join(oldParent, "nested"))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := os.Rename(oldParent, filepath.Join(base, "moved")); err != nil {
		if runtime.GOOS == "windows" && errors.Is(err, os.ErrPermission) {
			t.Skip("host prevents renaming an open directory")
		}
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(oldParent, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	file, err := root.OpenFile("state.db", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(base, "moved", "nested", "state.db")); err != nil {
		t.Fatalf("anchored creation missing from renamed directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(oldParent, "nested", "state.db")); !os.IsNotExist(err) {
		t.Fatalf("creation unexpectedly followed replacement path: %v", err)
	}
}

func TestExistingNestedPathCannotHideManagedLink(t *testing.T) {
	base := t.TempDir()
	target := t.TempDir()
	if err := os.Mkdir(filepath.Join(target, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(base, ".legion")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	path := filepath.Join(base, ".legion", "nested", "state.db")
	if err := ensurePrivateStoreFile(path); err == nil {
		t.Fatal("followed managed link")
	}
	if _, err := os.Stat(filepath.Join(target, "nested", "state.db")); !os.IsNotExist(err) {
		t.Fatalf("unexpected target: %v", err)
	}
}
