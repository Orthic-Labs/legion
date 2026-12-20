package audit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	ruffRunTimeout   = 30 * time.Second
	ruffOutputLimit  = 8 * 1024 * 1024
	ruffExitClean    = 0
	ruffExitFindings = 1
)

var (
	ErrRuffRun       = errors.New("ruff run rejected")
	ErrRuffRoot      = fmt.Errorf("%w: invalid root", ErrRuffRun)
	ErrRuffTool      = fmt.Errorf("%w: invalid tool", ErrRuffRun)
	ErrRuffOutput    = fmt.Errorf("%w: bounded output exceeded", ErrRuffRun)
	ErrRuffExecution = fmt.Errorf("%w: execution incomplete", ErrRuffRun)
)

// RunRuff stages exactly the digest-bound inventory under an isolated temporary
// root, then invokes only the caller-bound Ruff executable with --isolated.
// Resolve Ruff on the host. Reject repository tools & ignore project config.
// An observed invocation alone cannot establish full lint coverage.
func RunRuff(ctx context.Context, root string, inventory []byte, digest, tool string) (PythonEvidenceResult, error) {
	if ctx == nil {
		return PythonEvidenceResult{}, ErrRuffRun
	}
	if tool == "" || strings.ContainsAny(tool, "\x00\r\n") {
		return PythonEvidenceResult{}, ErrRuffTool
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return PythonEvidenceResult{}, ErrRuffRoot
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return PythonEvidenceResult{}, ErrRuffRoot
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return PythonEvidenceResult{}, ErrRuffRoot
	}
	scope, err := PythonScopeFor(inventory, digest)
	if err != nil {
		return PythonEvidenceResult{}, fmt.Errorf("%w: %v", ErrRuffRun, err)
	}
	files, selected, err := readRuffInputs(root, scope)
	if err != nil {
		return PythonEvidenceResult{}, err
	}
	if len(selected) == 0 {
		return PythonEvidenceResult{}, fmt.Errorf("%w: no-python-files", ErrRuffRun)
	}
	bin, err := exec.LookPath(tool)
	if err != nil || !filepath.IsAbs(bin) {
		return PythonEvidenceResult{}, ErrRuffTool
	}
	bin, err = filepath.EvalSymlinks(bin)
	if err != nil || !outsideCustodyRun(root, bin) {
		return PythonEvidenceResult{}, ErrRuffTool
	}
	stage, err := os.MkdirTemp("", "legion-ruff-")
	if err != nil {
		return PythonEvidenceResult{}, fmt.Errorf("%w: stage", ErrRuffRun)
	}
	defer os.RemoveAll(stage)
	if _, err := stagePythonBytes(scope, files); err != nil {
		return PythonEvidenceResult{}, fmt.Errorf("%w: stage: %v", ErrRuffRun, err)
	}
	if err := writeRuffStage(stage, files); err != nil {
		return PythonEvidenceResult{}, fmt.Errorf("%w: stage: %v", ErrRuffRun, err)
	}
	sort.Strings(selected)
	args := []string{"check", "--isolated", "--no-cache", "--output-format", "json", "--"}
	for _, path := range selected {
		args = append(args, "."+string(filepath.Separator)+filepath.FromSlash(path))
	}
	runCtx, cancel := context.WithTimeout(ctx, ruffRunTimeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, bin, args...)
	cmd.WaitDelay = 2 * time.Second
	cmd.Dir = stage
	cmd.Env = ruffEnvironment()
	var stdout, stderr boundedRuffBuffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if stdout.overflow || stderr.overflow {
		return PythonEvidenceResult{Status: string(PythonRuffUnknown), Gaps: []string{"python-ruff-output-limit"}}, ErrRuffOutput
	}
	if runCtx.Err() != nil {
		return PythonEvidenceResult{Status: string(PythonRuffUnknown), Gaps: []string{"python-ruff-execution-incomplete"}}, ErrRuffExecution
	}
	exit := ruffExitCode(runErr)
	if exit == nil || (stderr.buf.Len() != 0) || (runErr != nil && *exit != ruffExitClean && *exit != ruffExitFindings) {
		return PythonEvidenceResult{Status: string(PythonRuffUnknown), Gaps: []string{"python-ruff-execution-incomplete"}}, ErrRuffExecution
	}
	parsed := ClassifyPythonRuffRun(exit, stdout.buf.Bytes(), ruffOutputLimit)
	if parsed.Status != PythonRuffClean && parsed.Status != PythonRuffFindings {
		return PythonEvidenceResult{Status: string(parsed.Status), Gaps: parsed.Gaps, ReportDigest: parsed.ReportDigest}, ErrRuffExecution
	}
	out := PythonEvidenceResult{Status: string(parsed.Status), FindingsTruncated: parsed.FindingsTruncated, ReportDigest: parsed.ReportDigest, ExecutionProven: true, Gaps: []string{"lint-scope-unproven"}}
	out.Command = append([]string{"ruff"}, args...)
	out.ExitCode = exit
	out.RawReport = append([]byte(nil), stdout.buf.Bytes()...)
	allowed := make(map[string]struct{}, len(selected))
	for _, path := range selected {
		allowed[path] = struct{}{}
	}
	for _, f := range parsed.Findings {
		path, ok := normalizePythonEvidencePath(f.Path, stage, allowed)
		if !ok {
			return PythonEvidenceResult{}, fmt.Errorf("%w: finding outside staged inputs", ErrRuffRun)
		}
		out.Findings = append(out.Findings, PythonFinding{Rule: f.Rule, Severity: f.Severity, Path: path, Message: f.Message, Line: f.Line})
	}
	out.AffectedFiles = len(uniqueRuffPaths(out.Findings))
	listArgs := append([]string{"check", "--isolated", "--no-cache", "--show-files", "--"}, args[6:]...)
	list := exec.CommandContext(runCtx, bin, listArgs...)
	list.WaitDelay = 2 * time.Second
	list.Dir, list.Env = stage, ruffEnvironment()
	var names, diagnostics boundedRuffBuffer
	list.Stdout, list.Stderr = &names, &diagnostics
	out.ListExit = ruffExitCode(list.Run())
	out.ListCommand = append([]string{"ruff"}, listArgs...)
	out.FileList = append([]byte(nil), names.buf.Bytes()...)
	if out.ListExit != nil && *out.ListExit == 0 && runCtx.Err() == nil && !names.overflow && !diagnostics.overflow && diagnostics.buf.Len() == 0 && exactRuffSelection(out.FileList, stage, allowed) {
		out.CheckedFiles = len(allowed)
		out.LintScopeProven = true
		out.Gaps = nil
	}
	if out.FindingsTruncated > 0 {
		out.Gaps = append(out.Gaps, fmt.Sprintf("ruff-findings-truncated:%d", out.FindingsTruncated))
	}
	return out, nil
}

