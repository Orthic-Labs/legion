package gatetools

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFnmatchCase(t *testing.T) {
	cases := []struct {
		name, pat string
		want      bool
	}{
		{"a/b/c.md", "*.md", true},
		{"README.md", "*.md", true},
		{"a.mdx", "*.md", false},
		{"docs/a/b.txt", "docs/**", true},
		{"src/docs/a", "docs/**", false},
		{"x/migrations/y", "**/migrations/**", true},
		{"migrations/y", "**/migrations/**", false},
		{"file1", "file?", true},
		{"file", "file?", false},
		{"fileA", "file[A-C]", true},
		{"fileD", "file[A-C]", false},
		{"fileD", "file[!A-C]", true},
		{"fileA", "file[!A-C]", false},
		{"file[", "file[", true},
		{"a.b", "a.b", true},
		{"axb", "a.b", false},
		{".env.local", ".env.*", true},
		{".git/config", ".git/*", true},
		{"A.MD", "*.md", false},
	}
	for _, c := range cases {
		if got := FnmatchCase(c.name, c.pat); got != c.want {
			t.Errorf("FnmatchCase(%q, %q) = %v, want %v", c.name, c.pat, got, c.want)
		}
	}
}

func TestGlobMatchLastSegmentWithoutSlash(t *testing.T) {
	if !GlobMatch("a/b/c.md", "*.md") {
		t.Fatal("a pattern without a slash must match the final segment")
	}
	if GlobMatch("a/b/c.md", "b/*.md") {
		t.Fatal("a pattern with a slash must match the whole path")
	}
	if !GlobMatch("a/b/c.md", "a/*/c.md") {
		t.Fatal("star crosses a segment inside a slash pattern")
	}
}

func TestNormalizeNewlinesAndReadText(t *testing.T) {
	if got := NormalizeNewlines("a\r\nb\rc\n"); got != "a\nb\nc\n" {
		t.Fatalf("got %q", got)
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(p, []byte("x\r\ny"), 0o644); err != nil {
		t.Fatal(err)
	}
	text, err := ReadText(p)
	if err != nil || text != "x\ny" {
		t.Fatalf("ReadText = %q, %v", text, err)
	}
	raw, err := ReadTextRaw(p)
	if err != nil || raw != "x\r\ny" {
		t.Fatalf("ReadTextRaw = %q, %v", raw, err)
	}
	if _, err := ReadText(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("a missing file must fail")
	}
}

func TestExtractRepoFlag(t *testing.T) {
	dir := t.TempDir()
	repo, rest := ExtractRepoFlag([]string{"--check", "--repo", dir, "--x"})
	abs, _ := filepath.Abs(dir)
	if repo != abs {
		t.Fatalf("repo = %q, want %q", repo, abs)
	}
	if strings.Join(rest, " ") != "--check --x" {
		t.Fatalf("rest = %v", rest)
	}
}

func TestSplitNULDropsEmpty(t *testing.T) {
	got := SplitNUL([]byte("a\x00\x00b\x00"))
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("got %v", got)
	}
}

func TestEncodeJSONMatchesPython(t *testing.T) {
	m := map[string]any{"b": []any{}, "a": "é<>&", "c": map[string]any{}}
	if got := CanonJSON(m); got != `{"a":"é<>&","b":[],"c":{}}` {
		t.Fatalf("CanonJSON = %s", got)
	}
	if got := EncodeJSON(map[string]any{"a": []any{"x", "y"}}, 0, false); got != `{"a": ["x", "y"]}` {
		t.Fatalf("EncodeJSON default separators = %s", got)
	}
}

func TestOMapOrderAndDump(t *testing.T) {
	v, err := ParseOrdered(`{"z": 1, "a": [1, 2.5, {"k": null}], "e": [], "o": {}}`)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"z\": 1,\n  \"a\": [\n    1,\n    2.5,\n    {\n      \"k\": null\n    }\n  ],\n  \"e\": [],\n  \"o\": {}\n}"
	if got := DumpIndent(v, 2); got != want {
		t.Fatalf("DumpIndent =\n%s\nwant\n%s", got, want)
	}
	if _, err := ParseOrdered(`{"a": 1} {"b": 2}`); err == nil {
		t.Fatal("extra data must fail")
	}
	if _, err := ParseOrdered(`{"a": `); err == nil {
		t.Fatal("truncated JSON must fail")
	}
	if got := JSONString("a\"b\\c\n\x01é"); got != `"a\"b\\c\n\u0001é"` {
		t.Fatalf("JSONString = %s", got)
	}
}

func TestPyReprAndTruthy(t *testing.T) {
	cases := []struct {
		v    any
		want string
	}{
		{"abc", "'abc'"},
		{"it's", `"it's"`},
		{nil, "None"},
		{true, "True"},
		{[]string{"a", "b"}, "['a', 'b']"},
		{[]string{}, "[]"},
	}
	for _, c := range cases {
		if got := PyRepr(c.v); got != c.want {
			t.Errorf("PyRepr(%v) = %s, want %s", c.v, got, c.want)
		}
	}
	for _, v := range []any{nil, "", false, []any{}, map[string]any{}, int64(0)} {
		if Truthy(v) {
			t.Errorf("Truthy(%#v) must be false", v)
		}
	}
	if !Truthy("x") || !Truthy([]any{1}) {
		t.Error("non-empty values are truthy")
	}
}

func TestWriteFileAtomicReplaces(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sub", "f")
	for _, body := range []string{"one", "two"} {
		if err := writeFileAtomic(p, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(p)
	if !bytes.Equal(b, []byte("two")) {
		t.Fatalf("got %q", b)
	}
	if exists(p + ".tmp") {
		t.Fatal("the temporary file must be gone")
	}
}
