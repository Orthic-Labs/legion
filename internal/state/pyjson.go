package state

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// KV is one key of an OMap.
type KV struct {
	Key   string
	Value any
}

// OMap is a JSON object that keeps insertion order, like a Python dict. Use it
// where Python prints a dict without sort_keys.
type OMap []KV

// JSONStyle selects how PyJSON mirrors Python's json.dumps.
type JSONStyle struct {
	SortKeys    bool
	EnsureASCII bool
	// Indent is the per-level indent in spaces; zero prints one line.
	Indent int
	// Compact selects the separators (",", ":") instead of (", ", ": ").
	Compact bool
}

var (
	// CanonStyle matches json.dumps(obj, sort_keys=True, separators=(",", ":"), ensure_ascii=False).
	CanonStyle = JSONStyle{SortKeys: true, Compact: true}
	// DefaultStyle matches json.dumps(obj).
	DefaultStyle = JSONStyle{EnsureASCII: true}
	// SortedStyle matches json.dumps(obj, sort_keys=True).
	SortedStyle = JSONStyle{SortKeys: true, EnsureASCII: true}
	// NoASCIIStyle matches json.dumps(obj, ensure_ascii=False).
	NoASCIIStyle = JSONStyle{}
	// IndentSortedStyle matches json.dumps(obj, indent=2, sort_keys=True).
	IndentSortedStyle = JSONStyle{SortKeys: true, EnsureASCII: true, Indent: 2}
	// CompactStyle matches json.dumps(obj, separators=(",", ":")).
	CompactStyle = JSONStyle{EnsureASCII: true, Compact: true}
)

// Canon is the canonical JSON used for digests.
func Canon(v any) string { return PyJSON(v, CanonStyle) }

// SHA256Hex returns the lowercase SHA-256 of text.
func SHA256Hex(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// PyJSON encodes v the way Python's json.dumps does for the given style.
func PyJSON(v any, style JSONStyle) string {
	var b strings.Builder
	pyWrite(&b, v, style, 0)
	return b.String()
}

func pyIndent(b *strings.Builder, style JSONStyle, level int) {
	b.WriteByte('\n')
	b.WriteString(strings.Repeat(" ", style.Indent*level))
}

func pyWrite(b *strings.Builder, v any, style JSONStyle, level int) {
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
		return
	case bool:
		if t {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
		return
	case string:
		pyString(b, t, style.EnsureASCII)
		return
	case json.Number:
		b.WriteString(string(t))
		return
	case int:
		b.WriteString(strconv.FormatInt(int64(t), 10))
		return
	case int32:
		b.WriteString(strconv.FormatInt(int64(t), 10))
		return
	case int64:
		b.WriteString(strconv.FormatInt(t, 10))
		return
	case uint64:
		b.WriteString(strconv.FormatUint(t, 10))
		return
	case float64:
		b.WriteString(pyFloat(t))
		return
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		// Go maps have no order; sorting keeps the output deterministic. Use
		// OMap where Python's insertion order must be reproduced.
		sort.Strings(keys)
		kvs := make(OMap, 0, len(keys))
		for _, k := range keys {
			kvs = append(kvs, KV{k, t[k]})
		}
		pyObject(b, kvs, style, level)
		return
	case OMap:
		kvs := t
		if style.SortKeys {
			kvs = append(OMap(nil), t...)
			sort.SliceStable(kvs, func(i, j int) bool { return kvs[i].Key < kvs[j].Key })
		}
		pyObject(b, kvs, style, level)
		return
	case []any:
		pyArray(b, len(t), func(i int) any { return t[i] }, style, level)
		return
	case []string:
		pyArray(b, len(t), func(i int) any { return t[i] }, style, level)
		return
	case []int:
		pyArray(b, len(t), func(i int) any { return t[i] }, style, level)
		return
	case []int64:
		pyArray(b, len(t), func(i int) any { return t[i] }, style, level)
		return
	case []map[string]any:
		pyArray(b, len(t), func(i int) any { return t[i] }, style, level)
		return
	case map[string]string:
		generic := make(map[string]any, len(t))
		for k, val := range t {
			generic[k] = val
		}
		pyWrite(b, generic, style, level)
		return
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			b.WriteString("null")
			return
		}
		pyWrite(b, rv.Elem().Interface(), style, level)
		return
	}
	raw, err := json.Marshal(v)
	if err != nil {
		b.WriteString("null")
		return
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var generic any
	if dec.Decode(&generic) != nil {
		b.WriteString("null")
		return
	}
	pyWrite(b, generic, style, level)
}

func pyObject(b *strings.Builder, kvs OMap, style JSONStyle, level int) {
	if len(kvs) == 0 {
		b.WriteString("{}")
		return
	}
	itemSep, keySep := ", ", ": "
	if style.Compact {
		itemSep, keySep = ",", ":"
	} else if style.Indent > 0 {
		itemSep = ","
	}
	b.WriteByte('{')
	for i, kv := range kvs {
		if i > 0 {
			b.WriteString(itemSep)
		}
		if style.Indent > 0 {
			pyIndent(b, style, level+1)
		}
		pyString(b, kv.Key, style.EnsureASCII)
		b.WriteString(keySep)
		pyWrite(b, kv.Value, style, level+1)
	}
	if style.Indent > 0 {
		pyIndent(b, style, level)
	}
	b.WriteByte('}')
}

func pyArray(b *strings.Builder, n int, at func(int) any, style JSONStyle, level int) {
	if n == 0 {
		b.WriteString("[]")
		return
	}
	itemSep := ", "
	if style.Compact {
		itemSep = ","
	} else if style.Indent > 0 {
		itemSep = ","
	}
	b.WriteByte('[')
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(itemSep)
		}
		if style.Indent > 0 {
			pyIndent(b, style, level+1)
		}
		pyWrite(b, at(i), style, level+1)
	}
	if style.Indent > 0 {
		pyIndent(b, style, level)
	}
	b.WriteByte(']')
}

