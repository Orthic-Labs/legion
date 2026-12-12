package audit

// Pure interpretation of a recorded `ruff check --output-format json` report.
// This package never executes Ruff and never treats an absent report as a pass.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

type PythonRuffFinding struct {
	Rule, Severity, Path, Message string
	Line                          int
}

type PythonRuffReport struct{ Findings []PythonRuffFinding }

type PythonRuffStatus string

const (
	PythonRuffUnknown          PythonRuffStatus = "unknown"
	PythonRuffClean            PythonRuffStatus = "clean"
	PythonRuffFindings         PythonRuffStatus = "findings"
	PythonRuffMalformedReport  PythonRuffStatus = "malformed-report"
	PythonRuffOperationalError PythonRuffStatus = "operational-failure"
)

type PythonRuffOutcome struct {
	Status            PythonRuffStatus
	Findings          []PythonRuffFinding
	FindingsTruncated int
	Gaps              []string
	ReportDigest      string
}

// ParsePythonRuffReport parses Ruff's JSON array without discarding source
// location or rule identity. Unknown fields are allowed, as in serde_json.
func ParsePythonRuffReport(raw []byte) (PythonRuffReport, error) {
	var values []json.RawMessage
	if pwScanDocument(raw) != nil || json.Unmarshal(raw, &values) != nil || values == nil {
		return PythonRuffReport{}, errors.New("python-ruff-report-not-json")
	}
	out := PythonRuffReport{Findings: make([]PythonRuffFinding, 0, len(values))}
	for _, rawItem := range values {
		var item map[string]json.RawMessage
		if err := json.Unmarshal(rawItem, &item); err != nil || item == nil {
			return PythonRuffReport{}, errors.New("python-ruff-report-item-malformed")
		}
		var path, message string
		if json.Unmarshal(item["filename"], &path) != nil || path == "" {
			return PythonRuffReport{}, errors.New("python-ruff-filename-missing")
		}
		if json.Unmarshal(item["message"], &message) != nil || message == "" {
			return PythonRuffReport{}, errors.New("python-ruff-message-missing")
		}
		var code *string
		rawCode, ok := item["code"]
		if !ok {
			return PythonRuffReport{}, errors.New("python-ruff-code-malformed")
		}
		if string(rawCode) == "null" {
			code = nil
		} else {
			var value string
			if json.Unmarshal(rawCode, &value) != nil || value == "" {
				return PythonRuffReport{}, errors.New("python-ruff-code-malformed")
			}
			code = &value
		}
		var location map[string]json.RawMessage
		if json.Unmarshal(item["location"], &location) != nil || location == nil {
			return PythonRuffReport{}, errors.New("python-ruff-location-missing")
		}
		var row, column uint64
		if json.Unmarshal(location["row"], &row) != nil || row == 0 || json.Unmarshal(location["column"], &column) != nil || column == 0 || row > uint64(^uint(0)>>1) {
			return PythonRuffReport{}, errors.New("python-ruff-location-malformed")
		}
		rule, severity := "ruff:syntax-error", "error"
		if code != nil {
			rule, severity = "ruff:"+*code, "warning"
		}
		out.Findings = append(out.Findings, PythonRuffFinding{Rule: rule, Severity: severity, Path: path, Line: int(row), Message: pythonDiagnosticMessage(message)})
	}
	return out, nil
}

// ClassifyPythonRuffRun classifies only supplied exit/report evidence. Nil exit
// or absent output remains unknown; no status implies execution or coverage.
func ClassifyPythonRuffRun(exitCode *int, stdout []byte, maxFindings int) PythonRuffOutcome {
	sum := sha256.Sum256(stdout)
	out := PythonRuffOutcome{Status: PythonRuffUnknown, ReportDigest: "sha256:" + hex.EncodeToString(sum[:])}
	if exitCode == nil {
		out.Gaps = []string{"python-ruff-exit-missing"}
		return out
	}
	if len(bytes.TrimSpace(stdout)) == 0 {
		out.Gaps = []string{"python-ruff-report-missing"}
		return out
	}
	if *exitCode != 0 && *exitCode != 1 {
		out.Status = PythonRuffOperationalError
		out.Gaps = []string{fmt.Sprintf("python-ruff-exit:%d", *exitCode)}
		return out
	}
	report, err := ParsePythonRuffReport(stdout)
	if err != nil {
		out.Status = PythonRuffMalformedReport
		out.Gaps = []string{err.Error()}
		return out
	}
	if (*exitCode == 0) != (len(report.Findings) == 0) {
		out.Status = PythonRuffOperationalError
		out.Gaps = []string{"python-ruff-exit-diagnostic-mismatch"}
		return out
	}
	sort.SliceStable(report.Findings, func(i, j int) bool {
		a, b := report.Findings[i], report.Findings[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Rule < b.Rule
	})
	if len(report.Findings) == 0 {
		out.Status = PythonRuffClean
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
	out.Status = PythonRuffFindings
	return out
}

func pythonDiagnosticMessage(message string) string {
	text := []rune(strings.Join(strings.Fields(message), " "))
	return string(text[:min(len(text), 300)])
}
