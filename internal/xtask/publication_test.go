package xtask

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const publicationOpenPolicy = `{"kind":"legion-publication-policy","channels":{"github-release":{"allowed":true},"installer-url":{"allowed":true},"npm":{"allowed":false,"reason":"private-development-tooling"}}}`

const publicationProducedContract = `{"kind":"legion-distribution-contract","release":{"directRelease":{"status":"produced","product":"legion","targets":["macos-arm64","windows-x86_64"],"manifest":"release-manifest.json","signature":"release-manifest.cat","checksums":"checksums.json"}},"publication":{"blockedOn":[]}}`

var publicationTargets = map[string]string{"macos-arm64": "legion-%s-macos-aarch64.tar.gz", "windows-x86_64": "legion-%s-windows-x86_64.zip"}

func publicationRepo(t *testing.T, policy, contract, version string) string {
	t.Helper()
	repo := t.TempDir()
	for name, text := range map[string]string{
		"release/version.json":               `{"schemaVersion":1,"kind":"legion-release-version","version":"` + version + `"}`,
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

func publicationWrite(t *testing.T, dir, name, body string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

func publicationSignManifest(t *testing.T, dir, kind string) {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(dir, "release-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	if err := os.WriteFile(filepath.Join(dir, "release-manifest.cat"), recordsTestSignedData(t, sum[:], kind), 0o644); err != nil {
		t.Fatal(err)
	}
}

func publicationRelease(t *testing.T, version string) string {
	t.Helper()
	dir := t.TempDir()
	tag := "v" + version
	checksums := map[string]string{}
	var assets []map[string]any
	for target, pattern := range publicationTargets {
		name := strings.Replace(pattern, "%s", version, 1)
		archive := publicationWrite(t, dir, name, "archive of "+target)
		sbomName, provenanceName := "sbom-"+target+".cdx.json", "provenance-"+target+".intoto.jsonl"
		sbom := publicationWrite(t, dir, sbomName, "sbom of "+target)
		provenance := publicationWrite(t, dir, provenanceName, "provenance of "+target)
		checksums[name], checksums[sbomName], checksums[provenanceName] = archive, sbom, provenance
		assets = append(assets, map[string]any{
			"target": target, "name": name, "size": len("archive of " + target), "sha256": archive,
			"url":            "https://github.com/Orthic-Labs/legion/releases/download/" + tag + "/" + name,
			"sbomName":       sbomName,
			"sbomSha256":     sbom,
			"provenanceName": provenanceName, "provenanceSha256": provenance,
		})
	}
	rawChecksums, err := json.Marshal(map[string]any{"schemaVersion": 1, "algorithm": "sha256", "assets": checksums})
	if err != nil {
		t.Fatal(err)
	}
	checksumsDigest := publicationWrite(t, dir, "checksums.json", string(rawChecksums)+"\n")
	rawManifest, err := json.Marshal(map[string]any{
		"schemaVersion": 1, "kind": "rightkit-direct-release-manifest", "product": "legion", "version": version, "tag": tag,
		"sourceCommit": strings.Repeat("a", 40), "checksumsSha256": checksumsDigest, "assets": assets,
	})
	if err != nil {
		t.Fatal(err)
	}
	publicationWrite(t, dir, "release-manifest.json", string(rawManifest)+"\n")
	publicationSignManifest(t, dir, recordsSigned)
	return dir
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
	raw, err := os.ReadFile(filepath.Join(repo, publicationContractFile))
	if err != nil {
		t.Fatal(err)
	}
	var contract publicationContract
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	direct := contract.Release.DirectRelease
	judged := 0
	for _, file := range []string{direct.Manifest, direct.Signature, direct.Checksums} {
		if file != "" && file == filepath.Base(file) {
			judged++
		}
	}
	for _, key := range []string{"manifest", "signature", "checksums"} {
		if strings.Contains(problems, "release.directRelease."+key) {
			judged--
		}
	}
	if judged != 3 {
		t.Errorf("the gate judged %d of the 3 required files: %+v, problems:\n%s", judged, direct, problems)
	}
	if direct.Status != "produced" || direct.Product == "" || len(direct.Targets) != 4 {
		t.Errorf("the contract does not describe the direct release the gate reads: %+v", direct)
	}
	if strings.Contains(problems, "direct-release manifest is not produced") {
		t.Errorf("the gate does not take this repository's direct release as produced:\n%s", problems)
	}
	if gate.Allowed != (len(gate.Problems) == 0) {
		t.Errorf("allowed is %v with %d problems", gate.Allowed, len(gate.Problems))
	}
}

func TestPublicationIsAllowedOnlyWhenTheDirectReleaseIsWhole(t *testing.T) {
	repo := publicationRepo(t, publicationOpenPolicy, publicationProducedContract, "1.0.1")
	whole := publicationRelease(t, "1.0.1")
	gate, err := CheckPublication(repo, whole, []string{"github-release", "installer-url"})
	if err != nil || !gate.Allowed || len(gate.Files) != 9 || strings.Join(gate.Files[:3], ",") != "release-manifest.json,release-manifest.cat,checksums.json" {
		t.Fatalf("a release with everything required is refused: %+v %v", gate, err)
	}
	if got := publicationProblems(t, repo, whole, "github-release", "npm"); !strings.Contains(got, "does not allow the channel npm: private-development-tooling") {
		t.Errorf("a closed channel is not refused: %q", got)
	}
	if got := publicationProblems(t, repo, whole, "homebrew"); !strings.Contains(got, "has no channel named homebrew") {
		t.Errorf("an unknown channel is not refused: %q", got)
	}
	cases := []struct {
		name   string
		change func(dir string)
		want   string
	}{
		{"an archive missing", func(dir string) { os.Remove(filepath.Join(dir, "legion-1.0.1-windows-x86_64.zip")) }, "the archive of windows-x86_64 is not in the release: legion-1.0.1-windows-x86_64.zip"},
		{"a provenance missing", func(dir string) { os.Remove(filepath.Join(dir, "provenance-macos-arm64.intoto.jsonl")) }, "the provenance of macos-arm64 is not in the release"},
		{"an empty SBOM", func(dir string) { os.WriteFile(filepath.Join(dir, "sbom-macos-arm64.cdx.json"), nil, 0o644) }, "the SBOM of macos-arm64 is not in the release"},
		{"an archive changed after the manifest was written", func(dir string) {
			os.WriteFile(filepath.Join(dir, "legion-1.0.1-macos-aarch64.tar.gz"), []byte("archive of macos-arm64!"), 0o644)
		}, "the release manifest does not verify: legion-1.0.1-macos-aarch64.tar.gz: digest-mismatch"},
		{"a manifest with no signature file", func(dir string) { os.Remove(filepath.Join(dir, "release-manifest.cat")) }, "the signature of the release manifest is not in the release: release-manifest.cat"},
		{"a manifest signed with a certificate that signed itself", func(dir string) { publicationSignManifest(t, dir, recordsSelfSigned) }, "the signature of the release manifest is not a release signature: release-manifest.cat is self-signed"},
		{"a catalog nobody signed", func(dir string) { publicationSignManifest(t, dir, "none") }, "the signature of the release manifest is not a release signature: release-manifest.cat is none"},
		{"text in place of the catalog", func(dir string) {
			os.WriteFile(filepath.Join(dir, "release-manifest.cat"), []byte("stand-in for the signed catalog\n"), 0o644)
		}, "the signature of the release manifest is not a signed catalog"},
		{"a manifest changed after it was signed", func(dir string) {
			path := filepath.Join(dir, "release-manifest.json")
			raw, _ := os.ReadFile(path)
			os.WriteFile(path, append(raw, '\n'), 0o644)
		}, "the signature of the release manifest is the catalog of another file: release-manifest.cat does not list the SHA-256 of release-manifest.json"},
		{"checksums changed after the manifest was written", func(dir string) {
			path := filepath.Join(dir, "checksums.json")
			raw, _ := os.ReadFile(path)
			os.WriteFile(path, append(raw, '\n'), 0o644)
		}, "checksums.json does not match the checksums digest in release-manifest.json"},
		{"no checksums file", func(dir string) { os.Remove(filepath.Join(dir, "checksums.json")) }, "the checksums of the release is not in the release: checksums.json"},
	}
	for _, c := range cases {
		changed := publicationCopy(t, whole, c.change)
		if got := publicationProblems(t, repo, changed, "github-release"); !strings.Contains(got, c.want) {
			t.Errorf("%s is not refused: want %q in %q", c.name, c.want, got)
		}
	}
	unsigned := publicationCopy(t, whole, func(dir string) { os.Remove(filepath.Join(dir, "release-manifest.cat")) })
	got := publicationProblems(t, repo, unsigned, "github-release")
	for _, want := range []string{"the signature of the release manifest is not in the release"} {
		if !strings.Contains(got, want) {
			t.Errorf("an unsigned build is not refused for %q: %q", want, got)
		}
	}
	other := publicationRepo(t, publicationOpenPolicy, publicationProducedContract, "1.0.2")
	if got := publicationProblems(t, other, whole, "github-release"); !strings.Contains(got, "the release manifest is not for version 1.0.2 at tag v1.0.2") {
		t.Errorf("the release of another version is not refused: %q", got)
	}
}

func TestPublicationRefusesAManifestForAnotherProductTagAddressOrTarget(t *testing.T) {
	repo := publicationRepo(t, publicationOpenPolicy, publicationProducedContract, "1.0.1")
	whole := publicationRelease(t, "1.0.1")
	cases := []struct{ name, from, to, want string }{
		{"another product", `"product":"legion"`, `"product":"other"`, `the release manifest is for product "other", not "legion"`},
		{"another tag", `"tag":"v1.0.1"`, `"tag":"v1.0.1-rc.1"`, `at tag "v1.0.1-rc.1"`},
		{"another address", `https://github.com/Orthic-Labs/legion/releases/download/v1.0.1/legion-1.0.1-windows-x86_64.zip`, `https://example.invalid/legion-1.0.1-windows-x86_64.zip`, "the release manifest sends windows-x86_64 to"},
		{"a missing target", `"target":"macos-arm64"`, `"target":"macos-x86_64"`, "the release manifest has no asset for macos-arm64"},
	}
	resign := func(dir string, change func(raw string) string) {
		path := filepath.Join(dir, "release-manifest.json")
		raw, _ := os.ReadFile(path)
		os.WriteFile(path, []byte(change(string(raw))), 0o644)
		publicationSignManifest(t, dir, recordsSigned)
	}
	for _, c := range cases {
		changed := publicationCopy(t, whole, func(dir string) {
			resign(dir, func(raw string) string {
				if !strings.Contains(raw, c.from) {
					t.Fatalf("%s: the manifest has no %q", c.name, c.from)
				}
				return strings.Replace(raw, c.from, c.to, 1)
			})
		})
		if got := publicationProblems(t, repo, changed, "github-release"); !strings.Contains(got, c.want) {
			t.Errorf("%s is not refused: want %q in %q", c.name, c.want, got)
		}
	}
	notManifest := publicationCopy(t, whole, func(dir string) { resign(dir, func(string) string { return `{"kind":"something-else"}` }) })
	if got := publicationProblems(t, repo, notManifest, "github-release"); !strings.Contains(got, "release-manifest.json is not a direct-release manifest") {
		t.Errorf("a file of another kind was read as the manifest: %q", got)
	}
}

func TestPublicationAllowsAPreReleaseAtItsOwnTag(t *testing.T) {
	repo := publicationRepo(t, publicationOpenPolicy, publicationProducedContract, "1.0.6-rc.1")
	if got := publicationProblems(t, repo, publicationRelease(t, "1.0.6-rc.1"), "github-release"); got != "" {
		t.Fatalf("a pre-release at v1.0.6-rc.1 is refused: %s", got)
	}
	if got := publicationProblems(t, repo, publicationRelease(t, "1.0.6"), "github-release"); !strings.Contains(got, "is not for version 1.0.6-rc.1 at tag v1.0.6-rc.1") {
		t.Errorf("the stable release was taken for the pre-release: %q", got)
	}
}

func TestPublicationIsRefusedForEachMissingRequirement(t *testing.T) {
	whole := publicationRelease(t, "1.0.1")
	cases := []struct{ name, policy, contract, want string }{
		{"closed channel", strings.Replace(publicationOpenPolicy, `"github-release":{"allowed":true}`, `"github-release":{"allowed":false,"reason":"the owner's word is pending"}`, 1), publicationProducedContract, "does not allow the channel github-release: the owner's word is pending"},
		{"manifest not produced", publicationOpenPolicy, strings.Replace(publicationProducedContract, `"status":"produced"`, `"status":"not-produced"`, 1), `the direct-release manifest is not produced`},
		{"open blocker", publicationOpenPolicy, strings.Replace(publicationProducedContract, `"blockedOn":[]`, `"blockedOn":["owner-ruling:unblock-the-public-release-channel"]`, 1), "still lists owner-ruling:unblock-the-public-release-channel"},
		{"file outside the release", publicationOpenPolicy, strings.Replace(publicationProducedContract, `"checksums.json"`, `"../checksums.json"`, 1), "release.directRelease.checksums"},
		{"no manifest named", publicationOpenPolicy, strings.Replace(publicationProducedContract, `"manifest":"release-manifest.json",`, ``, 1), "release.directRelease.manifest"},
		{"no signature named", publicationOpenPolicy, strings.Replace(publicationProducedContract, `"signature":"release-manifest.cat",`, ``, 1), "release.directRelease.signature"},
		{"the manifest named as its own signature", publicationOpenPolicy, strings.Replace(publicationProducedContract, `"release-manifest.cat"`, `"release-manifest.json"`, 1), "release.directRelease.signature"},
		{"no targets", publicationOpenPolicy, strings.Replace(publicationProducedContract, `"targets":["macos-arm64","windows-x86_64"],`, ``, 1), "names no product or no targets"},
	}
	for _, c := range cases {
		repo := publicationRepo(t, c.policy, c.contract, "1.0.1")
		if got := publicationProblems(t, repo, whole, "github-release"); !strings.Contains(got, c.want) {
			t.Errorf("%s: want %q in %q", c.name, c.want, got)
		}
	}
	if _, err := CheckPublication(publicationRepo(t, `{"kind":"something-else"}`, publicationProducedContract, "1.0.1"), whole, []string{"github-release"}); err == nil {
		t.Error("a policy file of another kind was read as the policy")
	}
	if _, err := CheckPublication(publicationRepo(t, publicationOpenPolicy, publicationProducedContract, "1.0.1"), whole, nil); err == nil {
		t.Error("a publication that names no channel was checked")
	}
}
