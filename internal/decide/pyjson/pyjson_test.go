package pyjson

import (
	"math"
	"math/big"
	"strings"
	"testing"
)

func TestFloatRepr(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{1.0, "1.0"},
		{100.0, "100.0"},
		{0.1, "0.1"},
		{2.5, "2.5"},
		{123456789.125, "123456789.125"},
		{1e16, "1e+16"},
		{1e15, "1000000000000000.0"},
		{1.5e-7, "1.5e-07"},
		{1e-5, "1e-05"},
		{0.0001, "0.0001"},
		{-2.5e-7, "-2.5e-07"},
		{-0.0, "0.0"},
		{math.Copysign(0, -1), "-0.0"},
		{1.2345678901234568e17, "1.2345678901234568e+17"},
	}
	for _, c := range cases {
		if got := FloatRepr(c.in); got != c.want {
			t.Errorf("FloatRepr(%v) = %q, want %q", c.in, got, c.want)
		}
	}
	if FloatJSON(math.NaN()) != "NaN" || FloatJSON(math.Inf(-1)) != "-Infinity" {
		t.Errorf("FloatJSON special values are wrong")
	}
}

func TestDumpsMatchesPython(t *testing.T) {
	obj := NewObject()
	obj.Set("k", "hé\U0001F600\x7f")
	obj.Set("f", []any{1.0, 1e16, 1e-5, 123456789.125, 0.1, 100.0, -2.5e-7})
	want := `{"k": "h\u00e9\ud83d\ude00\u007f", "f": [1.0, 1e+16, 1e-05, 123456789.125, 0.1, 100.0, -2.5e-07]}`
	if got := Dumps(obj, Default); got != want {
		t.Errorf("Dumps = %s\nwant    %s", got, want)
	}
	indented := NewObject()
	indented.Set("b", int64(1))
	indented.Set("a", []any{int64(1), int64(2)})
	wantIndent := "{\n  \"b\": 1,\n  \"a\": [\n    1,\n    2\n  ]\n}"
	if got := Dumps(indented, Options{EnsureASCII: true, Indent: 2}); got != wantIndent {
		t.Errorf("indented Dumps = %q, want %q", got, wantIndent)
	}
	if got := Dumps(map[string]any{"b": 1, "a": []string{"x"}}, Options{SortKeys: true, Indent: -1}); got != `{"a": ["x"], "b": 1}` {
		t.Errorf("sorted Dumps = %s", got)
	}
	if got := Dumps("hé\x7f", Options{Indent: -1}); got != "\"hé\x7f\"" {
		t.Errorf("non-ASCII Dumps = %q", got)
	}
	if got := Dumps([]any{}, Default) + Dumps(NewObject(), Default); got != "[]{}" {
		t.Errorf("empty containers = %q", got)
	}
}

func TestCacheKeyGolden(t *testing.T) {
	text := `{"model": "m1", "state": {"items": {"a": "héllo 中", "b": ["x", 1, 2.5, true, null]}}, "questions": {"q": {"type": "choice", "instructions": "Pick \"one\".", "criteria": {"a": "A", "b": "B"}}, "r": {"type": "score", "instructions": "s", "criteria": ["lo", "hi"]}}}`
	v, err := Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	got := Dumps([]any{"openrouter", v}, Options{SortKeys: true, Indent: -1})
	want := `["openrouter", {"model": "m1", "questions": {"q": {"criteria": {"a": "A", "b": "B"}, "instructions": "Pick \"one\".", "type": "choice"}, "r": {"criteria": ["lo", "hi"], "instructions": "s", "type": "score"}}, "state": {"items": {"a": "héllo 中", "b": ["x", 1, 2.5, true, null]}}}]`
	if got != want {
		t.Errorf("Dumps =\n%s\nwant\n%s", got, want)
	}
}

