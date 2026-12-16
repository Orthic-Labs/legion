package xtask

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

func TestPackageReleaseWritesACompactArchiveOfTheSameTree(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("package-release refuses a Windows host")
	}
	if _, err := exec.LookPath("xz"); err != nil {
		t.Skip("the compact archive needs the xz program")
	}
	repo := newAssembleRepo(t)
	out := filepath.Join(t.TempDir(), "out")
	var seen [][]string
	result, err := PackageReleaseArchives(ArchiveOptions{RepoRoot: repo, Out: out, Targets: archiveTestTargets(), Compact: true}, archiveTestRunner(t, &seen))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Compact) != len(result.Archives) {
		t.Fatalf("%d compact archives for %d archives", len(result.Compact), len(result.Archives))
	}
	sums := readFile(t, out, "SHA256SUMS")
	for i, small := range result.Compact {
		full := result.Archives[i]
		if !strings.HasSuffix(small.File, ".tar.xz") || small.GOOS != full.GOOS || small.GOARCH != full.GOARCH || small.RuntimeSHA256 != full.RuntimeSHA256 {
			t.Fatalf("compact %+v does not match %+v", small, full)
		}
		if !strings.Contains(sums, small.SHA256+"  "+small.File+"\n") || readFile(t, out, small.File+".sha256") != small.SHA256+"  "+small.File+"\n" {
			t.Fatalf("%s is not in SHA256SUMS or its sidecar", small.File)
		}
		listed, err := exec.Command("tar", "-tJf", filepath.Join(out, small.File)).Output()
		if err != nil {
			t.Fatal(err)
		}
		names := strings.Fields(string(listed))
		sort.Strings(names)
		if len(names) != full.Entries {
			t.Fatalf("%s holds %d entries, %s holds %d", small.File, len(names), full.File, full.Entries)
		}
	}
	if _, err := VerifyReleaseArchives(out); err != nil {
		t.Fatal(err)
	}
	manifest := readFile(t, out, ReleaseManifestName(result.ReleaseVersion))
	for _, small := range result.Compact {
		if !strings.Contains(manifest, small.File) {
			t.Fatalf("the manifest does not list %s", small.File)
		}
	}
	if err := os.WriteFile(filepath.Join(out, result.Compact[0].File), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyReleaseArchives(out); err == nil {
		t.Fatal("a changed compact archive verified")
	}
}
