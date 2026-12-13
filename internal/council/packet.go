package council

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

var (
	driveRE        = regexp.MustCompile(`^[A-Za-z]:/`)
	placeholderRE  = regexp.MustCompile(`\{\{[^{}\n]+\}\}`)
	absPathRE      = regexp.MustCompile(`(?:[A-Za-z]:[\\/]|/)[^\n|]+`)
	exactQuoteRE   = regexp.MustCompile(`(?m)^>\s+\S.{15,}$`)
	fencedRE       = regexp.MustCompile("(?s)```(?:text)?\\s*\\n(.+?)\\n```")
	tableRuleRE    = regexp.MustCompile(`^\|[\s:|-]+\|$`)
	nonLetters     = regexp.MustCompile(`[^a-z]+`)
	secretMatchers = compileSecrets()
)

type namedPattern struct {
	name string
	re   *regexp.Regexp
}

func compileSecrets() []namedPattern {
	out := make([]namedPattern, len(secretPatterns))
	for i, p := range secretPatterns {
		out[i] = namedPattern{name: p.name, re: regexp.MustCompile(p.pattern)}
	}
	return out
}

// labelValue is label_value: the text after a "- label" line start, trimmed, and
// whether the label was found.
func labelValue(text, label string) (string, bool) {
	re := regexp.MustCompile(`(?m)^-\s*` + regexp.QuoteMeta(label) + `\s*(.*)$`)
	m := re.FindStringSubmatch(text)
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

// pySplitExt is os.path.splitext(path)[1]: the extension, with leading dots of
// the file name not counted as an extension.
func pySplitExt(path string) string {
	sep := strings.LastIndexAny(path, `/\`)
	name := path[sep+1:]
	start := 0
	for start < len(name) && name[start] == '.' {
		start++
	}
	dot := strings.LastIndex(name, ".")
	if dot < start || dot < 0 {
		return ""
	}
	return name[dot:]
}

// normalized is normalized(): a path with forward slashes, no trailing slash,
// made absolute and, on Windows, lower case.
func normalized(value string, windows bool) string {
	raw := strings.Trim(strings.TrimSpace(value), "`\"'")
	raw = strings.ReplaceAll(raw, `\`, "/")
	var result string
	if driveRE.MatchString(raw) {
		result = strings.TrimRight(raw, "/")
	} else {
		expanded := raw
		if raw == "~" || strings.HasPrefix(raw, "~/") {
			if home, err := os.UserHomeDir(); err == nil {
				expanded = home + raw[1:]
			}
		}
		abs, err := filepath.Abs(expanded)
		if err != nil {
			abs = expanded
		}
		result = strings.ReplaceAll(abs, `\`, "/")
		if len(result) > 1 {
			result = strings.TrimRight(result, "/")
		}
	}
	if windows {
		return strings.ToLower(result)
	}
	return result
}

// tableRows is table_rows: the cells of every table row between two markers.
func tableRows(text, start, end string) [][]string {
	a := strings.Index(text, start)
	b := strings.Index(text, end)
	if a < 0 || b < 0 || a >= b {
		return nil
	}
	var rows [][]string
	for _, line := range strings.Split(text[a:b], "\n") {
		if strings.HasPrefix(line, "|") && !tableRuleRE.MatchString(line) {
			cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
			for i := range cells {
				cells[i] = strings.TrimSpace(cells[i])
			}
			rows = append(rows, cells)
		}
	}
	return rows
}

// section is text[start:end] for the first start marker and the first end
// marker after it, or to the end of the text when there is none.
func section(text, start, end string) (string, bool) {
	s := strings.Index(text, start)
	if s < 0 {
		return "", false
	}
	e := strings.Index(text[s:], end)
	if e < 0 {
		return text[s:], true
	}
	return text[s : s+e], true
}

func uniqueSorted(items []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range items {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// ValidatePacket is validate_packet: the defects of an external review packet,
// sorted and without duplicates. inline accepts a packet with Packet path
// INLINE, and template checks only the headings and labels.
func ValidatePacket(text, path string, inline, template, windows bool) []string {
	var errs []string
	cursor := -1
	for _, heading := range packetHeadings {
		pos := -1
		if cursor+1 <= len(text) {
			if i := strings.Index(text[cursor+1:], heading); i >= 0 {
				pos = cursor + 1 + i
			}
		}
		if pos < 0 {
			errs = append(errs, "missing or out-of-order heading: "+heading)
		} else {
			cursor = pos
		}
	}
	for _, label := range packetLabels {
		value, found := labelValue(text, label)
		if !found {
			errs = append(errs, "missing label: "+label)
		} else if value == "" {
			errs = append(errs, "empty label: "+label)
		}
	}
	if template {
		return uniqueSorted(errs)
	}
	if placeholderRE.MatchString(text) {
		errs = append(errs, "unfilled placeholder remains")
	}
	if mode, _ := labelValue(text, "**Mode:**"); mode != packetMode {
		errs = append(errs, "Mode must be "+packetMode)
	}
	declared, _ := labelValue(text, "**Packet path:**")
	if inline {
		if strings.ToUpper(strings.Trim(declared, "`")) != "INLINE" {
			errs = append(errs, "inline packet must declare Packet path INLINE")
		}
	} else {
		if !filepath.IsAbs(path) {
			errs = append(errs, "durable packet validator requires absolute file path")
		}
		if !absPathRE.MatchString(declared) {
			errs = append(errs, "durable packet must declare absolute Packet path")
		} else if normalized(declared, windows) != normalized(path, windows) {
			errs = append(errs, "declared Packet path does not match validated file")
		}
		parts := strings.Split(normalized(path, windows), "/")
		forbidden := false
		for _, p := range parts {
			if contains(forbiddenStorage, p) || strings.HasPrefix(p, ".validator-") {
				forbidden = true
			}
		}
		if forbidden {
			errs = append(errs, "durable packet cannot use temporary/cache/review-run storage")
		}
		if strings.ToLower(pySplitExt(path)) != ".md" {
			errs = append(errs, "durable packet must be Markdown")
		}
	}
	exactBlock := ""
	if s := strings.Index(text, "### Exact request"); s >= 0 {
		if e := strings.Index(text[s:], "### Desired outcome"); e >= 0 {
			exactBlock = text[s : s+e]
		} else {
			exactBlock = text[s:]
		}
	}
	if !exactQuoteRE.MatchString(exactBlock) {
		errs = append(errs, "Exact request must include substantive verbatim quote")
	}
	for _, t := range []struct{ name, start, end string }{
		{"failure", "## 3. What Went Wrong", "## 4. Current System & State"},
		{"attempt", "## 6. Existing Attempts & Inputs", "## 7. Evidence Bundle"},
	} {
		rows := tableRows(text, t.start, t.end)
		if len(rows) < 2 {
			errs = append(errs, t.name+" table requires data row")
		}
		for i, row := range rows {
			if i == 0 {
				continue
			}
			incomplete := len(row) != 3
			for _, cell := range row {
				if len(cell) < 6 {
					incomplete = true
				}
			}
			if incomplete {
				errs = append(errs, fmt.Sprintf("%s table row %d is incomplete", t.name, i))
			}
		}
	}
	evidence, _ := section(text, "## 7. Evidence Bundle", "## 8. Known Unknowns")
	fenced := fencedRE.FindStringSubmatch(evidence)
	if fenced == nil || utf8.RuneCountInString(strings.TrimSpace(fenced[1])) < 60 {
		errs = append(errs, "Evidence Bundle requires substantive embedded evidence")
	}
	lower := strings.ToLower(text)
	for _, phrase := range bannedPhrases {
		if strings.Contains(lower, phrase) {
			errs = append(errs, "old-context dependency: "+phrase)
		}
	}
	for _, p := range secretMatchers {
		if p.re.MatchString(text) {
			errs = append(errs, "possible secret detected: "+p.name)
		}
	}
	if !strings.Contains(text, "READY_TO_IMPLEMENT") || !strings.Contains(text, "REVISE_PACKET") {
		errs = append(errs, "response contract lacks required verdict values")
	}
	return uniqueSorted(errs)
}

// ValidateExternalReviewPacket is validate_external_review_packet: a packet
// without the packet-only mode line fails at once.
func ValidateExternalReviewPacket(text, path string, inline, template, windows bool) []string {
	if !strings.Contains(text, packetMode) {
		return []string{"Mode must be " + packetMode}
	}
	return ValidatePacket(text, path, inline, template, windows)
}
