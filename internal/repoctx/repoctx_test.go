package repoctx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSlashAndNormalizeText(t *testing.T) {
	if got := Slash(`D:\a\b`); got != "D:/a/b" {
		t.Errorf("Slash = %q", got)
	}
	if got := NormalizeText("a\r\nb\rc\n"); got != "a\nb\nc\n" {
		t.Errorf("NormalizeText = %q", got)
	}
}

func TestSplitLines(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"one", 1},
		{"one\ntwo\n", 2},
		{"one\n\ntwo", 3},
	}
	for _, c := range cases {
		if got := len(SplitLines(c.in)); got != c.want {
			t.Errorf("SplitLines(%q) has %d lines, want %d", c.in, got, c.want)
		}
	}
}

func TestGlobMatch(t *testing.T) {
	cases := []struct {
		path, pat string
		want      bool
	}{
		{"src/a.go", "*.go", true},
		{"src/sub/a.go", "*.go", true},
		{"src/a.go", "src/*.go", true},
		{`src\a.go`, "src/*.go", true},
		{"docs/x/y.md", "docs/**", true},
		{"src/a.go", "docs/**", false},
		{"LICENSE", "LICENSE*", true},
		{"a.py", "*.go", false},
		{"pkg/__pycache__/x.pyc", "**/__pycache__/**", true},
	}
	for _, c := range cases {
		if got := GlobMatch(c.path, c.pat); got != c.want {
			t.Errorf("GlobMatch(%q, %q) = %v, want %v", c.path, c.pat, got, c.want)
		}
	}
}

func TestIgnoreListKeepsConfiguredEmptyList(t *testing.T) {
	if got := IgnoreList(nil); len(got) != len(DefaultIgnore) {
		t.Errorf("nil config should give the default list, got %d items", len(got))
	}
	if got := IgnoreList([]string{}); len(got) != 0 {
		t.Errorf("empty configured list should stay empty, got %v", got)
	}
}

func TestParseHunksAddsAndRemoves(t *testing.T) {
	diff := strings.Join([]string{
		"diff --git a/x.go b/x.go",
		"index 1..2 100644",
		"--- a/x.go",
		"+++ b/x.go",
		"@@ -1,2 +1,2 @@",
		"-old",
		"+new",
		" keep",
	}, "\n")
	hunks := ParseHunks(diff)
	if len(hunks) != 1 {
		t.Fatalf("got %d hunks, want 1", len(hunks))
	}
	h := hunks[0]
	if h.ID != "h1" || h.File != "x.go" || h.Add != 1 || h.Del != 1 || h.NewFile {
		t.Errorf("hunk = %+v", h)
	}
}

func TestParseHunksSkipsLegionState(t *testing.T) {
	diff := strings.Join([]string{
		"diff --git a/.legion/state/x b/.legion/state/x",
		"--- a/.legion/state/x",
		"+++ b/.legion/state/x",
		"@@ -0,0 +1 @@",
		"+x",
	}, "\n")
	if hunks := ParseHunks(diff); len(hunks) != 0 {
		t.Errorf("state hunks were not skipped: %d", len(hunks))
	}
}

func TestParseHunksNewFileAndUnknownPath(t *testing.T) {
	diff := "diff --git a/n.go b/n.go\nnew file mode 100644\n--- /dev/null\n+++ b/n.go\n@@ -0,0 +1 @@\n+package n\n"
	hunks := ParseHunks(diff)
	if len(hunks) != 1 || !hunks[0].NewFile || hunks[0].File != "n.go" {
		t.Fatalf("new file hunk = %+v", hunks)
	}
	noHeader := "@@ -1 +1 @@\n+x\n"
	if hunks := ParseHunks(noHeader); len(hunks) != 1 || hunks[0].File != "?" {
		t.Errorf("hunk without a file header = %+v, want one hunk for file ?", hunks)
	}
}

func TestFirstChange(t *testing.T) {
	h := Hunk{Text: "@@ -1 +1 @@\n+   \n-real line"}
	if got := FirstChange(h); got != "-real line" {
		t.Errorf("FirstChange = %q", got)
	}
	if got := FirstChange(Hunk{Text: "@@ -1 +1 @@\n context"}); got != "" {
		t.Errorf("FirstChange of context-only hunk = %q", got)
	}
}

