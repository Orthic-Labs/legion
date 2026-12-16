package xtask

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func archiveTestTargets() []ReleaseTarget {
	unix := ReleaseTarget{GOOS: "linux", GOARCH: "arm64"}
	if runtime.GOOS == "linux" && runtime.GOARCH == "arm64" {
		unix = ReleaseTarget{GOOS: "linux", GOARCH: "amd64"}
	}
	return []ReleaseTarget{unix, {GOOS: "windows", GOARCH: "arm64"}}
}

func archiveTestRunner(t *testing.T, seen *[][]string) CommandRunner {
	t.Helper()
	return func(dir string, env []string, argv ...string) (string, error) {
		if len(argv) > 1 && argv[1] == "env" {
			return RunCommand(dir, env, argv...)
		}
		*seen = append(*seen, env)
		suffix := ""
		for _, item := range env {
			if item == "GOOS=windows" {
				suffix = ".exe"
			}
		}
		out := ""
		for i := range argv[:len(argv)-1] {
			if argv[i] == "-o" {
				out = strings.TrimRight(argv[i+1], `/\`)
			}
		}
		for _, name := range []string{"legion", "lg-hook", "xtask"} {
			writeAssembleFile(t, out, name+suffix, "binary "+name)
		}
		return "", nil
	}
}

func packageForTest(t *testing.T, repo, out string, force bool) ReleaseArchives {
	t.Helper()
	var seen [][]string
	result, err := PackageReleaseArchives(ArchiveOptions{RepoRoot: repo, Out: out, Targets: archiveTestTargets(), Force: force}, archiveTestRunner(t, &seen))
	if err != nil {
		t.Fatal(err)
	}
	for _, env := range seen {
		if !strings.Contains(strings.Join(env, ","), "CGO_ENABLED=0") {
			t.Fatalf("a release build must be static: env = %v", env)
		}
	}
	return result
}

func TestPackageReleaseRefusesAWindowsHost(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the refusal is for a Windows host")
	}
	_, err := PackageReleaseArchives(ArchiveOptions{RepoRoot: newAssembleRepo(t), Out: filepath.Join(t.TempDir(), "out")}, nil)
	if err == nil || !strings.Contains(err.Error(), "Linux or macOS") {
		t.Fatalf("err = %v", err)
	}
}

func TestPackageReleaseWritesOneVerifiedArchivePerTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("package-release refuses a Windows host")
	}
	repo := newAssembleRepo(t)
	out := filepath.Join(t.TempDir(), "out")
	result := packageForTest(t, repo, out, false)
	if result.Status != "complete" || result.ReleaseVersion != "1.0.1" || result.Signed || len(result.Archives) != 2 {
		t.Fatalf("result = %+v", result)
	}
	unix, windows := result.Archives[0], result.Archives[1]
	if !strings.HasPrefix(unix.File, "legion-1.0.1-linux-") || !strings.HasSuffix(unix.File, ".tar.gz") || windows.File != "legion-1.0.1-windows-arm64.zip" {
		t.Fatalf("files = %s, %s", unix.File, windows.File)
	}
	for _, name := range []string{unix.File, unix.File + ".sha256", windows.File, windows.File + ".sha256", "SHA256SUMS", "release-archives.json"} {
		if !exists(out, name) {
			t.Fatalf("%s is missing", name)
		}
	}
	if side := readFile(t, out, unix.File+".sha256"); side != unix.SHA256+"  "+unix.File+"\n" {
		t.Fatalf("sidecar = %q", side)
	}
	base := strings.TrimSuffix(unix.File, ".tar.gz")
	modes := map[string]int64{}
	handle, err := os.Open(filepath.Join(out, unix.File))
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	unzipped, err := gzip.NewReader(handle)
	if err != nil {
		t.Fatal(err)
	}
	reader := tar.NewReader(unzipped)
	last := ""
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if header.Typeflag != tar.TypeReg || !strings.HasPrefix(header.Name, base+"/") || header.Name <= last || header.ModTime.Unix() != archiveDefaultEpoch {
			t.Fatalf("entry %s: type %d, time %d, after %s", header.Name, header.Typeflag, header.ModTime.Unix(), last)
		}
		last = header.Name
		modes[strings.TrimPrefix(header.Name, base+"/")] = header.Mode
	}
	if modes["bin/legion"] != 0o755 || modes["share/legion/release.json"] != 0o644 || len(modes) != unix.Entries {
		t.Fatalf("modes: bin/legion %o, release.json %o, %d entries of %d", modes["bin/legion"], modes["share/legion/release.json"], len(modes), unix.Entries)
	}
	packed, err := zip.OpenReader(filepath.Join(out, windows.File))
	if err != nil {
		t.Fatal(err)
	}
	defer packed.Close()
	names := map[string]bool{}
	for _, file := range packed.File {
		names[file.Name] = true
	}
	if !names["legion-1.0.1-windows-arm64/bin/legion.exe"] || names["legion-1.0.1-windows-arm64/bin/legion"] || len(names) != windows.Entries {
		t.Fatalf("zip holds %d entries of %d", len(names), windows.Entries)
	}
	verified, err := VerifyReleaseArchives(out)
	if err != nil || verified.Status != "verified" || len(verified.Archives) != 2 {
		t.Fatalf("verify: %v %+v", err, verified)
	}
	again := packageForTest(t, repo, filepath.Join(t.TempDir(), "again"), false)
	if again.Archives[0].SHA256 != unix.SHA256 || again.Archives[1].SHA256 != windows.SHA256 {
		t.Fatal("the same source must give the same archives")
	}
}

func TestVerifyReleaseArchivesCatchesAChange(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("package-release refuses a Windows host")
	}
	repo := newAssembleRepo(t)
	out := filepath.Join(t.TempDir(), "out")
	result := packageForTest(t, repo, out, false)
	name := result.Archives[0].File
	side := readFile(t, out, name+".sha256")
	writeAssembleFile(t, out, name+".sha256", strings.Repeat("0", 64)+"  "+name+"\n")
	if _, err := VerifyReleaseArchives(out); err == nil || !strings.Contains(err.Error(), ".sha256 does not match") {
		t.Fatalf("a wrong sidecar: %v", err)
	}
	writeAssembleFile(t, out, name+".sha256", side)
	raw, err := os.ReadFile(filepath.Join(out, name))
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)/2] ^= 0xff
	if err := os.WriteFile(filepath.Join(out, name), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyReleaseArchives(out); err == nil || !strings.Contains(err.Error(), "does not match the record") {
		t.Fatalf("a changed archive: %v", err)
	}
	if _, err := VerifyReleaseArchives(t.TempDir()); err == nil {
		t.Fatal("an empty folder is not a release")
	}
}

func TestPackageReleaseRefusals(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("package-release refuses a Windows host")
	}
	repo := newAssembleRepo(t)
	var seen [][]string
	run := archiveTestRunner(t, &seen)
	foreign := t.TempDir()
	writeAssembleFile(t, foreign, "notes.txt", "mine")
	if _, err := PackageReleaseArchives(ArchiveOptions{RepoRoot: repo, Out: foreign, Targets: archiveTestTargets()}, run); err == nil || !strings.Contains(err.Error(), "left alone") {
		t.Fatalf("a folder with other files: %v", err)
	}
	if readFile(t, foreign, "notes.txt") != "mine" {
		t.Fatal("the other file was touched")
	}
	if _, err := PackageReleaseArchives(ArchiveOptions{RepoRoot: repo, Out: repo, Targets: archiveTestTargets()}, run); err == nil || !strings.Contains(err.Error(), "must not hold the repository") {
		t.Fatalf("the repository as output: %v", err)
	}
	out := filepath.Join(t.TempDir(), "out")
	packageForTest(t, repo, out, false)
	if _, err := PackageReleaseArchives(ArchiveOptions{RepoRoot: repo, Out: out, Targets: archiveTestTargets()}, run); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("a second run without force: %v", err)
	}
	packageForTest(t, repo, out, true)
	if _, err := PackageReleaseArchives(ArchiveOptions{Out: out}, run); err == nil {
		t.Fatal("a missing repository root must be refused")
	}
}

func TestParseReleaseTargets(t *testing.T) {
	all, err := ParseReleaseTargets("")
	if err != nil || len(all) != 4 || all[0] != (ReleaseTarget{GOOS: "darwin", GOARCH: "arm64"}) || all[3] != (ReleaseTarget{GOOS: "linux", GOARCH: "arm64"}) {
		t.Fatalf("default targets = %v, %v", all, err)
	}
	one, err := ParseReleaseTargets(" linux/amd64 ,windows/amd64")
	if err != nil || len(one) != 2 || one[1].GOOS != "windows" {
		t.Fatalf("two targets = %v, %v", one, err)
	}
	for _, bad := range []string{"linux", "linux/amd64/x", "linux/amd64,linux/amd64", "Linux/AMD64", "/amd64"} {
		if _, err := ParseReleaseTargets(bad); err == nil {
			t.Fatalf("%q was accepted", bad)
		}
	}
}

func TestPackageReleaseTakesSignedProgramsInPlaceOfABuild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("package-release refuses a Windows host")
	}
	repo := newAssembleRepo(t)
	signed := recordsTestSignedBin(t, "windows", "arm64")
	var seen [][]string
	run := archiveTestRunner(t, &seen)
	targets := archiveTestTargets()
	out := filepath.Join(t.TempDir(), "out")
	result, err := PackageReleaseArchives(ArchiveOptions{RepoRoot: repo, Out: out, Targets: targets, Signed: map[string]string{"windows/arm64": signed}}, run)
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 {
		t.Fatalf("only the unsigned target is built: %d builds", len(seen))
	}
	if result.Archives[0].Signed || !result.Archives[1].Signed || !result.Signed {
		t.Fatalf("signed flags = %v %v, release %v", result.Archives[0].Signed, result.Archives[1].Signed, result.Signed)
	}
	verified, err := VerifyReleaseArchives(out)
	if err != nil || !verified.Signed {
		t.Fatalf("verify: %+v %v", verified, err)
	}
	if _, err := PackageReleaseArchives(ArchiveOptions{RepoRoot: repo, Out: filepath.Join(t.TempDir(), "o2"), Targets: targets, Signed: map[string]string{"darwin/arm64": signed}}, run); err == nil || !strings.Contains(err.Error(), "not a target") {
		t.Fatalf("signed programs for a target that is not built: %v", err)
	}
	if _, err := PackageReleaseArchives(ArchiveOptions{RepoRoot: repo, Out: filepath.Join(t.TempDir(), "o3"), Targets: targets, Signed: map[string]string{"windows/arm64": t.TempDir()}}, run); err == nil || !strings.Contains(err.Error(), "no signed programs") {
		t.Fatalf("an empty folder of signed programs: %v", err)
	}
}
