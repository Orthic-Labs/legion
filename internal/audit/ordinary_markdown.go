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
