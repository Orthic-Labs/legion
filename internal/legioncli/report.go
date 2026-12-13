package legioncli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/Orthic-Labs/legion/internal/audit"
)

// runReport mirrors engine/bins/legion/src/commands/report.rs.  Report files
// are data: this command never claims a report is complete unless it parsed
// one of the two supported evidence schemas.
func runReport(args []string, out, errOut io.Writer, jsonOut bool) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, "Usage: legion report REPORT [--report KIND] [--format FORMAT] [--out FILE]")
		return 2
	}
	pathName, kind, format, outPath := "", "audit", "json", ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--report", "--format", "--out":
			if i+1 >= len(args) {
				fmt.Fprintf(errOut, "legion report: %s requires a value\n", args[i])
				return 2
			}
			i++
			switch args[i-1] {
			case "--report":
				kind = args[i]
			case "--format":
				format = args[i]
			case "--out":
				outPath = args[i]
			}
		default:
			if strings.HasPrefix(args[i], "-") {
				fmt.Fprintf(errOut, "legion report: unsupported option %q\n", args[i])
				return 2
			}
			if pathName != "" {
				fmt.Fprintln(errOut, "legion report: expected one report path")
				return 2
			}
			pathName = args[i]
		}
	}
	if pathName == "" {
		fmt.Fprintln(errOut, "legion report: report path is required")
		return 2
	}
	if kind == "trend" || kind == "debt" {
		root, err := reportStoreRoot(pathName)
		if err != nil {
			fmt.Fprintln(errOut, "legion report:", err)
			return 2
		}
		var rendered string
		switch kind {
		case "trend":
			rendered, err = trendProjection(root, format)
		case "debt":
			rendered, err = debtProjection(root, format)
		}
		if err != nil {
			fmt.Fprintln(errOut, "legion report:", err)
			return 2
		}
		if outPath != "" {
			if err := writeNewReport(outPath, []byte(rendered)); err != nil {
				fmt.Fprintln(errOut, "legion report:", err)
				return 1
			}
			return 0
		}
		fmt.Fprint(out, rendered)
		return 0
	}
	raw, err := os.ReadFile(pathName)
	if err != nil {
		fmt.Fprintln(errOut, "legion report:", err)
		return 1
	}
	if err := audit.ValidateEvidenceJSON(raw); err != nil {
		fmt.Fprintln(errOut, "legion report: invalid report:", err)
		return 2
	}
	var value map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		fmt.Fprintln(errOut, "legion report: invalid report:", err)
		return 2
	}
	schema, err := reportSchema(raw, value)
	if err != nil {
		fmt.Fprintln(errOut, "legion report: invalid report:", err)
		return 2
	}
	rendered, err := renderReport(value, schema, kind, format, outPath != "")
	if kind == "audit" && format == "json" && err == nil {
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, raw, "", "  "); err != nil {
			fmt.Fprintln(errOut, "legion report: invalid report:", err)
			return 2
		}
		rendered = pretty.String() + "\n"
	}
	if err != nil {
		fmt.Fprintln(errOut, "legion report:", err)
		return 2
	}
	if outPath != "" {
		if err := writeNewReport(outPath, []byte(rendered)); err != nil {
			fmt.Fprintln(errOut, "legion report:", err)
			return 1
		}
		return 0
	}
	if jsonOut && format != "json" {
		// --json controls the command envelope; raw renderings remain raw.
	}
	fmt.Fprint(out, rendered)
	return 0
}

func reportSchema(raw []byte, v map[string]any) (int, error) {
	if v == nil {
		return 0, fmt.Errorf("report must be an object")
	}
	if _, ok := v["schemaVersion"]; ok {
		return 0, fmt.Errorf("unsupported field schemaVersion; use schema_version")
	}
	versionRaw, ok := v["schema_version"].(json.Number)
	if !ok {
		return 0, fmt.Errorf("schema_version must be 1 or 2")
	}
	version, err := strconv.Atoi(versionRaw.String())
	if err != nil || version != 1 && version != 2 {
		return 0, fmt.Errorf("schema_version must be 1 or 2")
	}
	schema := version
	if err := validateReport(raw, v, schema); err != nil {
		return 0, err
	}
	return schema, nil
}