func TestParseKeepsOrderAndNumberKinds(t *testing.T) {
	v, err := Parse([]byte(` {"z": 1, "a": 2.0, "m": [1e2, -0, 12345678901234567890], "z": 3, "n": NaN} `))
	if err != nil {
		t.Fatal(err)
	}
	obj := v.(*Object)
	if got := strings.Join(obj.Keys(), ","); got != "z,a,m,n" {
		t.Errorf("keys = %s, want z,a,m,n", got)
	}
	if obj.Value("z") != int64(3) {
		t.Errorf("duplicate key should keep the last value, got %v", obj.Value("z"))
	}
	if f, ok := obj.Value("a").(float64); !ok || f != 2.0 {
		t.Errorf("a = %#v, want float 2.0", obj.Value("a"))
	}
	list := obj.Value("m").([]any)
	if f, ok := list[0].(float64); !ok || f != 100 {
		t.Errorf("1e2 = %#v, want float 100", list[0])
	}
	if list[1] != int64(0) {
		t.Errorf("-0 = %#v, want int 0", list[1])
	}
	if b, ok := list[2].(*big.Int); !ok || b.String() != "12345678901234567890" {
		t.Errorf("big int = %#v", list[2])
	}
	if f, ok := obj.Value("n").(float64); !ok || !math.IsNaN(f) {
		t.Errorf("NaN = %#v", obj.Value("n"))
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{``, "Expecting value: line 1 column 1 (char 0)"},
		{`{"a": 1,}`, "Expecting property name enclosed in double quotes: line 1 column 9 (char 8)"},
		{`{"a" 1}`, "Expecting ':' delimiter: line 1 column 6 (char 5)"},
		{`[1 2]`, "Expecting ',' delimiter: line 1 column 4 (char 3)"},
		{`[1,]`, "Expecting value: line 1 column 4 (char 3)"},
		{`"abc`, "Unterminated string starting at: line 1 column 1 (char 0)"},
		{"\"a\nb\"", "Invalid control character at: line 1 column 3 (char 2)"},
		{`{} x`, "Extra data: line 1 column 4 (char 3)"},
		{"{\n\"a\": ?}", "Expecting value: line 2 column 6 (char 7)"},
		{`01`, "Extra data: line 1 column 2 (char 1)"},
		{`"\q"`, "Invalid \\escape: line 1 column 2 (char 1)"},
	}
	for _, c := range cases {
		_, err := Parse([]byte(c.in))
		if err == nil {
			t.Errorf("Parse(%q) succeeded, want %q", c.in, c.want)
			continue
		}
		if err.Error() != c.want {
			t.Errorf("Parse(%q) = %q, want %q", c.in, err.Error(), c.want)
		}
	}
	if _, err := Parse([]byte{0xff, 0xfe}); err == nil {
		t.Errorf("invalid UTF-8 should fail")
	}
	deep := strings.Repeat("[", 2000) + strings.Repeat("]", 2000)
	if _, err := Parse([]byte(deep)); err == nil {
		t.Errorf("2000-deep nesting should fail")
	}
}

func TestParseEscapes(t *testing.T) {
	v, err := Parse([]byte(`"aé😀\n\/"`))
	if err != nil {
		t.Fatal(err)
	}
	if v != "aé\U0001F600\n/" {
		t.Errorf("got %q", v)
	}
	lone, err := Parse([]byte(`"\ud800x"`))
	if err != nil || lone != "�x" {
		t.Errorf("lone surrogate = %q, %v", lone, err)
	}
}

func TestReprAndStr(t *testing.T) {
	obj := NewObject()
	obj.Set("a", "it's")
	obj.Set("b", []any{int64(1), 2.0, nil, true})
	if got := Repr(obj); got != `{'a': "it's", 'b': [1, 2.0, None, True]}` {
		t.Errorf("Repr = %s", got)
	}
	if Str("plain") != "plain" || Str(nil) != "None" || Str(1.5) != "1.5" {
		t.Errorf("Str values wrong")
	}
}

func TestEqualAndTruthy(t *testing.T) {
	if !Equal(int64(1), 1.0) || !Equal(true, int64(1)) || Equal("1", int64(1)) {
		t.Errorf("number equality is wrong")
	}
	a, _ := Parse([]byte(`{"x": [1, {"y": 2}]}`))
	b, _ := Parse([]byte(`{"x": [1.0, {"y": 2}]}`))
	c, _ := Parse([]byte(`{"x": [1, {"y": 3}]}`))
	if !Equal(a, b) || Equal(a, c) {
		t.Errorf("container equality is wrong")
	}
	for _, v := range []any{nil, false, "", int64(0), 0.0, []any{}, NewObject()} {
		if Truthy(v) {
			t.Errorf("Truthy(%#v) = true", v)
		}
	}
	for _, v := range []any{true, "a", int64(2), 0.5, []any{nil}} {
		if !Truthy(v) {
			t.Errorf("Truthy(%#v) = false", v)
		}
	}
}

func TestObjectOps(t *testing.T) {
	o := NewObject()
	o.Set("a", 1)
	o.Set("b", 2)
	o.Set("a", 3)
	o.Delete("a")
	if got := strings.Join(o.Keys(), ","); got != "b" || o.Len() != 1 || o.Has("a") {
		t.Errorf("after delete keys = %s", got)
	}
	var none *Object
	if none.Len() != 0 || none.Has("x") || none.Value("x") != nil || none.Keys() != nil {
		t.Errorf("nil object must be empty")
	}
}
