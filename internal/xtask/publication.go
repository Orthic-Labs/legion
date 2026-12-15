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
	Status string `json:"status"`
	File   string `json:"file"`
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
	for _, item := range required {
		file := strings.ReplaceAll(item.artifact.File, "<version>", version)
		switch {
		case item.artifact.Status != "produced":
			gate.Problems = append(gate.Problems, fmt.Sprintf("the %s is not produced: release.%s.status in %s is %q", item.label, item.key, publicationContractFile, item.artifact.Status))
		case file == "" || file != filepath.Base(file) || strings.HasPrefix(file, "."):
			gate.Problems = append(gate.Problems, fmt.Sprintf("release.%s.file in %s does not name a file of the release: %q", item.key, publicationContractFile, item.artifact.File))
		case dir == "":
			gate.Files = append(gate.Files, file)
		default:
			info, err := os.Lstat(filepath.Join(dir, file))
			if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				gate.Problems = append(gate.Problems, fmt.Sprintf("the %s is not in the release: %s is missing or empty in %s", item.label, file, dir))
				continue
			}
			gate.Files = append(gate.Files, file)
		}
	}
	gate.Allowed = len(gate.Problems) == 0
	return gate, nil
}
