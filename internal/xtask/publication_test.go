package xtask

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const publicationOpenPolicy = `{"kind":"legion-publication-policy","channels":{"github-release":{"allowed":true},"installer-url":{"allowed":true},"npm":{"allowed":false,"reason":"private-development-tooling"}}}`

const publicationProducedContract = `{"kind":"legion-distribution-contract","release":{"signedManifest":{"status":"produced","file":"legion-<version>.manifest.json","signature":"legion-<version>.manifest.cat"},"sbom":{"status":"produced","file":"legion-<version>.cdx.json"},"provenance":{"status":"produced","file":"legion-<version>.intoto.jsonl"}},"publication":{"blockedOn":[]}}`

func publicationRepo(t *testing.T, policy, contract string) string {
	t.Helper()
	repo := t.TempDir()
	for name, text := range map[string]string{
		"release/version.json":               `{"schemaVersion":1,"kind":"legion-release-version","version":"1.0.1"}`,
		"release/publication-policy.json":    policy,
		"release/distribution-contract.json": contract,
	} {
		path := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return repo
}

func publicationRelease(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("package-release refuses a Windows host")
	}
	build, _ := recordsTestRelease(t)
	out := filepath.Join(t.TempDir(), "release")
	if _, err := build(out, nil); err != nil {
		t.Fatal(err)
	}
	publicationSignManifest(t, out, recordsSigned)
	return out
}

func publicationSignManifest(t *testing.T, dir, kind string) {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(dir, "legion-1.0.1.manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	if err := os.WriteFile(filepath.Join(dir, "legion-1.0.1.manifest.cat"), recordsTestSignedData(t, sum[:], kind), 0o644); err != nil {
		t.Fatal(err)
	}
}

