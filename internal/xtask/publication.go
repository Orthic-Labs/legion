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

type publicationArtifact struct {
	Status    string `json:"status"`
	File      string `json:"file"`
	Signature string `json:"signature"`
}

type publicationContract struct {
	Release struct {
		SignedManifest publicationArtifact `json:"signedManifest"`
		SBOM           publicationArtifact `json:"sbom"`
		Provenance     publicationArtifact `json:"provenance"`
	} `json:"release"`
	Publication struct {
		BlockedOn []string `json:"blockedOn"`
	} `json:"publication"`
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
	required := []struct {
		key, label string
		artifact   publicationArtifact
	}{
		{"signedManifest", "signed release manifest", contract.Release.SignedManifest},
		{"sbom", "SBOM", contract.Release.SBOM},
		{"provenance", "provenance", contract.Release.Provenance},
	}
	plain := func(name string) bool {
		return name != "" && name == filepath.Base(name) && !strings.HasPrefix(name, ".")
	}
	present := func(label, file string) bool {
		if dir == "" {
			return true
		}
		info, err := os.Lstat(filepath.Join(dir, file))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			gate.Problems = append(gate.Problems, fmt.Sprintf("the %s is not in the release: %s is missing or empty in %s", label, file, dir))
			return false
		}
		return true
	}
	manifest, catalog := "", ""
	for _, item := range required {
		file := strings.ReplaceAll(item.artifact.File, "<version>", version)
		signature := strings.ReplaceAll(item.artifact.Signature, "<version>", version)
		switch {
		case item.artifact.Status != "produced":
			gate.Problems = append(gate.Problems, fmt.Sprintf("the %s is not produced: release.%s.status in %s is %q", item.label, item.key, publicationContractFile, item.artifact.Status))
			continue
		case !plain(file):
			gate.Problems = append(gate.Problems, fmt.Sprintf("release.%s.file in %s does not name a file of the release: %q", item.key, publicationContractFile, item.artifact.File))
			continue
		case item.key == "signedManifest" && (!plain(signature) || signature == file):
			gate.Problems = append(gate.Problems, fmt.Sprintf("release.%s.signature in %s does not name the signature of the manifest: %q", item.key, publicationContractFile, item.artifact.Signature))
			continue
		}
		if present(item.label, file) {
			gate.Files = append(gate.Files, file)
			if item.key == "signedManifest" {
				manifest = file
			}
		}
		if item.key == "signedManifest" && present("signature of the release manifest", signature) {
			gate.Files = append(gate.Files, signature)
			catalog = signature
		}
	}
	if dir != "" && manifest != "" && catalog != "" {
		status, lists, err := recordsCatalog(filepath.Join(dir, catalog), filepath.Join(dir, manifest))
		switch {
		case err != nil:
			gate.Problems = append(gate.Problems, fmt.Sprintf("the signature of the release manifest is not a signed catalog: %s: %v", catalog, err))
		case status != recordsSigned:
			gate.Problems = append(gate.Problems, fmt.Sprintf("the signature of the release manifest is not a release signature: %s is %s", catalog, status))
		case !lists:
			gate.Problems = append(gate.Problems, fmt.Sprintf("the signature of the release manifest is the catalog of another file: %s does not list the SHA-256 of %s", catalog, manifest))
		}
	}
	if dir != "" && manifest != "" {
		verified, err := VerifyManifest(filepath.Join(dir, manifest), dir)
		if err != nil {
			gate.Problems = append(gate.Problems, fmt.Sprintf("the release manifest does not verify: %v", err))
		} else {
			for _, issue := range verified.Issues {
				gate.Problems = append(gate.Problems, fmt.Sprintf("the release manifest does not verify: %v: %s", issue.Artifact, issue.Issue))
			}
			var listed ReleaseManifest
			raw, _ := os.ReadFile(filepath.Join(dir, manifest))
			if json.Unmarshal(raw, &listed) != nil || listed.Version != version {
				gate.Problems = append(gate.Problems, fmt.Sprintf("the release manifest is not for version %s", version))
			}
			already := map[string]bool{}
			for _, entry := range append(append([]ManifestEntry{}, listed.Artifacts...), listed.Checksums...) {
				already[entry.Path] = true
			}
			for _, file := range gate.Files {
				already[file] = true
			}
			for _, section := range [][]ManifestEntry{listed.SBOMs, listed.Provenance, listed.Notices, listed.Notarization, listed.QualificationArtifacts} {
				for _, entry := range section {
					if plain(entry.Path) && !already[entry.Path] {
						already[entry.Path] = true
						gate.Files = append(gate.Files, entry.Path)
					}
				}
			}
		}
	}
	gate.Allowed = len(gate.Problems) == 0
	return gate, nil
}
