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

func TestPackageReleaseWritesOnlyTarXzArchives(t *testing.T) {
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
	if len(result.Archives) != len(archiveTestTargets()) {
		t.Fatalf("%d archives for %d targets", len(result.Archives), len(archiveTestTargets()))
	}
	sums := readFile(t, out, "SHA256SUMS")
	manifest := readFile(t, out, ReleaseManifestName(result.ReleaseVersion))
	for _, archive := range result.Archives {
		if !strings.HasSuffix(archive.File, ".tar.xz") || archive.Bytes <= 0 || len(archive.SHA256) != 64 {
			t.Fatalf("archive %+v is not a finished .tar.xz", archive)
		}
		if !strings.Contains(sums, archive.SHA256+"  "+archive.File+"\n") || readFile(t, out, archive.File+".sha256") != archive.SHA256+"  "+archive.File+"\n" {
			t.Fatalf("%s is not in SHA256SUMS or its sidecar", archive.File)
		}
		if !strings.Contains(manifest, archive.File) {
			t.Fatalf("the manifest does not list %s", archive.File)
		}
		listed, err := exec.Command("tar", "-tJf", filepath.Join(out, archive.File)).Output()
		if err != nil {
			t.Fatal(err)
		}
		names := strings.Fields(string(listed))
		sort.Strings(names)
		if len(names) != archive.Entries {
			t.Fatalf("%s holds %d entries, the record says %d", archive.File, len(names), archive.Entries)
		}
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".tar.gz") || strings.HasSuffix(entry.Name(), ".zip") {
			t.Fatalf("a compact release still wrote %s", entry.Name())
		}
	}
	if _, err := VerifyReleaseArchives(out); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, result.Archives[0].File), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyReleaseArchives(out); err == nil {
		t.Fatal("a changed archive verified")
	}
}
