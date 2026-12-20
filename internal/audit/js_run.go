package audit

// This file is the process boundary for the JavaScript native providers. It
// stages only digest-bound sources, runs an explicitly supplied executable in
// an empty temporary tree, and feeds its bounded output to the pure adapters.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	jsRunTimeout    = 30 * time.Second
	jsRunMaxBytes   = 8 * 1024 * 1024
	jsRunMaxSource  = MaxJudgedFileBytes
	jsRunProbeBytes = 64 * 1024
	jsRunMaxFiles   = JSMaxFilesPerUnit
	jsRunMaxTool    = jsDistributionMaxBytes
	// An individual judged source may reach 1 MiB. Keep the existing
	// total staging limit even when a package includes a large bundle.
	jsRunMaxSourceBytes = int64(2000 * 512 * 1024)
)

var (
	ErrJSRun       = errors.New("javascript native run rejected")
	ErrJSRunRoot   = fmt.Errorf("%w: invalid root", ErrJSRun)
	ErrJSRunTool   = fmt.Errorf("%w: invalid executable", ErrJSRun)
	ErrJSRunOutput = fmt.Errorf("%w: bounded output exceeded", ErrJSRun)
)

// JSRunConfig contains caller-owned signed selection and pin evidence. The
// runner never reads package.json or linter configuration.
type JSRunConfig struct {
	Root, Inventory, ExpectedInventoryDigest, PackageDir string
	Distribution                                         JSDistribution
	ConfigDigest                                         string
	Linter                                               JSLinter

	Timeout     time.Duration
	MaxFindings int
}

