package xtask

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const publicationOpenPolicy = `{"kind":"legion-publication-policy","channels":{"github-release":{"allowed":true},"installer-url":{"allowed":true},"npm":{"allowed":false,"reason":"private-development-tooling"}}}`

const publicationProducedContract = `{"kind":"legion-distribution-contract","release":{"signedManifest":{"status":"produced","file":"legion-<version>.manifest.json"},"sbom":{"status":"produced","file":"legion-<version>.cdx.json"},"provenance":{"status":"produced","file":"legion-<version>.intoto.jsonl"}},"publication":{"blockedOn":[]}}`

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

func publicationRelease(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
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
	judged := len(gate.Files)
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
	whole := publicationRelease(t, "legion-1.0.1.manifest.json", "legion-1.0.1.cdx.json", "legion-1.0.1.intoto.jsonl")
	gate, err := CheckPublication(repo, whole, []string{"github-release", "installer-url"})
	if err != nil || !gate.Allowed || strings.Join(gate.Files, ",") != "legion-1.0.1.manifest.json,legion-1.0.1.cdx.json,legion-1.0.1.intoto.jsonl" {
		t.Fatalf("a release with everything required is refused: %+v %v", gate, err)
	}
	if got := publicationProblems(t, repo, whole, "github-release", "npm"); !strings.Contains(got, "does not allow the channel npm: private-development-tooling") {
		t.Errorf("a closed channel is not refused: %q", got)
	}
	if got := publicationProblems(t, repo, whole, "homebrew"); !strings.Contains(got, "has no channel named homebrew") {
		t.Errorf("an unknown channel is not refused: %q", got)
	}
	partial := publicationRelease(t, "legion-1.0.1.manifest.json", "legion-1.0.1.cdx.json")
	if got := publicationProblems(t, repo, partial, "github-release"); !strings.Contains(got, "the provenance is not in the release: legion-1.0.1.intoto.jsonl") {
		t.Errorf("a release without its provenance is not refused: %q", got)
	}
	empty := publicationRelease(t, "legion-1.0.1.manifest.json", "legion-1.0.1.intoto.jsonl")
	if err := os.WriteFile(filepath.Join(empty, "legion-1.0.1.cdx.json"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := publicationProblems(t, repo, empty, "github-release"); !strings.Contains(got, "the SBOM is not in the release") {
		t.Errorf("an empty SBOM is not refused: %q", got)
	}
}

func TestPublicationIsRefusedForEachMissingRequirement(t *testing.T) {
	whole := publicationRelease(t, "legion-1.0.1.manifest.json", "legion-1.0.1.cdx.json", "legion-1.0.1.intoto.jsonl")
	cases := []struct {
		name, policy, contract, want string
	}{
		{"closed channel", strings.Replace(publicationOpenPolicy, `"github-release":{"allowed":true}`, `"github-release":{"allowed":false,"reason":"the owner's word is pending"}`, 1), publicationProducedContract, "does not allow the channel github-release: the owner's word is pending"},
		{"manifest not produced", publicationOpenPolicy, strings.Replace(publicationProducedContract, `"signedManifest":{"status":"produced"`, `"signedManifest":{"status":"not-produced"`, 1), `the signed release manifest is not produced`},
		{"open blocker", publicationOpenPolicy, strings.Replace(publicationProducedContract, `"blockedOn":[]`, `"blockedOn":["owner-ruling:unblock-the-public-release-channel"]`, 1), "still lists owner-ruling:unblock-the-public-release-channel"},
		{"file outside the release", publicationOpenPolicy, strings.Replace(publicationProducedContract, `legion-<version>.cdx.json`, `../legion.cdx.json`, 1), "release.sbom.file"},
		{"no file named", publicationOpenPolicy, strings.Replace(publicationProducedContract, `,"file":"legion-<version>.intoto.jsonl"`, ``, 1), "release.provenance.file"},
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