func publicationCopy(t *testing.T, from string, change func(dir string)) string {
	t.Helper()
	dir := t.TempDir()
	entries, err := os.ReadDir(from)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		raw, err := os.ReadFile(filepath.Join(from, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, entry.Name()), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	change(dir)
	return dir
}

func publicationProblems(t *testing.T, repo, dir string, channels ...string) string {
	t.Helper()
	gate, err := CheckPublication(repo, dir, channels)
	if err != nil {
		t.Fatal(err)
	}
	if gate.Allowed != (len(gate.Problems) == 0) {
		t.Fatalf("allowed is %v with problems %v", gate.Allowed, gate.Problems)
	}
	return strings.Join(gate.Problems, "\n")
}

func TestThisRepositoryGivesAVerdictOnEveryRequirement(t *testing.T) {
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	gate, err := CheckPublication(repo, "", []string{"github-release", "installer-url"})
	if err != nil {
		t.Fatal(err)
	}
	problems := strings.Join(gate.Problems, "\n")
	for _, name := range []string{"github-release", "installer-url"} {
		if strings.Contains(problems, "has no channel named "+name) {
			t.Errorf("the policy no longer names the channel %s", name)
		}
	}
	judged := 0
	for _, file := range gate.Files {
		if !strings.HasSuffix(file, ".cat") {
			judged++
		}
	}
	for _, label := range []string{"signed release manifest", "SBOM", "provenance"} {
		if strings.Contains(problems, "the "+label+" is not produced") {
			judged++
		}
	}
	for _, key := range []string{"signedManifest", "sbom", "provenance"} {
		if strings.Contains(problems, "release."+key+".file") {
			judged++
		}
	}
	if judged != 3 {
		t.Errorf("the gate judged %d of the 3 required files: files %v, problems:\n%s", judged, gate.Files, problems)
	}
	if gate.Allowed != (len(gate.Problems) == 0) {
		t.Errorf("allowed is %v with %d problems", gate.Allowed, len(gate.Problems))
	}
}

func TestPublicationIsAllowedOnlyWhenEveryRequirementIsMet(t *testing.T) {
	repo := publicationRepo(t, publicationOpenPolicy, publicationProducedContract)
	whole := publicationRelease(t)
	gate, err := CheckPublication(repo, whole, []string{"github-release", "installer-url"})
	if want := "legion-1.0.1.manifest.json,legion-1.0.1.manifest.cat,legion-1.0.1.cdx.json,legion-1.0.1.intoto.jsonl,legion-1.0.1.NOTICES.txt,legion-1.0.1-macos-aarch64.notarization.json,legion-1.0.1.qualification-macos.md,legion-1.0.1.qualification-windows.md"; err != nil || !gate.Allowed || strings.Join(gate.Files, ",") != want {
		t.Fatalf("a release with everything required is refused: %+v %v", gate, err)
	}
	if got := publicationProblems(t, repo, whole, "github-release", "npm"); !strings.Contains(got, "does not allow the channel npm: private-development-tooling") {
		t.Errorf("a closed channel is not refused: %q", got)
	}
	if got := publicationProblems(t, repo, whole, "homebrew"); !strings.Contains(got, "has no channel named homebrew") {
		t.Errorf("an unknown channel is not refused: %q", got)
	}
	partial := publicationCopy(t, whole, func(dir string) { os.Remove(filepath.Join(dir, "legion-1.0.1.intoto.jsonl")) })
	if got := publicationProblems(t, repo, partial, "github-release"); !strings.Contains(got, "the provenance is not in the release: legion-1.0.1.intoto.jsonl") {
		t.Errorf("a release without its provenance is not refused: %q", got)
	}
	empty := publicationCopy(t, whole, func(dir string) { os.WriteFile(filepath.Join(dir, "legion-1.0.1.cdx.json"), nil, 0o644) })
	if got := publicationProblems(t, repo, empty, "github-release"); !strings.Contains(got, "the SBOM is not in the release") {
		t.Errorf("an empty SBOM is not refused: %q", got)
	}
	unsigned := publicationCopy(t, whole, func(dir string) { os.Remove(filepath.Join(dir, "legion-1.0.1.manifest.cat")) })
	if got := publicationProblems(t, repo, unsigned, "github-release"); !strings.Contains(got, "the signature of the release manifest is not in the release: legion-1.0.1.manifest.cat") {
		t.Errorf("a release whose manifest is not signed is not refused: %q", got)
	}
	for _, c := range []struct{ name, kind, want string }{
		{"a manifest signed with a certificate that signed itself", recordsSelfSigned, "is not a release signature: legion-1.0.1.manifest.cat is self-signed"},
		{"a catalog nobody signed", "none", "is not a release signature: legion-1.0.1.manifest.cat is none"},
	} {
		copied := publicationCopy(t, whole, func(dir string) { publicationSignManifest(t, dir, c.kind) })
		if got := publicationProblems(t, repo, copied, "github-release"); !strings.Contains(got, "the signature of the release manifest "+c.want) {
			t.Errorf("%s is not refused: %q", c.name, got)
		}
	}
	text := publicationCopy(t, whole, func(dir string) {
		os.WriteFile(filepath.Join(dir, "legion-1.0.1.manifest.cat"), []byte("stand-in for the signed catalog\n"), 0o644)
	})
	if got := publicationProblems(t, repo, text, "github-release"); !strings.Contains(got, "the signature of the release manifest is not a signed catalog") {
		t.Errorf("text in place of the catalog is not refused: %q", got)
	}
	resigned := publicationCopy(t, whole, func(dir string) {
		path := filepath.Join(dir, "legion-1.0.1.manifest.json")
		raw, _ := os.ReadFile(path)
		os.WriteFile(path, append(raw, '\n'), 0o644)
	})
	if got := publicationProblems(t, repo, resigned, "github-release"); !strings.Contains(got, "is the catalog of another file: legion-1.0.1.manifest.cat does not list the SHA-256 of legion-1.0.1.manifest.json") {
		t.Errorf("a manifest changed after it was signed is not refused: %q", got)
	}
	changed := publicationCopy(t, whole, func(dir string) {
		os.WriteFile(filepath.Join(dir, "legion-1.0.1.NOTICES.txt"), []byte("changed after the manifest was written\n"), 0o644)
	})
	if got := publicationProblems(t, repo, changed, "github-release"); !strings.Contains(got, "the release manifest does not verify: legion-1.0.1.NOTICES.txt: digest-mismatch") {
		t.Errorf("a release changed after its manifest was written is not refused: %q", got)
	}
	build, _ := recordsTestRelease(t)
	plain := filepath.Join(t.TempDir(), "plain")
	if _, err := build(plain, func(o *ArchiveOptions) { o.Signed, o.Notarization, o.Qualification = nil, nil, nil }); err != nil {
		t.Fatal(err)
	}
	rehearsal := publicationCopy(t, plain, func(dir string) {
		publicationSignManifest(t, dir, recordsSigned)
	})
	got := publicationProblems(t, repo, rehearsal, "github-release")
	for _, want := range []string{"legion-1.0.1-windows-x86_64.zip: not-signed", "legion-1.0.1-macos-aarch64.tar.gz: notarization-status-unresolved", "qualificationArtifacts: missing"} {
		if !strings.Contains(got, "the release manifest does not verify: "+want) {
			t.Errorf("an unsigned build is not refused for %q: %q", want, got)
		}
	}
	other := publicationRepo(t, publicationOpenPolicy, publicationProducedContract)
	if err := os.WriteFile(filepath.Join(other, "release", "version.json"), []byte(`{"schemaVersion":1,"kind":"legion-release-version","version":"1.0.2"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := publicationProblems(t, other, whole, "github-release"); !strings.Contains(got, "legion-1.0.2.manifest.json is missing") {
		t.Errorf("the release of another version is not refused: %q", got)
	}
}

func TestPublicationIsRefusedForEachMissingRequirement(t *testing.T) {
	whole := publicationRelease(t)
	cases := []struct {
		name, policy, contract, want string
	}{
		{"closed channel", strings.Replace(publicationOpenPolicy, `"github-release":{"allowed":true}`, `"github-release":{"allowed":false,"reason":"the owner's word is pending"}`, 1), publicationProducedContract, "does not allow the channel github-release: the owner's word is pending"},
		{"manifest not produced", publicationOpenPolicy, strings.Replace(publicationProducedContract, `"signedManifest":{"status":"produced"`, `"signedManifest":{"status":"not-produced"`, 1), `the signed release manifest is not produced`},
		{"open blocker", publicationOpenPolicy, strings.Replace(publicationProducedContract, `"blockedOn":[]`, `"blockedOn":["owner-ruling:unblock-the-public-release-channel"]`, 1), "still lists owner-ruling:unblock-the-public-release-channel"},
		{"file outside the release", publicationOpenPolicy, strings.Replace(publicationProducedContract, `legion-<version>.cdx.json`, `../legion.cdx.json`, 1), "release.sbom.file"},
		{"no file named", publicationOpenPolicy, strings.Replace(publicationProducedContract, `,"file":"legion-<version>.intoto.jsonl"`, ``, 1), "release.provenance.file"},
		{"no signature named", publicationOpenPolicy, strings.Replace(publicationProducedContract, `,"signature":"legion-<version>.manifest.cat"`, ``, 1), "release.signedManifest.signature"},
		{"the manifest named as its own signature", publicationOpenPolicy, strings.Replace(publicationProducedContract, `legion-<version>.manifest.cat`, `legion-<version>.manifest.json`, 1), "release.signedManifest.signature"},
	}
	for _, c := range cases {
		repo := publicationRepo(t, c.policy, c.contract)
		if got := publicationProblems(t, repo, whole, "github-release"); !strings.Contains(got, c.want) {
			t.Errorf("%s: want %q in %q", c.name, c.want, got)
		}
	}
	if _, err := CheckPublication(publicationRepo(t, `{"kind":"something-else"}`, publicationProducedContract), whole, []string{"github-release"}); err == nil {
		t.Error("a policy file of another kind was read as the policy")
	}
	if _, err := CheckPublication(publicationRepo(t, publicationOpenPolicy, publicationProducedContract), whole, nil); err == nil {
		t.Error("a publication that names no channel was checked")
	}
}
