package audit

// Pure port of the Biome result handling in
// engine/crates/legion-audit/src/native_providers/code/javascript_native.rs
// (parse_biome_report and the Biome branch of classify_run). No IO: the
// caller supplies stdout, stderr, the exit code and a frozen-source reader.
// Biome never proves the checked-file count, so a Biome run can never be
// "clean"; that is deliberate and preserved.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	biomeProviderID         = "code.javascript.native"
	biomeMaxMessageRunes    = 300
	biomeReportNotJSON      = "native-lint-report-not-json"
	biomeReportShape        = "native-lint-report-shape"
	biomeScannedSetUnproven = "biome-scanned-set-unproven"
)

var (
	biomeAcceptedExitCodes    = []int{0, 1}
	biomeConfigMarkers        = []string{"failed to parse configuration", "invalid configuration", "configuration error"}
	biomeUnsupportedRuleMarks = []string{"rule not found", "unknown rule", "not a supported rule"}
)

// BiomeDiagnostic is one parsed Biome diagnostic. Line is 0 when unresolved.
type BiomeDiagnostic struct {
	Rule        string
	Severity    string
	Path        string
	Line        int
	Message     string
	ConfigError bool
}

// BiomeReport is the parsed reporter output. FilesScanned is always nil:
// the Biome JSON reporter does not prove the checked-file count.
type BiomeReport struct {
	Diagnostics         []BiomeDiagnostic
	FilesScanned        *int
	DiagnosticsNotShown int
	UnresolvedLines     int
}

func biomeSeverityLabel(value string) string {
	switch value {
	case "error", "fatal":
		return "error"
	case "warning":
		return "warning"
	default:
		return "note"
	}
}

func biomeTruncatedMessage(message string) string {
	message = strings.Join(strings.Fields(message), " ")
	runes := []rune(message)
	if len(runes) <= biomeMaxMessageRunes {
		return message
	}
	return string(runes[:biomeMaxMessageRunes])
}

// biomeLineAt returns the 1-based line of a byte offset, false past the end.
func biomeLineAt(text []byte, offset uint64) (int, bool) {
	if offset > uint64(len(text)) {
		return 0, false
	}
	return bytes.Count(text[:offset], []byte{'\n'}) + 1, true
}

func biomeObject(value any) map[string]any {
	object, _ := value.(map[string]any)
	return object
}

func biomeString(value any) (string, bool) {
	text, ok := value.(string)
	return text, ok
}

// biomeUint mirrors serde_json as_u64: integers only, no floats or negatives.
func biomeUint(value any) (uint64, bool) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	parsed, err := strconv.ParseUint(number.String(), 10, 64)
	return parsed, err == nil
}

func ParseBiomeReport(stdout []byte, sources func(string) ([]byte, bool)) (BiomeReport, error) {
	if !utf8.Valid(stdout) || rejectUnpairedEscapes(stdout) != nil || pwScanDocument(stdout) != nil {
		return BiomeReport{}, errors.New(biomeReportNotJSON)
	}
	decoder := json.NewDecoder(bytes.NewReader(stdout))
	decoder.UseNumber()
	var root any
	if err := decoder.Decode(&root); err != nil {
		return BiomeReport{}, errors.New(biomeReportNotJSON)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return BiomeReport{}, errors.New(biomeReportNotJSON)
	}
	top := biomeObject(root)
	items, ok := top["diagnostics"].([]any)
	if !ok {
		return BiomeReport{}, errors.New(biomeReportShape)
	}
	report := BiomeReport{}
	if count, ok := biomeUint(biomeObject(top["summary"])["diagnosticsNotPrinted"]); ok {
		report.DiagnosticsNotShown = int(count)
	}
	for _, raw := range items {
		item := biomeObject(raw)
		category, _ := biomeString(item["category"])
		location := biomeObject(item["location"])

		path := ""
		if text, ok := biomeString(location["path"]); ok {
			path = text
		} else if text, ok := biomeString(biomeObject(location["path"])["file"]); ok {
			path = text
		}

		line, resolved := 0, false
		if value, ok := biomeUint(biomeObject(location["start"])["line"]); ok && value > 0 {
			line, resolved = int(value), true
		}
		if !resolved {
			var text []byte
			haveText := false
			if inline, ok := biomeString(location["sourceCode"]); ok {
				text, haveText = []byte(inline), true
			} else if sources != nil {
				text, haveText = sources(path)
			}
			if span, ok := location["span"].([]any); ok && len(span) > 0 && haveText {
				if offset, ok := biomeUint(span[0]); ok {
					line, resolved = biomeLineAt(text, offset)
				}
			}
		}
		if !resolved {
			report.UnresolvedLines++
			line = 0
		}

		message, ok := biomeString(item["message"])
		if !ok {
			message, _ = biomeString(item["description"])
		}
		severity, _ := biomeString(item["severity"])
		report.Diagnostics = append(report.Diagnostics, BiomeDiagnostic{
			Rule:        category,
			Severity:    biomeSeverityLabel(severity),
			Path:        path,
			Line:        line,
			Message:     biomeTruncatedMessage(message),
			ConfigError: strings.HasPrefix(category, "internalError") || strings.HasPrefix(category, "configuration"),
		})
	}
	return report, nil
}

