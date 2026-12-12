package audit

// Pure interpretation of a recorded mypy text report. This package never
// executes mypy and never treats absent or incomplete evidence as a pass.

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type MypyFinding struct {
	Rule, Severity, Path, Message string
	Line                          int
}

type MypyReport struct {
	Findings      []MypyFinding
	CheckedFiles  int
	AffectedFiles int
	Errors        int
}

type MypyStatus string

const (
	MypyUnknown          MypyStatus = "unknown"
	MypyClean            MypyStatus = "clean"
	MypyFindings         MypyStatus = "findings"
	MypyMalformedReport  MypyStatus = "malformed-report"
	MypyOperationalError MypyStatus = "operational-failure"
)

type MypyOutcome struct {
	Status            MypyStatus
	Findings          []MypyFinding
	FindingsTruncated int
	CheckedFiles      int
	AffectedFiles     int
	Gaps              []string
}

var (
	mypyCleanSummary = regexp.MustCompile(`^Success: no issues found in ([1-9][0-9]*) source files?$`)
	mypyErrorSummary = regexp.MustCompile(`^Found ([1-9][0-9]*) errors? in ([1-9][0-9]*) files? \(checked ([1-9][0-9]*) source files?\)$`)
	mypyDiagnostic   = regexp.MustCompile(`^(.+?):([1-9][0-9]*)(?::[1-9][0-9]*)?: (error|warning|note): (.+?)(?:  \[([^\]]+)\])?$`)
)

// ParseMypyReport preserves diagnostic path, line, rule and severity. A
// terminal summary is mandatory; malformed, truncated or extra output fails
// closed, matching the Rust parser's completion protocol.
func ParseMypyReport(raw []byte) (MypyReport, error) {
	if len(bytes.TrimSpace(raw)) == 0 || !utf8.Valid(raw) {
		return MypyReport{}, errors.New("mypy-report-missing-or-encoding")
	}
	var summaryErrors, summaryAffected, summaryFiles int
	summarySeen := false
	findings := make([]MypyFinding, 0)
	errorsFound := 0
	errorPaths := make(map[string]struct{})
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	text = strings.TrimSuffix(text, "\n")
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			return MypyReport{}, errors.New("mypy-diagnostic-malformed")
		}
		if summarySeen {
			return MypyReport{}, errors.New("mypy-output-after-summary")
		}
		if c := mypyCleanSummary.FindStringSubmatch(line); c != nil {
			files, err := strconv.Atoi(c[1])
			if err != nil {
				return MypyReport{}, errors.New("mypy-summary-count")
			}
			summarySeen, summaryErrors, summaryAffected, summaryFiles = true, 0, 0, files
			continue
		}
		if c := mypyErrorSummary.FindStringSubmatch(line); c != nil {
			declared, e1 := strconv.Atoi(c[1])
			affected, e2 := strconv.Atoi(c[2])
			files, e3 := strconv.Atoi(c[3])
			if e1 != nil || e2 != nil || e3 != nil {
				return MypyReport{}, errors.New("mypy-summary-count")
			}
			summarySeen, summaryErrors, summaryAffected, summaryFiles = true, declared, affected, files
			continue
		}
		c := mypyDiagnostic.FindStringSubmatch(line)
		if c == nil {
			return MypyReport{}, errors.New("mypy-diagnostic-malformed")
		}
		lineNo, err := strconv.Atoi(c[2])
		if err != nil {
			return MypyReport{}, errors.New("mypy-diagnostic-line")
		}
		severity := c[3]
		if severity == "error" {
			errorsFound++
			errorPaths[c[1]] = struct{}{}
		}
		if severity != "note" {
			rule := "mypy:diagnostic"
			if c[5] != "" {
				rule = "mypy:" + c[5]
			}
			if severity != "error" {
				severity = "warning"
			}
			findings = append(findings, MypyFinding{Rule: rule, Severity: severity, Path: c[1], Line: lineNo, Message: pythonDiagnosticMessage(c[4])})
		}
	}
	if !summarySeen || summaryErrors != errorsFound || summaryAffected != len(errorPaths) || summaryAffected > summaryFiles {
		return MypyReport{}, errors.New("mypy-completion-mismatch")
	}
	return MypyReport{Findings: findings, CheckedFiles: summaryFiles, AffectedFiles: summaryAffected, Errors: errorsFound}, nil
}

// ClassifyMypyRun classifies only supplied exit/report evidence. Missing exit
// or report remains unknown; no status implies execution or coverage.
func ClassifyMypyRun(exitCode *int, stdout []byte, maxFindings int) MypyOutcome {
	out := MypyOutcome{Status: MypyUnknown}
	if exitCode == nil {
		out.Gaps = []string{"mypy-exit-missing"}
		return out
	}
	if len(bytes.TrimSpace(stdout)) == 0 {
		out.Gaps = []string{"mypy-report-missing"}
		return out
	}
	if *exitCode != 0 && *exitCode != 1 {
		out.Status = MypyOperationalError
		out.Gaps = []string{fmt.Sprintf("mypy-exit:%d", *exitCode)}
		return out
	}
	report, err := ParseMypyReport(stdout)
	if err != nil {
		out.Status = MypyMalformedReport
		out.Gaps = []string{err.Error()}
		return out
	}
	out.CheckedFiles = report.CheckedFiles
	out.AffectedFiles = report.AffectedFiles
	if (*exitCode == 0) != (report.Errors == 0) {
		out.Status = MypyOperationalError
		out.Gaps = []string{"mypy-exit-diagnostic-mismatch"}
		return out
	}
	if maxFindings < 0 {
		maxFindings = 0
	}
	out.FindingsTruncated = len(report.Findings) - maxFindings
	if out.FindingsTruncated < 0 {
		out.FindingsTruncated = 0
	}
	if maxFindings > len(report.Findings) {
		maxFindings = len(report.Findings)
	}
	out.Findings = append(out.Findings, report.Findings[:maxFindings]...)
	if len(report.Findings) == 0 {
		out.Status = MypyClean
	} else {
		out.Status = MypyFindings
	}
	return out
}
