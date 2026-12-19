package xtask

import (
	"debug/macho"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func recordsTestProgram(t *testing.T, goos, goarch string) string {
	t.Helper()
	work := t.TempDir()
	writeAssembleFile(t, work, "go.mod", "module example.test/hello\n\ngo 1.21\n")
	writeAssembleFile(t, work, "main.go", "package main\n\nfunc main() { println(\"hello\") }\n")
	out := filepath.Join(work, "hello")
	build := exec.Command("go", "build", "-o", out, ".")
	build.Dir = work
	build.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=0", "GOFLAGS=", "GOWORK=off")
	if shown, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build for %s/%s: %v\n%s", goos, goarch, err, shown)
	}
	return out
}

func recordsTestSignPE(t *testing.T, path string) {
	t.Helper()
	table := recordsTestWinCertificate(recordsTestSignedData(t, []byte("x"), recordsSigned))
	recordsTestSignPEWith(t, path, table, len(table))
}

func recordsTestBlob(flags uint32, cms []byte) []byte {
	directory := make([]byte, 16)
	binary.BigEndian.PutUint32(directory[0:], 0xfade0c02)
	binary.BigEndian.PutUint32(directory[4:], 16)
	binary.BigEndian.PutUint32(directory[12:], flags)
	blobs := [][]byte{directory}
	if cms != nil {
		wrapper := make([]byte, 8, 8+len(cms))
		binary.BigEndian.PutUint32(wrapper[0:], 0xfade0b01)
		binary.BigEndian.PutUint32(wrapper[4:], uint32(8+len(cms)))
		blobs = append(blobs, append(wrapper, cms...))
	}
	super := make([]byte, 12+8*len(blobs))
	binary.BigEndian.PutUint32(super[0:], 0xfade0cc0)
	binary.BigEndian.PutUint32(super[8:], uint32(len(blobs)))
	for i, blob := range blobs {
		binary.BigEndian.PutUint32(super[12+8*i:], uint32([]int{0, 0x10000}[i]))
		binary.BigEndian.PutUint32(super[16+8*i:], uint32(len(super)))
		super = append(super, blob...)
	}
	binary.BigEndian.PutUint32(super[4:], uint32(len(super)))
	return super
}

