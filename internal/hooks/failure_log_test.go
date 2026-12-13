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
