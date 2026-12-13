package foundation

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// jsonNumber stands for any JSON number; the validator only ever checks that a
// value is not a string, list or object.
type jsonNumber struct{}

// jsonSyntaxError is json.JSONDecodeError: message, line, column and char
// offset, rendered as Python renders it.
type jsonSyntaxError struct {
	msg string
}

func (e *jsonSyntaxError) Error() string { return e.msg }

// jsonStop is the StopIteration the scanner raises for "Expecting value".
type jsonStop struct{ pos int }

type jsonParser struct {
	s []rune
}

func (p *jsonParser) fail(msg string, pos int) {
	lineno := 1
	last := -1
	for i := 0; i < pos && i < len(p.s); i++ {
		if p.s[i] == '\n' {
			lineno++
			last = i
		}
	}
	colno := pos - last
	if last < 0 {
		colno = pos + 1
	}
	panic(&jsonSyntaxError{msg: fmt.Sprintf("%s: line %d column %d (char %d)", msg, lineno, colno, pos)})
}

func isJSONSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' }

func (p *jsonParser) skipSpace(i int) int {
	for i < len(p.s) && isJSONSpace(p.s[i]) {
		i++
	}
	return i
}

func (p *jsonParser) has(i int, lit string) bool {
	r := []rune(lit)
	if i+len(r) > len(p.s) {
		return false
	}
	for k, c := range r {
		if p.s[i+k] != c {
			return false
		}
	}
	return true
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

// value is scan_once: the value starting at i and the index after it.
func (p *jsonParser) value(i int) (any, int) {
	n := len(p.s)
	if i >= n {
		panic(jsonStop{pos: i})
	}
	switch c := p.s[i]; {
	case c == '"':
		return p.str(i + 1)
	case c == '{':
		return p.object(i + 1)
	case c == '[':
		return p.array(i + 1)
	case c == 'n' && i+3 < n && p.has(i, "null"):
		return nil, i + 4
	case c == 't' && i+3 < n && p.has(i, "true"):
		return true, i + 4
	case c == 'f' && i+4 < n && p.has(i, "false"):
		return false, i + 5
	case c == 'N' && i+2 < n && p.has(i, "NaN"):
		return jsonNumber{}, i + 3
	case c == 'I' && i+7 < n && p.has(i, "Infinity"):
		return jsonNumber{}, i + 8
	case c == '-' && i+8 < n && p.has(i, "-Infinity"):
		return jsonNumber{}, i + 9
	}
	return p.number(i)
}

// number is the C scanner's _match_number_unicode.
func (p *jsonParser) number(start int) (any, int) {
	n := len(p.s)
	end := n - 1
	i := start
	if p.s[i] == '-' {
		i++
		if i > end {
			panic(jsonStop{pos: start})
		}
	}
	switch {
	case p.s[i] >= '1' && p.s[i] <= '9':
		i++
		for i <= end && isDigit(p.s[i]) {
			i++
		}
	case p.s[i] == '0':
		i++
	default:
		panic(jsonStop{pos: start})
	}
	if i < end && p.s[i] == '.' && isDigit(p.s[i+1]) {
		i++
		for i <= end && isDigit(p.s[i]) {
			i++
		}
	}
	if i < end && (p.s[i] == 'e' || p.s[i] == 'E') {
		eStart := i
		i++
		if i < end && (p.s[i] == '-' || p.s[i] == '+') {
			i++
		}
		digitsFrom := i
		for i <= end && isDigit(p.s[i]) {
			i++
		}
		if i == digitsFrom {
			i = eStart
		}
	}
	return jsonNumber{}, i
}

func hexValue(r rune) (int, bool) {
	switch {
	case r >= '0' && r <= '9':
		return int(r - '0'), true
	case r >= 'a' && r <= 'f':
		return int(r-'a') + 10, true
	case r >= 'A' && r <= 'F':
		return int(r-'A') + 10, true
	}
	return 0, false
}

// str is scanstring_unicode: the string whose opening quote precedes end.
func (p *jsonParser) str(end int) (any, int) {
	n := len(p.s)
	begin := end - 1
	var out []rune
	for {
		if end >= n {
			p.fail("Unterminated string starting at", begin)
		}
		next := end
		var c rune
		for ; next < n; next++ {
			c = p.s[next]
			if c == '"' || c == '\\' {
				break
			}
			if c <= 0x1f {
				p.fail("Invalid control character at", next)
			}
		}
		if next >= n || (c != '"' && c != '\\') {
			p.fail("Unterminated string starting at", begin)
		}
		out = append(out, p.s[end:next]...)
		if c == '"' {
			return string(out), next + 1
		}
		next++
		if next == n {
			p.fail("Unterminated string starting at", begin)
		}
		c = p.s[next]
		if c != 'u' {
			end = next + 1
			switch c {
			case '"', '\\', '/':
			case 'b':
				c = '\b'
			case 'f':
				c = '\f'
			case 'n':
				c = '\n'
			case 'r':
				c = '\r'
			case 't':
				c = '\t'
			default:
				p.fail("Invalid \\escape", end-2)
			}
			out = append(out, c)
			continue
		}
		next++
		end = next + 4
		if end >= n {
			p.fail("Invalid \\uXXXX escape", next-1)
		}
		code := 0
		for ; next < end; next++ {
			d, ok := hexValue(p.s[next])
			if !ok {
				p.fail("Invalid \\uXXXX escape", end-5)
			}
			code = code<<4 | d
		}
		if code >= 0xd800 && code <= 0xdbff && end+6 < n && p.s[next] == '\\' && p.s[next+1] == 'u' {
			next += 2
			end += 6
			code2 := 0
			for ; next < end; next++ {
				d, ok := hexValue(p.s[next])
				if !ok {
					p.fail("Invalid \\uXXXX escape", end-5)
				}
				code2 = code2<<4 | d
			}
			if code2 >= 0xdc00 && code2 <= 0xdfff {
				code = 0x10000 + (code-0xd800)<<10 + (code2 - 0xdc00)
			} else {
				end -= 6
			}
		}
		if code >= 0xd800 && code <= 0xdfff {
			out = append(out, utf8.RuneError)
		} else {
			out = append(out, rune(code))
		}
	}
}

func (p *jsonParser) object(i int) (any, int) {
	n := len(p.s)
	obj := map[string]any{}
	i = p.skipSpace(i)
	if i >= n || p.s[i] != '}' {
		for {
			if i >= n || p.s[i] != '"' {
				p.fail("Expecting property name enclosed in double quotes", i)
			}
			keyValue, next := p.str(i + 1)
			key := keyValue.(string)
			i = p.skipSpace(next)
			if i >= n || p.s[i] != ':' {
				p.fail("Expecting ':' delimiter", i)
			}
			i = p.skipSpace(i + 1)
			val, next := p.value(i)
			obj[key] = val
			i = p.skipSpace(next)
			if i < n && p.s[i] == '}' {
				break
			}
			if i >= n || p.s[i] != ',' {
				p.fail("Expecting ',' delimiter", i)
			}
			i = p.skipSpace(i + 1)
		}
	}
	return obj, i + 1
}

func (p *jsonParser) array(i int) (any, int) {
	n := len(p.s)
	list := []any{}
	i = p.skipSpace(i)
	if i >= n || p.s[i] != ']' {
		for {
			val, next := p.value(i)
			list = append(list, val)
			i = p.skipSpace(next)
			if i < n && p.s[i] == ']' {
				break
			}
			if i >= n || p.s[i] != ',' {
				p.fail("Expecting ',' delimiter", i)
			}
			i = p.skipSpace(i + 1)
		}
	}
	return list, i + 1
}

// parseJSON is json.loads: it returns the decoded value or the
// JSONDecodeError text. Objects are map[string]any, arrays []any, strings
// string, null nil, booleans bool and every number a jsonNumber.
func parseJSON(text string) (result any, err error) {
	p := &jsonParser{s: []rune(text)}
	defer func() {
		switch r := recover().(type) {
		case nil:
		case *jsonSyntaxError:
			result, err = nil, r
		case jsonStop:
			func() {
				defer func() {
					if inner, ok := recover().(*jsonSyntaxError); ok {
						result, err = nil, inner
					}
				}()
				p.fail("Expecting value", r.pos)
			}()
		default:
			panic(r)
		}
	}()
	if strings.HasPrefix(text, "\xef\xbb\xbf") {
		p.fail("Unexpected UTF-8 BOM (decode using utf-8-sig)", 0)
	}
	i := p.skipSpace(0)
	value, end := p.value(i)
	end = p.skipSpace(end)
	if end != len(p.s) {
		p.fail("Extra data", end)
	}
	return value, nil
}

// jsonString quotes s as json.dumps(s, ensure_ascii=False) does.
func jsonString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 0x20 {
				b.WriteString(`\u` + fmt.Sprintf("%04x", r))
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func jsonUint(v uint64) string { return strconv.FormatUint(v, 10) }
