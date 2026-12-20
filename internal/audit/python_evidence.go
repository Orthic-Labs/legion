package audit

// Python evidence is a read-only adapter for reports already produced by
// Rust's Python tools. It never starts a process and makes no coverage claim.

import (
	"path/filepath"
	"strings"
)

type PythonFinding struct {
	Rule, Severity, Path, Message string
	Line                          int
}

type PythonEvidenceResult struct {
	FileList          []byte   `json:"-"`
	ListCommand       []string `json:"-"`
	ListExit          *int     `json:"-"`
	LintScopeProven   bool
	Status            string
	Findings          []PythonFinding
	FindingsTruncated int
	CheckedFiles      int
	AffectedFiles     int
	Gaps              []string
	ReportDigest      string
	ManifestDigest    string
	ExecutionProven   bool
	CoverageProven    bool
	Command           []string
	ExitCode          *int
	RawReport         []byte `json:"-"`
}

// normalizePythonEvidencePath accepts report paths relative to StageRoot or
// absolute paths inside it. Separators are normalized, while traversal,
// aliases, and paths outside the staged root are rejected before lookup.
func normalizePythonEvidencePath(raw, stageRoot string, allowed map[string]struct{}) (string, bool) {
	if raw == "" || strings.IndexByte(raw, 0) >= 0 {
		return "", false
	}
	normal := strings.ReplaceAll(raw, "\\", "/")
	isAbsolute := filepath.IsAbs(filepath.FromSlash(normal))
	parts := strings.Split(normal, "/")
	for i, part := range parts {
		if isAbsolute && i == 0 && part == "" {
			continue
		}
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	root, err := filepath.Abs(stageRoot)
	if err != nil {
		return "", false
	}
	root = filepath.Clean(root)
	path := normal
	if isAbsolute {
		abs, err := filepath.Abs(filepath.FromSlash(normal))
		if err != nil {
			return "", false
		}
		rel, err := filepath.Rel(root, filepath.Clean(abs))
		if err != nil || rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".." {
			return "", false
		}
		path = filepath.ToSlash(rel)
	}
	if !pythonStagePathOK(path) {
		return "", false
	}
	if _, ok := allowed[path]; !ok {
		return "", false
	}
	return path, true
}
