//go:build windows

package xtask

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPackageReleaseRefusesAWindowsHost(t *testing.T) {
	_, err := PackageReleaseArchives(ArchiveOptions{RepoRoot: newAssembleRepo(t), Out: filepath.Join(t.TempDir(), "out")}, nil)
	if err == nil || !strings.Contains(err.Error(), "Linux or macOS") {
		t.Fatalf("err = %v", err)
	}
}
