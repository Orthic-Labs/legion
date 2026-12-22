package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

var accessibilityExtensions = map[string]bool{"html": true, "htm": true, "jsx": true, "tsx": true, "vue": true, "svelte": true, "astro": true, "css": true, "scss": true, "sass": true, "less": true}

func accessibilityExtension(name string) string {
	return strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".")
}
func accessibilitySource(name string) bool {
	return accessibilityExtensions[accessibilityExtension(name)]
}

func accessibilityNonDOM(file, text string) bool {
	for _, part := range strings.FieldsFunc(strings.ToLower(file), func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == "remotion" || part == ".remotion" {
			return true
		}
	}
	lower := strings.ToLower(text)
	return strings.Contains(lower, "from 'remotion'") || strings.Contains(lower, `from "remotion"`) || strings.Contains(lower, "require('remotion')") || strings.Contains(lower, `require("remotion")`) || strings.Contains(lower, "@remotion/")
}

func accessibilityOccurrences(text, needle string) []int {
	lower, target := strings.ToLower(text), strings.ToLower(needle)
	var out []int
	for from := 0; from <= len(lower)-len(target); {
		i := strings.Index(lower[from:], target)
		if i < 0 {
			break
		}
		i += from
		out = append(out, i)
		from = i + 1
	}
	return out
}

func accessibilityTags(text, tag string) [][2]int {
	lower, needle := strings.ToLower(text), "<"+strings.ToLower(tag)
	var out [][2]int
	for _, start := range accessibilityOccurrences(lower, needle) {
		if end := strings.IndexByte(lower[start:], '>'); end >= 0 {
			out = append(out, [2]int{start, start + end + 1})
		}
	}
	return out
}

func accessibilityHasAttr(tag string, names ...string) bool {
	lower := strings.ToLower(tag)
	for _, name := range names {
		if strings.Contains(lower, strings.ToLower(name)+"=") || strings.Contains(lower, strings.ToLower(name)+" =") {
			return true
		}
	}
	return false
}

func accessibilityPositiveTabindex(text string) []int {
	var out []int
	for _, offset := range accessibilityOccurrences(text, "tabindex") {
		if offset > 0 && (accessibilityAlphaNum(text[offset-1]) || strings.ContainsRune("_-:", rune(text[offset-1]))) {
			continue
		}
		cursor := offset + len("tabindex")
		for cursor < len(text) && isASCIIWhitespace(text[cursor]) {
			cursor++
		}
		if cursor >= len(text) || text[cursor] != '=' {
			continue
		}
		cursor++
		for cursor < len(text) && isASCIIWhitespace(text[cursor]) {
			cursor++
		}
		var closing byte
		if cursor < len(text) {
			switch text[cursor] {
			case '\'', '"':
				closing = text[cursor]
			case '{':
				closing = '}'
			}
		}
		if closing != 0 {
			cursor++
			for cursor < len(text) && isASCIIWhitespace(text[cursor]) {
				cursor++
			}
		}
		if cursor < len(text) && text[cursor] == '-' {
			continue
		}
		if cursor < len(text) && text[cursor] == '+' {
			cursor++
		}
		positive := false
		for cursor < len(text) && text[cursor] >= '0' && text[cursor] <= '9' {
			if text[cursor] != '0' {
				positive = true
			}
			cursor++
		}
		if !positive {
			continue
		}
		if closing != 0 {
			for cursor < len(text) && isASCIIWhitespace(text[cursor]) {
				cursor++
			}
			if cursor >= len(text) || text[cursor] != closing {
				continue
			}
		} else if cursor < len(text) && !isASCIIWhitespace(text[cursor]) && text[cursor] != '>' {
			continue
		}
		out = append(out, offset)
	}
	return out
}

func accessibilityAlphaNum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}
func isASCIIWhitespace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}
func accessibilityLine(text string, offset int) int { return 1 + strings.Count(text[:offset], "\n") }
func accessibilityID(rule, file string, line int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d", rule, file, line)))
	return "sha256:" + hex.EncodeToString(sum[:])
}
func accessibilityCandidate(rule, severity, file string, line int) map[string]any {
	return map[string]any{"id": accessibilityID(rule, file, line), "ruleId": rule, "severityHint": severity, "file": file, "line": line, "evidence": []any{map[string]any{"file": file, "line": line, "endLine": line}}}
}