func recordsTestSignMacho(t *testing.T, path string) {
	t.Helper()
	file, err := macho.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var offset, size int64
	for _, load := range file.Loads {
		raw := load.Raw()
		if len(raw) >= 16 && file.ByteOrder.Uint32(raw[0:4]) == 0x1d {
			offset, size = int64(file.ByteOrder.Uint32(raw[8:12])), int64(file.ByteOrder.Uint32(raw[12:16]))
		}
	}
	file.Close()
	blob := recordsTestBlob(0x10000, recordsTestSignedData(t, []byte("x"), recordsSigned))
	if size < int64(len(blob)) {
		t.Fatalf("the linker's signature is %d bytes, too small for the stand-in", size)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	copy(raw[offset:offset+size], make([]byte, size))
	copy(raw[offset:], blob)
	if err := os.WriteFile(path, raw, 0o755); err != nil {
		t.Fatal(err)
	}
}

func recordsTestSignedBin(t *testing.T, goos, goarch string) string {
	t.Helper()
	program := recordsTestProgram(t, goos, goarch)
	suffix := ""
	if goos == "windows" {
		recordsTestSignPE(t, program)
		suffix = ".exe"
	} else {
		recordsTestSignMacho(t, program)
	}
	raw, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	for _, name := range []string{"legion", "legion-dev", "xtask"} {
		if err := os.WriteFile(filepath.Join(bin, name+suffix), raw, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

func recordsTestManifest(t *testing.T, out string) ReleaseManifest {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(out, ReleaseManifestName("1.0.1")))
	if err != nil {
		t.Fatal(err)
	}
	var manifest ReleaseManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	return manifest
}

func recordsTestIssues(t *testing.T, out string) (bool, string) {
	t.Helper()
	result, err := VerifyManifest(filepath.Join(out, ReleaseManifestName("1.0.1")), out)
	if err != nil {
		t.Fatal(err)
	}
	var issues []string
	for _, issue := range result.Issues {
		name, _ := issue.Artifact.(string)
		issues = append(issues, name+":"+issue.Issue)
	}
	return result.Valid, strings.Join(issues, " ")
}

func TestSignatureReadFromTheProgramItself(t *testing.T) {
	mac := recordsTestProgram(t, "darwin", "arm64")
	if got := recordsSignature(mac, "darwin"); got != recordsAdHoc {
		t.Fatalf("a macOS program as the linker leaves it: %q, want %q", got, recordsAdHoc)
	}
	recordsTestSignMacho(t, mac)
	if got := recordsSignature(mac, "darwin"); got != recordsSigned {
		t.Fatalf("a macOS program with a certificate signature: %q", got)
	}
	windows := recordsTestProgram(t, "windows", "amd64")
	if got := recordsSignature(windows, "windows"); got != "none" {
		t.Fatalf("a Windows program as the linker leaves it: %q", got)
	}
	recordsTestSignPE(t, windows)
	if got := recordsSignature(windows, "windows"); got != recordsSigned {
		t.Fatalf("a Windows program with a certificate table: %q", got)
	}
	text := filepath.Join(t.TempDir(), "legion")
	if err := os.WriteFile(text, []byte("not a program"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := recordsSignature(text, "darwin"); got != "unreadable" {
		t.Fatalf("a file that is not a program: %q", got)
	}
	if got := recordsSignature(text, "linux"); got != "not-applicable" {
		t.Fatalf("a Linux program: %q", got)
	}
}

func TestMachoSignatureKinds(t *testing.T) {
	issued := recordsTestSignedData(t, []byte("x"), recordsSigned)
	own := recordsTestSignedData(t, []byte("x"), recordsSelfSigned)
	for _, c := range []struct {
		name string
		blob []byte
		want string
	}{
		{"the linker's own", recordsTestBlob(0x20002, nil), recordsAdHoc},
		{"codesign with no identity", recordsTestBlob(0x10002, []byte{}), recordsAdHoc},
		{"an issued certificate", recordsTestBlob(0x10000, issued), recordsSigned},
		{"a certificate that signed itself", recordsTestBlob(0x10000, own), recordsSelfSigned},
		{"an issued certificate under the ad hoc flag", recordsTestBlob(0x10002, issued), recordsAdHoc},
		{"no certificate and no ad hoc flag", recordsTestBlob(0x10000, []byte{}), recordsAdHoc},
		{"not a signature", []byte("0123456789abcdef"), "none"},
		{"cut short", recordsTestBlob(0x10000, issued)[:20], "none"},
	} {
		got, err := recordsMachoBlob(c.blob)
		if err != nil || got != c.want {
			t.Errorf("%s: %q %v, want %q", c.name, got, err, c.want)
		}
	}
	for name, blob := range map[string][]byte{
		"bytes that are no certificate data": recordsTestBlob(0x10000, make([]byte, 4096)),
		"certificate data cut off":           recordsTestBlob(0x10000, issued)[:len(recordsTestBlob(0x10000, issued))-40],
	} {
		if got, err := recordsMachoBlob(blob); err == nil {
			t.Errorf("%s read as %q", name, got)
		}
	}
	status := func(kinds ...string) string {
		var programs []ReleaseProgram
		for _, kind := range kinds {
			programs = append(programs, ReleaseProgram{Signature: kind})
		}
		return recordsSignatureStatus(programs)
	}
	if status() != recordsUnsigned || status(recordsSigned, recordsSigned) != recordsSigned || status(recordsSigned, recordsAdHoc) != recordsAdHoc || status(recordsSigned, "none") != recordsUnsigned || status(recordsAdHoc, "unreadable") != recordsUnsigned {
		t.Fatal("the status of an archive is its weakest program")
	}
}

func TestBuildInformationOfARealProgram(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	bin := t.TempDir()
	raw, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "legion"), raw, 0o755); err != nil {
		t.Fatal(err)
	}
	found, err := recordsInspectPrograms(bin, "linux")
	if err != nil || found.GoVersion != runtime.Version() || len(found.Programs) != 1 || len(found.Programs[0].SHA256) != 64 {
		t.Fatalf("inspect: %+v %v", found, err)
	}
	folder := recordsModuleFolder("/cache", releaseModule{Path: "github.com/Azure/Go-Kit", Version: "v1.0.0"})
	if folder != filepath.Join("/cache", "github.com", "!azure", "!go-!kit@v1.0.0") {
		t.Fatalf("module folder = %s", folder)
	}
}

func TestPackageReleaseWritesTheReleaseRecords(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("package-release refuses a Windows host")
	}
	repo := newAssembleRepo(t)
	out := filepath.Join(t.TempDir(), "out")
	result := packageForTest(t, repo, out, false)
	for _, name := range []string{ReleaseManifestName("1.0.1"), ReleaseSBOMName("1.0.1"), ReleaseProvenanceName("1.0.1"), ReleaseNoticesName("1.0.1")} {
		if info, err := os.Stat(filepath.Join(out, name)); err != nil || info.Size() == 0 {
			t.Fatalf("%s was not written: %v", name, err)
		}
	}
	manifest := recordsTestManifest(t, out)
	if len(manifest.Artifacts) != 2 || len(manifest.Checksums) != 2 || len(manifest.SBOMs) != 1 || len(manifest.Provenance) != 1 || len(manifest.Notices) != 1 {
		t.Fatalf("manifest sections: %+v", manifest)
	}
	if len(manifest.Signatures) != 1 || manifest.Signatures[0].Status != recordsUnsigned || manifest.Signatures[0].Path != result.Archives[1].File || len(manifest.Signatures[0].Programs) != 1 {
		t.Fatalf("signatures: %+v", manifest.Signatures)
	}
	var sbom struct {
		BomFormat    string `json:"bomFormat"`
		SpecVersion  string `json:"specVersion"`
		SerialNumber string `json:"serialNumber"`
		Components   []struct {
			Name   string `json:"name"`
			Hashes []struct {
				Content string `json:"content"`
			} `json:"hashes"`
		} `json:"components"`
	}
	raw, _ := os.ReadFile(filepath.Join(out, ReleaseSBOMName("1.0.1")))
	if err := json.Unmarshal(raw, &sbom); err != nil || sbom.BomFormat != "CycloneDX" || sbom.SpecVersion != "1.6" || len(sbom.SerialNumber) != 45 || len(sbom.Components) != 2 || sbom.Components[0].Hashes[0].Content != result.Archives[0].SHA256 {
		t.Fatalf("sbom: %+v %v", sbom, err)
	}
	var statement struct {
		Type    string `json:"_type"`
		Subject []struct {
			Name   string            `json:"name"`
			Digest map[string]string `json:"digest"`
		} `json:"subject"`
		PredicateType string `json:"predicateType"`
		Predicate     struct {
			RunDetails struct {
				Builder struct {
					ID string `json:"id"`
				} `json:"builder"`
			} `json:"runDetails"`
		} `json:"predicate"`
	}
	raw, _ = os.ReadFile(filepath.Join(out, ReleaseProvenanceName("1.0.1")))
	if strings.Count(string(raw), "\n") != 1 {
		t.Fatalf("the provenance is one JSON line: %q", raw)
	}
	if err := json.Unmarshal(raw, &statement); err != nil || statement.Type != "https://in-toto.io/Statement/v1" || statement.PredicateType != "https://slsa.dev/provenance/v1" || len(statement.Subject) != 2 || statement.Subject[1].Digest["sha256"] != result.Archives[1].SHA256 || statement.Predicate.RunDetails.Builder.ID != recordsLocalBuilder {
		t.Fatalf("provenance: %+v %v", statement, err)
	}
	if _, err := VerifyReleaseArchives(out); err != nil {
		t.Fatalf("a fresh release does not verify: %v", err)
	}
	valid, issues := recordsTestIssues(t, out)
	if valid || !strings.Contains(issues, result.Archives[1].File+":not-signed") || !strings.Contains(issues, "qualificationArtifacts:missing") {
		t.Fatalf("an unsigned build must not verify as a release: %v %s", valid, issues)
	}
	again := filepath.Join(t.TempDir(), "again")
	packageForTest(t, repo, again, false)
	for _, name := range []string{ReleaseManifestName("1.0.1"), ReleaseSBOMName("1.0.1"), ReleaseProvenanceName("1.0.1"), ReleaseNoticesName("1.0.1")} {
		first, _ := os.ReadFile(filepath.Join(out, name))
		second, _ := os.ReadFile(filepath.Join(again, name))
		if string(first) != string(second) {
			t.Fatalf("%s differs between two builds of one source", name)
		}
	}
	for _, name := range []string{ReleaseSBOMName("1.0.1"), ReleaseProvenanceName("1.0.1"), ReleaseNoticesName("1.0.1")} {
		path := filepath.Join(again, name)
		kept, _ := os.ReadFile(path)
		if err := os.WriteFile(path, append(kept, ' '), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := VerifyReleaseArchives(again); err == nil || !strings.Contains(err.Error(), name+" does not match the manifest") {
			t.Fatalf("a changed %s: %v", name, err)
		}
		if err := os.WriteFile(path, kept, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(filepath.Join(again, ReleaseManifestName("1.0.1"))); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyReleaseArchives(again); err == nil {
		t.Fatal("a release without its manifest verified")
	}
}

func recordsTestRelease(t *testing.T) (func(string, func(*ArchiveOptions)) (ReleaseArchives, error), string) {
	t.Helper()
	repo := newAssembleRepo(t)
	writeAssembleFile(t, repo, ".git/HEAD", strings.Repeat("ab", 20)+"\n")
	mac, windows := recordsTestSignedBin(t, "darwin", "arm64"), recordsTestSignedBin(t, "windows", "amd64")
	notes := t.TempDir()
	writeAssembleFile(t, notes, "answer.json", `{"id":"1","status":"Accepted"}`)
	writeAssembleFile(t, notes, "refused.json", `{"id":"1","status":"Invalid"}`)
	writeAssembleFile(t, notes, "macos.md", "qualified")
	writeAssembleFile(t, notes, "windows.md", "qualified")
	targets := []ReleaseTarget{{GOOS: "darwin", GOARCH: "arm64"}, {GOOS: "windows", GOARCH: "amd64"}, {GOOS: "linux", GOARCH: "amd64"}}
	var seen [][]string
	return func(out string, change func(*ArchiveOptions)) (ReleaseArchives, error) {
		opts := ArchiveOptions{RepoRoot: repo, Out: out, Targets: targets,
			Signed:        map[string]string{"darwin/arm64": mac, "windows/amd64": windows},
			Notarization:  map[string]string{"darwin/arm64": filepath.Join(notes, "answer.json")},
			Qualification: []string{filepath.Join(notes, "macos.md"), filepath.Join(notes, "windows.md")},
			Builder:       "https://github.com/Orthic-Labs/legion/.github/workflows/go.yml@refs/tags/v1.0.1", Invocation: "https://github.com/Orthic-Labs/legion/actions/runs/1/attempts/1"}
		if change != nil {
			change(&opts)
		}
		return PackageReleaseArchives(opts, archiveTestRunner(t, &seen))
	}, notes
}

func TestASignedNotarizedQualifiedReleaseVerifies(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("package-release refuses a Windows host")
	}
	build, notes := recordsTestRelease(t)
	out := filepath.Join(t.TempDir(), "out")
	result, err := build(out, nil)
	if err != nil || !result.Signed {
		t.Fatalf("package: signed %v, %v", result.Signed, err)
	}
	if _, err := VerifyReleaseArchives(out); err != nil {
		t.Fatal(err)
	}
	if valid, issues := recordsTestIssues(t, out); !valid {
		t.Fatalf("a signed, notarized and qualified release does not verify: %s", issues)
	}
	manifest := recordsTestManifest(t, out)
	if manifest.SourceRevision != strings.Repeat("ab", 20) || len(manifest.Signatures) != 2 || manifest.Signatures[0].Kind != "apple-code-signature" || manifest.Signatures[1].Kind != "authenticode" || len(manifest.QualificationArtifacts) != 2 {
		t.Fatalf("manifest: %+v", manifest)
	}
	if entry := manifest.Notarization[0]; entry.Status != "accepted" || entry.Path != "legion-1.0.1-macos-aarch64.notarization.json" {
		t.Fatalf("notarization: %+v", entry)
	}
	raw, _ := os.ReadFile(filepath.Join(out, ReleaseProvenanceName("1.0.1")))
	for _, want := range []string{`"gitCommit":"` + strings.Repeat("ab", 20), `"id":"https://github.com/Orthic-Labs/legion/.github/workflows/go.yml@refs/tags/v1.0.1"`, `"invocationId":"https://github.com/Orthic-Labs/legion/actions/runs/1/attempts/1"`, `"programsSignedBeforePackaging":["darwin/arm64","windows/amd64"]`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("the provenance does not carry %s: %s", want, raw)
		}
	}
	scratch := func() string { return filepath.Join(t.TempDir(), "o") }
	unsigned, err := build(scratch(), func(o *ArchiveOptions) { o.Notarization = nil })
	if err != nil {
		t.Fatal(err)
	}
	if valid, issues := recordsTestIssues(t, unsigned.Output); valid || !strings.Contains(issues, "notarization-status-unresolved") {
		t.Fatalf("a release with no notarization answer: %v %s", valid, issues)
	}
	refused, err := build(scratch(), func(o *ArchiveOptions) {
		o.Notarization = map[string]string{"darwin/arm64": filepath.Join(notes, "refused.json")}
	})
	if err != nil {
		t.Fatal(err)
	}
	if valid, issues := recordsTestIssues(t, refused.Output); valid || !strings.Contains(issues, "notarization-not-accepted") {
		t.Fatalf("a release Apple did not accept: %v %s", valid, issues)
	}
	adHoc := recordsTestSignedBin(t, "darwin", "arm64")
	plain := recordsTestProgram(t, "darwin", "arm64")
	kept, _ := os.ReadFile(plain)
	if err := os.WriteFile(filepath.Join(adHoc, "legion"), kept, 0o755); err != nil {
		t.Fatal(err)
	}
	rehearsal, err := build(scratch(), func(o *ArchiveOptions) { o.Signed["darwin/arm64"] = adHoc })
	if err != nil || rehearsal.Signed || rehearsal.Archives[0].Signed {
		t.Fatalf("one ad hoc program makes the archive unsigned: %+v %v", rehearsal.Signed, err)
	}
	if valid, issues := recordsTestIssues(t, rehearsal.Output); valid || !strings.Contains(issues, "legion-1.0.1-macos-aarch64.tar.gz:not-signed") {
		t.Fatalf("an ad hoc release: %v %s", valid, issues)
	}
	bare := t.TempDir()
	for _, name := range []string{"legion.exe", "legion-dev.exe", "xtask.exe"} {
		writeAssembleFile(t, bare, name, "not signed")
	}
	if _, err := build(scratch(), func(o *ArchiveOptions) { o.Signed["windows/amd64"] = bare }); err == nil || !strings.Contains(err.Error(), "carry no signature") {
		t.Fatalf("programs given as signed that are not: %v", err)
	}
	if _, err := build(scratch(), func(o *ArchiveOptions) {
		o.Notarization = map[string]string{"windows/amd64": filepath.Join(notes, "answer.json")}
	}); err == nil || !strings.Contains(err.Error(), "not a macOS target") {
		t.Fatalf("a notarization answer for Windows: %v", err)
	}
	if _, err := build(scratch(), func(o *ArchiveOptions) {
		o.Qualification = []string{filepath.Join(notes, "macos.md"), filepath.Join(notes, "macos.md")}
	}); err == nil || !strings.Contains(err.Error(), "two qualification records") {
		t.Fatalf("one qualification record twice: %v", err)
	}
}

func TestNoticesFetchAModuleTheMachineDoesNotHold(t *testing.T) {
	cache, goRoot, out := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(goRoot, "LICENSE"), []byte("go licence\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	held := releaseModule{Path: "example.com/held", Version: "v1.0.0"}
	absent := releaseModule{Path: "example.com/Absent", Version: "v0.1.9"}
	if err := os.MkdirAll(recordsModuleFolder(cache, held), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(recordsModuleFolder(cache, held), "LICENSE"), []byte("held licence\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	asked := []string{}
	fetch := true
	run := func(dir string, env []string, argv ...string) (string, error) {
		if len(argv) == 4 && argv[1] == "env" {
			return cache + "\n" + goRoot + "\n", nil
		}
		if len(argv) == 4 && argv[1] == "mod" && argv[2] == "download" {
			asked = append(asked, argv[3])
			if !fetch {
				return "no network", errors.New("exit status 1")
			}
			folder := recordsModuleFolder(cache, absent)
			if err := os.MkdirAll(folder, 0o755); err != nil {
				return "", err
			}
			return "", os.WriteFile(filepath.Join(folder, "LICENSE.md"), []byte("fetched licence\n"), 0o644)
		}
		return "", errors.New("unexpected command: " + strings.Join(argv, " "))
	}
	result := ReleaseArchives{ReleaseVersion: "1.0.1"}
	if _, err := recordsWriteNotices(out, "", result, []releaseModule{held, absent}, "go1.27.5", run); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != "example.com/Absent@v0.1.9" {
		t.Fatalf("fetched %v, want only the module the cache did not hold", asked)
	}
	raw, err := os.ReadFile(filepath.Join(out, ReleaseNoticesName("1.0.1")))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"go licence", "held licence", "fetched licence", "example.com/Absent v0.1.9 (LICENSE.md)"} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("the notices lack %q:\n%s", want, raw)
		}
	}
	if err := os.RemoveAll(recordsModuleFolder(cache, absent)); err != nil {
		t.Fatal(err)
	}
	fetch = false
	_, err = recordsWriteNotices(t.TempDir(), "", result, []releaseModule{held, absent}, "go1.27.5", run)
	if err == nil || !strings.Contains(err.Error(), "example.com/Absent v0.1.9") || !strings.Contains(err.Error(), "no network") {
		t.Fatalf("a module that cannot be fetched must stop the build by name, got %v", err)
	}
}
