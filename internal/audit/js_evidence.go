package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"unicode/utf8"
)

// JSEvidenceInput is a pre-recorded, single-unit observation.  It contains no
// Runnable flag: eligibility is derived only after selection, source, pin and
// probe evidence have all been checked.
type JSEvidenceInput struct {
	// Inventory is the raw, digest-bound inventory. Selection is
	// reconstructed from it; callers cannot widen or replace the selected unit.
	Inventory               []byte
	ExpectedInventoryDigest string
	PackageDir              string
	SourceBytes             map[string][]byte
	Linter                  JSLinter
	PinVersion              string
	PinDigest               string
	ToolDigest              string
	// ConfigDigest is the digest of Rust's owned linter config.
	ConfigDigest string
	Probe        JSProbeEvidence
	ExitCode     *int
	Stdout       []byte
	Stderr       []byte
	MaxFindings  int
}

// JSEvidenceResult is deliberately not an execution, provenance or coverage
// receipt.  Gaps are retained even when a report contains findings.
type JSEvidenceResult struct {
	Command                              []string `json:"-"`
	Version                              string   `json:"-"`
	ExitCode                             *int     `json:"-"`
	RawReport                            []byte   `json:"-"`
	DistributionDigest, ExecutableDigest string
	Status                               string
	Findings                             []JSFinding
	FindingsTruncated                    int
	FilesExpected                        int
	FilesScanned                         *int
	Gaps                                 []string
	ReportDigest                         string
	PackageDir                           string
	ScopeDigest                          string
	ExecutionProven                      bool
	ProvenanceProven                     bool
	CoverageProven                       bool
}

type JSFinding struct {
	Rule, Severity, Path, Message string
	Line                          int
}

var (
	ErrJSUnknownPackage = errors.New("javascript evidence: unknown package")
	ErrJSUnitRejected   = errors.New("javascript evidence: unit rejected")
	ErrJSMissingMeta    = errors.New("javascript evidence: missing metadata")
)

