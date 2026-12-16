package legioncli

import (
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUpdateTakesTheCompactArchiveAndUnpacksIt(t *testing.T) {
	xzPath, err := exec.LookPath("xz")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("the compact archive is made with the xz program")
	}
	base := t.TempDir()
	tree := updateTree(t, filepath.Join(base, "tree"), "2.0.0", "2.0.0", false)
	gz := filepath.Join(base, "legion-2.0.0-test.tar.gz")
	updateArchive(t, tree, gz)
	in, err := os.Open(gz)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(in)
	if err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(base, "plain.tar")
	out, _ := os.Create(plain)
	if _, err := io.Copy(out, zr); err != nil {
		t.Fatal(err)
	}
	out.Close()
	in.Close()
	small := filepath.Join(base, "legion-2.0.0-test.tar.xz")
	packed, err := exec.Command(xzPath, "-6", "-c", plain).Output()
	if err != nil || os.WriteFile(small, packed, 0o644) != nil {
		t.Fatalf("xz: %v", err)
	}

	sum := strings.Repeat("a", 64)
	record := updateRecord{Version: "2.0.0",
		Archives: []updateRecordArchive{{File: "legion-2.0.0-test.tar.gz", GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, SHA256: sum}},
		Compact:  []updateRecordArchive{{File: "legion-2.0.0-test.tar.xz", GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, SHA256: sum}},
	}
	if got, err := updateRecordPick(record); err != nil || got.File != "legion-2.0.0-test.tar.xz" {
		t.Fatalf("with a compact archive the updater takes %q, %v", got.File, err)
	}
	record.Compact[0].GOARCH = "other"
	if got, err := updateRecordPick(record); err != nil || got.File != "legion-2.0.0-test.tar.gz" {
		t.Fatalf("with no compact archive for this system the updater takes %q, %v", got.File, err)
	}
	only := updateRecord{Version: "2.0.0", Archives: []updateRecordArchive{{File: "legion-2.0.0-test.tar.xz", GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, SHA256: sum, Bytes: 9}}}
	if got, err := updateRecordPick(only); err != nil || got.File != "legion-2.0.0-test.tar.xz" || got.Bytes != 9 {
		t.Fatalf("with only .tar.xz archives the updater takes %+v, %v", got, err)
	}
	record.Compact[0] = updateRecordArchive{File: "../x.tar.xz", GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, SHA256: sum}
	if _, err := updateRecordPick(record); err == nil {
		t.Fatal("a compact archive name with a path in it was taken")
	}

	fromGz, err := updateUnpack(gz, filepath.Join(base, "gz"))
	if err != nil {
		t.Fatalf("unpack the full archive: %v", err)
	}
	fromXz, err := updateUnpack(small, filepath.Join(base, "xz"))
	if err != nil {
		t.Fatalf("unpack the compact archive: %v", err)
	}
	a, _ := os.ReadFile(filepath.Join(fromGz, "share", "legion", "release.json"))
	b, _ := os.ReadFile(filepath.Join(fromXz, "share", "legion", "release.json"))
	if len(a) == 0 || string(a) != string(b) {
		t.Fatalf("the two archives unpack differently: %q and %q", a, b)
	}
	if info, err := os.Stat(filepath.Join(fromXz, "bin", "lg-hook")); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Fatal("the hook program from the compact archive is not executable")
	}
}
