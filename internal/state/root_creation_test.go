package state

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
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
	moved := filepath.Join(base, "moved")
	renameErr := os.Rename(oldParent, moved)
	if renameErr != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(renameErr)
		}
		var linkErr *os.LinkError
		if !errors.As(renameErr, &linkErr) {
			t.Fatalf("rename error type = %T, want *os.LinkError: %v", renameErr, renameErr)
		}
		var errno syscall.Errno
		if !errors.As(linkErr.Err, &errno) || (errno != syscall.Errno(5) && errno != syscall.Errno(32)) {
			t.Fatalf("rename OS error = %v, want access denied or sharing violation", linkErr.Err)
		}
		file, openErr := root.OpenFile("state.db", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if openErr != nil {
			t.Fatal(openErr)
		}
		if closeErr := file.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if _, statErr := os.Stat(filepath.Join(oldParent, "nested", "state.db")); statErr != nil {
			t.Fatalf("same rooted directory missing created file: %v", statErr)
		}
		if _, statErr := os.Stat(filepath.Join(moved, "nested", "state.db")); !os.IsNotExist(statErr) {
			t.Fatalf("stale-path substitution unexpectedly succeeded: %v", statErr)
		}
		return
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
	if err := makeManagedDirectoryLink(filepath.Join(base, ".legion"), target); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(base, ".legion", "nested", "state.db")
	if err := ensurePrivateStoreFile(path); err == nil {
		t.Fatal("followed managed link")
	}
	if _, err := os.Stat(filepath.Join(target, "nested", "state.db")); !os.IsNotExist(err) {
		t.Fatalf("unexpected target: %v", err)
	}
}
