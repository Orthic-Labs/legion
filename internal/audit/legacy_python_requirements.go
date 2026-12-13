package audit

// Pure local port of legacy_checks/python_requirements.rs. It validates
// digest-frozen requirements pins & pip-audit JSON; it never starts a tool.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type PythonRequirementFile struct {
	Path           string
	Digest         string
	Bytes          []byte
	Snapshot       string
	SnapshotDigest string
}

// PythonRequirementsSelection is the authenticated selection supplied by a
// signed provider plan. Every identity is required before a binding is made.
type PythonRequirementsSelection struct {
	Files             []PythonRequirementFile
	InventoryDigest   string
	DenominatorDigest string
	SnapshotIdentity  string
}

type PythonRequirementsBinding struct {
	ExpectedPackages  map[string]string
	Files             []PythonRequirementFile
	InventoryDigest   string
	DenominatorDigest string
	SnapshotIdentity  string
}

// PreparePythonRequirementsBinding validates listed frozen requirement files
// and combines their exact pins without resolving or executing anything.
func PreparePythonRequirementsBinding(selection PythonRequirementsSelection) (PythonRequirementsBinding, error) {
	if strings.TrimSpace(selection.InventoryDigest) == "" {
		return PythonRequirementsBinding{}, fmt.Errorf("inventory-digest-missing")
	}
	if strings.TrimSpace(selection.DenominatorDigest) == "" {
		return PythonRequirementsBinding{}, fmt.Errorf("denominator-digest-missing")
	}
	if strings.TrimSpace(selection.SnapshotIdentity) == "" {
		return PythonRequirementsBinding{}, fmt.Errorf("snapshot-identity-missing")
	}
	files := selection.Files
	expected := make(map[string]string)
	for index, file := range files {
		if !safePythonInputPath(file.Path) {
			return PythonRequirementsBinding{}, fmt.Errorf("unsafe-input-path:%s", file.Path)
		}
		name := filepath.Base(filepath.FromSlash(file.Path))
		if !strings.HasPrefix(name, "requirements") || !strings.HasSuffix(name, ".txt") {
			return PythonRequirementsBinding{}, fmt.Errorf("unsupported-python-input:%s", file.Path)
		}
		if file.Digest == "" {
			return PythonRequirementsBinding{}, fmt.Errorf("input-digest-missing:%s", file.Path)
		}
		// Scratch snapshots are absolute on native runs. Treat the name as
		// evidence only and never open it as an input path.
		nameOnDisk := strings.ReplaceAll(file.Snapshot, "\\", "/")
		if strings.IndexByte(nameOnDisk, 0) >= 0 || strings.Contains("/"+nameOnDisk+"/", "/../") || filepath.Base(nameOnDisk) != fmt.Sprintf("requirements-%d.txt", index) || file.SnapshotDigest != file.Digest {
			return PythonRequirementsBinding{}, fmt.Errorf("snapshot-identity-missing:%s", file.Path)
		}
		if PythonRequirementsDigest(file.Bytes) != file.Digest {
			return PythonRequirementsBinding{}, fmt.Errorf("input-drift:%s", file.Path)
		}
		if !utf8.Valid(file.Bytes) {
			return PythonRequirementsBinding{}, fmt.Errorf("input-not-utf8:%s", file.Path)
		}
		pins, err := ParsePythonRequirementPins(string(file.Bytes))
		if err != nil {
			return PythonRequirementsBinding{}, fmt.Errorf("%s:%w", file.Path, err)
		}
		for packageName, version := range pins {
			if _, exists := expected[packageName]; exists {
				return PythonRequirementsBinding{}, fmt.Errorf("duplicate-requirement:%s", packageName)
			}
			expected[packageName] = version
		}
	}
	if len(files) == 0 || len(expected) == 0 {
		return PythonRequirementsBinding{}, fmt.Errorf("requirements-pins-empty")
	}
	return PythonRequirementsBinding{ExpectedPackages: expected, Files: append([]PythonRequirementFile(nil), files...), InventoryDigest: selection.InventoryDigest, DenominatorDigest: selection.DenominatorDigest, SnapshotIdentity: selection.SnapshotIdentity}, nil
}

// PreflightPythonRequirementsBinding is the named preflight entry point for a
// RunCandidateSuite-style caller after it authenticates signed selection data.
func PreflightPythonRequirementsBinding(selection PythonRequirementsSelection) (PythonRequirementsBinding, error) {
	return PreparePythonRequirementsBinding(selection)
}

func PythonRequirementsDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// CanonicalPythonRequirementName applies the PEP 503 separator folding used
// by the Rust adapter, without accepting names outside its bounded grammar.
func CanonicalPythonRequirementName(name string) (string, bool) {
	if name == "" || !isASCIIAlphaNum(name[0]) || !isASCIIAlphaNum(name[len(name)-1]) {
		return "", false
	}
	for i := 0; i < len(name); i++ {
		if !isASCIIAlphaNum(name[i]) && !strings.ContainsAny(name[i:i+1], "-_.") {
			return "", false
		}
	}
	out := strings.Builder{}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c == '-' || c == '_' || c == '.' {
			if out.Len() == 0 || !strings.HasSuffix(out.String(), "-") {
				out.WriteByte('-')
			}
		} else if c >= 'A' && c <= 'Z' {
			out.WriteByte(c + ('a' - 'A'))
		} else {
			out.WriteByte(c)
		}
	}
	return out.String(), true
}