// RunJSNative executes one pinned Biome or Oxlint unit. A result with gaps is
// intentionally returned for partial coverage. A clean runtime result needs
// the full named set in an isolated stage and a matching processed count.
func RunJSNative(ctx context.Context, cfg JSRunConfig) (JSEvidenceResult, error) {
	if ctx == nil || cfg.Distribution.linter != cfg.Linter || cfg.Linter == "" || !cfg.Linter.Known() || cfg.Distribution.executable == "" || strings.ContainsAny(cfg.Distribution.executable, "\x00\r\n") {
		return JSEvidenceResult{}, ErrJSRun
	}
	if !validSHA256Digest(cfg.ConfigDigest) || cfg.ConfigDigest != JSOwnedConfigDigest(cfg.Linter) || cfg.Distribution.version == "" || !validSHA256Digest(cfg.Distribution.distributionDigest) {
		return JSEvidenceResult{}, fmt.Errorf("%w: config pin", ErrJSRun)
	}
	if cfg.Timeout <= 0 || cfg.Timeout > jsRunTimeout {
		cfg.Timeout = jsRunTimeout
	}
	root, err := filepath.Abs(cfg.Root)
	if err != nil {
		return JSEvidenceResult{}, ErrJSRunRoot
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return JSEvidenceResult{}, ErrJSRunRoot
	}
	st, err := os.Stat(root)
	if err != nil || !st.IsDir() {
		return JSEvidenceResult{}, ErrJSRunRoot
	}
	selection, err := SelectJSNativeFromInventory([]byte(cfg.Inventory), cfg.ExpectedInventoryDigest)
	if err != nil {
		return JSEvidenceResult{}, fmt.Errorf("%w: selection: %v", ErrJSRun, err)
	}
	var unit *JSUnit
	for i := range selection.Units {
		if selection.Units[i].Dir == cfg.PackageDir {
			unit = &selection.Units[i]
			break
		}
	}
	if unit == nil || unit.ZeroFiles || unit.OverCap || len(unit.Gaps) != 0 || len(unit.Files) == 0 || len(unit.Files) > jsRunMaxFiles {
		return JSEvidenceResult{}, fmt.Errorf("%w: selection unit", ErrJSRun)
	}
	files := make(map[string][]byte, len(unit.Files))

	if !filepath.IsAbs(cfg.Distribution.executable) {
		return JSEvidenceResult{}, ErrJSRunTool
	}
	bin := filepath.Clean(cfg.Distribution.executable)
	bin, err = filepath.EvalSymlinks(bin)
	if err != nil {
		return JSEvidenceResult{}, ErrJSRunTool
	}
	toolStat, err := os.Stat(bin)
	if err != nil || !toolStat.Mode().IsRegular() || toolStat.Size() > jsRunMaxTool {
		return JSEvidenceResult{}, ErrJSRunTool
	}
	if strings.EqualFold(filepath.VolumeName(root), filepath.VolumeName(bin)) {
		if rel, relErr := filepath.Rel(root, bin); relErr != nil || rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
			return JSEvidenceResult{}, ErrJSRunTool
		}
	}
	toolFile, err := os.Open(bin)
	if err != nil {
		return JSEvidenceResult{}, ErrJSRunTool
	}
	toolBytes, err := io.ReadAll(io.LimitReader(toolFile, jsRunMaxTool+1))
	_ = toolFile.Close()
	if err != nil || len(toolBytes) > jsRunMaxTool {
		return JSEvidenceResult{}, ErrJSRunTool
	}
	sum := sha256.Sum256(toolBytes)
	toolDigest := "sha256:" + hex.EncodeToString(sum[:])
	if gaps := JSDistributionDigestGaps(cfg.Linter, cfg.Distribution.executableDigest, toolDigest); len(gaps) != 0 {
		return JSEvidenceResult{Status: string(JSOxlintIncomplete), Gaps: gaps}, fmt.Errorf("%w: executable pin", ErrJSRun)
	}
	// Use only authenticated bytes, even if the original path changes.
	stagedTool, _, _, releaseTool, err := writeJSDistributionBinary(toolBytes, cfg.Distribution.version, func() {})
	if err != nil {
		return JSEvidenceResult{}, ErrJSRunTool
	}
	defer releaseTool()
	bin = stagedTool
	remaining := jsRunMaxSourceBytes
	for _, f := range unit.Files {
		data, readErr := readJSBounded(root, f.Path)
		if readErr != nil {
			return JSEvidenceResult{}, fmt.Errorf("%w: source: %v", ErrJSRun, readErr)
		}
		if _, sealErr := SealInventoryBlob(&f.Digest, data); sealErr != nil {
			return JSEvidenceResult{}, fmt.Errorf("%w: source digest", ErrJSRun)
		}
		remaining -= int64(len(data))
		if remaining < 0 {
			return JSEvidenceResult{Gaps: []string{"javascript-source-budget-exceeded"}}, ErrJSRun
		}
		if err := ctx.Err(); err != nil {
			return JSEvidenceResult{Gaps: []string{"javascript-staging-interrupted"}}, err
		}
		files[f.Path] = data
	}
	stage, err := os.MkdirTemp("", "legion-js-")
	if err != nil {
		return JSEvidenceResult{}, fmt.Errorf("%w: stage", ErrJSRun)
	}
	defer os.RemoveAll(stage)
	for path, data := range files {
		full := filepath.Join(stage, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			return JSEvidenceResult{}, err
		}
		if err := os.WriteFile(full, data, 0600); err != nil {
			return JSEvidenceResult{}, err
		}
	}
	configName, configBytes := JSOwnedConfig(cfg.Linter)
	if err := os.WriteFile(filepath.Join(stage, configName), configBytes, 0600); err != nil {
		return JSEvidenceResult{}, fmt.Errorf("%w: config stage", ErrJSRun)
	}
	probeCtx, cancelProbe := context.WithTimeout(ctx, cfg.Timeout)
	probeCmd := exec.CommandContext(probeCtx, bin, "--version")
	probeCmd.WaitDelay = 2 * time.Second
	probeCmd.Dir, probeCmd.Env = stage, jsRunEnvironment()
	var probeStdout, probeStderr jsRunBuffer
	probeStdout.limit, probeStdout.buf = jsRunProbeBytes, bytes.Buffer{}
	probeStderr.limit, probeStderr.buf = jsRunProbeBytes, bytes.Buffer{}
	probeCmd.Stdout, probeCmd.Stderr = &probeStdout, &probeStderr
	probeErr := probeCmd.Run()
	probe := JSProbeEvidence{Available: true, HasExit: probeErr == nil && !probeStdout.overflow && !probeStderr.overflow, Output: probeStdout.buf.Bytes()}
	if ee, ok := probeErr.(*exec.ExitError); ok {
		probe.ExitCode = ee.ExitCode()
	}
	if probeCtx.Err() != nil {
		probe.HasExit = false
	}
	cancelProbe()
	preflight := JSProbePin(cfg.Linter, cfg.Distribution.version, cfg.Distribution.pinnedDigest, cfg.Distribution.distributionDigest, probe)
	if len(preflight.Gaps) != 0 {
		return JSEvidenceResult{Status: string(JSOxlintIncomplete), Gaps: preflight.Gaps}, fmt.Errorf("%w: pin or probe", ErrJSRun)
	}

	args := []string{}
	if cfg.Linter == JSLinterBiome {
		args = []string{"lint", "--config-path", ".", "--reporter=json", "--max-diagnostics=1000"}
	} else {
		args = []string{"--config", "./" + configName, "--format", "json", "--disable-nested-config"}
	}
	for _, f := range unit.Files {
		args = append(args, "./"+filepath.ToSlash(f.Path))
	}
	runCtx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, bin, args...)
	cmd.WaitDelay = 2 * time.Second
	cmd.Dir = stage
	cmd.Env = jsRunEnvironment()
	var stdout, stderr jsRunBuffer
	stdout.limit, stderr.limit = jsRunMaxBytes/2, jsRunMaxBytes/2
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if stdout.overflow || stderr.overflow {
		return JSEvidenceResult{Status: string(JSOxlintIncomplete), Gaps: []string{"javascript-native-output-limit"}}, ErrJSRunOutput
	}
	if runCtx.Err() != nil {
		return JSEvidenceResult{Status: string(JSOxlintIncomplete), Gaps: []string{"javascript-native-execution-incomplete"}}, ErrJSRun
	}
	exit := jsRunExitCode(runErr)
	if exit == nil {
		return JSEvidenceResult{}, ErrJSRun
	}
	input := JSEvidenceInput{Inventory: []byte(cfg.Inventory), ExpectedInventoryDigest: cfg.ExpectedInventoryDigest, PackageDir: cfg.PackageDir, SourceBytes: files, Linter: cfg.Linter, PinVersion: cfg.Distribution.version, PinDigest: cfg.Distribution.pinnedDigest, ToolDigest: cfg.Distribution.distributionDigest, ConfigDigest: cfg.ConfigDigest, Probe: probe, ExitCode: exit, Stdout: stdout.buf.Bytes(), Stderr: stderr.buf.Bytes(), MaxFindings: cfg.MaxFindings}
	result, err := VerifyJSUnit(input)
	result.DistributionDigest = cfg.Distribution.distributionDigest
	result.ExecutableDigest = toolDigest
	result.Command = append([]string{string(cfg.Linter)}, args...)
	result.Version = cfg.Distribution.version
	result.ExitCode = exit
	result.RawReport = append([]byte(nil), stdout.buf.Bytes()...)
	if err == nil {
		result.ExecutionProven = true
		result.ProvenanceProven = true
		reconcileStagedJS(&result, cfg.Linter)
	}
	return result, err
}

