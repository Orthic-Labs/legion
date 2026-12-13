// Package pyjson reads and writes JSON the way Python's json module does. The
// decision cache key and the council request digest are hashes of Python's
// json.dumps output, and the council record checks list defects in the order
// Python walks a dict, so both need a parser that keeps key order and an
// encoder that matches Python byte for byte.
package pyjson

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Object is a JSON object that keeps the insertion order of its keys, as a
// Python dict does. A key that is set again keeps its first position.
type Object struct {
	keys []string
	vals map[string]any
}

// NewObject returns an empty object.
func NewObject() *Object { return &Object{vals: map[string]any{}} }

// Set stores v under key.
func (o *Object) Set(key string, v any) {
	if _, seen := o.vals[key]; !seen {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = v
}

// Get returns the value under key and whether the key is present.
func (o *Object) Get(key string) (any, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.vals[key]
	return v, ok
}

// Value returns the value under key, or nil when the key is absent.
func (o *Object) Value(key string) any {
	v, _ := o.Get(key)
	return v
}

// Has reports whether key is present.
func (o *Object) Has(key string) bool {
	_, ok := o.Get(key)
	return ok
}

// Keys returns the keys in insertion order.
func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}
	return append([]string(nil), o.keys...)
}

// Len returns the number of keys.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

// Delete removes key.
func (o *Object) Delete(key string) {
	if o == nil {
		return
	}
	if _, ok := o.vals[key]; !ok {
		return
	}
	delete(o.vals, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			break
		}
	}
}

// Copy returns a shallow copy.
func (o *Object) Copy() *Object {
	out := NewObject()
	if o == nil {
		return out
	}
	for _, k := range o.keys {
		out.Set(k, o.vals[k])
	}
	return out
}

// SyntaxError is a JSON syntax error with Python's message shape.
type SyntaxError struct {
	Msg  string
	Pos  int
	Line int
	Col  int
}

// Error returns the message as Python's JSONDecodeError prints it.
func (e *SyntaxError) Error() string {
	return fmt.Sprintf("%s: line %d column %d (char %d)", e.Msg, e.Line, e.Col, e.Pos)
}

const maxDepth = 1000

type parser struct {
	s     string
	i     int
	depth int
}

// Parse decodes one JSON document. Objects become *Object, arrays []any,
// integers int64 (or *big.Int when they do not fit), other numbers float64.
// Like Python it accepts NaN, Infinity and -Infinity, and it rejects text
// after the document.
func Parse(data []byte) (any, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("invalid UTF-8 in JSON text")
	}
	p := &parser{s: string(data)}
	p.ws()
	v, err := p.value()
	if err != nil {
		return nil, err
	}
	p.ws()
	if p.i != len(p.s) {
		return nil, p.fail("Extra data", p.i)
	}
	return v, nil
}

func (p *parser) fail(msg string, at int) error {
	if at > len(p.s) {
		at = len(p.s)
	}
	head := p.s[:at]
	pos := utf8.RuneCountInString(head)
	line := strings.Count(head, "\n") + 1
	col := pos + 1
	if nl := strings.LastIndex(head, "\n"); nl >= 0 {
		col = utf8.RuneCountInString(head[nl+1:]) + 1
	}
	return &SyntaxError{Msg: msg, Pos: pos, Line: line, Col: col}
}

