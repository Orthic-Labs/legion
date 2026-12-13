package state

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func makeManagedDirectoryLink(link, target string) error {
	if err := os.Symlink(target, link); err == nil {
		return nil
	} else if runtime.GOOS != "windows" {
		return err
	}
	cmd := exec.Command("cmd", "/c", "mklink", "/J", link, target)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("symlink failed and junction failed: %w (%s)", err, output)
	}
	return nil
}

func TestEnsurePrivateStoreFileCreatesPrivatePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "state.db")
	if err := ensurePrivateStoreFile(path); err != nil {
		t.Fatal(err)
	}
	parentInfo, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if got := parentInfo.Mode().Perm(); runtime.GOOS != "windows" && got != 0o700 {
		t.Fatalf("parent mode = %#o, want %#o", got, 0o700)
	}
	fileInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fileInfo.Mode().Perm(); runtime.GOOS != "windows" && got != 0o600 {
		t.Fatalf("file mode = %#o, want %#o", got, 0o600)
	}
}

func TestEnsurePrivateStoreFileDoesNotTruncateExisting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	if err := os.WriteFile(path, []byte("keep"), 0o640); err != nil {
		t.Fatal(err)
	}
	before, statErr := os.Stat(path)
	if statErr != nil {
		t.Fatal(statErr)
	}
	if err := ensurePrivateStoreFile(path); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != "keep" {
		t.Fatalf("existing store changed to %q", contents)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != before.Mode().Perm() {
		t.Fatalf("existing file mode changed to %#o", got)
	}
}

func TestEnsurePrivateStoreFileRejectsManagedSymlink(t *testing.T) {
	for _, managed := range []string{".legion", "nogit", "hash", "legion"} {
		t.Run(managed, func(t *testing.T) {
			root := t.TempDir()
			var path string
			switch managed {
			case ".legion":
				path = filepath.Join(root, ".legion", "nogit", "hash", "state.db")
				if err := makeManagedDirectoryLink(filepath.Join(root, ".legion"), root); err != nil {
					t.Fatal(err)
				}
			case "nogit":
				if err := os.MkdirAll(filepath.Join(root, ".legion"), 0o700); err != nil {
					t.Fatal(err)
				}
				path = filepath.Join(root, ".legion", "nogit", "hash", "state.db")
				if err := makeManagedDirectoryLink(filepath.Join(root, ".legion", "nogit"), root); err != nil {
					t.Fatal(err)
				}
			case "hash":
				if err := os.MkdirAll(filepath.Join(root, ".legion", "nogit"), 0o700); err != nil {
					t.Fatal(err)
				}
				path = filepath.Join(root, ".legion", "nogit", "hash", "state.db")
				if err := makeManagedDirectoryLink(filepath.Join(root, ".legion", "nogit", "hash"), root); err != nil {
					t.Fatal(err)
				}
			case "legion":
				if err := os.MkdirAll(filepath.Join(root, "common"), 0o700); err != nil {
					t.Fatal(err)
				}
				path = filepath.Join(root, "common", "legion", "state.db")
				if err := makeManagedDirectoryLink(filepath.Join(root, "common", "legion"), root); err != nil {
					t.Fatal(err)
				}
			}
			if err := ensurePrivateStoreFile(path); err == nil {
				t.Fatal("expected managed symbolic link rejection")
			}
		})
	}
}
