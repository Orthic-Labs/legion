package xtask

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	publicationPolicyFile   = "release/publication-policy.json"
	publicationContractFile = "release/distribution-contract.json"
)

type publicationChannel struct {
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"`
}

type publicationPolicy struct {
	Channels map[string]publicationChannel `json:"channels"`
}

type publicationDirect struct {
	Status    string   `json:"status"`
	Manifest  string   `json:"manifest"`
	Signature string   `json:"signature"`
	Checksums string   `json:"checksums"`
	Product   string   `json:"product"`
	Targets   []string `json:"targets"`
}

type publicationContract struct {
	Release struct {
		DirectRelease publicationDirect `json:"directRelease"`
	} `json:"release"`
	Publication struct {
		BlockedOn []string `json:"blockedOn"`
	} `json:"publication"`
}

type publicationManifestAsset struct {
	Target           string `json:"target"`
	Name             string `json:"name"`
	URL              string `json:"url"`
	Size             int64  `json:"size"`
	SHA256           string `json:"sha256"`
	ProvenanceName   string `json:"provenanceName"`
	ProvenanceSHA256 string `json:"provenanceSha256"`
	SBOMName         string `json:"sbomName"`
	SBOMSHA256       string `json:"sbomSha256"`
}

type publicationManifest struct {
	Kind         string                     `json:"kind"`
	Product      string                     `json:"product"`
	Version      string                     `json:"version"`
	Tag          string                     `json:"tag"`
	SourceCommit string                     `json:"sourceCommit"`
	ChecksumsSHA string                     `json:"checksumsSha256"`
	Assets       []publicationManifestAsset `json:"assets"`
}

type publicationChecksums struct {
	Algorithm string            `json:"algorithm"`
	Assets    map[string]string `json:"assets"`
}

type PublicationGate struct {
	Allowed  bool     `json:"allowed"`
	Channels []string `json:"channels"`
	Files    []string `json:"files"`
	Problems []string `json:"problems"`
}