func (p *parser) ws() {
	for p.i < len(p.s) {
		switch p.s[p.i] {
		case ' ', '\t', '\n', '\r':
			p.i++
		default:
			return
		}
	}
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func (p *parser) literal(word string, v any) (any, bool) {
	if strings.HasPrefix(p.s[p.i:], word) {
		p.i += len(word)
		return v, true
	}
	return nil, false
}

func (p *parser) value() (any, error) {
	if p.i >= len(p.s) {
		return nil, p.fail("Expecting value", p.i)
	}
	switch c := p.s[p.i]; c {
	case '"':
		s, err := p.str()
		if err != nil {
			return nil, err
		}
		return s, nil
	case '{':
		return p.object()
	case '[':
		return p.array()
	case 'n':
		if v, ok := p.literal("null", nil); ok {
			return v, nil
		}
	case 't':
		if v, ok := p.literal("true", true); ok {
			return v, nil
		}
	case 'f':
		if v, ok := p.literal("false", false); ok {
			return v, nil
		}
	case 'N':
		if v, ok := p.literal("NaN", math.NaN()); ok {
			return v, nil
		}
	case 'I':
		if v, ok := p.literal("Infinity", math.Inf(1)); ok {
			return v, nil
		}
	}
	return p.number()
}

func (p *parser) object() (any, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxDepth {
		return nil, p.fail("maximum recursion depth exceeded", p.i)
	}
	p.i++
	obj := NewObject()
	p.ws()
	if p.i < len(p.s) && p.s[p.i] == '}' {
		p.i++
		return obj, nil
	}
	for {
		if p.i >= len(p.s) || p.s[p.i] != '"' {
			return nil, p.fail("Expecting property name enclosed in double quotes", p.i)
		}
		key, err := p.str()
		if err != nil {
			return nil, err
		}
		p.ws()
		if p.i >= len(p.s) || p.s[p.i] != ':' {
			return nil, p.fail("Expecting ':' delimiter", p.i)
		}
		p.i++
		p.ws()
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		obj.Set(key, v)
		p.ws()
		if p.i < len(p.s) && p.s[p.i] == '}' {
			p.i++
			return obj, nil
		}
		if p.i >= len(p.s) || p.s[p.i] != ',' {
			return nil, p.fail("Expecting ',' delimiter", p.i)
		}
		p.i++
		p.ws()
	}
}

func (p *parser) array() (any, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxDepth {
		return nil, p.fail("maximum recursion depth exceeded", p.i)
	}
	p.i++
	out := []any{}
	p.ws()
	if p.i < len(p.s) && p.s[p.i] == ']' {
		p.i++
		return out, nil
	}
	for {
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		p.ws()
		if p.i < len(p.s) && p.s[p.i] == ']' {
			p.i++
			return out, nil
		}
		if p.i >= len(p.s) || p.s[p.i] != ',' {
			return nil, p.fail("Expecting ',' delimiter", p.i)
		}
		p.i++
		p.ws()
	}
}

func (p *parser) hex4(at int) (rune, bool) {
	if at < 0 || at+4 > len(p.s) {
		return 0, false
	}
	for _, c := range []byte(p.s[at : at+4]) {
		isHex := isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return 0, false
		}
	}
	n, err := strconv.ParseUint(p.s[at:at+4], 16, 32)
	if err != nil {
		return 0, false
	}
	return rune(n), true
}

func (p *parser) str() (string, error) {
	begin := p.i
	p.i++
	var b strings.Builder
	for {
		if p.i >= len(p.s) {
			return "", p.fail("Unterminated string starting at", begin)
		}
		c := p.s[p.i]
		switch {
		case c == '"':
			p.i++
			return b.String(), nil
		case c == '\\':
			p.i++
			if p.i >= len(p.s) {
				return "", p.fail("Unterminated string starting at", begin)
			}
			switch e := p.s[p.i]; e {
			case '"', '\\', '/':
				b.WriteByte(e)
				p.i++
			case 'b':
				b.WriteByte('\b')
				p.i++
			case 'f':
				b.WriteByte('\f')
				p.i++
			case 'n':
				b.WriteByte('\n')
				p.i++
			case 'r':
				b.WriteByte('\r')
				p.i++
			case 't':
				b.WriteByte('\t')
				p.i++
			case 'u':
				r, ok := p.hex4(p.i + 1)
				if !ok {
					return "", p.fail("Invalid \\uXXXX escape", p.i-1)
				}
				p.i += 5
				if r >= 0xD800 && r < 0xDC00 && strings.HasPrefix(p.s[p.i:], "\\u") {
					if r2, ok2 := p.hex4(p.i + 2); ok2 && r2 >= 0xDC00 && r2 < 0xE000 {
						r = 0x10000 + (r-0xD800)<<10 + (r2 - 0xDC00)
						p.i += 6
					}
				}
				if r >= 0xD800 && r < 0xE000 {
					r = utf8.RuneError
				}
				b.WriteRune(r)
			default:
				return "", p.fail("Invalid \\escape", p.i-1)
			}
		case c < 0x20:
			return "", p.fail("Invalid control character at", p.i)
		default:
			b.WriteByte(c)
			p.i++
		}
	}
}

