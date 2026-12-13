package repoctx

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Field is one key and value of an ordered JSON object.
type Field struct {
	Key   string
	Value any
}

// Object is an ordered JSON object, in Python dict insertion order.
type Object []Field

// PyJSON encodes v as Python's json.dumps(v) does: ", " and ": " separators,
// ensure_ascii escaping and no indentation. Values may be nil, bool, int,
// int64, float64, string, []string, []any or Object.
func PyJSON(v any) string {
	var b strings.Builder
	writePy(&b, v, -1, 0)
	return b.String()
}

// PyJSONIndent encodes v as Python's json.dumps(v, indent=n) does.
func PyJSONIndent(v any, n int) string {
	var b strings.Builder
	writePy(&b, v, n, 0)
	return b.String()
}

func writePy(b *strings.Builder, v any, indent, level int) {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if x {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case int:
		b.WriteString(strconv.Itoa(x))
	case int64:
		b.WriteString(strconv.FormatInt(x, 10))
	case float64:
		b.WriteString(pyFloat(x))
	case string:
		pyString(b, x)
	case []string:
		items := make([]any, len(x))
		for i, s := range x {
			items[i] = s
		}
		writePyList(b, items, indent, level)
	case []any:
		writePyList(b, x, indent, level)
	case Object:
		writePyObject(b, x, indent, level)
	default:
		pyString(b, fmt.Sprint(x))
	}
}

func writePyList(b *strings.Builder, items []any, indent, level int) {
	if len(items) == 0 {
		b.WriteString("[]")
		return
	}
	b.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			b.WriteString(pySep(indent))
		}
		newline(b, indent, level+1)
		writePy(b, item, indent, level+1)
	}
	newline(b, indent, level)
	b.WriteByte(']')
}

func writePyObject(b *strings.Builder, obj Object, indent, level int) {
	if len(obj) == 0 {
		b.WriteString("{}")
		return
	}
	b.WriteByte('{')
	for i, f := range obj {
		if i > 0 {
			b.WriteString(pySep(indent))
		}
		newline(b, indent, level+1)
		pyString(b, f.Key)
		b.WriteString(": ")
		writePy(b, f.Value, indent, level+1)
	}
	newline(b, indent, level)
	b.WriteByte('}')
}

// pySep is the item separator: ", " compact, "," when indenting.
func pySep(indent int) string {
	if indent >= 0 {
		return ","
	}
	return ", "
}

func newline(b *strings.Builder, indent, level int) {
	if indent < 0 {
		return
	}
	b.WriteByte('\n')
	b.WriteString(strings.Repeat(" ", indent*level))
}

// pyFloat formats a float the way Python's repr does for the values these
// tools emit: integral values keep ".0"; others use the shortest form.
func pyFloat(f float64) string {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	if f == math.Trunc(f) && math.Abs(f) < 1e16 {
		return strconv.FormatFloat(f, 'f', 1, 64)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// pyString writes s as a JSON string with ensure_ascii escaping.
func pyString(b *strings.Builder, s string) {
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
			if r < 0x20 || r > 0x7e {
				if r > 0xFFFF {
					hi, lo := utf16.EncodeRune(r)
					fmt.Fprintf(b, `\u%04x\u%04x`, hi, lo)
				} else {
					fmt.Fprintf(b, `\u%04x`, r)
				}
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}