func pyString(b *strings.Builder, s string, ascii bool) {
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r == utf8.RuneError && size == 1 {
			r = 0xFFFD
		}
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r < 0x20:
			fmt.Fprintf(b, `\u%04x`, r)
		case r < 0x7f || (!ascii):
			b.WriteRune(r)
		case r == 0x7f:
			b.WriteRune(r)
		case r > 0xFFFF:
			r -= 0x10000
			fmt.Fprintf(b, `\u%04x\u%04x`, 0xD800+(r>>10), 0xDC00+(r&0x3FF))
		default:
			fmt.Fprintf(b, `\u%04x`, r)
		}
	}
	b.WriteByte('"')
}

func pyFloat(f float64) string {
	if math.IsNaN(f) {
		return "NaN"
	}
	if math.IsInf(f, 1) {
		return "Infinity"
	}
	if math.IsInf(f, -1) {
		return "-Infinity"
	}
	// Python's repr switches to exponent form below 1e-4 and from 1e16 up;
	// strconv's shortest 'g' switches at 1e21 only for 'f' widths, so decide
	// from the decimal exponent and print fixed digits otherwise.
	exp := strconv.FormatFloat(f, 'e', -1, 64)
	if at := strings.IndexByte(exp, 'e'); at >= 0 {
		if n, err := strconv.Atoi(exp[at+1:]); err == nil && (n < -4 || n >= 16) {
			return exp
		}
	}
	fixed := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.ContainsAny(fixed, ".") {
		fixed += ".0"
	}
	return fixed
}

// OMap helpers.

// Get returns the value of key.
func (o OMap) Get(key string) (any, bool) {
	for _, kv := range o {
		if kv.Key == key {
			return kv.Value, true
		}
	}
	return nil, false
}

// Set replaces the value of key in place or appends it, keeping order.
func (o OMap) Set(key string, value any) OMap {
	for i := range o {
		if o[i].Key == key {
			o[i].Value = value
			return o
		}
	}
	return append(o, KV{Key: key, Value: value})
}

// DecodeOrdered decodes JSON keeping object key order (objects become OMap)
// and integers exact (json.Number).
func DecodeOrdered(text string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	v, err := decodeOrderedValue(dec)
	if err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, fmt.Errorf("trailing data after JSON value")
	}
	return v, nil
}

func decodeOrderedValue(dec *json.Decoder) (any, error) {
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
		out := OMap{}
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyTok.(string)
			if !ok {
				return nil, fmt.Errorf("object key is not a string")
			}
			val, err := decodeOrderedValue(dec)
			if err != nil {
				return nil, err
			}
			out = out.Set(key, val)
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		return out, nil
	case '[':
		out := []any{}
		for dec.More() {
			val, err := decodeOrderedValue(dec)
			if err != nil {
				return nil, err
			}
			out = append(out, val)
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		return out, nil
	}
	return nil, fmt.Errorf("unexpected delimiter %v", delim)
}

// DecodeJSON decodes text into generic values with integers kept exact
// (json.Number) so that re-encoding does not turn 900 into 900.0.
func DecodeJSON(text string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, fmt.Errorf("trailing data after JSON value")
	}
	return out, nil
}
