package audit

// Pure Oxlint JSON result parsing/classification, ported from
// engine/crates/legion-audit/src/native_providers/code/javascript_native.rs.
// It performs no process or filesystem IO and makes no coverage claim beyond
// evidence present in supplied report bytes.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

const jsOxlintMaxMessageChars = 300

type JSOxlintDiagnostic struct {
	Rule        string
	Severity    string
	Path        string
	Line        int
	Message     string
	ConfigError bool
}

type JSOxlintReport struct {
	Diagnostics     []JSOxlintDiagnostic
	FilesScanned    *int
	UnresolvedLines int
}

type JSOxlintFinding struct {
	Rule, Severity, Path, Message string
	Line                          int
}

type JSOxlintStatus string

const (
	JSOxlintClean              JSOxlintStatus = "clean"
	JSOxlintFindings           JSOxlintStatus = "findings"
	JSOxlintZeroFiles          JSOxlintStatus = "zero-files"
	JSOxlintInvalidConfig      JSOxlintStatus = "invalid-config"
	JSOxlintUnsupportedRule    JSOxlintStatus = "unsupported-rule"
	JSOxlintMalformedReport    JSOxlintStatus = "malformed-report"
	JSOxlintOperationalFailure JSOxlintStatus = "operational-failure"
	JSOxlintIncomplete         JSOxlintStatus = "incomplete"
)

type JSOxlintUnit struct {
	FilesExpected int
	Runnable      bool
	Gaps          []string
	PackageDir    string
	ScopeDigest   string
}

type JSOxlintOutcome struct {
	Status            JSOxlintStatus
	Findings          []JSOxlintFinding
	FindingsTruncated int
	FilesExpected     int
	FilesScanned      *int
	Gaps              []string
	ReportDigest      string
	PackageDir        string
	ScopeDigest       string
}

func jsOxlintGap(kind string) string { return JSNativeProviderID + ":" + kind }

func jsOxlintSeverity(value string) string {
	switch value {
	case "error", "fatal":
		return "error"
	case "warning":
		return "warning"
	default:
		return "note"
	}
}

func jsOxlintRuleID(code string) string {
	open := strings.IndexByte(code, '(')
	if open >= 0 && strings.HasSuffix(code, ")") {
		return code[:open] + "/" + code[open+1:len(code)-1]
	}
	return code
}

func jsOxlintMessage(message string) string {
	message = strings.Join(strings.Fields(message), " ")
	if utf8.RuneCountInString(message) <= jsOxlintMaxMessageChars {
		return message
	}
	runes := []rune(message)
	return string(runes[:jsOxlintMaxMessageChars])
}

// ParseJSOxlintReport parses Oxlint --format json. Unknown optional fields are
// ignored exactly as serde's default; missing diagnostics is a malformed shape.
func ParseJSOxlintReport(raw []byte) (JSOxlintReport, error) {
	if !utf8.Valid(raw) || rejectUnpairedEscapes(raw) != nil {
		return JSOxlintReport{}, fmt.Errorf("%s", jsOxlintGap("native-lint-report-not-json"))
	}
	if err := pwScanDocument(raw); err != nil {
		return JSOxlintReport{}, fmt.Errorf("%s", jsOxlintGap("native-lint-report-not-json"))
	}
	var shape map[string]json.RawMessage
	if err := json.Unmarshal(raw, &shape); err != nil || shape == nil {
		return JSOxlintReport{}, fmt.Errorf("%s", jsOxlintGap("native-lint-report-shape"))
	}
	diagnosticsRaw, ok := shape["diagnostics"]
	if !ok || len(diagnosticsRaw) == 0 || diagnosticsRaw[0] != '[' {
		return JSOxlintReport{}, fmt.Errorf("%s", jsOxlintGap("native-lint-report-shape"))
	}
	var items []json.RawMessage
	if err := json.Unmarshal(diagnosticsRaw, &items); err != nil {
		return JSOxlintReport{}, fmt.Errorf("%s", jsOxlintGap("native-lint-report-shape"))
	}
	out := JSOxlintReport{}
	if numberRaw, ok := shape["number_of_files"]; ok {
		var number uint64
		if string(numberRaw) != "null" && json.Unmarshal(numberRaw, &number) == nil && number <= uint64(^uint(0)>>1) {
			v := int(number)
			out.FilesScanned = &v
		}
	}
	for _, rawItem := range items {
		var item map[string]json.RawMessage
		_ = json.Unmarshal(rawItem, &item)
		stringField := func(key string) string {
			var value string
			if json.Unmarshal(item[key], &value) == nil {
				return value
			}
			return ""
		}
		line := 0
		var labels []json.RawMessage
		if json.Unmarshal(item["labels"], &labels) == nil && len(labels) > 0 {
			var label, span map[string]json.RawMessage
			if json.Unmarshal(labels[0], &label) == nil && json.Unmarshal(label["span"], &span) == nil {
				var found uint64
				if json.Unmarshal(span["line"], &found) == nil && found > 0 {
					line = int(found)
				}
			}
		}
		if line == 0 {
			out.UnresolvedLines++
		}
		out.Diagnostics = append(out.Diagnostics, JSOxlintDiagnostic{
			Rule: jsOxlintRuleID(stringField("code")), Severity: jsOxlintSeverity(stringField("severity")),
			Path: stringField("filename"), Line: line, Message: jsOxlintMessage(stringField("message")),
		})
	}
	return out, nil
}

func jsOxlintDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ClassifyJSOxlintRun classifies a completed Oxlint invocation. exitCode nil
// represents timeout/signal/no exit. maxFindings bounds returned findings but
// preserves the count omitted.
func ClassifyJSOxlintRun(unit JSOxlintUnit, exitCode *int, stdout, stderr []byte, maxFindings int) JSOxlintOutcome {
	out := JSOxlintOutcome{Status: JSOxlintIncomplete, FilesExpected: unit.FilesExpected,
		Gaps: append([]string(nil), unit.Gaps...), ReportDigest: jsOxlintDigest(stdout),
		PackageDir: unit.PackageDir, ScopeDigest: unit.ScopeDigest}
	if unit.FilesExpected == 0 {
		out.Status = JSOxlintZeroFiles
		return out
	}
	if !unit.Runnable || len(unit.Gaps) != 0 {
		return out
	}
	lower := strings.ToLower(string(stderr))
	if strings.Contains(lower, "failed to parse configuration") || strings.Contains(lower, "invalid configuration") || strings.Contains(lower, "configuration error") {
		out.Status = JSOxlintInvalidConfig
		return out
	}
	if strings.Contains(lower, "rule not found") || strings.Contains(lower, "unknown rule") || strings.Contains(lower, "not a supported rule") {
		out.Status = JSOxlintUnsupportedRule
		return out
	}
	if exitCode == nil {
		out.Gaps = append(out.Gaps, jsOxlintGap("native-lint-no-exit"))
		out.Status = JSOxlintOperationalFailure
		return out
	}
	if *exitCode != 0 && *exitCode != 1 {
		out.Gaps = append(out.Gaps, jsOxlintGap(fmt.Sprintf("native-lint-exit:%d", *exitCode)))
		out.Status = JSOxlintOperationalFailure
		return out
	}
	report, err := ParseJSOxlintReport(stdout)
	if err != nil {
		out.Gaps = append(out.Gaps, err.Error())
		out.Status = JSOxlintMalformedReport
		return out
	}
	out.FilesScanned = report.FilesScanned
	switch {
	case report.FilesScanned == nil:
		out.Gaps = append(out.Gaps, jsOxlintGap("native-lint-scanned-set-unproven"))
	case *report.FilesScanned != unit.FilesExpected:
		out.Gaps = append(out.Gaps, jsOxlintGap(fmt.Sprintf("native-lint-scanned-set-mismatch:%d/%d", *report.FilesScanned, unit.FilesExpected)))
	}
	if report.UnresolvedLines > 0 {
		out.Gaps = append(out.Gaps, jsOxlintGap(fmt.Sprintf("native-lint-line-unresolved:%d", report.UnresolvedLines)))
	}
	if *exitCode == 1 && len(report.Diagnostics) == 0 {
		out.Gaps = append(out.Gaps, jsOxlintGap("native-lint-exit-without-diagnostics"))
		out.Status = JSOxlintOperationalFailure
		return out
	}
	sort.SliceStable(report.Diagnostics, func(i, j int) bool {
		a, b := report.Diagnostics[i], report.Diagnostics[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Rule < b.Rule
	})
	if len(report.Diagnostics) == 0 {
		if len(out.Gaps) == 0 {
			out.Status = JSOxlintClean
		}
		return out
	}
	if maxFindings < 0 {
		maxFindings = 0
	}
	out.FindingsTruncated = len(report.Diagnostics) - maxFindings
	if out.FindingsTruncated < 0 {
		out.FindingsTruncated = 0
	}
	if maxFindings > len(report.Diagnostics) {
		maxFindings = len(report.Diagnostics)
	}
	for _, d := range report.Diagnostics[:maxFindings] {
		out.Findings = append(out.Findings, JSOxlintFinding{Rule: d.Rule, Severity: d.Severity, Path: d.Path, Line: d.Line, Message: d.Message})
	}
	out.Status = JSOxlintFindings
	return out
}
