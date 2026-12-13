package repoctx

import (
	"regexp"
	"strings"
)

// DefaultIgnore is repo.DEFAULT_IGNORE, used when verify.ignore is not a list.
var DefaultIgnore = []string{
	"*.md", "*.rst", "docs/**", "LICENSE*", "CHANGELOG*", ".coverage", ".coverage.*", "*.log",
	"node_modules/**", "dist/**", "build/**", "target/**", "coverage/**", "**/__pycache__/**", "*.pyc",
}

// IgnoreList is repo.ignore_list: the configured patterns when a list is set
// (configured non-nil, even when empty), otherwise DefaultIgnore.
func IgnoreList(configured []string) []string {
	if configured != nil {
		return configured
	}
	return DefaultIgnore
}

var globCache = map[string]*regexp.Regexp{}

func hasRunesAt(r []rune, i int, lit string) bool {
	l := []rune(lit)
	if i < 0 || i+len(l) > len(r) {
		return false
	}
	for k, c := range l {
		if r[i+k] != c {
			return false
		}
	}
	return true
}

func indexRuneFrom(r []rune, c rune, from int) int {
	if from < 0 {
		from = 0
	}
	for i := from; i < len(r); i++ {
		if r[i] == c {
			return i
		}
	}
	return -1
}

// globRegex translates a pattern as repo._glob_regex does. It returns nil when
// the translated pattern is not a valid regular expression, which never matches.
func globRegex(pat string) *regexp.Regexp {
	rs := []rune(pat)
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(rs); {
		switch {
		case hasRunesAt(rs, i, "**/"):
			b.WriteString("(?:.*/)?")
			i += 3
		case hasRunesAt(rs, i, "/**") && i+3 == len(rs):
			b.WriteString("(?:/.*)?")
			i += 3
		case hasRunesAt(rs, i, "**"):
			b.WriteString(".*")
			i += 2
		case rs[i] == '*':
			b.WriteString("[^/]*")
			i++
		case rs[i] == '?':
			b.WriteString("[^/]")
			i++
		case rs[i] == '[' && indexRuneFrom(rs, ']', i+2) >= 0:
			j := indexRuneFrom(rs, ']', i+2)
			b.WriteString(string(rs[i : j+1]))
			i = j + 1
		default:
			b.WriteString(regexp.QuoteMeta(string(rs[i])))
			i++
		}
	}
	b.WriteString("$")
	rx, err := regexp.Compile(b.String())
	if err != nil {
		return nil
	}
	return rx
}

// GlobMatch reports whether path matches the glob pat (repo.glob_match). A
// pattern without a slash also matches the final path component.
func GlobMatch(path, pat string) bool {
	p, pattern := Slash(path), Slash(pat)
	rx, ok := globCache[pattern]
	if !ok {
		rx = globRegex(pattern)
		globCache[pattern] = rx
	}
	if rx != nil && rx.MatchString(p) {
		return true
	}
	if !strings.Contains(pattern, "/") {
		base := p
		if i := strings.LastIndex(p, "/"); i >= 0 {
			base = p[i+1:]
		}
		return rx != nil && rx.MatchString(base)
	}
	return false
}

// Ignored reports whether path matches any pattern (repo.ignored).
func Ignored(path string, patterns []string) bool {
	for _, pat := range patterns {
		if GlobMatch(path, pat) {
			return true
		}
	}
	return false
}
