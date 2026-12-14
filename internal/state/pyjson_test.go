package state

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestPyJSONStyles(t *testing.T) {
	value := map[string]any{
		"b": []any{int64(1), "é", nil, true, 2.5},
		"a": OMap{{"z", 1}, {"y", map[string]any{}}},
		"c": []any{},
	}
	tests := []struct {
		name  string
		style JSONStyle
		want  string
	}{
		{"canonical", CanonStyle, `{"a":{"y":{},"z":1},"b":[1,"é",null,true,2.5],"c":[]}`},
		{"default python", DefaultStyle, `{"b": [1, "\u00e9", null, true, 2.5], "a": {"z": 1, "y": {}}, "c": []}`},
		{"sorted python", SortedStyle, `{"a": {"y": {}, "z": 1}, "b": [1, "\u00e9", null, true, 2.5], "c": []}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := PyJSON(value, tc.style)
			if tc.name == "default python" {
				// Go map order is random; only an ordered value is stable.
				got = PyJSON(OMap{{"b", value["b"]}, {"a", value["a"]}, {"c", value["c"]}}, tc.style)
			}
			if got != tc.want {
				t.Fatalf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

func TestPyJSONIndent(t *testing.T) {
	got := PyJSON(map[string]any{"k": []any{int64(1)}, "e": []any{}}, IndentSortedStyle)
	want := "{\n  \"e\": [],\n  \"k\": [\n    1\n  ]\n}"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestPyJSONEscapes(t *testing.T) {
	tests := []struct {
		in    string
		ascii bool
		want  string
	}{
		{"a\"b\\c\n\t", false, `"a\"b\\c\n\t"`},
		{"\x01", false, `"\u0001"`},
		{"\U0001F600", true, `"\ud83d\ude00"`},
		{"\U0001F600", false, "\"\U0001F600\""},
		{"<>& ", false, "\"<>& \""},
	}
	for _, tc := range tests {
		got := PyJSON(tc.in, JSONStyle{EnsureASCII: tc.ascii})
		if got != tc.want {
			t.Fatalf("PyJSON(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
}

func TestPyJSONNumbersAndPointers(t *testing.T) {
	n := int64(7)
	var none *string
	got := PyJSON([]any{json.Number("900"), 3.0, 1e16, &n, none, 0.5}, CanonStyle)
	if want := `[900,3.0,1e+16,7,null,0.5]`; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestSHA256Hex(t *testing.T) {
	if got := SHA256Hex("abc"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("sha256 = %s", got)
	}
}

func TestDecodeJSONKeepsIntegers(t *testing.T) {
	v, err := DecodeJSON(`{"n": 900, "l": [1, 2]}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := Canon(v); got != `{"l":[1,2],"n":900}` {
		t.Fatalf("canon = %s", got)
	}
	if _, err := DecodeJSON(`{} extra`); err == nil {
		t.Fatal("trailing data accepted")
	}
	if _, err := DecodeJSON(`{`); err == nil {
		t.Fatal("truncated JSON accepted")
	}
}

func TestCheckWrite(t *testing.T) {
	tests := []struct {
		name, writer, sql string
		wantErr           bool
	}{
		{"owner writes its table", "lg-task", "INSERT INTO tasks (id) VALUES (1)", false},
		{"other writer refused", "pre_tool", "INSERT INTO tasks (id) VALUES (1)", true},
		{"update checked", "lg-verify", "UPDATE evidence SET status = 'x'", false},
		{"update refused", "lg-task", "update evidence set status = 'x'", true},
		{"unknown table", "lg-task", "INSERT INTO nope (a) VALUES (1)", true},
		{"events open to every writer", "anything", "INSERT INTO events (ts) VALUES (1)", false},
		{"events delete refused", "anything", "DELETE FROM events", true},
		{"retention may delete events", "retention", "DELETE FROM events WHERE ts < 1", false},
		{"retention may delete turns", "retention", "DELETE FROM turns WHERE ts < 1", false},
		{"retention may not delete tasks", "retention", "DELETE FROM tasks", true},
		{"retention may not insert turns", "retention", "INSERT INTO turns (session) VALUES (1)", true},
		{"select refused for writers", "lg-task", "SELECT 1", true},
		{"select allowed for store", "store", "SELECT 1", false},
		{"insert or replace", "lg-orders", "INSERT OR REPLACE INTO orders_seen (session) VALUES (1)", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckWrite(tc.writer, tc.sql)
			if (err != nil) != tc.wantErr {
				t.Fatalf("CheckWrite(%q, %q) = %v, wantErr %v", tc.writer, tc.sql, err, tc.wantErr)
			}
			var we *WriterError
			if err != nil && !errors.As(err, &we) {
				t.Fatalf("error %T is not a WriterError", err)
			}
		})
	}
}
