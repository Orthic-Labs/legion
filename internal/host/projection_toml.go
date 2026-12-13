// Adapted from RightKit qa/go/owner/toml.go at a27804de4ea765ad1d92591c33eb83a443fcbf5b.
// Keep the installed reader independent of workspace paths and toolchains.
package host

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// parseRegistrationTOML is a minimal strict TOML reader for supported registration documents (standard
// library only). It accepts comments, [table] and [[array.of.tables]] headers with dotted and
// quoted names, key = value with dotted keys, basic and literal one-line strings, integers,
// floats, booleans, arrays (multi-line, comments and a trailing comma allowed) and one-line inline
// tables. It refuses anything else with a line-numbered error: multi-line strings, date-times,
// duplicate keys, a redefined table, a key that is both a table and a value, trailing text after
// a value, and bad escapes. Values come back as string, int64, float64, bool, []any and
// map[string]any (an array of tables is a []any of map[string]any).
func parseRegistrationTOML(text string) (map[string]any, error) {
	text = strings.TrimPrefix(text, "\ufeff")
	p := &tomlParser{s: text, line: 1}
	root := map[string]any{}
	p.root = root
	p.cur = root
	p.defined = map[string]bool{}
	if err := p.document(); err != nil {
		return nil, fmt.Errorf("TOML line %d: %w", p.line, err)
	}
	return root, nil
}

type tomlParser struct {
	depth   int
	s       string
	i       int
	line    int
	root    map[string]any
	cur     map[string]any
	curPath string
	defined map[string]bool // explicit [table] headers, by joined path
}

func (p *tomlParser) eof() bool { return p.i >= len(p.s) }

func (p *tomlParser) peek() byte {
	if p.eof() {
		return 0
	}
	return p.s[p.i]
}

// skipInline skips spaces and tabs only.
func (p *tomlParser) skipInline() {
	for !p.eof() && (p.s[p.i] == ' ' || p.s[p.i] == '\t') {
		p.i++
	}
}

// skipComment skips a # comment to the end of the line (not the newline).
func (p *tomlParser) skipComment() error {
	if p.peek() != '#' {
		return nil
	}
	for !p.eof() && p.s[p.i] != '\n' {
		c := p.s[p.i]
		if c < 0x20 && c != '\t' && c != '\r' || c == 0x7f {
			return fmt.Errorf("control character in a comment")
		}
		p.i++
	}
	return nil
}

// endOfLine consumes spaces, an optional comment and the newline (or end of input).
func (p *tomlParser) endOfLine() error {
	p.skipInline()
	if err := p.skipComment(); err != nil {
		return err
	}
	if p.eof() {
		return nil
	}
	if p.s[p.i] == '\r' && p.i+1 < len(p.s) && p.s[p.i+1] == '\n' {
		p.i++
	}
	if p.s[p.i] != '\n' {
		return fmt.Errorf("unexpected %q after the value", string(p.s[p.i]))
	}
	p.i++
	p.line++
	return nil
}

// skipSpace skips whitespace, newlines and comments (inside arrays).
func (p *tomlParser) skipSpace() error {
	for !p.eof() {
		switch p.s[p.i] {
		case ' ', '\t', '\r':
			p.i++
		case '\n':
			p.i++
			p.line++
		case '#':
			if err := p.skipComment(); err != nil {
				return err
			}
		default:
			return nil
		}
	}
	return nil
}

func (p *tomlParser) document() error {
	for {
		if err := p.skipSpace(); err != nil {
			return err
		}
		if p.eof() {
			return nil
		}
		if p.peek() == '[' {
			if err := p.header(); err != nil {
				return err
			}
		} else {
			if err := p.keyValue(p.cur, p.curPath); err != nil {
				return err
			}
		}
		if err := p.endOfLine(); err != nil {
			return err
		}
	}
}