func isASCIIAlphaNum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func ExactPythonRequirementVersion(version string) bool {
	if version == "" {
		return false
	}
	for _, part := range strings.Split(version, ".") {
		if part == "" || len(part) > 1 && part[0] == '0' {
			return false
		}
		for i := 0; i < len(part); i++ {
			if part[i] < '0' || part[i] > '9' {
				return false
			}
		}
	}
	return true
}

// ParsePythonRequirementPins parses only exact name==numeric.release pins.
func ParsePythonRequirementPins(text string) (map[string]string, error) {
	expected := make(map[string]string)
	for lineNo, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, version, ok := strings.Cut(line, "==")
		if !ok {
			return nil, fmt.Errorf("unsupported-requirement-line:%d", lineNo+1)
		}
		canonical, ok := CanonicalPythonRequirementName(name)
		if !ok {
			return nil, fmt.Errorf("unsupported-requirement-name:%d", lineNo+1)
		}
		if !ExactPythonRequirementVersion(version) {
			return nil, fmt.Errorf("unsupported-requirement-version:%d", lineNo+1)
		}
		if _, exists := expected[canonical]; exists {
			return nil, fmt.Errorf("duplicate-requirement:%s", canonical)
		}
		expected[canonical] = version
	}
	return expected, nil
}

// ReadFrozenPythonRequirements verifies a normal, bounded, non-symlink file.
func ReadFrozenPythonRequirements(root, relative, expectedDigest string) ([]byte, error) {
	if !safePythonInputPath(relative) {
		return nil, fmt.Errorf("unsafe-input-path:%s", relative)
	}
	normal := strings.ReplaceAll(relative, "\\", "/")
	parts := strings.Split(normal, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return nil, fmt.Errorf("unsafe-input-path:%s", relative)
		}
	}
	path := root
	for _, part := range parts {
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if err != nil {
			return nil, fmt.Errorf("input-missing:%s", relative)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("input-symlink:%s", relative)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("input-unreadable:%s", relative)
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, fmt.Errorf("input-not-bounded-file:%s", relative)
	}
	data, err := boundedRead(path, 1<<20)
	if err != nil {
		return nil, fmt.Errorf("input-unreadable:%s", relative)
	}
	if PythonRequirementsDigest(data) != expectedDigest {
		return nil, fmt.Errorf("input-drift:%s", relative)
	}
	return data, nil
}

func safePythonInputPath(relative string) bool {
	if relative == "" || strings.ContainsAny(relative, ":\x00") {
		return false
	}
	normal := strings.ReplaceAll(relative, "\\", "/")
	if filepath.IsAbs(filepath.FromSlash(normal)) || filepath.VolumeName(normal) != "" || strings.HasPrefix(normal, "/") {
		return false
	}
	for _, part := range strings.Split(normal, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// ReconcilePythonRequirements requires an exact pip-audit response for the
// frozen package set and returns total vulnerability rows.
func ReconcilePythonRequirements(binding PythonRequirementsBinding, report []byte) (uint64, bool) {
	if len(binding.ExpectedPackages) == 0 || ValidateEvidenceJSON(report) != nil {
		return 0, false
	}
	var value struct {
		Dependencies []map[string]json.RawMessage `json:"dependencies"`
		Fixes        []json.RawMessage            `json:"fixes"`
	}
	if json.Unmarshal(report, &value) != nil || value.Dependencies == nil || value.Fixes == nil || len(value.Dependencies) != len(binding.ExpectedPackages) || len(value.Fixes) != 0 {
		return 0, false
	}
	seen := make(map[string]struct{}, len(value.Dependencies))
	var count uint64
	for _, row := range value.Dependencies {
		if _, skipped := row["skip_reason"]; skipped {
			return 0, false
		}
		var name, version string
		if json.Unmarshal(row["name"], &name) != nil || json.Unmarshal(row["version"], &version) != nil {
			return 0, false
		}
		canonical, ok := CanonicalPythonRequirementName(name)
		if !ok || canonical != name {
			return 0, false
		}
		if _, duplicate := seen[name]; duplicate {
			return 0, false
		}
		seen[name] = struct{}{}
		if expected, exists := binding.ExpectedPackages[name]; !exists || expected != version {
			return 0, false
		}
		var vulnerabilities []struct {
			ID          string            `json:"id"`
			FixVersions []json.RawMessage `json:"fix_versions"`
		}
		if raw, present := row["vulns"]; !present || string(raw) == "null" || json.Unmarshal(raw, &vulnerabilities) != nil || vulnerabilities == nil {
			return 0, false
		}
		for _, vulnerability := range vulnerabilities {
			if vulnerability.ID == "" {
				return 0, false
			}
			if vulnerability.FixVersions == nil {
				return 0, false
			}
			for _, fix := range vulnerability.FixVersions {
				var ignored string
				if json.Unmarshal(fix, &ignored) != nil {
					return 0, false
				}
			}
		}
		if uint64(len(vulnerabilities)) > ^uint64(0)-count {
			return 0, false
		}
		count += uint64(len(vulnerabilities))
	}
	return count, true
}
