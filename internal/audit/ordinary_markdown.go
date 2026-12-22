package audit

import (
	"fmt"
	"html"
	"net/url"
	"path"
	"sort"
	"strings"
)

// Source, tools and reviewer replies are data, even inside a Markdown report.
func reportText(s string) string {
	s = html.EscapeString(strings.Join(strings.Fields(s), " "))
	return strings.NewReplacer("\\", "\\\\", "`", "\\`", "[", "\\[", "]", "\\]", "*", "\\*", "_", "\\_", "|", "\\|", "~", "\\~").Replace(s)
}

func reportCode(s string) string {
	s = strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
	longest, current := 0, 0
	for _, ch := range s {
		if ch == '`' {
			current++
			longest = max(longest, current)
		} else {
			current = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") {
		s = " " + s + " "
	}
	return fence + s + fence
}

// Keep navigable evidence local to the run, including on Windows.
func reportLink(label, name string) string {
	if name == "facts.json#gate" {
		return "[" + label + "](facts.json#gate)"
	}
	base := strings.TrimSuffix(name, "/")
	if base == "" || base == "." || base == ".." || strings.HasPrefix(base, "../") ||
		strings.HasPrefix(base, "/") || strings.ContainsAny(name, "\\:\r\n") || path.Clean(base) != base {
		return label + " (invalid evidence path)"
	}
	parts := strings.Split(name, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return "[" + label + "](" + strings.Join(parts, "/") + ")"
}

func renderBlockers(b *strings.Builder, r *OrdinaryRun) {
	for _, row := range r.Rows {
		if row.Failed {
			fmt.Fprintf(b, "- %s failed in the stored gate result.\n", reportCode(row.ID))
		}
	}
	scanners, groups := 0, 0
	for _, f := range r.Facts.Findings {
		if blocksVerdict(f.Severity) {
			scanners++
		}
	}
	for _, g := range r.Groups {
		if g.Challenge != ChallengeRefuted && blocksVerdict(g.Severity) {
			groups++
		}
	}
	if scanners+groups > 0 {
		fmt.Fprintf(b, "- High or critical findings include %d scanner results & %d unrefuted review groups. [All blockers](verdict.json)\n", scanners, groups)
	}
}

type scannerSummaryKey struct {
	check, severity, title string
}

// Group only the presentation. Raw findings, independent decisions, severity
// and blocker accounting stay intact. Do not infer a shared root cause.
func renderScannerSummary(b *strings.Builder, findings []ToolFinding) {
	findings = renderCoverageEvidence(b, findings)
	if len(findings) == 0 {
		return
	}
	groups := map[scannerSummaryKey][]ToolFinding{}
	var keys []scannerSummaryKey
	for _, f := range findings {
		k := scannerSummaryKey{f.Check, f.Severity, f.Title}
		if len(groups[k]) == 0 {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], f)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, c := keys[i], keys[j]
		if a.severity != c.severity {
			if severityRank(a.severity) != severityRank(c.severity) {
				return severityRank(a.severity) > severityRank(c.severity)
			}
			return a.severity < c.severity
		}
		if a.check != c.check {
			return a.check < c.check
		}
		return a.title < c.title
	})
	fmt.Fprintf(b, "## Scanner results\n\n%d results grouped by check, severity & title. Each row shows one location. [Raw findings](facts.json)", len(findings))
	b.WriteString(" include scanner locations. See independent decisions above when present.\n\n")
	for _, k := range keys {
		list := groups[k]
		f := list[0]
		fmt.Fprintf(b, "- **%s** × %d · %s · %s at %s", reportText(k.severity), len(list), reportCode(k.check), reportText(k.title), reportCode(f.Location))
		if f.Message != "" && f.Message != k.title && !strings.Contains(k.check, "secret") {
			msg := []rune(strings.Join(strings.Fields(f.Message), " "))
			if len(msg) > 240 {
				msg = append(msg[:240], '…')
			}
			fmt.Fprintf(b, " — %s", reportText(string(msg)))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
}

const unreferencedSourceRule = "untested-source"

// renderCoverageEvidence states the file-name heuristic once per folder instead
// of listing one low finding per file. The raw findings stay in facts.json.
func renderCoverageEvidence(b *strings.Builder, findings []ToolFinding) []ToolFinding {
	counts := map[string]int{}
	total := 0
	rest := make([]ToolFinding, 0, len(findings))
	for _, f := range findings {
		if f.Title != unreferencedSourceRule {
			rest = append(rest, f)
			continue
		}
		file, _, _ := strings.Cut(f.Location, ":")
		folder, _, nested := strings.Cut(path.Clean(file), "/")
		if !nested {
			folder = "(top level)"
		}
		counts[folder]++
		total++
	}
	if total == 0 {
		return findings
	}
	folders := make([]string, 0, len(counts))
	for folder := range counts {
		folders = append(folders, folder)
	}
	sort.Slice(folders, func(i, j int) bool {
		if counts[folders[i]] != counts[folders[j]] {
			return counts[folders[i]] > counts[folders[j]]
		}
		return folders[i] < folders[j]
	})
	var parts []string
	for i, folder := range folders {
		if i == 8 {
			parts = append(parts, fmt.Sprintf("%d more folders", len(folders)-8))
			break
		}
		parts = append(parts, fmt.Sprintf("%s %d", reportCode(folder), counts[folder]))
	}
	fmt.Fprintf(b, "## Test evidence\n\n%d source files have no test file that names or references them (%s). This is a file-name heuristic, not a coverage result and not an assessment of what any test checks: it did not run or read the project's executable tests, such as integration, contract, property, native journey or dependency tests, and a suite may deliberately have no unit tests. Zero tests is not a finding by itself. A test gap is a defect only where a reviewer traced a meaningful uncovered risk or a violated requirement; missing evidence stays a GAP. [Raw findings](facts.json) keep every file.\n\n", total, strings.Join(parts, ", "))
	return rest
}