// BiomeFinding is a reported finding after ordering and capping.
type BiomeFinding struct {
	Rule     string
	Severity string
	Path     string
	Line     int
	Message  string
}

// BiomeRunInput is one completed Biome run for one frozen unit.
type BiomeRunInput struct {
	FilesExpected int
	Runnable      bool
	ExitCode      *int // nil for a signal or timeout
	Stdout        []byte
	Stderr        []byte
	Sources       func(string) ([]byte, bool)
	MaxFindings   int
	UnitGaps      []string
}

// BiomeOutcome carries status, findings and every incomplete signal.
type BiomeOutcome struct {
	Status            string
	Findings          []BiomeFinding
	FindingsTruncated int
	FilesExpected     int
	Gaps              []string
	ReportDigest      string
}

func biomeGap(kind string) string { return biomeProviderID + ":" + kind }

func biomeContainsAny(text string, markers []string) bool {
	for _, marker := range markers {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

// ClassifyBiomeRun mirrors classify_run for Biome. Statuses: clean (never
// reachable for Biome), findings, zero-files, invalid-config,
// unsupported-rule, malformed-report, operational-failure, incomplete.
func ClassifyBiomeRun(in BiomeRunInput) BiomeOutcome {
	digest := sha256.Sum256(in.Stdout)
	out := BiomeOutcome{
		Status:        "incomplete",
		FilesExpected: in.FilesExpected,
		Gaps:          append([]string(nil), in.UnitGaps...),
		ReportDigest:  "sha256:" + hex.EncodeToString(digest[:]),
	}
	if in.FilesExpected == 0 {
		out.Status = "zero-files"
		return out
	}
	if !in.Runnable {
		return out
	}
	if len(in.UnitGaps) > 0 {
		return out
	}
	stderr := strings.ToLower(string(in.Stderr))
	if biomeContainsAny(stderr, biomeConfigMarkers) {
		out.Status = "invalid-config"
		return out
	}
	if biomeContainsAny(stderr, biomeUnsupportedRuleMarks) {
		out.Status = "unsupported-rule"
		return out
	}
	fail := func(kind string) BiomeOutcome {
		out.Gaps = append(out.Gaps, biomeGap(kind))
		out.Status = "operational-failure"
		return out
	}
	if in.ExitCode == nil {
		return fail("native-lint-no-exit")
	}
	code := *in.ExitCode
	accepted := false
	for _, want := range biomeAcceptedExitCodes {
		accepted = accepted || want == code
	}
	if !accepted {
		return fail(fmt.Sprintf("native-lint-exit:%d", code))
	}
	report, err := ParseBiomeReport(in.Stdout, in.Sources)
	if err != nil {
		out.Gaps = append(out.Gaps, biomeGap(err.Error()))
		out.Status = "malformed-report"
		return out
	}
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.ConfigError {
			out.Status = "invalid-config"
			return out
		}
	}
	out.Gaps = append(out.Gaps, biomeGap(biomeScannedSetUnproven))
	if report.DiagnosticsNotShown > 0 {
		out.Gaps = append(out.Gaps, biomeGap(fmt.Sprintf("native-lint-diagnostics-truncated:%d", report.DiagnosticsNotShown)))
	}
	if report.UnresolvedLines > 0 {
		out.Gaps = append(out.Gaps, biomeGap(fmt.Sprintf("native-lint-line-unresolved:%d", report.UnresolvedLines)))
	}
	if code == 1 && len(report.Diagnostics) == 0 {
		return fail("native-lint-exit-without-diagnostics")
	}
	diagnostics := report.Diagnostics
	sort.SliceStable(diagnostics, func(i, j int) bool {
		left, right := diagnostics[i], diagnostics[j]
		if left.Path != right.Path {
			return left.Path < right.Path
		}
		if left.Line != right.Line {
			return left.Line < right.Line
		}
		return left.Rule < right.Rule
	})
	if len(diagnostics) == 0 {
		return out // Status stays incomplete: Biome cannot prove the scanned set.
	}
	limit := in.MaxFindings
	if limit < 0 {
		limit = 0
	}
	if len(diagnostics) > limit {
		out.FindingsTruncated = len(diagnostics) - limit
		diagnostics = diagnostics[:limit]
	}
	for _, d := range diagnostics {
		out.Findings = append(out.Findings, BiomeFinding{Rule: d.Rule, Severity: d.Severity, Path: d.Path, Line: d.Line, Message: d.Message})
	}
	out.Status = "findings"
	return out
}
