package productstatus

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDetectOriginAndManifest(t *testing.T) {
	data := t.TempDir()
	t.Setenv("HOME", data)
	t.Setenv("USERPROFILE", data)
	t.Setenv("LOCALAPPDATA", data)
	if runtime.GOOS != "windows" {
		t.Setenv("XDG_DATA_HOME", data)
	}
	root, _ := stableProductRoot()
	exe := filepath.Join(root, "current", "bin", executableName())
	if err := os.MkdirAll(filepath.Dir(exe), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "current", "share", "legion", "release.json")
	if err := os.MkdirAll(filepath.Dir(manifest), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte(`{"releaseVersion":"1.2.3","runtime":{"sha256":"ignored"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("runtime"), 0700); err != nil {
		t.Fatal(err)
	}
	o, got, err := installedManifest(exe)
	if err != nil || got != manifest || o.Kind != originInstalled || o.Generation != nil {
		t.Fatalf("origin=%+v path=%q err=%v", o, got, err)
	}
	if err := checkInstalledPath(o, manifest); err != nil {
		t.Fatal(err)
	}
	if err := checkInstalledPath(o, filepath.Join(root, "current", "..", "staged")); err == nil {
		t.Fatal("accepted traversal")
	}
}

func TestDevelopmentOrigin(t *testing.T) {
	data := t.TempDir()
	t.Setenv("HOME", data)
	t.Setenv("USERPROFILE", data)
	t.Setenv("LOCALAPPDATA", data)
	if runtime.GOOS != "windows" {
		t.Setenv("XDG_DATA_HOME", data)
	}
	o := detectOrigin(filepath.Join(data, "repo", executableName()))
	if o.Kind != originDevelopment || o.InstallRoot != nil {
		t.Fatalf("got %+v", o)
	}
}
