package hooks

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNewFailureLogCreatesPrivateDirectoryAndAppendsLines(t *testing.T) {
	home := filepath.Join(t.TempDir(), "nested", ".legion")
	log := NewFailureLog(home)
	if err := log("first"); err != nil {
		t.Fatalf("first log: %v", err)
	}
	if err := log("second"); err != nil {
		t.Fatalf("second log: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(home, "hook-errors.log"))
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if string(got) != "first\nsecond\n" {
		t.Fatalf("log contents = %q", got)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(home)
		if err != nil {
			t.Fatalf("stat home: %v", err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("home permissions = %o, want private", info.Mode().Perm())
		}
		logInfo, err := os.Stat(filepath.Join(home, "hook-errors.log"))
		if err != nil {
			t.Fatalf("stat log: %v", err)
		}
		if logInfo.Mode().Perm()&0o077 != 0 {
			t.Fatalf("log permissions = %o, want private", logInfo.Mode().Perm())
		}
	}
}

func TestNewFailureLogWritesOneTerminatingNewline(t *testing.T) {
	home := filepath.Join(t.TempDir(), ".legion")
	if err := NewFailureLog(home)("already terminated\n"); err != nil {
		t.Fatalf("log: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(home, "hook-errors.log"))
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if string(got) != "already terminated\n" {
		t.Fatalf("log contents = %q", got)
	}
}

func TestNewFailureLogReturnsFilesystemError(t *testing.T) {
	if err := NewFailureLog("")("diagnostic"); err == nil {
		t.Fatal("empty home unexpectedly succeeded")
	}
	file := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(file, []byte("occupied"), 0o600); err != nil {
		t.Fatalf("seed path: %v", err)
	}
	err := NewFailureLog(file)("diagnostic")
	if err == nil || !strings.Contains(err.Error(), "create failure log directory") {
		t.Fatalf("error = %v, want directory creation failure", err)
	}
}

func TestNewFailureLogRejectsManagedDirectorySymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatalf("make target: %v", err)
	}
	home := filepath.Join(root, ".legion")
	if err := os.Symlink(target, home); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := NewFailureLog(home)("diagnostic"); err == nil {
		t.Fatal("managed directory symlink unexpectedly accepted")
	}
	if _, err := os.Stat(filepath.Join(target, "hook-errors.log")); !os.IsNotExist(err) {
		t.Fatalf("symlink target changed, stat error = %v", err)
	}
}

func TestNewFailureLogRejectsLogSymlink(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, ".legion")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatalf("make home: %v", err)
	}
	target := filepath.Join(root, "outside.log")
	if err := os.WriteFile(target, []byte("keep\n"), 0o600); err != nil {
		t.Fatalf("seed target: %v", err)
	}
	path := filepath.Join(home, "hook-errors.log")
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := NewFailureLog(home)("diagnostic"); err == nil {
		t.Fatal("log symlink unexpectedly accepted")
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read target: %v", err)
	}
	if string(got) != "keep\n" {
		t.Fatalf("symlink target changed to %q", got)
	}
}