func readJSBounded(root, rel string) ([]byte, error) {
	if !filepath.IsLocal(filepath.FromSlash(rel)) || strings.HasPrefix(rel, "-") {
		return nil, ErrJSRunRoot
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	clean, err := filepath.Abs(full)
	if err != nil || !strings.HasPrefix(clean, root+string(filepath.Separator)) {
		return nil, ErrJSRunRoot
	}
	for p := filepath.Dir(clean); p != root; p = filepath.Dir(p) {
		if p == filepath.Dir(p) {
			return nil, ErrJSRunRoot
		}
		s, e := os.Lstat(p)
		if e != nil || s.Mode()&os.ModeSymlink != 0 {
			return nil, ErrJSRunRoot
		}
	}
	s, err := os.Lstat(clean)
	if err != nil || !s.Mode().IsRegular() || s.Mode()&os.ModeSymlink != 0 || s.Size() > jsRunMaxSource {
		return nil, ErrJSRunRoot
	}
	f, err := os.OpenInRoot(root, filepath.FromSlash(rel))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(s, opened) || opened.Size() != s.Size() {
		return nil, ErrJSRunRoot
	}
	b, err := io.ReadAll(io.LimitReader(f, jsRunMaxSource+1))
	if err != nil || len(b) > jsRunMaxSource {
		return nil, ErrJSRunRoot
	}
	readStat, err := f.Stat()
	if err != nil || !os.SameFile(opened, readStat) || readStat.Size() != opened.Size() || int64(len(b)) != opened.Size() || !readStat.ModTime().Equal(opened.ModTime()) {
		return nil, ErrJSRunRoot
	}
	after, err := os.Lstat(clean)
	if err != nil || !after.Mode().IsRegular() || after.Mode()&os.ModeSymlink != 0 || !os.SameFile(opened, after) || after.Size() != readStat.Size() {
		return nil, ErrJSRunRoot
	}
	return b, nil
}

type jsRunBuffer struct {
	buf      bytes.Buffer
	overflow bool
	limit    int
}

func (b *jsRunBuffer) Write(p []byte) (int, error) {
	limit := b.limit
	if limit <= 0 {
		limit = jsRunMaxBytes
	}
	if b.buf.Len()+len(p) > limit {
		b.overflow = true
		return len(p), nil
	}
	return b.buf.Write(p)
}
func jsRunExitCode(err error) *int {
	if err == nil {
		n := 0
		return &n
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		n := ee.ExitCode()
		return &n
	}
	return nil
}
func jsRunEnvironment() []string {
	return []string{"CI=true", "COREPACK_ENABLE_NETWORK=0", "NODE_OPTIONS=--no-addons", "NO_COLOR=1", "PATH="}
}

// JSON order is part of the Rust scope digest. These bytes follow
// javascript_native.rs NATIVE_RULES and serde_json preserve_order.
func JSOwnedConfig(linter JSLinter) (string, []byte) {
	switch linter {
	case JSLinterOxlint:
		return "legion-owned-oxlint.json", []byte(ownedOxlintJSON)
	case JSLinterBiome:
		return "biome.json", []byte(ownedBiomeJSON)
	default:
		return "", nil
	}
}
func JSOwnedConfigDigest(linter JSLinter) string {
	_, b := JSOwnedConfig(linter)
	return jsDistributionDigest(b)
}

const ownedOxlintJSON = `{
  "plugins": [
    "eslint",
    "jsx-a11y",
    "react",
    "typescript"
  ],
  "rules": {
    "eslint/no-debugger": "error",
    "eslint/no-eval": "error",
    "eslint/eqeqeq": "error",
    "eslint/no-unused-vars": "error",
    "eslint/no-dupe-keys": "error",
    "eslint/no-unreachable": "error",
    "react/rules-of-hooks": "error",
    "react/exhaustive-deps": "error",
    "react/jsx-key": "error",
    "react/no-danger": "error",
    "jsx-a11y/alt-text": "error",
    "jsx-a11y/anchor-is-valid": "error",
    "jsx-a11y/click-events-have-key-events": "error",
    "jsx-a11y/no-static-element-interactions": "error",
    "jsx-a11y/label-has-associated-control": "error",
    "jsx-a11y/heading-has-content": "error",
    "typescript/no-explicit-any": "error",
    "typescript/no-non-null-assertion": "error"
  }
}`
const ownedBiomeJSON = `{
  "formatter": {
    "enabled": false
  },
  "assist": {
    "enabled": false
  },
  "linter": {
    "enabled": true,
    "rules": {
      "recommended": false,
      "a11y": {
        "useAltText": "error",
        "useValidAnchor": "error",
        "useKeyWithClickEvents": "error",
        "noStaticElementInteractions": "error",
        "noLabelWithoutControl": "error",
        "useHeadingContent": "error"
      },
      "correctness": {
        "noUnusedVariables": "error",
        "noUnreachable": "error",
        "useHookAtTopLevel": "error",
        "useExhaustiveDependencies": "error",
        "useJsxKeyInIterable": "error"
      },
      "security": {
        "noGlobalEval": "error",
        "noDangerouslySetInnerHtml": "error"
      },
      "style": {
        "noNonNullAssertion": "error"
      },
      "suspicious": {
        "noDebugger": "error",
        "noDoubleEquals": "error",
        "noDuplicateObjectKeys": "error",
        "noExplicitAny": "error"
      }
    }
  }
}`

// Only the process boundary can bind counts to actual inputs. The owned
// configuration and isolated directory admit exactly the named files. A JSON
// report supplied by a caller without that isolation remains unproven.
func reconcileStagedJS(out *JSEvidenceResult, linter JSLinter) {
	if !out.ExecutionProven || !out.ProvenanceProven || out.FilesExpected < 1 || out.ExitCode == nil || (*out.ExitCode != 0 && *out.ExitCode != 1) {
		return
	}
	if linter == JSLinterBiome && slices.Contains(out.Gaps, biomeGap(biomeScannedSetUnproven)) {
		var report struct {
			Command string
			Summary struct{ Changed, Unchanged, Skipped, DiagnosticsNotPrinted *int }
		}
		if json.Unmarshal(out.RawReport, &report) != nil || report.Command != "lint" {
			return
		}
		s := report.Summary
		if s.Changed == nil || s.Unchanged == nil || s.Skipped == nil || s.DiagnosticsNotPrinted == nil || *s.Changed != 0 || *s.Skipped != 0 || *s.DiagnosticsNotPrinted != 0 || *s.Unchanged != out.FilesExpected {
			return
		}
		out.FilesScanned = s.Unchanged
		out.Gaps = slices.DeleteFunc(out.Gaps, func(g string) bool { return g == biomeGap(biomeScannedSetUnproven) })
		if len(out.Gaps) == 0 && out.Status == "incomplete" && *out.ExitCode == 0 && len(out.Findings) == 0 {
			out.Status = "clean"
		}
	}
	if out.FindingsTruncated > 0 {
		out.Gaps = append(out.Gaps, fmt.Sprintf("%s-findings-truncated:%d", linter, out.FindingsTruncated))
	}
	out.CoverageProven = len(out.Gaps) == 0 && out.FilesScanned != nil && *out.FilesScanned == out.FilesExpected && (out.Status == "clean" || out.Status == "findings")
}