// VerifyJSUnit composes verified source selection, a successful pinned version
// probe and one pre-recorded linter report. It never runs a process, reads a
// path outside SourceBytes, or certifies execution, provenance or full cover.
func VerifyJSUnit(in JSEvidenceInput) (JSEvidenceResult, error) {
	if len(in.Inventory) == 0 || !validSHA256Digest(in.ExpectedInventoryDigest) {
		return JSEvidenceResult{}, ErrJSMissingMeta
	}
	selected, err := SelectJSNativeFromInventory(in.Inventory, in.ExpectedInventoryDigest)
	if err != nil {
		return JSEvidenceResult{}, ErrJSUnitRejected
	}
	selection := selected
	if selection.RepositoryID == "" || selection.Generation == "" ||
		!validSHA256Digest(selection.InventoryDigest) || !selection.DigestVerified {
		return JSEvidenceResult{}, ErrJSMissingMeta
	}
	if in.Linter == "" || in.PinVersion == "" || !validSHA256Digest(in.PinDigest) || !validSHA256Digest(in.ToolDigest) || !validSHA256Digest(in.ConfigDigest) {
		return JSEvidenceResult{}, ErrJSMissingMeta
	}
	if !in.Linter.Known() {
		return JSEvidenceResult{}, ErrJSUnknownPackage
	}
	var unit *JSUnit
	for i := range selection.Units {
		if selection.Units[i].Dir == in.PackageDir {
			unit = &selection.Units[i]
			break
		}
	}
	if unit == nil {
		return JSEvidenceResult{}, ErrJSUnknownPackage
	}
	if unit.ZeroFiles || len(unit.Files) == 0 || len(unit.Gaps) != 0 {
		return JSEvidenceResult{}, ErrJSUnitRejected
	}
	selection.Units = []JSUnit{*unit}
	verified, err := VerifyJSNativeSelection(selection, in.SourceBytes)
	if err != nil {
		return JSEvidenceResult{}, ErrJSUnitRejected
	}
	selection = verified
	if selection.Evidence != JSVerifiedSourceBytes {
		return JSEvidenceResult{}, ErrJSUnitRejected
	}
	for _, f := range unit.Files {
		b, ok := in.SourceBytes[f.Path]
		if !ok {
			return JSEvidenceResult{}, ErrJSUnitRejected
		}
		if !utf8.Valid(b) {
			return JSEvidenceResult{}, ErrJSUnitRejected
		}
	}
	probe := JSProbePin(in.Linter, in.PinVersion, in.PinDigest, in.ToolDigest, in.Probe)
	allowed := make(map[string][]byte, len(unit.Files))
	for _, f := range unit.Files {
		allowed[f.Path] = in.SourceBytes[f.Path]
	}
	sources := func(path string) ([]byte, bool) { b, ok := allowed[path]; return b, ok }
	out := JSEvidenceResult{FilesExpected: len(unit.Files), PackageDir: in.PackageDir, ScopeDigest: jsUnitScopeDigest(in, *unit)}
	allFindings := int(^uint(0) >> 1)
	switch in.Linter {
	case JSLinterOxlint:
		r := ClassifyJSOxlintRun(JSOxlintUnit{FilesExpected: len(unit.Files), Runnable: true, Gaps: unit.Gaps, PackageDir: in.PackageDir, ScopeDigest: out.ScopeDigest}, in.ExitCode, in.Stdout, in.Stderr, allFindings)
		out.Status, out.FilesScanned, out.Gaps, out.ReportDigest = string(r.Status), r.FilesScanned, r.Gaps, r.ReportDigest
		for _, f := range r.Findings {
			if !jsUnitOwnsPath(unit, f.Path) {
				return JSEvidenceResult{}, ErrJSUnitRejected
			}
			out.Findings = append(out.Findings, JSFinding{f.Rule, f.Severity, f.Path, f.Message, f.Line})
		}
		out.FindingsTruncated = r.FindingsTruncated
		out.Findings = trimJSFindings(out.Findings, in.MaxFindings, &out.FindingsTruncated)
	case JSLinterBiome:
		r := ClassifyBiomeRun(BiomeRunInput{FilesExpected: len(unit.Files), Runnable: true, UnitGaps: unit.Gaps, ExitCode: in.ExitCode, Stdout: in.Stdout, Stderr: in.Stderr, Sources: sources, MaxFindings: allFindings})
		out.Status, out.Gaps, out.ReportDigest = r.Status, r.Gaps, r.ReportDigest
		for _, f := range r.Findings {
			if !jsUnitOwnsPath(unit, f.Path) {
				return JSEvidenceResult{}, ErrJSUnitRejected
			}
			out.Findings = append(out.Findings, JSFinding{f.Rule, f.Severity, f.Path, f.Message, f.Line})
		}
		out.FindingsTruncated = r.FindingsTruncated
		out.Findings = trimJSFindings(out.Findings, in.MaxFindings, &out.FindingsTruncated)
	}
	// A valid source/unit and recorded report remain useful diagnostics even
	// when pin/probe evidence is missing. Keep report digest, findings and
	// classifier gaps, but make the result explicitly incomplete: findings are
	// never confirmed without admissible pin/probe evidence.
	if len(probe.Gaps) != 0 || !probe.VersionProven {
		out.Gaps = append(out.Gaps, probe.Gaps...)
		out.Status = string(JSOxlintIncomplete)
	}
	// Preserve findings from a runnable unit even if unrelated sources
	// were unowned. Incomplete selection can never produce a clean result.
	if len(selection.Gaps) != 0 {
		out.Gaps = append(out.Gaps, selection.Gaps...)
		out.Status = string(JSOxlintIncomplete)
	}
	return out, nil
}

func trimJSFindings(findings []JSFinding, limit int, truncated *int) []JSFinding {
	if limit < 0 {
		limit = 0
	}
	if len(findings) > limit {
		*truncated += len(findings) - limit
		findings = findings[:limit]
	}
	return findings
}

func jsUnitOwnsPath(unit *JSUnit, path string) bool {
	for _, f := range unit.Files {
		if f.Path == path {
			return true
		}
	}
	return false
}

// Rust unit_scope_digest is sha256(tool-id, package label, pin version,
// owned config digest, sorted path/digest listing), joined by exact newlines.

func jsUnitScopeDigest(in JSEvidenceInput, unit JSUnit) string {
	files := append([]JSSourceFile(nil), unit.Files...)
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	listing := make([]string, len(files))
	for i, f := range files {
		listing[i] = f.Path + "\x00" + f.Digest
	}
	tool := string(in.Linter)
	sum := sha256.Sum256([]byte(strings.Join([]string{tool, jsLabel(in.PackageDir), in.PinVersion, in.ConfigDigest, strings.Join(listing, "\n")}, "\n")))
	return "sha256:" + hex.EncodeToString(sum[:])
}