func (p *parser) number() (any, error) {
	start := p.i
	j := p.i
	if j < len(p.s) && p.s[j] == '-' {
		j++
		if strings.HasPrefix(p.s[j:], "Infinity") {
			p.i = j + len("Infinity")
			return math.Inf(-1), nil
		}
	}
	if j >= len(p.s) {
		return nil, p.fail("Expecting value", start)
	}
	switch {
	case p.s[j] == '0':
		j++
	case p.s[j] >= '1' && p.s[j] <= '9':
		for j < len(p.s) && isDigit(p.s[j]) {
			j++
		}
	default:
		return nil, p.fail("Expecting value", start)
	}
	isFloat := false
	if j+1 < len(p.s) && p.s[j] == '.' && isDigit(p.s[j+1]) {
		isFloat = true
		j++
		for j < len(p.s) && isDigit(p.s[j]) {
			j++
		}
	}
	if j < len(p.s) && (p.s[j] == 'e' || p.s[j] == 'E') {
		k := j + 1
		if k < len(p.s) && (p.s[k] == '+' || p.s[k] == '-') {
			k++
		}
		if k < len(p.s) && isDigit(p.s[k]) {
			isFloat = true
			for k < len(p.s) && isDigit(p.s[k]) {
				k++
			}
			j = k
		}
	}
	lit := p.s[start:j]
	p.i = j
	if !isFloat {
		if n, err := strconv.ParseInt(lit, 10, 64); err == nil {
			return n, nil
		}
		b := new(big.Int)
		if _, ok := b.SetString(lit, 10); ok {
			return b, nil
		}
		return nil, p.fail("Expecting value", start)
	}
	f, err := strconv.ParseFloat(lit, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return nil, p.fail("Expecting value", start)
	}
	return f, nil
}

// Deep converts any Go value into the canonical tree this package writes:
// nil, bool, string, int64, *big.Int, float64, []any and *Object. Maps with
// string keys become objects with sorted keys. A value of another kind becomes
// its fmt.Sprint string.
func Deep(v any) any {
	switch x := v.(type) {
	case nil, bool, string, int64, float64, *big.Int:
		return x
	case *Object:
		if x == nil {
			return nil
		}
		out := NewObject()
		for _, k := range x.keys {
			out.Set(k, Deep(x.vals[k]))
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = Deep(x[i])
		}
		return out
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface:
		if rv.IsNil() {
			return nil
		}
		return Deep(rv.Elem().Interface())
	case reflect.Bool:
		return rv.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		u := rv.Uint()
		if u > math.MaxInt64 {
			return new(big.Int).SetUint64(u)
		}
		return int64(u)
	case reflect.Float32, reflect.Float64:
		return rv.Float()
	case reflect.String:
		return rv.String()
	case reflect.Slice, reflect.Array:
		out := make([]any, rv.Len())
		for i := range out {
			out[i] = Deep(rv.Index(i).Interface())
		}
		return out
	case reflect.Map:
		if rv.Type().Key().Kind() == reflect.String {
			keys := rv.MapKeys()
			names := make([]string, len(keys))
			for i, k := range keys {
				names[i] = k.String()
			}
			sort.Strings(names)
			out := NewObject()
			for _, name := range names {
				out.Set(name, Deep(rv.MapIndex(reflect.ValueOf(name).Convert(rv.Type().Key())).Interface()))
			}
			return out
		}
	}
	return fmt.Sprint(v)
}

// Options control Dumps. The zero value is not Python's default; use Default.
type Options struct {
	SortKeys    bool
	EnsureASCII bool
	// Indent is the indent width, or -1 for the compact ", " and ": " form.
	Indent int
}