func accessibilityScan(file, text string, findings *[]any, seen map[string]bool) {
	push := func(rule, severity string, offset int) {
		line := accessibilityLine(text, offset)
		row := accessibilityCandidate(rule, severity, file, line)
		id := row["id"].(string)
		if !seen[id] {
			seen[id] = true
			*findings = append(*findings, row)
		}
	}
	for _, r := range accessibilityTags(text, "img") {
		if !accessibilityHasAttr(text[r[0]:r[1]], "alt") {
			push("a11y.image-alt", "high", r[0])
		}
	}
	for _, offset := range accessibilityPositiveTabindex(text) {
		push("a11y.positive-tabindex", "high", offset)
	}
	for _, r := range accessibilityTags(text, "button") {
		open := text[r[0]:r[1]]
		if accessibilityHasAttr(open, "aria-label", "aria-labelledby", "title") {
			continue
		}
		lower := strings.ToLower(text)
		close := r[1]
		if i := strings.Index(lower[r[1]:], "</button>"); i >= 0 {
			close += i
		}
		visible := false
		for _, ch := range text[r[1]:close] {
			if !isUnicodeWhitespace(ch) && ch != '<' && ch != '>' {
				visible = true
				break
			}
		}
		if !visible {
			push("a11y.empty-button-name", "high", r[0])
		}
	}
	for _, tag := range []string{"div", "span"} {
		for _, r := range accessibilityTags(text, tag) {
			open := text[r[0]:r[1]]
			if (accessibilityHasAttr(open, "onclick", "@click", "v-on:click")) && !accessibilityHasAttr(open, "onkeydown", "onkeyup", "@keydown", "@keyup", "role", "tabindex") {
				push("a11y.pointer-only-handler", "medium", r[0])
			}
		}
	}
	for _, needle := range []string{"onmouseover", "onmouseenter", "@mouseover", "@mouseenter"} {
		for _, offset := range accessibilityOccurrences(text, needle) {
			start := strings.LastIndex(text[:offset], "<")
			end := offset + openTagEnd(text[offset:])
			if start < 0 || !accessibilityHasAttr(text[start:end], "onfocus", "@focus") {
				push("a11y.hover-without-focus", "medium", offset)
			}
		}
	}
	for _, needle := range []string{"autofocus", "autoFocus"} {
		for _, offset := range accessibilityOccurrences(text, needle) {
			push("a11y.autofocus", "medium", offset)
		}
	}
	lower := strings.ToLower(text)
	global := strings.Contains(lower, ":focus") && (strings.Contains(lower, "box-shadow:") || strings.Contains(lower, "border:") || (strings.Contains(lower, "outline:") && !strings.Contains(lower, "outline: none")))
	for _, needle := range []string{"outline-none", "outline: none", "outline:none", "outline: 0", "outline:0"} {
		for _, offset := range accessibilityOccurrences(text, needle) {
			lo, hi := offset-400, offset+400
			if lo < 0 {
				lo = 0
			}
			if hi > len(text) {
				hi = len(text)
			}
			window := text[lo:hi]
			wl := strings.ToLower(window)
			local := strings.Contains(wl, "focus:ring") || strings.Contains(wl, "focus:shadow") || strings.Contains(wl, "focus-visible:ring") || (strings.Contains(wl, "focus {") && strings.Contains(wl, "outline:") && !strings.Contains(wl, "outline: none"))
			if !global && !local {
				push("a11y.focus-outline-removed", "high", offset)
			}
		}
	}
	if accessibilityExtension(file) == "css" || accessibilityExtension(file) == "scss" || accessibilityExtension(file) == "sass" || accessibilityExtension(file) == "less" {
		if (strings.Contains(lower, "animation:") || strings.Contains(lower, "@keyframes")) && !strings.Contains(lower, "prefers-reduced-motion") {
			push("a11y.reduced-motion", "medium", 0)
		}
	}
}

func isUnicodeWhitespace(r rune) bool { return unicode.IsSpace(r) }

// RunAccessibilitySuite evaluates digest-bound source inventory using Rust's legacy accessibility rules.
func RunAccessibilitySuite(root string, inventory []byte, digest string) (map[string]any, error) {
	if err := verifyInventoryDigest(inventory, digest); err != nil {
		return nil, err
	}
	var inv inventoryDoc
	if err := json.Unmarshal(inventory, &inv); err != nil {
		return nil, err
	}
	findings, gaps, scanned := []any{}, []string{}, []string{}
	examined := 0
	seen := map[string]bool{}
	for _, entry := range inv.Entries {
		b, err := readSealedInput(root, entry, inventoryReadLimit)
		if err != nil || !utf8.Valid(b) {
			gaps = append(gaps, "accessibility-input-unverified:"+entry.Path)
			continue
		}
		examined++
		if suiteSample(entry.Path) || !accessibilitySource(entry.Path) || accessibilityNonDOM(entry.Path, string(b)) {
			continue
		}
		scanned = append(scanned, entry.Path)
		accessibilityScan(entry.Path, string(b), &findings, seen)
	}
	if len(inv.Entries) == 0 {
		gaps = append(gaps, "accessibility-denominator-zero")
	}
	status := "pass"
	if len(findings) > 0 {
		status = "fail"
	}
	return map[string]any{"schemaVersion": 1, "provider": "accessibility.internal-suite", "providerVersion": "1.0.0", "ownerProvider": "accessibility.internal-suite", "phase": "static-source", "role": "candidate-generator", "status": status, "complete": len(gaps) == 0, "applicable": len(scanned) > 0, "required": len(scanned) > 0, "coverage": map[string]any{"expectedFiles": len(inv.Entries), "scannedFiles": len(scanned), "scanned": scanned, "pathCount": examined, "examined": examined}, "candidates": findings, "findings": []any{}, "receipts": []any{}, "coverageGaps": gaps, "degradation": []any{}}, nil
}

// openTagEnd finds the '>' that closes an opening tag from inside it. One inside {...} belongs to an expression, such as
// the arrow of a JSX handler.
func openTagEnd(rest string) int {
	depth := 0
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '{':
			depth++
		case '}':
			depth--
		case '>':
			if depth <= 0 {
				return i
			}
		}
	}
	return 0
}
