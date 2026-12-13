package gatetools

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// OMap is an insertion-ordered JSON object, matching a Python dict when the
// generators render files with json.dumps and no sort_keys.
type OMap struct {
	keys []string
	vals map[string]any
}

// NewOMap builds an ordered object from alternating key and value arguments.
func NewOMap(kv ...any) *OMap {
	m := &OMap{vals: map[string]any{}}
	for i := 0; i+1 < len(kv); i += 2 {
		m.Set(kv[i].(string), kv[i+1])
	}
	return m
}

// Set assigns a key, keeping its first position when it already exists.
func (m *OMap) Set(k string, v any) {
	if _, ok := m.vals[k]; !ok {
		m.keys = append(m.keys, k)
	}
	m.vals[k] = v
}

// Get returns the value of a key.
func (m *OMap) Get(k string) (any, bool) {
	v, ok := m.vals[k]
	return v, ok
}

// Str returns a string value or "".
func (m *OMap) Str(k string) string {
	s, _ := m.vals[k].(string)
	return s
}

// Keys returns the keys in insertion order.
func (m *OMap) Keys() []string { return append([]string{}, m.keys...) }

// Len is the number of keys.
func (m *OMap) Len() int { return len(m.keys) }

// ParseOrdered decodes JSON keeping object key order and numbers as json.Number.
func ParseOrdered(text string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	v, err := parseOrderedValue(dec)
	if err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, fmt.Errorf("extra data after the JSON document")
	}
	return v, nil
}

func parseOrderedValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	delim, isDelim := tok.(json.Delim)
	if !isDelim {
		return tok, nil
	}
	switch delim {
	case '{':
		m := NewOMap()
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, err
			}
			key, _ := kt.(string)
			v, err := parseOrderedValue(dec)
			if err != nil {
				return nil, err
			}
			m.Set(key, v)
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		return m, nil
	case '[':
		list := []any{}
		for dec.More() {
			v, err := parseOrderedValue(dec)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		return list, nil
	}
	return nil, fmt.Errorf("unexpected delimiter %v", delim)
}

func jsonString(s string) string {
	var sb strings.Builder
	sb.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			sb.WriteString(`\"`)
		case '\\':
			sb.WriteString(`\\`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\t':
			sb.WriteString(`\t`)
		case '\b':
			sb.WriteString(`\b`)
		case '\f':
			sb.WriteString(`\f`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&sb, `\u%04x`, r)
			} else if r == utf8.RuneError {
				sb.WriteRune(r)
			} else {
				sb.WriteRune(r)
			}
		}
	}
	sb.WriteByte('"')
	return sb.String()
}

// JSONString renders s as json.dumps(s, ensure_ascii=False) does.
func JSONString(s string) string { return jsonString(s) }

// DumpIndent renders v as json.dumps(v, indent=indent, ensure_ascii=False)
// does, with insertion-ordered objects.
func DumpIndent(v any, indent int) string {
	var sb strings.Builder
	dumpValue(&sb, v, indent, 0)
	return sb.String()
}

func dumpValue(sb *strings.Builder, v any, indent, level int) {
	pad := func(n int) string { return "\n" + strings.Repeat(" ", indent*n) }
	switch t := v.(type) {
	case nil:
		sb.WriteString("null")
	case bool:
		if t {
			sb.WriteString("true")
		} else {
			sb.WriteString("false")
		}
	case string:
		sb.WriteString(jsonString(t))
	case int:
		sb.WriteString(strconv.Itoa(t))
	case int64:
		sb.WriteString(strconv.FormatInt(t, 10))
	case json.Number:
		sb.WriteString(string(t))
	case float64:
		sb.WriteString(strconv.FormatFloat(t, 'g', -1, 64))
	case []string:
		items := make([]any, len(t))
		for i, s := range t {
			items[i] = s
		}
		dumpValue(sb, items, indent, level)
	case []any:
		if len(t) == 0 {
			sb.WriteString("[]")
			return
		}
		sb.WriteString("[")
		for i, item := range t {
			if i > 0 {
				sb.WriteString(",")
			}
			sb.WriteString(pad(level + 1))
			dumpValue(sb, item, indent, level+1)
		}
		sb.WriteString(pad(level))
		sb.WriteString("]")
	case *OMap:
		if t.Len() == 0 {
			sb.WriteString("{}")
			return
		}
		sb.WriteString("{")
		for i, k := range t.keys {
			if i > 0 {
				sb.WriteString(",")
			}
			sb.WriteString(pad(level + 1))
			sb.WriteString(jsonString(k))
			sb.WriteString(": ")
			dumpValue(sb, t.vals[k], indent, level+1)
		}
		sb.WriteString(pad(level))
		sb.WriteString("}")
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		m := NewOMap()
		for _, k := range keys {
			m.Set(k, t[k])
		}
		dumpValue(sb, m, indent, level)
	default:
		sb.WriteString(jsonString(fmt.Sprint(v)))
	}
}

// PyRepr renders a value the way Python's repr does for the shapes the
// generators print in error messages.
func PyRepr(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case bool:
		if t {
			return "True"
		}
		return "False"
	case string:
		quote := "'"
		if strings.Contains(t, "'") && !strings.Contains(t, `"`) {
			quote = `"`
		}
		var sb strings.Builder
		sb.WriteString(quote)
		for _, r := range t {
			switch {
			case r == '\\':
				sb.WriteString(`\\`)
			case string(r) == quote:
				sb.WriteString(`\` + quote)
			case r == '\n':
				sb.WriteString(`\n`)
			case r == '\r':
				sb.WriteString(`\r`)
			case r == '\t':
				sb.WriteString(`\t`)
			case r < 0x20 || r == 0x7f:
				fmt.Fprintf(&sb, `\x%02x`, r)
			default:
				sb.WriteRune(r)
			}
		}
		sb.WriteString(quote)
		return sb.String()
	case json.Number:
		return string(t)
	case []any:
		parts := make([]string, len(t))
		for i, x := range t {
			parts[i] = PyRepr(x)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case []string:
		parts := make([]string, len(t))
		for i, x := range t {
			parts[i] = PyRepr(x)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = PyRepr(k) + ": " + PyRepr(t[k])
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case *OMap:
		parts := make([]string, len(t.keys))
		for i, k := range t.keys {
			parts[i] = PyRepr(k) + ": " + PyRepr(t.vals[k])
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return fmt.Sprint(v)
}