func readRuffInputs(root string, scope PythonScope) (map[string][]byte, []string, error) {
	if len(scope.Entries) == 0 || len(scope.Entries) > PythonStageMaxFiles {
		return nil, nil, ErrPythonStageCount
	}
	base, err := os.OpenRoot(root)
	if err != nil {
		return nil, nil, ErrRuffRoot
	}
	defer base.Close()
	files := make(map[string][]byte, len(scope.Entries))
	var selected []string
	var total uint64
	for _, entry := range scope.Entries {
		if !filepath.IsLocal(entry.Path) || !pythonStagePathOK(entry.Path) {
			return nil, nil, ErrRuffRoot
		}
		full := filepath.Join(root, filepath.FromSlash(entry.Path))
		rel, err := filepath.Rel(root, full)
		if err != nil || filepath.ToSlash(rel) != entry.Path {
			return nil, nil, ErrRuffRoot
		}
		for parent := filepath.Dir(full); parent != root; parent = filepath.Dir(parent) {
			st, e := os.Lstat(parent)
			if e != nil || st.Mode()&os.ModeSymlink != 0 {
				return nil, nil, ErrRuffRoot
			}
		}
		remaining := uint64(PythonStageMaxBytes) - total
		data, err := readRuffFile(base, filepath.FromSlash(entry.Path), remaining)
		if err != nil {
			return nil, nil, ErrRuffRoot
		}
		total += uint64(len(data))
		files[entry.Path] = data
		if kotlinExtension(entry.Path) == "py" {
			selected = append(selected, entry.Path)
		}
	}
	return files, selected, nil
}

func readRuffFile(base *os.Root, path string, remaining uint64) ([]byte, error) {
	before, err := base.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || before.Mode()&os.ModeSymlink != 0 || uint64(before.Size()) > remaining {
		return nil, ErrRuffRoot
	}
	f, err := base.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(before, opened) || opened.Size() != before.Size() || opened.ModTime() != before.ModTime() {
		return nil, ErrRuffRoot
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(remaining)+1))
	if err != nil || uint64(len(data)) > remaining {
		return nil, ErrRuffRoot
	}
	after, err := base.Lstat(path)
	if err != nil || !os.SameFile(before, after) || !after.Mode().IsRegular() || after.Mode()&os.ModeSymlink != 0 || after.Size() != before.Size() || after.ModTime() != before.ModTime() {
		return nil, ErrRuffRoot
	}
	return data, nil
}

func writeRuffStage(stage string, files map[string][]byte) error {
	for path, data := range files {
		full := filepath.Join(stage, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			return err
		}
		file, err := os.OpenFile(full, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, writeErr := file.Write(data)
		if err := file.Close(); err != nil {
			return err
		}
		if writeErr != nil {
			return writeErr
		}
	}
	return nil
}

type boundedRuffBuffer struct {
	buf      bytes.Buffer
	overflow bool
}

func (b *boundedRuffBuffer) Write(p []byte) (int, error) {
	if b.overflow || b.buf.Len()+len(p) > ruffOutputLimit {
		b.overflow = true
		return len(p), nil
	}
	return b.buf.Write(p)
}
func ruffEnvironment() []string {
	if p := os.Getenv("PATH"); p != "" {
		return []string{"PATH=" + p, "PYTHONSAFEPATH=1"}
	}
	return []string{"PYTHONSAFEPATH=1"}
}
func ruffExitCode(err error) *int {
	if err == nil {
		n := 0
		return &n
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		n := exit.ExitCode()
		return &n
	}
	return nil
}
func uniqueRuffPaths(findings []PythonFinding) map[string]struct{} {
	out := make(map[string]struct{})
	for _, f := range findings {
		out[f.Path] = struct{}{}
	}
	return out
}

var _ io.Writer = (*boundedRuffBuffer)(nil)

// Ruff's --show-files resolves the same explicit inputs in the same isolated
// tree. Require exact membership and multiplicity before crediting lint scope.
func exactRuffSelection(raw []byte, stage string, allowed map[string]struct{}) bool {
	if len(allowed) == 0 || len(raw) == 0 {
		return false
	}
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n"), "\n")
	if len(lines) != len(allowed) {
		return false
	}
	seen := map[string]bool{}
	for _, line := range lines {
		name, ok := normalizePythonEvidencePath(line, stage, allowed)
		if !ok || seen[name] {
			return false
		}
		seen[name] = true
	}
	return true
}