func publicationRead(repo, rel, kind string, into any) error {
	data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
	if err != nil {
		return fmt.Errorf("%s cannot be read: %w", rel, err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("%s is not valid JSON: %w", rel, err)
	}
	var head struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(data, &head); err != nil || head.Kind != kind {
		return fmt.Errorf("%s is not a %s", rel, kind)
	}
	return nil
}

func CheckPublication(repo, dir string, channels []string) (PublicationGate, error) {
	gate := PublicationGate{Channels: channels, Files: []string{}, Problems: []string{}}
	if len(channels) == 0 {
		return gate, fmt.Errorf("no channel was named")
	}
	var policy publicationPolicy
	if err := publicationRead(repo, publicationPolicyFile, "legion-publication-policy", &policy); err != nil {
		return gate, err
	}
	var contract publicationContract
	if err := publicationRead(repo, publicationContractFile, "legion-distribution-contract", &contract); err != nil {
		return gate, err
	}
	version, err := assembleReleaseVersion(repo)
	if err != nil {
		return gate, err
	}
	for _, name := range channels {
		channel, known := policy.Channels[name]
		switch {
		case !known:
			gate.Problems = append(gate.Problems, fmt.Sprintf("%s has no channel named %s", publicationPolicyFile, name))
		case !channel.Allowed:
			gate.Problems = append(gate.Problems, fmt.Sprintf("%s does not allow the channel %s: %s", publicationPolicyFile, name, channel.Reason))
		}
	}
	for _, open := range contract.Publication.BlockedOn {
		gate.Problems = append(gate.Problems, fmt.Sprintf("%s still lists %s under publication.blockedOn", publicationContractFile, open))
	}
	direct := contract.Release.DirectRelease
	plain := func(name string) bool {
		return name != "" && name == filepath.Base(name) && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, `/\`)
	}
	if direct.Status != "produced" {
		gate.Problems = append(gate.Problems, fmt.Sprintf("the direct-release manifest is not produced: release.directRelease.status in %s is %q", publicationContractFile, direct.Status))
		gate.Allowed = false
		return gate, nil
	}
	named := len(gate.Problems)
	for _, field := range []struct{ key, value string }{{"manifest", direct.Manifest}, {"signature", direct.Signature}, {"checksums", direct.Checksums}} {
		if !plain(field.value) {
			gate.Problems = append(gate.Problems, fmt.Sprintf("release.directRelease.%s in %s does not name a file of the release: %q", field.key, publicationContractFile, field.value))
		}
	}
	if direct.Signature == direct.Manifest && direct.Signature != "" {
		gate.Problems = append(gate.Problems, fmt.Sprintf("release.directRelease.signature in %s does not name the signature of the manifest: %q", publicationContractFile, direct.Signature))
	}
	if direct.Product == "" || len(direct.Targets) == 0 {
		gate.Problems = append(gate.Problems, fmt.Sprintf("release.directRelease in %s names no product or no targets", publicationContractFile))
	}
	if len(gate.Problems) == named && dir != "" {
		publicationCheckDirect(&gate, direct, dir, version, plain)
	}
	gate.Allowed = len(gate.Problems) == 0
	return gate, nil
}

func publicationDigest(dir, name string) (string, int64, bool) {
	info, err := os.Lstat(filepath.Join(dir, name))
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return "", 0, false
	}
	sum, size, err := archiveDigest(filepath.Join(dir, name))
	if err != nil {
		return "", 0, false
	}
	return sum, size, true
}

func publicationCheckDirect(gate *PublicationGate, direct publicationDirect, dir, version string, plain func(string) bool) {
	problem := func(format string, args ...any) {
		gate.Problems = append(gate.Problems, fmt.Sprintf(format, args...))
	}
	have := func(label, name string) bool {
		if _, _, ok := publicationDigest(dir, name); !ok {
			problem("the %s is not in the release: %s is missing or empty in %s", label, name, dir)
			return false
		}
		return true
	}
	manifestOK := have("direct-release manifest", direct.Manifest)
	signatureOK := have("signature of the release manifest", direct.Signature)
	checksumsOK := have("checksums of the release", direct.Checksums)
	if manifestOK {
		gate.Files = append(gate.Files, direct.Manifest)
	}
	if signatureOK {
		gate.Files = append(gate.Files, direct.Signature)
	}
	if checksumsOK {
		gate.Files = append(gate.Files, direct.Checksums)
	}
	if manifestOK && signatureOK {
		status, lists, err := recordsCatalog(filepath.Join(dir, direct.Signature), filepath.Join(dir, direct.Manifest))
		switch {
		case err != nil:
			problem("the signature of the release manifest is not a signed catalog: %s: %v", direct.Signature, err)
		case status != recordsSigned:
			problem("the signature of the release manifest is not a release signature: %s is %s", direct.Signature, status)
		case !lists:
			problem("the signature of the release manifest is the catalog of another file: %s does not list the SHA-256 of %s", direct.Signature, direct.Manifest)
		}
	}
	if !manifestOK {
		return
	}
	var manifest publicationManifest
	raw, _ := os.ReadFile(filepath.Join(dir, direct.Manifest))
	if json.Unmarshal(raw, &manifest) != nil || manifest.Kind != "rightkit-direct-release-manifest" {
		problem("%s is not a direct-release manifest", direct.Manifest)
		return
	}
	if manifest.Product != direct.Product {
		problem("the release manifest is for product %q, not %q", manifest.Product, direct.Product)
	}
	if manifest.Version != version || manifest.Tag != "v"+version {
		problem("the release manifest is not for version %s at tag v%s: it names version %q at tag %q", version, version, manifest.Version, manifest.Tag)
	}
	if manifest.SourceCommit == "" {
		problem("the release manifest names no source commit")
	}
	checksums := publicationChecksums{}
	if checksumsOK {
		sum, _, _ := publicationDigest(dir, direct.Checksums)
		if sum != manifest.ChecksumsSHA {
			problem("%s does not match the checksums digest in %s", direct.Checksums, direct.Manifest)
		}
		raw, _ := os.ReadFile(filepath.Join(dir, direct.Checksums))
		if json.Unmarshal(raw, &checksums) != nil || checksums.Algorithm != "sha256" {
			problem("%s is not a sha256 checksums file", direct.Checksums)
		}
	}
	seen := map[string]bool{}
	prefix := "https://github.com/Orthic-Labs/legion/releases/download/v" + version + "/"
	for _, asset := range manifest.Assets {
		seen[asset.Target] = true
		for _, file := range []struct{ label, name, sum string }{
			{"archive", asset.Name, asset.SHA256},
			{"SBOM", asset.SBOMName, asset.SBOMSHA256},
			{"provenance", asset.ProvenanceName, asset.ProvenanceSHA256},
		} {
			if !plain(file.name) {
				problem("the release manifest names a %s for %s that is not a file of the release: %q", file.label, asset.Target, file.name)
				continue
			}
			sum, size, ok := publicationDigest(dir, file.name)
			switch {
			case !ok:
				problem("the %s of %s is not in the release: %s is missing or empty in %s", file.label, asset.Target, file.name, dir)
				continue
			case sum != file.sum:
				problem("the release manifest does not verify: %s: digest-mismatch", file.name)
			case file.label == "archive" && size != asset.Size:
				problem("the release manifest does not verify: %s: size-mismatch", file.name)
			}
			if checksumsOK && checksums.Assets[file.name] != file.sum {
				problem("the release manifest does not verify: %s: not listed in %s with that digest", file.name, direct.Checksums)
			}
			gate.Files = append(gate.Files, file.name)
		}
		if !strings.HasPrefix(asset.URL, prefix) || strings.TrimPrefix(asset.URL, prefix) != asset.Name {
			problem("the release manifest sends %s to %q, not to %s%s", asset.Target, asset.URL, prefix, asset.Name)
		}
	}
	for _, target := range direct.Targets {
		if !seen[target] {
			problem("the release manifest has no asset for %s", target)
		}
	}
}
