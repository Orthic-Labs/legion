package xtask

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const unsignedCandidateKind = "legion-unsigned-release-candidate"

// CandidateExpectation is the identity Rust binds into candidate.json.
type CandidateExpectation struct {
	Version        string
	Target         string
	SourceRevision string
}

// NativeCandidate is the digest-bound unsigned candidate record.
type NativeCandidate struct {
	SchemaVersion  int
	Kind           string
	Product        string
	Version        string
	Target         string
	SourceRevision string
	Files          map[string]NativeCandidateFile
}

type NativeCandidateFile struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

func readCandidateFile(root, name string) (NativeCandidateFile, error) {
	p := filepath.Join(root, name)
	st, err := os.Lstat(p)
	if err != nil || !st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0 {
		return NativeCandidateFile{}, fmt.Errorf("candidate file is missing or unsafe: %s", p)
	}
	f, err := os.Open(p)
	if err != nil {
		return NativeCandidateFile{}, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return NativeCandidateFile{}, err
	}
	return NativeCandidateFile{Name: name, Size: st.Size(), SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

// VerifyNativeCandidate matches Rust check_unsigned_candidate's manifest,
// exact-directory, size and digest contracts. It performs no writes or child
// process execution.
func VerifyNativeCandidate(root string, want CandidateExpectation) (NativeCandidate, error) {
	rootInfo, err := os.Lstat(root)
	if err != nil || !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		return NativeCandidate{}, fmt.Errorf("unsafe candidate directory")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return NativeCandidate{}, err
	}
	if len(entries) != 4 {
		return NativeCandidate{}, fmt.Errorf("candidate artifact root must contain exactly candidate.json, archive, SBOM, and provenance")
	}
	present := map[string]bool{}
	for _, entry := range entries {
		st, err := entry.Info()
		if err != nil || entry.Type()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
			return NativeCandidate{}, fmt.Errorf("unsafe candidate entry: %s", entry.Name())
		}
		present[entry.Name()] = true
	}
	if !present["candidate.json"] {
		return NativeCandidate{}, fmt.Errorf("missing candidate.json")
	}
	b, err := os.ReadFile(filepath.Join(root, "candidate.json"))
	if err != nil {
		return NativeCandidate{}, err
	}
	var raw struct {
		SchemaVersion                                  int `json:"schemaVersion"`
		Kind, Product, Version, Target, SourceRevision string
		Files                                          map[string]NativeCandidateFile `json:"files"`
	}
	if json.Unmarshal(b, &raw) != nil {
		return NativeCandidate{}, fmt.Errorf("candidate.json schema is invalid")
	}
	if raw.SchemaVersion != 1 || raw.Kind != unsignedCandidateKind || raw.Product != "legion" || raw.Version != want.Version || raw.Target != want.Target || raw.SourceRevision != want.SourceRevision {
		return NativeCandidate{}, fmt.Errorf("candidate.json identity does not match unsigned candidate")
	}
	roles := make([]string, 0, len(raw.Files))
	for k := range raw.Files {
		roles = append(roles, k)
	}
	sort.Strings(roles)
	if strings.Join(roles, ",") != "archive,provenance,sbom" {
		return NativeCandidate{}, fmt.Errorf("candidate.json files must contain exactly archive, sbom, and provenance")
	}
	ext := ".zip"
	if strings.HasPrefix(want.Target, "macos-") {
		ext = ".tar.gz"
	}
	stem := fmt.Sprintf("legion-%s-%s", want.Version, want.Target)
	expectedNames := map[string]string{"archive": stem + ext, "sbom": stem + ".cdx.json", "provenance": stem + ".intoto.jsonl"}
	seen := map[string]bool{}
	for role, f := range raw.Files {
		if !present[f.Name] || f.Name != expectedNames[role] || seen[f.Name] {
			return NativeCandidate{}, fmt.Errorf("candidate file name mismatch: %s", role)
		}
		seen[f.Name] = true
		observed, err := readCandidateFile(root, f.Name)
		if err != nil {
			return NativeCandidate{}, err
		}
		if f.Name == "" || f.Size < 1 || f.Size != observed.Size || !strings.EqualFold(f.SHA256, observed.SHA256) {
			return NativeCandidate{}, fmt.Errorf("candidate file digest or size mismatch: %s", role)
		}
	}
	return NativeCandidate{1, raw.Kind, raw.Product, raw.Version, raw.Target, raw.SourceRevision, raw.Files}, nil
}