func validateReport(raw []byte, v map[string]any, schema int) error {
	if err := requiredFields(v, "schema_version", "report_id", "status", "findings", "gaps", "claims", "targets"); err != nil {
		return err
	}
	if err := stringField(v, "report_id", true); err != nil {
		return err
	}
	if err := stringField(v, "status", true); err != nil {
		return err
	}
	if !oneOf(v["status"].(string), "clean", "findings", "incomplete", "failed", "blocked") {
		return fmt.Errorf("status has unsupported value")
	}
	if err := stringArrayField(v, "gaps"); err != nil {
		return err
	}
	if _, ok := v["claims"].(map[string]any); !ok {
		return fmt.Errorf("claims must be an object")
	}
	if err := stringArrayField(v, "targets"); err != nil {
		return err
	}
	findings, ok := v["findings"].([]any)
	if !ok {
		return fmt.Errorf("findings must be an array")
	}
	ids := map[string]bool{}
	for i, item := range findings {
		f, ok := item.(map[string]any)
		if !ok {
			return fmt.Errorf("findings[%d] must be an object", i)
		}
		id, err := validateFinding(f, schema)
		if err != nil {
			return fmt.Errorf("findings[%d]: %w", i, err)
		}
		if ids[id] {
			return fmt.Errorf("findings.id: duplicate finding id")
		}
		ids[id] = true
	}
	if schema == 2 {
		if err := requiredFields(v, "scope", "unresolvedPossible", "reasoningBudgetUsed"); err != nil {
			return err
		}
		if err := validateScope(v["scope"]); err != nil {
			return err
		}
		if err := uintField(v, "unresolvedPossible"); err != nil {
			return err
		}
		if b, ok := v["reasoningBudgetUsed"].(map[string]any); !ok {
			return fmt.Errorf("reasoningBudgetUsed must be an object")
		} else if err := requiredFields(b, "judgment", "specialist", "mechanical", "seats"); err != nil {
			return fmt.Errorf("reasoningBudgetUsed: %w", err)
		} else {
			if err := rejectUnknown(b, "judgment", "specialist", "mechanical", "seats"); err != nil {
				return fmt.Errorf("reasoningBudgetUsed: %w", err)
			}
			for _, k := range []string{"judgment", "specialist", "mechanical", "seats"} {
				if err := uintField(b, k); err != nil {
					return fmt.Errorf("reasoningBudgetUsed: %w", err)
				}
			}
		}
	}
	return nil
}

func validateFinding(f map[string]any, schema int) (string, error) {
	allowed := map[string]bool{"id": true, "severity": true, "title": true, "message": true, "provider": true, "locations": true, "evidence": true}
	if schema == 2 {
		for _, k := range []string{"confidence", "confidenceBasis", "anchor", "attribution", "disposition"} {
			allowed[k] = true
		}
	}
	for k := range f {
		if !allowed[k] {
			return "", fmt.Errorf("unsupported field %s", k)
		}
	}
	if err := requiredFields(f, "id", "severity", "title", "message", "locations", "evidence"); err != nil {
		return "", err
	}
	if err := stringField(f, "id", true); err != nil {
		return "", err
	}
	id := f["id"].(string)
	for _, k := range []string{"severity", "title", "message"} {
		if err := stringField(f, k, false); err != nil {
			return "", err
		}
	}
	if p, ok := f["provider"]; ok && p != nil {
		if _, ok := p.(string); !ok {
			return "", fmt.Errorf("provider must be string or null")
		}
	}
	if err := stringArrayField(f, "locations"); err != nil {
		return "", err
	}
	if _, ok := f["evidence"].(map[string]any); !ok {
		return "", fmt.Errorf("evidence must be an object")
	}
	if schema == 2 {
		if err := validateFindingV2(f); err != nil {
			return "", err
		}
	}
	return id, nil
}

