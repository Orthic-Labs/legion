package cognition

import "strings"

type tomlEntry struct{ section, key, value string }

func stripTomlComment(s string) string {
	var q byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == '\\' && q == '"' {
				i++
			} else if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '#':
			return s[:i]
		}
	}
	return s
}

func bracketDepth(s string) int {
	var q byte
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == '\\' && q == '"' {
				i++
			} else if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			depth--
		}
	}
	return depth
}

func indexOutsideQuotes(s string, want byte) int {
	var q byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == '\\' && q == '"' {
				i++
			} else if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == want:
			return i
		}
	}
	return -1
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

func splitTop(s string, sep byte) []string {
	var parts []string
	var q byte
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == '\\' && q == '"' {
				i++
			} else if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			depth--
		case c == sep && depth == 0:
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

func parseInlineTable(v string) map[string]string {
	v = strings.TrimSpace(v)
	if !strings.HasPrefix(v, "{") {
		return nil
	}
	inner := strings.TrimSpace(strings.TrimSuffix(v[1:], "}"))
	m := map[string]string{}
	for _, part := range splitTop(inner, ',') {
		eq := indexOutsideQuotes(part, '=')
		if eq < 0 {
			continue
		}
		m[unquote(part[:eq])] = unquote(part[eq+1:])
	}
	return m
}

func parseStringArray(v string) []string {
	v = strings.TrimSpace(v)
	if !strings.HasPrefix(v, "[") {
		return nil
	}
	inner := strings.TrimSuffix(v[1:], "]")
	var out []string
	for _, part := range splitTop(inner, ',') {
		if s := unquote(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func parseTOML(data string) []tomlEntry {
	var out []tomlEntry
	section := ""
	lines := strings.Split(data, "\n")
	clean := func(i int) string {
		return strings.TrimSpace(stripTomlComment(strings.TrimRight(lines[i], "\r")))
	}
	for i := 0; i < len(lines); i++ {
		line := clean(i)
		if line == "" {
			continue
		}
		if line[0] == '[' {
			section = strings.TrimSpace(strings.Trim(line, "[]"))
			continue
		}
		eq := indexOutsideQuotes(line, '=')
		if eq < 0 {
			continue
		}
		key := unquote(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if strings.HasPrefix(val, `"""`) || strings.HasPrefix(val, "'''") {
			delim := val[:3]
			if !strings.Contains(val[3:], delim) {
				for i++; i < len(lines) && !strings.Contains(lines[i], delim); i++ {
				}
			}
			out = append(out, tomlEntry{section, key, ""})
			continue
		}
		for bracketDepth(val) > 0 && i+1 < len(lines) {
			i++
			val += " " + clean(i)
		}
		out = append(out, tomlEntry{section, key, val})
	}
	return out
}