func TestParseAndResolveConflicts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.txt")
	body := "a\n<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> branch\nz\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	blocks, err := ParseConflicts(path)
	if err != nil || len(blocks) != 1 {
		t.Fatalf("ParseConflicts = %d blocks, err %v", len(blocks), err)
	}
	if blocks[0].Ours != "ours" || blocks[0].Theirs != "theirs" || blocks[0].Base != "" || blocks[0].Start != 1 || blocks[0].End != 5 {
		t.Errorf("block = %+v", blocks[0])
	}

	if ok, err := ResolveConflict(path, 3, "ours"); ok || err != nil {
		t.Errorf("out-of-range index resolved: ok=%v err=%v", ok, err)
	}
	if ok, err := ResolveConflict(path, 0, "bogus"); ok || err != nil {
		t.Errorf("unknown choice resolved: ok=%v err=%v", ok, err)
	}
	if ok, err := ResolveConflict(path, 0, "both"); !ok || err != nil {
		t.Fatalf("both failed: ok=%v err=%v", ok, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := NormalizeText(string(data)); got != "a\nours\ntheirs\nz\n" {
		t.Errorf("resolved file = %q", got)
	}
}

func TestParseConflictsNegative(t *testing.T) {
	dir := t.TempDir()
	clean := filepath.Join(dir, "clean.txt")
	if err := os.WriteFile(clean, []byte("no markers\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if blocks, err := ParseConflicts(clean); err != nil || len(blocks) != 0 {
		t.Errorf("clean file: %d blocks, err %v", len(blocks), err)
	}
	if _, err := ParseConflicts(filepath.Join(dir, "missing.txt")); err == nil {
		t.Errorf("missing file did not return an error")
	}
}

func TestSqueezeShortTextUnchanged(t *testing.T) {
	out, stats := Squeeze("hello", 100, 25, 60)
	if out != "hello" || stats.Squeezed || stats.Raw != 5 || stats.Out != 5 {
		t.Errorf("Squeeze(short) = %q %+v", out, stats)
	}
}

func TestSqueezeKeepsFailureLines(t *testing.T) {
	var lines []string
	for i := 0; i < 300; i++ {
		lines = append(lines, fmt.Sprintf("record %d: payload %s", i, strings.Repeat("x", i%7)))
		if i == 150 {
			lines = append(lines, "ERROR: boom in step")
		}
	}
	text := strings.Join(lines, "\n")
	out, stats := Squeeze(text, 6000, 25, 60)
	if !stats.Squeezed || stats.Out >= stats.Raw {
		t.Fatalf("text was not squeezed: %+v", stats)
	}
	if !strings.Contains(out, "ERROR: boom in step") || !strings.Contains(out, "lines omitted") {
		t.Errorf("squeezed output lost the failure or the omission marker")
	}
}

func TestPyJSONMatchesPythonDumps(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"object", Object{{Key: "id", Value: `a"b`}, {Key: "n", Value: 1}, {Key: "ok", Value: true}, {Key: "z", Value: nil}}},
		{"non-ascii", Object{{Key: "t", Value: "é"}}},
		{"empty list", Object{{Key: "l", Value: []any{}}}},
	}
	wants := []string{
		`{"id": "a\"b", "n": 1, "ok": true, "z": null}`,
		`{"t": "\u00e9"}`,
		`{"l": []}`,
	}
	for i, c := range cases {
		if got := PyJSON(c.in); got != wants[i] {
			t.Errorf("%s: PyJSON = %s, want %s", c.name, got, wants[i])
		}
	}
	if got := PyJSONIndent(Object{{Key: "a", Value: Object{}}}, 2); got != "{\n  \"a\": {}\n}" {
		t.Errorf("PyJSONIndent = %q", got)
	}
}

func TestNormalizeCommandNegative(t *testing.T) {
	if cmd, ok := NormalizeCommand("go test ./...", 0); !ok || cmd.Name != "cmd1" || cmd.Rung != 2 || !cmd.Compiles {
		t.Errorf("string command = %+v ok=%v", cmd, ok)
	}
	if _, ok := NormalizeCommand(map[string]any{"name": "x"}, 0); ok {
		t.Errorf("object without cmd was accepted")
	}
	if _, ok := NormalizeCommand(map[string]any{"cmd": "   "}, 0); ok {
		t.Errorf("blank cmd was accepted")
	}
	if _, ok := NormalizeCommand(42.0, 0); ok {
		t.Errorf("number was accepted")
	}
	if cmd, ok := NormalizeCommand(map[string]any{"cmd": "make", "rung": 9.0}, 2); !ok || cmd.Rung != 2 || cmd.Name != "cmd3" {
		t.Errorf("out-of-range rung = %+v ok=%v", cmd, ok)
	}
}

func TestDetectEntriesCases(t *testing.T) {
	dir := t.TempDir()
	label, cmds := DetectEntries(dir, VerifyConfig{Autodetect: false})
	if label != "managed (autodetect off; set verify.commands)" || len(cmds) != 0 {
		t.Errorf("autodetect off: %q %v", label, cmds)
	}
	label, cmds = DetectEntries(dir, VerifyConfig{Commands: []any{"go test ./..."}})
	if label != "configured" || len(cmds) != 1 || cmds[0].Cmd != "go test ./..." {
		t.Errorf("configured: %q %v", label, cmds)
	}
	label, cmds = DetectEntries(dir, VerifyConfig{Autodetect: true})
	if label != "unknown" || len(cmds) != 0 {
		t.Errorf("empty project: %q %v", label, cmds)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	label, cmds = DetectEntries(dir, VerifyConfig{Autodetect: true})
	if label != "go" || len(cmds) != 2 || cmds[0].Cmd != "go vet ./..." || cmds[1].Cmd != "go test ./..." {
		t.Errorf("go project: %q %v", label, cmds)
	}
}

func TestDetectEntriesMakefileTarget(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Makefile"), []byte("verify:\n\techo ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	label, cmds := DetectEntries(dir, VerifyConfig{Autodetect: true})
	if label != "make" || len(cmds) != 1 || cmds[0].Cmd != "make -s verify" || cmds[0].Rung != 3 {
		t.Errorf("makefile verify: %q %+v", label, cmds)
	}
}