func validateFindingV2(f map[string]any) error {
	if err := requiredFields(f, "confidence", "confidenceBasis", "attribution", "disposition"); err != nil {
		return err
	}
	for _, k := range []string{"confidence", "attribution", "disposition"} {
		if err := stringField(f, k, false); err != nil {
			return err
		}
	}
	if !oneOf(f["confidence"].(string), "proven", "likely", "possible", "legacy-unknown") || !oneOf(f["attribution"].(string), "introduced", "regressed-elsewhere", "pre-existing", "unresolved", "legacy") || !oneOf(f["disposition"].(string), "executed", "reused") {
		return fmt.Errorf("unsupported v2 finding enum")
	}
	if a, ok := f["anchor"]; ok && a != nil {
		m, ok := a.(map[string]any)
		if !ok {
			return fmt.Errorf("anchor must be object or null")
		}
		if err := requiredFields(m, "path", "range", "lineHash", "state"); err != nil {
			return err
		}
		if err := rejectUnknown(m, "path", "range", "lineHash", "state"); err != nil {
			return err
		}
		if err := stringField(m, "path", false); err != nil {
			return err
		}
		if err := stringField(m, "lineHash", false); err != nil {
			return err
		}
		if !oneOf(m["state"].(string), "resolved", "in-diff", "beyond-diff", "position-failed") {
			return fmt.Errorf("anchor.state has unsupported value")
		}
		r, ok := m["range"].(map[string]any)
		if !ok {
			return fmt.Errorf("anchor.range must be object")
		}
		if err := rejectUnknown(r, "start", "end"); err != nil {
			return err
		}
		for _, k := range []string{"start", "end"} {
			if err := uintField(r, k); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateScope(value any) error {
	m, ok := value.(map[string]any)
	if !ok {
		return fmt.Errorf("scope must be an object")
	}
	if err := requiredFields(m, "spec", "head"); err != nil {
		return err
	}
	if err := rejectUnknown(m, "spec", "baseRefOid", "mergeBaseOid", "head", "snapshotKey", "indexSchemaVersion"); err != nil {
		return err
	}
	if err := stringField(m, "spec", false); err != nil {
		return err
	}
	if err := stringField(m, "head", false); err != nil {
		return err
	}
	for _, k := range []string{"baseRefOid", "mergeBaseOid", "snapshotKey"} {
		if x, ok := m[k]; ok && x != nil {
			if _, ok := x.(string); !ok {
				return fmt.Errorf("scope.%s must be string or null", k)
			}
		}
	}
	if x, ok := m["indexSchemaVersion"]; ok && x != nil {
		if n, ok := x.(json.Number); !ok {
			return fmt.Errorf("scope.indexSchemaVersion must be integer")
		} else if _, err := strconv.ParseUint(n.String(), 10, 32); err != nil {
			return fmt.Errorf("scope.indexSchemaVersion must be integer")
		}
	}
	return nil
}
func requiredFields(v map[string]any, keys ...string) error {
	for _, k := range keys {
		if _, ok := v[k]; !ok {
			return fmt.Errorf("missing required field %s", k)
		}
	}
	return nil
}
func rejectUnknown(v map[string]any, allowed ...string) error {
	set := make(map[string]bool, len(allowed))
	for _, key := range allowed {
		set[key] = true
	}
	for key := range v {
		if !set[key] {
			return fmt.Errorf("unsupported field %s", key)
		}
	}
	return nil
}
func stringField(v map[string]any, key string, id bool) error {
	s, ok := v[key].(string)
	if !ok || (id && (strings.TrimSpace(s) == "" || strings.IndexFunc(s, unicode.IsControl) >= 0)) {
		return fmt.Errorf("%s must be non-empty string", key)
	}
	return nil
}
func stringArrayField(v map[string]any, key string) error {
	a, ok := v[key].([]any)
	if !ok {
		return fmt.Errorf("%s must be an array", key)
	}
	for _, x := range a {
		if _, ok := x.(string); !ok {
			return fmt.Errorf("%s must contain strings", key)
		}
	}
	return nil
}
func uintField(v map[string]any, key string) error {
	n, ok := v[key].(json.Number)
	if !ok {
		return fmt.Errorf("%s must be an unsigned integer", key)
	}
	if _, err := strconv.ParseUint(n.String(), 10, 64); err != nil {
		return fmt.Errorf("%s must be an unsigned integer", key)
	}
	return nil
}
func oneOf(s string, values ...string) bool {
	for _, v := range values {
		if s == v {
			return true
		}
	}
	return false
}

func renderReport(v map[string]any, schema int, kind, format string, fileOutput bool) (string, error) {
	if kind == "audit" && format == "json" {
		b, _ := json.MarshalIndent(v, "", "  ")
		return string(append(b, '\n')), nil
	}
	switch kind {
	case "assurance":
		return assuranceProjection(v, format)
	case "audit":
		switch format {
		case "md", "markdown":
			return reportMarkdown(v), nil
		case "html":
			return reportHTML(v), nil
		case "sarif":
			return reportSARIF(v)
		}
	case "review":
		if format == "markdown" || format == "md" {
			return reportMarkdown(v), nil
		}
		if format == "github-review" {
			if !fileOutput {
				return "", fmt.Errorf("--format github-review requires --out; output is a file only")
			}
			return reportGitHub(v)
		}
	case "ponytail":
		if format == "markdown" || format == "md" {
			return reportPonytail(v), nil
		}
	}
	_ = schema
	return "", fmt.Errorf("unsupported report/format combination: --report %s --format %s", kind, format)
}

func reportStatus(v map[string]any) string {
	for _, k := range []string{"status", "auditStatus", "audit_status"} {
		if s, ok := v[k].(string); ok {
			return s
		}
	}
	return "unknown"
}
func reportList(v map[string]any, keys ...string) []any {
	for _, k := range keys {
		if a, ok := v[k].([]any); ok {
			return a
		}
	}
	return nil
}

func reportMarkdown(v map[string]any) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Evidence Report\n\n- Status: `%s`\n", reportStatus(v))
	b.WriteString("\n## Targets\n\n")
	for _, x := range reportList(v, "targets") {
		fmt.Fprintf(&b, "- `%v`\n", x)
	}
	b.WriteString("\n## Coverage & omissions\n\n")
	for _, x := range reportList(v, "gaps", "coverageGaps", "coverage_gaps") {
		fmt.Fprintf(&b, "- %v\n", x)
	}
	for _, field := range []string{"claims", "auditAssuranceV1"} {
		if value, ok := v[field]; ok {
			raw, _ := json.MarshalIndent(value, "", "  ")
			fmt.Fprintf(&b, "\n## %s\n\n\x60\x60\x60json\n%s\n\x60\x60\x60\n", field, raw)
		}
	}
	b.WriteString("\n## Findings\n\n")
	findings := reportList(v, "findings")
	if len(findings) == 0 {
		b.WriteString("No findings recorded; status remains authoritative.\n")
	}
	for _, item := range findings {
		if f, ok := item.(map[string]any); ok {
			id := firstString(f, "id", "ruleId", "rule_id")
			title := firstString(f, "title", "message")
			msg := firstString(f, "message", "detail")
			fmt.Fprintf(&b, "### %s — %s\n\n- Severity: `%s`\n- Message: %s\n\n", id, title, firstString(f, "severity"), msg)
			if provider, ok := f["provider"].(string); ok {
				fmt.Fprintf(&b, "- Provider: %s\n", provider)
			}
			for _, location := range reportList(f, "locations") {
				fmt.Fprintf(&b, "- Location: %v\n", location)
			}
			raw, _ := json.MarshalIndent(f["evidence"], "", "  ")
			fmt.Fprintf(&b, "\nEvidence\n\n\x60\x60\x60json\n%s\n\x60\x60\x60\n\n", raw)
		}
	}
	return b.String()
}

func reportHTML(v map[string]any) string {
	return "<!doctype html><html><head><title>Evidence Report</title></head><body><h1>Evidence Report</h1><p>Status: <code>" + html.EscapeString(reportStatus(v)) + "</code></p><pre>" + html.EscapeString(reportMarkdown(v)) + "</pre></body></html>\n"
}
func reportPonytail(v map[string]any) string { return reportMarkdown(v) }
func reportGitHub(v map[string]any) (string, error) {
	b, err := json.MarshalIndent(map[string]any{"body": reportMarkdown(v), "event": "COMMENT", "comments": []any{}}, "", "  ")
	return string(append(b, '\n')), err
}

func reportSARIF(v map[string]any) (string, error) {
	results, rules := []any{}, []any{}
	for _, item := range reportList(v, "findings") {
		if f, ok := item.(map[string]any); ok {
			id := firstString(f, "id", "ruleId", "rule_id")
			sev := firstString(f, "severity")
			level := "note"
			if sev == "critical" || sev == "high" || sev == "error" {
				level = "error"
			} else if sev == "medium" || sev == "warning" || sev == "warn" {
				level = "warning"
			}
			msg := firstString(f, "message", "detail", "title")
			rules = append(rules, map[string]any{"id": id, "name": firstString(f, "title", "message"), "shortDescription": map[string]any{"text": msg}})
			results = append(results, map[string]any{"ruleId": id, "level": level, "message": map[string]any{"text": msg}, "locations": []any{}})
		}
	}
	root := map[string]any{"$schema": "https://json.schemastore.org/sarif-2.1.0.json", "version": "2.1.0", "runs": []any{map[string]any{"tool": map[string]any{"driver": map[string]any{"name": "RightKit", "rules": rules}}, "results": results, "properties": map[string]any{"status": reportStatus(v), "gaps": reportList(v, "gaps", "coverageGaps", "coverage_gaps")}}}}
	b, err := json.MarshalIndent(root, "", "  ")
	return string(append(b, '\n')), err
}

func firstString(v map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := v[k].(string); ok {
			return s
		}
	}
	return ""
}