// Default is json.dumps(value).
var Default = Options{EnsureASCII: true, Indent: -1}

// Dumps encodes v as Python's json.dumps does under the given options.
func Dumps(v any, o Options) string {
	var b strings.Builder
	write(&b, Deep(v), o, 0)
	return b.String()
}

func newline(b *strings.Builder, o Options, level int) {
	if o.Indent < 0 {
		return
	}
	b.WriteByte('\n')
	b.WriteString(strings.Repeat(" ", o.Indent*level))
}

func itemSep(o Options) string {
	if o.Indent < 0 {
		return ", "
	}
	return ","
}

func write(b *strings.Builder, v any, o Options, level int) {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if x {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case string:
		writeString(b, x, o.EnsureASCII)
	case int64:
		b.WriteString(strconv.FormatInt(x, 10))
	case *big.Int:
		b.WriteString(x.String())
	case float64:
		b.WriteString(FloatJSON(x))
	case []any:
		if len(x) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteByte('[')
		for i, item := range x {
			if i > 0 {
				b.WriteString(itemSep(o))
			}
			newline(b, o, level+1)
			write(b, item, o, level+1)
		}
		newline(b, o, level)
		b.WriteByte(']')
	case *Object:
		if x.Len() == 0 {
			b.WriteString("{}")
			return
		}
		keys := x.Keys()
		if o.SortKeys {
			sort.Strings(keys)
		}
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteString(itemSep(o))
			}
			newline(b, o, level+1)
			writeString(b, k, o.EnsureASCII)
			b.WriteString(": ")
			write(b, x.vals[k], o, level+1)
		}
		newline(b, o, level)
		b.WriteByte('}')
	default:
		writeString(b, fmt.Sprint(v), o.EnsureASCII)
	}
}

func writeString(b *strings.Builder, s string, ascii bool) {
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
			switch {
			case r < 0x20:
				fmt.Fprintf(b, `\u%04x`, r)
			case ascii && r > 0x7e:
				if r > 0xFFFF {
					r -= 0x10000
					fmt.Fprintf(b, `\u%04x\u%04x`, 0xD800+(r>>10), 0xDC00+(r&0x3FF))
				} else {
					fmt.Fprintf(b, `\u%04x`, r)
				}
			default:
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

// FloatRepr is Python's repr(float): the shortest round-trip digits, fixed
// notation for exponents from -4 to 15, and an exponent form with a sign and
// at least two digits beyond that.
func FloatRepr(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	case f == 0:
		if math.Signbit(f) {
			return "-0.0"
		}
		return "0.0"
	}
	sign := ""
	if f < 0 {
		sign = "-"
		f = -f
	}
	sci := strconv.FormatFloat(f, 'e', -1, 64)
	mant, expText, _ := strings.Cut(sci, "e")
	exp, _ := strconv.Atoi(expText)
	digits := strings.Replace(mant, ".", "", 1)
	if exp >= -4 && exp < 16 {
		switch {
		case exp < 0:
			return sign + "0." + strings.Repeat("0", -exp-1) + digits
		case len(digits) <= exp+1:
			return sign + digits + strings.Repeat("0", exp+1-len(digits)) + ".0"
		default:
			return sign + digits[:exp+1] + "." + digits[exp+1:]
		}
	}
	out := digits[:1]
	if len(digits) > 1 {
		out += "." + digits[1:]
	}
	expSign := "+"
	if exp < 0 {
		expSign = "-"
		exp = -exp
	}
	return sign + out + fmt.Sprintf("e%s%02d", expSign, exp)
}

// FloatJSON is how json.dumps writes a float: repr, except NaN and Infinity.
func FloatJSON(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	return FloatRepr(f)
}

// Repr is Python's repr for a decoded JSON value.
func Repr(v any) string {
	var b strings.Builder
	repr(&b, Deep(v))
	return b.String()
}

// Str is Python's str: a string unchanged, anything else as Repr.
func Str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return Repr(v)
}

