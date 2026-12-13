//go:build darwin || linux

package legioncli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKeyRingNarrowsEmptyDirectoryAndRefusesReinit(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := initKeyRing(dir); err != nil {
		t.Fatal(err)
	}
	for name, mode := range map[string]os.FileMode{"": 0700, initialKeyID + ".json": 0600, initialKeyID + ".key": 0600} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Mode().Perm() != mode {
			t.Fatalf("wrong permissions on %q: %v", name, err)
		}
	}
	if err := initKeyRing(dir); err == nil {
		t.Fatal("reinitialized existing ring")
	}
}

func TestKeyRingRejectsSymlinkAndSharedDirectory(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if err := initKeyRing(link); err == nil {
		t.Fatal("accepted symlink")
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "unrelated"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := initKeyRing(dir); err == nil {
		t.Fatal("accepted shared directory")
	}
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0755 {
		t.Fatal("modified shared directory")
	}
}
