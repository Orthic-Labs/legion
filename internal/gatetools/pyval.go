package gatetools

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Dynamic JSON values follow Python's json module: objects are
// map[string]any, arrays are []any and numbers are json.Number so integers
// stay distinct from floats.

// ParseJSON decodes one JSON document, keeping numbers as json.Number.
func ParseJSON(text string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("extra data after the JSON document")
		}
		return nil, err
	}
	return v, nil
}

// Truthy reports Python truthiness for a decoded JSON value.
func Truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case json.Number:
		f, err := t.Float64()
		return err != nil || f != 0
	case float64:
		return t != 0
	case int:
		return t != 0
	case int64:
		return t != 0
	case []any:
		return len(t) > 0
	case map[string]any:
		return len(t) > 0
	case []string:
		return len(t) > 0
	}
	return true
}

// IsInt is isinstance(x, int) and not a bool.
func IsInt(v any) bool {
	switch t := v.(type) {
	case int:
		return true
	case int64:
		return true
	case json.Number:
		return !strings.ContainsAny(string(t), ".eE")
	}
	return false
}

// IsNum is isinstance(x, (int, float)) and not a bool.
func IsNum(v any) bool {
	switch v.(type) {
	case int, int64, float64, json.Number:
		return true
	}
	return false
}

// Num returns a decoded number as float64.
func Num(v any) (float64, bool) {
	switch t := v.(type) {
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case float64:
		return t, true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	}
	return 0, false
}

// AsMap returns v as an object.
func AsMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}

// AsList returns v as an array.
func AsList(v any) ([]any, bool) {
	l, ok := v.([]any)
	return l, ok
}

// AsStr returns v as a string.
func AsStr(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

// IsStrList is isinstance(x, list) and every item a string.
func IsStrList(v any) bool {
	l, ok := v.([]any)
	if !ok {
		return false
	}
	for _, i := range l {
		if _, ok := i.(string); !ok {
			return false
		}
	}
	return true
}

// PyStr is str(v) for decoded values.
func PyStr(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case bool:
		if t {
			return "True"
		}
		return "False"
	case string:
		return t
	case json.Number:
		return string(t)
	}
	return fmt.Sprint(v)
}

// EncodeJSON renders v the way json.dumps does: sorted keys, ensure_ascii off,
// and when indent is positive that many spaces per level; compact separators
// are `,` and `:` when indent is zero and compact is set.
func EncodeJSON(v any, indent int, compact bool) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if indent > 0 {
		enc.SetIndent("", strings.Repeat(" ", indent))
	}
	if err := enc.Encode(v); err != nil {
		return ""
	}
	s := strings.TrimSuffix(buf.String(), "\n")
	s = strings.ReplaceAll(s, " ", ` `)
	s = strings.ReplaceAll(s, " ", ` `)
	if indent == 0 && !compact {
		return pySpaced(s)
	}
	return s
}

// pySpaced converts Go's compact encoding to json.dumps' default `, ` and `: `.
func pySpaced(s string) string {
	var sb strings.Builder
	inStr, esc := false, false
	for _, r := range s {
		sb.WriteRune(r)
		if inStr {
			if esc {
				esc = false
			} else if r == '\\' {
				esc = true
			} else if r == '"' {
				inStr = false
			}
			continue
		}
		switch r {
		case '"':
			inStr = true
		case ',', ':':
			sb.WriteRune(' ')
		}
	}
	return sb.String()
}

// CanonJSON is canon(): sorted keys, compact separators, no ASCII escaping.
func CanonJSON(v any) string { return EncodeJSON(v, 0, true) }

// MapKeys returns the keys of an object in order.
func MapKeys(m map[string]any) []string { return sortedKeys(m) }

// KeySet returns the keys of an object as a set.
func KeySet(m map[string]any) map[string]bool {
	out := make(map[string]bool, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}

// SetEqual compares two string sets.
func SetEqual(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

// SymDiff is the sorted symmetric difference of two string sets.
func SymDiff(a, b map[string]bool) []string {
	var out []string
	for k := range a {
		if !b[k] {
			out = append(out, k)
		}
	}
	for k := range b {
		if !a[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// DeepEqual compares decoded JSON values, numbers by value.
func DeepEqual(a, b any) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, v := range x {
			w, ok := y[k]
			if !ok || !DeepEqual(v, w) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !DeepEqual(x[i], y[i]) {
				return false
			}
		}
		return true
	}
	if IsNum(a) && IsNum(b) {
		f, _ := Num(a)
		g, _ := Num(b)
		return f == g
	}
	return a == b
}

// DeepCopy clones a decoded JSON value.
func DeepCopy(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, w := range x {
			out[k] = DeepCopy(w)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, w := range x {
			out[i] = DeepCopy(w)
		}
		return out
	}
	return v
}
