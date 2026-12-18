package xtask

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssembleReleaseVersionAcceptsAPreReleaseAndNamesItsArchivesSafely(t *testing.T) {
	for version, ok := range map[string]bool{"1.0.6": true, "1.0.6-rc.1": true, "1.0.6-RC.1": false, "1.0.6+b": false, "1.0": false} {
		repo := t.TempDir()
		if err := os.MkdirAll(filepath.Join(repo, "release"), 0o755); err != nil {
			t.Fatal(err)
		}
		body := `{"schemaVersion":1,"kind":"legion-release-version","version":"` + version + `"}`
		if err := os.WriteFile(filepath.Join(repo, "release", "version.json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := assembleReleaseVersion(repo)
		if ok && (err != nil || got != version) {
			t.Errorf("%s: got %q, %v", version, got, err)
		}
		if !ok && (err == nil || !strings.Contains(err.Error(), "invalid release version")) {
			t.Errorf("%s was accepted: %q, %v", version, got, err)
		}
	}
	for _, name := range []string{"legion-1.0.6-rc.1-macos-aarch64", "legion-1.0.6-rc.1-windows-x86_64"} {
		if !assembleToken(name) {
			t.Errorf("archive base %s is not a plain file name token", name)
		}
	}
}

func TestInstallerAcceptsAPreReleaseVersion(t *testing.T) {
	if _, err := RenderInnoTemplate("v=@@VERSION@@ a=@@ACTIVATION_SCRIPT@@ s=@@SOURCE_ROOT@@ o=@@OUTPUT_ROOT@@ n=@@SETUP_NAME@@ d=@@DEVELOPMENT_INSTALL@@", "/a", "/s", "/o", "1.0.6-rc.1", "x86_64", false); err != nil && strings.Contains(err.Error(), "invalid release version") {
		t.Fatalf("a pre-release version is refused: %v", err)
	}
}
