package audit

// Python evidence is a read-only adapter for reports already produced by
// Rust's Python tools. It never starts a process and makes no coverage claim.

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

type PythonEvidenceTool string

const (
	PythonEvidenceCompile PythonEvidenceTool = "compile"
	PythonEvidenceRuff    PythonEvidenceTool = "ruff"
	PythonEvidenceMypy    PythonEvidenceTool = "mypy"
)

type PythonEvidenceInput struct {
	Inventory               []byte
	ExpectedInventoryDigest string
	RawManifest             []byte
	ExpectedManifestDigest  string
	StageRoot               string
	Tool                    PythonEvidenceTool
	ExitCode                *int
	Stdout, Stderr          []byte
	MaxFindings             int
}

type PythonFinding struct {
	Rule, Severity, Path, Message string
	Line                          int
}

type PythonEvidenceResult struct {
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
}

var (
	ErrPythonEvidence        = errors.New("python evidence rejected")
	ErrPythonEvidenceMissing = fmt.Errorf("%w: missing evidence", ErrPythonEvidence)
	ErrPythonEvidenceTool    = fmt.Errorf("%w: unknown tool", ErrPythonEvidence)
	ErrPythonEvidenceStderr  = fmt.Errorf("%w: stderr is not empty", ErrPythonEvidence)
	ErrPythonEvidenceFinding = fmt.Errorf("%w: finding outside staged inputs", ErrPythonEvidence)
	ErrPythonEvidenceReport  = fmt.Errorf("%w: invalid report", ErrPythonEvidence)
)

// VerifyPythonEvidence binds a recorded report to the digest-frozen source
// tree and supplied stage. Every finding is checked before MaxFindings limits
// the returned slice; counts therefore describe the complete report.
func VerifyPythonEvidence(in PythonEvidenceInput) (PythonEvidenceResult, error) {
	if len(in.Inventory) == 0 || in.ExpectedInventoryDigest == "" || len(in.RawManifest) == 0 ||
		in.ExpectedManifestDigest == "" || in.StageRoot == "" || in.ExitCode == nil || len(bytes.TrimSpace(in.Stdout)) == 0 {
		return PythonEvidenceResult{}, ErrPythonEvidenceMissing
	}
	if in.Tool != PythonEvidenceCompile && in.Tool != PythonEvidenceRuff && in.Tool != PythonEvidenceMypy {
		return PythonEvidenceResult{}, ErrPythonEvidenceTool
	}
	if in.Tool == PythonEvidenceMypy && (in.Stderr == nil || len(in.Stderr) != 0) {
		return PythonEvidenceResult{}, ErrPythonEvidenceStderr
	}
	if *in.ExitCode != 0 && *in.ExitCode != 1 {
		return PythonEvidenceResult{}, ErrPythonEvidenceReport
	}
	snap, err := SnapshotPythonTree(in.Inventory, in.ExpectedInventoryDigest, in.RawManifest, in.ExpectedManifestDigest, in.StageRoot)
	if err != nil {
		return PythonEvidenceResult{}, err
	}
	allowed := make(map[string]struct{}, len(snap.StagedFiles))
	for path := range snap.StagedFiles {
		allowed[path] = struct{}{}
	}
	var selected []string
	for path := range allowed {
		if kotlinExtension(path) == "py" {
			selected = append(selected, path)
		}
	}
	if len(selected) == 0 {
		return PythonEvidenceResult{}, ErrPythonEvidenceMissing
	}
	var out PythonEvidenceResult
	var all []PythonFinding
	switch in.Tool {
	case PythonEvidenceCompile:
		r, err := ParsePythonCompile(in.Stdout, selected)
		if err != nil || (*in.ExitCode != 0 && len(r.Findings) == 0) {
			return PythonEvidenceResult{}, ErrPythonEvidenceReport
		}
		out.Status = "clean"
		if len(r.Findings) > 0 {
			out.Status = "findings"
		}
		out.CheckedFiles, out.AffectedFiles = len(selected), len(r.Findings)
		out.ReportDigest = blobContentDigest(in.Stdout)
		for _, f := range r.Findings {
			all = append(all, PythonFinding{f.Rule, f.Severity, f.Path, f.Message, f.Line})
		}
	case PythonEvidenceRuff:
		r, parseErr := ParsePythonRuffReport(in.Stdout)
		if parseErr != nil {
			return PythonEvidenceResult{}, fmt.Errorf("%w: %v", ErrPythonEvidenceReport, parseErr)
		}
		if (*in.ExitCode == 0) != (len(r.Findings) == 0) {
			return PythonEvidenceResult{}, ErrPythonEvidenceReport
		}
		out.Status = string(PythonRuffClean)
		if len(r.Findings) != 0 {
			out.Status = string(PythonRuffFindings)
		}
		// Ruff JSON does not carry a checked-file denominator. Do not infer one
		// from staged inputs: that would fabricate coverage evidence.
		out.Gaps = []string{"lint-scope-unproven"}
		seen := map[string]struct{}{}
		for _, f := range r.Findings {
			path, ok := normalizePythonEvidencePath(f.Path, in.StageRoot, allowed)
			if !ok {
				return PythonEvidenceResult{}, ErrPythonEvidenceFinding
			}
			all = append(all, PythonFinding{f.Rule, f.Severity, path, f.Message, f.Line})
			seen[path] = struct{}{}
		}
		out.AffectedFiles = len(seen)
		out.ReportDigest = blobContentDigest(in.Stdout)
	case PythonEvidenceMypy:
		r, parseErr := ParseMypyReport(in.Stdout)
		if parseErr != nil {
			return PythonEvidenceResult{}, fmt.Errorf("%w: %v", ErrPythonEvidenceReport, parseErr)
		}
		if (*in.ExitCode == 0) != (r.Errors == 0) {
			return PythonEvidenceResult{}, ErrPythonEvidenceReport
		}
		out.Status = string(MypyClean)
		if len(r.Findings) != 0 {
			out.Status = string(MypyFindings)
		}
		if r.CheckedFiles != len(selected) {
			out.Gaps = append(out.Gaps, "mypy-checked-file-count-mismatch")
			if len(r.Findings) == 0 {
				out.Status = "unknown"
			}
		}
		out.CheckedFiles, out.AffectedFiles = r.CheckedFiles, r.AffectedFiles
		errorPaths := map[string]struct{}{}
		for _, f := range r.Findings {
			path, ok := normalizePythonEvidencePath(f.Path, in.StageRoot, allowed)
			if !ok {
				return PythonEvidenceResult{}, ErrPythonEvidenceFinding
			}
			all = append(all, PythonFinding{f.Rule, f.Severity, path, f.Message, f.Line})
			if f.Severity == "error" {
				errorPaths[path] = struct{}{}
			}
		}
		if len(errorPaths) != r.AffectedFiles {
			return PythonEvidenceResult{}, ErrPythonEvidenceReport
		}
		out.ReportDigest = blobContentDigest(in.Stdout)
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Path != all[j].Path {
			return all[i].Path < all[j].Path
		}
		if all[i].Line != all[j].Line {
			return all[i].Line < all[j].Line
		}
		return all[i].Rule < all[j].Rule
	})
	limit := in.MaxFindings
	if limit < 0 {
		limit = 0
	}
	if limit < len(all) {
		out.FindingsTruncated = len(all) - limit
	} else {
		limit = len(all)
	}
	out.Findings = append([]PythonFinding(nil), all[:limit]...)
	out.ManifestDigest = snap.ManifestDigest
	return out, nil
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
