package state

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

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