func (p *tomlParser) header() error {
	array := strings.HasPrefix(p.s[p.i:], "[[")
	if array {
		p.i += 2
	} else {
		p.i++
	}
	p.skipInline()
	path, err := p.keyPath()
	if err != nil {
		return err
	}
	p.skipInline()
	closer := "]"
	if array {
		closer = "]]"
	}
	if !strings.HasPrefix(p.s[p.i:], closer) {
		return fmt.Errorf("a table header must end with %s", closer)
	}
	p.i += len(closer)
	cur := p.root
	joined := ""
	for n, part := range path {
		joined += "\x00" + part
		last := n == len(path)-1
		existing, ok := cur[part]
		switch {
		case !ok && !last:
			m := map[string]any{}
			cur[part] = m
			cur = m
		case !ok && last && array:
			m := map[string]any{}
			cur[part] = []any{m}
			cur = m
			delete(p.defined, joined+"\x01")
		case !ok && last:
			m := map[string]any{}
			cur[part] = m
			p.defined[joined] = true
			cur = m
		default:
			switch v := existing.(type) {
			case map[string]any:
				if last {
					if array {
						return fmt.Errorf("%q is already a table, not an array of tables", strings.Join(path, "."))
					}
					if p.defined[joined] {
						return fmt.Errorf("the table [%s] is defined twice", strings.Join(path, "."))
					}
					p.defined[joined] = true
				}
				cur = v
			case []any:
				if len(v) == 0 {
					return fmt.Errorf("%q is an empty array", strings.Join(path, "."))
				}
				last0, isTable := v[len(v)-1].(map[string]any)
				if !isTable {
					return fmt.Errorf("%q is an array of values, not of tables", strings.Join(path, "."))
				}
				if last {
					if !array {
						return fmt.Errorf("%q is an array of tables; use [[%s]]", strings.Join(path, "."), strings.Join(path, "."))
					}
					m := map[string]any{}
					cur[part] = append(v, m)
					cur = m
					// A new element starts with no explicitly defined sub-tables.
					for k := range p.defined {
						if strings.HasPrefix(k, joined+"\x00") {
							delete(p.defined, k)
						}
					}
				} else {
					cur = last0
				}
			default:
				return fmt.Errorf("%q is already a value", strings.Join(path, "."))
			}
		}
	}
	p.cur = cur
	p.curPath = joined
	return nil
}

// keyPath reads a dotted key: bare (A-Za-z0-9_-) or quoted parts.
func (p *tomlParser) keyPath() ([]string, error) {
	var parts []string
	for {
		p.skipInline()
		part, err := p.keyPart()
		if err != nil {
			return nil, err
		}
		parts = append(parts, part)
		p.skipInline()
		if p.peek() == '.' {
			p.i++
			continue
		}
		return parts, nil
	}
}

func (p *tomlParser) keyPart() (string, error) {
	switch p.peek() {
	case '"':
		return p.basicString()
	case '\'':
		return p.literalString()
	}
	start := p.i
	for !p.eof() {
		c := p.s[p.i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' {
			p.i++
			continue
		}
		break
	}
	if p.i == start {
		return "", fmt.Errorf("expected a key")
	}
	return p.s[start:p.i], nil
}

func (p *tomlParser) keyValue(table map[string]any, tablePath string) error {
	path, err := p.keyPath()
	if err != nil {
		return err
	}
	p.skipInline()
	if p.peek() != '=' {
		return fmt.Errorf("expected = after the key %q", strings.Join(path, "."))
	}
	p.i++
	p.skipInline()
	val, err := p.value()
	if err != nil {
		return err
	}
	cur := table
	for n, part := range path[:len(path)-1] {
		next, ok := cur[part]
		if !ok {
			m := map[string]any{}
			cur[part] = m
			cur = m
			continue
		}
		m, isMap := next.(map[string]any)
		if !isMap {
			return fmt.Errorf("the key %q is already a value", strings.Join(path[:n+1], "."))
		}
		cur = m
	}
	key := path[len(path)-1]
	if _, dup := cur[key]; dup {
		return fmt.Errorf("the key %q is defined twice", strings.Join(path, "."))
	}
	cur[key] = val
	_ = tablePath
	return nil
}

func (p *tomlParser) value() (any, error) {
	if p.depth >= 128 {
		return nil, fmt.Errorf("TOML nesting limit exceeded")
	}
	p.depth++
	defer func() { p.depth-- }()

	if p.eof() {
		return nil, fmt.Errorf("expected a value")
	}
	switch c := p.peek(); {
	case c == '"':
		if strings.HasPrefix(p.s[p.i:], `"""`) {
			return nil, fmt.Errorf("multi-line strings are not supported")
		}
		return p.basicString()
	case c == '\'':
		if strings.HasPrefix(p.s[p.i:], `'''`) {
			return nil, fmt.Errorf("multi-line strings are not supported")
		}
		return p.literalString()
	case c == '[':
		return p.array()
	case c == '{':
		return p.inlineTable()
	}
	start := p.i
	for !p.eof() {
		c := p.s[p.i]
		if c == ',' || c == ']' || c == '}' || c == '#' || c == '\n' || c == '\r' || c == ' ' || c == '\t' {
			break
		}
		p.i++
	}
	word := p.s[start:p.i]
	switch word {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "":
		return nil, fmt.Errorf("expected a value")
	}
	return parseTOMLNumber(word)
}