func repr(b *strings.Builder, v any) {
	switch x := v.(type) {
	case nil:
		b.WriteString("None")
	case bool:
		if x {
			b.WriteString("True")
		} else {
			b.WriteString("False")
		}
	case string:
		reprString(b, x)
	case int64:
		b.WriteString(strconv.FormatInt(x, 10))
	case *big.Int:
		b.WriteString(x.String())
	case float64:
		b.WriteString(FloatRepr(x))
	case []any:
		b.WriteByte('[')
		for i, item := range x {
			if i > 0 {
				b.WriteString(", ")
			}
			repr(b, item)
		}
		b.WriteByte(']')
	case *Object:
		b.WriteByte('{')
		for i, k := range x.Keys() {
			if i > 0 {
				b.WriteString(", ")
			}
			reprString(b, k)
			b.WriteString(": ")
			repr(b, x.vals[k])
		}
		b.WriteByte('}')
	default:
		reprString(b, fmt.Sprint(v))
	}
}

func reprString(b *strings.Builder, s string) {
	quote := '\''
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}
	b.WriteRune(quote)
	for _, r := range s {
		switch {
		case r == quote || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(b, `\x%02x`, r)
		case r < 0x7f:
			b.WriteRune(r)
		case unicode.IsPrint(r):
			b.WriteRune(r)
		case r <= 0xff:
			fmt.Fprintf(b, `\x%02x`, r)
		case r <= 0xffff:
			fmt.Fprintf(b, `\u%04x`, r)
		default:
			fmt.Fprintf(b, `\U%08x`, r)
		}
	}
	b.WriteRune(quote)
}

// IsNumber is isinstance(v, (int, float)) and not a bool.
func IsNumber(v any) bool {
	switch v.(type) {
	case int64, *big.Int, float64:
		return true
	}
	return false
}

// IsInt is isinstance(v, int) and not a bool.
func IsInt(v any) bool {
	switch v.(type) {
	case int64, *big.Int:
		return true
	}
	return false
}

// Float converts a number (not a bool) to float64.
func Float(v any) (float64, bool) {
	switch x := v.(type) {
	case int64:
		return float64(x), true
	case float64:
		return x, true
	case *big.Int:
		f, _ := new(big.Float).SetInt(x).Float64()
		return f, true
	}
	return 0, false
}

// Truthy is Python's truth test for a decoded JSON value.
func Truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case int64:
		return x != 0
	case *big.Int:
		return x.Sign() != 0
	case float64:
		return x != 0
	case []any:
		return len(x) > 0
	case *Object:
		return x.Len() > 0
	}
	return true
}

// Equal is Python's == for decoded JSON values: 1, 1.0 and True are equal, and
// containers compare by content.
func Equal(a, b any) bool {
	a, b = Deep(a), Deep(b)
	if an, aok := numeric(a); aok {
		bn, bok := numeric(b)
		return bok && an.Cmp(bn) == 0
	}
	switch x := a.(type) {
	case nil:
		return b == nil
	case string:
		y, ok := b.(string)
		return ok && x == y
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !Equal(x[i], y[i]) {
				return false
			}
		}
		return true
	case *Object:
		y, ok := b.(*Object)
		if !ok || x.Len() != y.Len() {
			return false
		}
		for _, k := range x.keys {
			other, present := y.vals[k]
			if !present || !Equal(x.vals[k], other) {
				return false
			}
		}
		return true
	}
	return false
}

// numeric returns a rational for a bool or number, for exact comparison.
func numeric(v any) (*big.Rat, bool) {
	switch x := v.(type) {
	case bool:
		if x {
			return big.NewRat(1, 1), true
		}
		return big.NewRat(0, 1), true
	case int64:
		return new(big.Rat).SetInt64(x), true
	case *big.Int:
		return new(big.Rat).SetInt(x), true
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, false
		}
		r := new(big.Rat)
		if r.SetFloat64(x) == nil {
			return nil, false
		}
		return r, true
	}
	return nil, false
}