func parseTOMLNumber(word string) (any, error) {
	if strings.Contains(word, "__") || strings.HasPrefix(word, "_") || strings.HasSuffix(word, "_") {
		return nil, fmt.Errorf("bad number %q", word)
	}
	clean := strings.ReplaceAll(word, "_", "")
	if clean == "" || !(clean[0] == '+' || clean[0] == '-' || clean[0] >= '0' && clean[0] <= '9') {
		return nil, fmt.Errorf("unsupported value %q (strings are quoted; dates are not supported)", word)
	}
	if strings.ContainsAny(clean, ":TZ") || strings.Count(clean, "-") > 1 && !strings.ContainsAny(clean, "eE") {
		return nil, fmt.Errorf("date-times are not supported: %q", word)
	}
	digits := strings.TrimLeft(clean, "+-")
	if len(digits) > 1 && digits[0] == '0' && digits[1] >= '0' && digits[1] <= '9' {
		return nil, fmt.Errorf("integers cannot have leading zeros: %q", word)
	}
	if strings.ContainsAny(clean, ".eE") && !strings.HasPrefix(digits, "0x") {
		f, err := strconv.ParseFloat(clean, 64)
		if err != nil {
			return nil, fmt.Errorf("bad float %q", word)
		}
		return f, nil
	}
	n, err := strconv.ParseInt(clean, 0, 64)
	if err != nil {
		return nil, fmt.Errorf("bad integer %q", word)
	}
	return n, nil
}

func (p *tomlParser) array() (any, error) {
	p.i++ // [
	out := []any{}
	for {
		if err := p.skipSpace(); err != nil {
			return nil, err
		}
		if p.eof() {
			return nil, fmt.Errorf("unterminated array")
		}
		if p.peek() == ']' {
			p.i++
			return out, nil
		}
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		if err := p.skipSpace(); err != nil {
			return nil, err
		}
		if p.eof() {
			return nil, fmt.Errorf("unterminated array")
		}
		switch p.peek() {
		case ',':
			p.i++
		case ']':
		default:
			return nil, fmt.Errorf("expected , or ] in an array")
		}
	}
}

func (p *tomlParser) inlineTable() (any, error) {
	p.i++ // {
	out := map[string]any{}
	p.skipInline()
	if p.peek() == '}' {
		p.i++
		return out, nil
	}
	for {
		p.skipInline()
		if err := p.keyValue(out, ""); err != nil {
			return nil, err
		}
		p.skipInline()
		switch p.peek() {
		case ',':
			p.i++
			p.skipInline()
			if p.peek() == '}' {
				return nil, fmt.Errorf("an inline table cannot have a trailing comma")
			}
		case '}':
			p.i++
			return out, nil
		default:
			return nil, fmt.Errorf("expected , or } in an inline table (inline tables stay on one line)")
		}
	}
}

func (p *tomlParser) literalString() (string, error) {
	p.i++ // '
	start := p.i
	for !p.eof() && p.s[p.i] != '\'' {
		if p.s[p.i] == '\n' {
			return "", fmt.Errorf("unterminated string")
		}
		p.i++
	}
	if p.eof() {
		return "", fmt.Errorf("unterminated string")
	}
	s := p.s[start:p.i]
	p.i++
	return s, nil
}

func (p *tomlParser) basicString() (string, error) {
	p.i++ // "
	var b strings.Builder
	for {
		if p.eof() {
			return "", fmt.Errorf("unterminated string")
		}
		c := p.s[p.i]
		switch {
		case c == '"':
			p.i++
			return b.String(), nil
		case c == '\n':
			return "", fmt.Errorf("unterminated string")
		case c == '\\':
			p.i++
			if p.eof() {
				return "", fmt.Errorf("unterminated string")
			}
			e := p.s[p.i]
			p.i++
			switch e {
			case 'b':
				b.WriteByte('\b')
			case 't':
				b.WriteByte('\t')
			case 'n':
				b.WriteByte('\n')
			case 'f':
				b.WriteByte('\f')
			case 'r':
				b.WriteByte('\r')
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			case 'u', 'U':
				width := 4
				if e == 'U' {
					width = 8
				}
				if p.i+width > len(p.s) {
					return "", fmt.Errorf("bad unicode escape")
				}
				n, err := strconv.ParseUint(p.s[p.i:p.i+width], 16, 32)
				if err != nil || !utf8.ValidRune(rune(n)) {
					return "", fmt.Errorf("bad unicode escape")
				}
				b.WriteRune(rune(n))
				p.i += width
			default:
				return "", fmt.Errorf("bad escape \\%c in a string", e)
			}
		case c < 0x20 && c != '\t' || c == 0x7f:
			return "", fmt.Errorf("control character in a string")
		default:
			b.WriteByte(c)
			p.i++
		}
	}
}
