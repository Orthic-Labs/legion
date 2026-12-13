package foundation

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// goldenCase is one run of the Python reference.
type goldenCase struct {
	name   string
	args   []string
	code   int
	stdout string
	stderr string
	files  map[string]string
}

// osSpecificGolden lists goldens whose text depends on the OS the Python
// reference ran on (Windows); they are checked only there.
var osSpecificGolden = map[string]bool{
	"report_dir":            true,
	"receipt_is_dir":        true,
	"export_outdir_is_file": true,
}

func writeFixtures(t *testing.T, dir string) {
	t.Helper()
	for name, content := range goldenFixtures {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGoldenAgainstPythonReference(t *testing.T) {
	for _, tc := range goldenCases {
		t.Run(tc.name, func(t *testing.T) {
			if osSpecificGolden[tc.name] && runtime.GOOS != "windows" {
				t.Skip("golden captured on Windows")
			}
			dir := t.TempDir()
			writeFixtures(t, dir)
			t.Chdir(dir)
			// The fixtures are not a repository; keep git from finding one above the temp dir.
			t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, &stdout, &stderr)
			if code != tc.code {
				t.Errorf("exit code = %d, want %d", code, tc.code)
			}
			if stdout.String() != tc.stdout {
				t.Errorf("stdout mismatch\n got: %q\nwant: %q", stdout.String(), tc.stdout)
			}
			if stderr.String() != tc.stderr {
				t.Errorf("stderr mismatch\n got: %q\nwant: %q", stderr.String(), tc.stderr)
			}
			for name, want := range tc.files {
				got, err := os.ReadFile(filepath.FromSlash(name))
				if err != nil {
					t.Errorf("file %s: %v", name, err)
					continue
				}
				if string(got) != want {
					t.Errorf("file %s mismatch\n got: %q\nwant: %q", name, got, want)
				}
			}
		})
	}
}

func TestJoinRootAndPathWithin(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	sibling := root + "-sibling"
	if err := os.MkdirAll(sibling, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(sibling) })
	resolvedRoot := realPath(root)
	tests := []struct {
		name     string
		relative string
		within   bool
	}{
		{"plain file", "src/a.go", true},
		{"nested missing", "no/such/file.go", true},
		{"dot segments inside", "sub/../a.go", true},
		{"parent escape", "../outside.go", false},
		{"deep parent escape", "sub/../../outside.go", false},
		{"sibling with shared prefix", "../" + filepath.Base(sibling) + "/x.go", false},
		{"root itself", "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			candidate := realPath(joinRoot(root, tc.relative))
			if got := pathWithin(candidate, resolvedRoot); got != tc.within {
				t.Errorf("pathWithin(%q) = %v, want %v", candidate, got, tc.within)
			}
		})
	}
	if runtime.GOOS == "windows" {
		if got := joinRoot(`C:\repo\`, "src/a.go"); got != "C:/repo/src/a.go" {
			t.Errorf("joinRoot windows = %q", got)
		}
		if !pathWithin(`C:\Repo\src`, `c:\repo`) {
			t.Error("pathWithin must ignore case on Windows")
		}
	} else if got := joinRoot("/repo/", "src/a.go"); got != "/repo/src/a.go" {
		t.Errorf("joinRoot posix = %q", got)
	}
}

func TestValidateCitationPathCases(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "a.go"), []byte("func Foo() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		cited string
		want  []string
	}{
		{"forward slash ok", "src/a.go#Foo", nil},
		{"backslash ok", `src\a.go#Foo`, nil},
		{"missing symbol", "src/a.go#Nope", []string{"symbol `Nope` not found for `R` in src/a.go"}},
		{"no symbol", "src/a.go", []string{"lacks path#symbol"}},
		{"escape backslash", `..\outside.go#Foo`, []string{"evidence path escapes `R` root: ../outside.go"}},
		{"escape forward", "../outside.go#Foo", []string{"evidence path escapes `R` root: ../outside.go"}},
		{"missing file", "src/gone.go#Foo", []string{"missing evidence file for `R`: src/gone.go"}},
		{"prose suffix", "src/a.md#Foo", []string{"prose evidence is forbidden for `R`: src/a.md"}},
		{"forbidden token", "node_modules/x.go#Foo", []string{"forbidden evidence path for `R`: node_modules/x.go"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			is := &issues{}
			validateCitation(is, 7, "R", tc.cited, root)
			if len(tc.want) == 0 && len(is.list) != 0 {
				t.Fatalf("unexpected issues: %v", is.list)
			}
			joined := strings.Join(is.list, "\n")
			for _, want := range tc.want {
				if !strings.Contains(joined, want) {
					t.Errorf("issues %q lack %q", joined, want)
				}
			}
		})
	}
}

func TestRealPathThroughSymlink(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "a", "b")
	for _, d := range []string{root, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.go"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	resolvedRoot := realPath(root)
	for _, relative := range []string{"link/secret.go", "link/../c.go"} {
		candidate := realPath(joinRoot(root, relative))
		if pathWithin(candidate, resolvedRoot) {
			t.Errorf("%s resolved to %s which should escape %s", relative, candidate, resolvedRoot)
		}
	}
}

func TestParseJSONValues(t *testing.T) {
	value, err := parseJSON(`{"a": 1, "a": "last", "b": [true, null, 1.5e3], "c": "\ud83d\ude00 \u00e9\n"}`)
	if err != nil {
		t.Fatal(err)
	}
	object := value.(map[string]any)
	if object["a"] != "last" {
		t.Errorf("duplicate key must keep the last value, got %v", object["a"])
	}
	if object["c"] != "\U0001F600 \u00e9\n" {
		t.Errorf("escapes decoded to %q", object["c"])
	}
	if list := object["b"].([]any); len(list) != 3 || list[0] != true || list[1] != nil {
		t.Errorf("array decoded to %v", list)
	}
	for _, bad := range []string{"", "{", "[1,]", `{"a":1,}`, "tru", "01", `"\x"`, "{} {}"} {
		if _, err := parseJSON(bad); err == nil {
			t.Errorf("parseJSON(%q) succeeded", bad)
		}
	}
}

func TestProseMatchers(t *testing.T) {
	tests := []struct {
		text   string
		ledger bool
		winner bool
	}{
		{"the winner takes it", true, true},
		{"winners everywhere", false, false},
		{"\u00e9winner", false, false},
		{"winner\u00e9", false, false},
		{"_winner", false, false},
		{"best observed here", true, true},
		{"outperformed the rest", true, true},
		{"outperformable", false, false},
		{"better than most", true, false},
		{"compared to another repo", true, false},
		{"compared with  repository", true, false},
		{"versus\u00a0other", true, false},
		{"versus others", false, false},
		{"comparedto another", false, false},
		{"rank \u2605", true, true},
		{"plain behavior", false, false},
	}
	for _, tc := range tests {
		if got := ledgerProse(tc.text); got != tc.ledger {
			t.Errorf("ledgerProse(%q) = %v, want %v", tc.text, got, tc.ledger)
		}
		if got := winnerProse(tc.text); got != tc.winner {
			t.Errorf("winnerProse(%q) = %v, want %v", tc.text, got, tc.winner)
		}
	}
	for text, want := range map[string]bool{
		"promotion=promote": true, "promotion=yes; x": true, "promotion=committed": true, "promotion=no": false, "promotion = yes": false,
	} {
		if got := committedPromotion(text); got != want {
			t.Errorf("committedPromotion(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestIsStableID(t *testing.T) {
	for id, want := range map[string]bool{
		"A1": true, "a.b_c:d-e": true, "9x": true, "": false, "_a": false, "-a": false, ".a": false,
		"a b": false, "a\n": false, "caf\u00e9": false, "a/b": false,
	} {
		if got := isStableID(id); got != want {
			t.Errorf("isStableID(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestSplitLinesAndCells(t *testing.T) {
	lines := splitLines("a\r\nb\r\n\r\nc\r")
	if want := []string{"a", "b", "", "c\r"}; strings.Join(lines, "|") != strings.Join(want, "|") || len(lines) != len(want) {
		t.Errorf("splitLines = %q, want %q", lines, want)
	}
	if got := splitLines(""); len(got) != 0 {
		t.Errorf("splitLines(\"\") = %q", got)
	}
	cells := splitCells("|| a | b ||")
	if len(cells) != 2 || cells[0] != "a" || cells[1] != "b" {
		t.Errorf("splitCells = %q", cells)
	}
	rows, err := parseTable("| A | B |\n|---|:-:|\n| 1 | 2 |\n| 3 | 4 |\n", []string{"A", "B"})
	if err != nil || len(rows) != 2 || rows[1].line != 4 {
		t.Errorf("parseTable = %v, %v", rows, err)
	}
	if _, err := parseTable("| A | B |\n| 1 |\n", []string{"A", "B"}); err == nil || err.Error() != "line 2: expected 2 cells, got 1" {
		t.Errorf("short row error = %v", err)
	}
}

func TestParseUsize(t *testing.T) {
	str := func(s string) *string { return &s }
	tests := []struct {
		in   *string
		want uint64
		ok   bool
	}{
		{str("0"), 0, true}, {str("+7"), 7, true}, {str("18446744073709551615"), 18446744073709551615, true},
		{str("18446744073709551616"), 0, false}, {str("-1"), 0, false}, {str(""), 0, false}, {str("+"), 0, false},
		{str("1.5"), 0, false}, {str("\u0663"), 0, false}, {nil, 0, false},
	}
	for _, tc := range tests {
		got, ok := parseUsize(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseUsize(%v) = %d, %v; want %d, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

// TestDebugStr expectations come from the Python reference's debug_str.
func TestDebugStr(t *testing.T) {
	tests := map[string]string{
		"plain":      "\"plain\"",
		"a\tb\r\n":   "\"a\\tb\\r\\n\"",
		"q\"\\":      "\"q\\\"\\\\\"",
		"nul\u0000":  "\"nul\\0\"",
		"\u0001":     "\"\\u{1}\"",
		"caf\u00e9":  "\"caf\u00e9\"",
		"z\u200b":    "\"z\\u{200b}\"",
		"e\u0301":    "\"e\\u{301}\"",
		"\u00a0":     "\"\\u{a0}\"",
		"\U0001f600": "\"\U0001f600\"",
		"\u007f":     "\"\\u{7f}\"",
		"\u2028":     "\"\\u{2028}\"",
		"\u20dd":     "\"\\u{20dd}\"",
		"\u3000":     "\"\\u{3000}\"",
		"\u2605":     "\"\u2605\"",
		"\ufeff":     "\"\\u{feff}\"",
		"\ue000":     "\"\\u{e000}\"",
		"\u00ad":     "\"\\u{ad}\"",
		"\u0085":     "\"\\u{85}\"",
		"\u1680":     "\"\\u{1680}\"",
		"\u2060":     "\"\\u{2060}\"",
		"\u2029":     "\"\\u{2029}\"",
		"\u202f":     "\"\\u{202f}\"",
		"\u00b2":     "\"\u00b2\"",
		"\u0663":     "\"\u0663\"",
		"\u3042":     "\"\u3042\"",
		"\u0600":     "\"\\u{600}\"",
		"\u200e":     "\"\\u{200e}\"",
		"\u0903":     "\"\u0903\"",
		"\ufe0f":     "\"\\u{fe0f}\"",
		"\u064b":     "\"\\u{64b}\"",
		"\u0488":     "\"\\u{488}\"",
		"\u3099":     "\"\\u{3099}\"",
		"\u0f3e":     "\"\u0f3e\"",
		"\U0010ffff": "\"\\u{10ffff}\"",
		"\U000e0001": "\"\\u{e0001}\"",
		"\u0300 x":   "\"\\u{300} x\"",
	}
	for in, want := range tests {
		if got := debugStr(in); got != want {
			t.Errorf("debugStr(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestIOMessage(t *testing.T) {
	_, err := os.ReadFile(filepath.Join(t.TempDir(), "missing"))
	if got := ioMessage(err); got != "No such file or directory (os error 2)" {
		t.Errorf("missing file message = %q", got)
	}
	if got := ioMessage(&fs.PathError{Op: "open", Path: "x", Err: fs.ErrPermission}); got != "Permission denied (os error 13)" {
		t.Errorf("permission message = %q", got)
	}
	if got := ioMessage(&fs.PathError{Op: "open", Path: "x", Err: fs.ErrExist}); got != "File exists (os error 17)" {
		t.Errorf("exists message = %q", got)
	}
	if got := ioMessage(errors.New("odd")); got != "odd" {
		t.Errorf("plain message = %q", got)
	}
}

func TestCSVAndJSONQuoting(t *testing.T) {
	if got := csvLine([]string{"a", "b,c", `d"e`, "f\ng", "h\ri", ""}); got != "a,\"b,c\",\"d\"\"e\",\"f\ng\",\"h\ri\",\r\n" {
		t.Errorf("csvLine = %q", got)
	}
	tests := map[string]string{
		"plain": `"plain"`, "a/b<c>&d": `"a/b<c>&d"`, "tab\t": `"tab\t"`, "\x01": `"\u0001"`, "\x7f": "\"\x7f\"",
		"\u2028": "\"\u2028\"", "caf\u00e9": "\"caf\u00e9\"", `q"\`: `"q\"\\"`, "\b\f": `"\b\f"`, "\x1f": `"\u001f"`,
	}
	for in, want := range tests {
		if got := jsonString(in); got != want {
			t.Errorf("jsonString(%q) = %s, want %s", in, got, want)
		}
	}
}

// gitRun runs git in dir and fails the test on error.
func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestRevisionBinding(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	writeFixtures(t, dir)
	donor := filepath.Join(dir, "donor")
	gitRun(t, donor, "init", "-q")
	gitRun(t, donor, "add", ".")
	gitRun(t, donor, "commit", "-q", "-m", "fixture")
	head := gitRun(t, donor, "rev-parse", "HEAD")
	t.Chdir(dir)

	manifestWith := func(name, commit string) {
		text := `{"product":"Prod","repo_roots":{"Prod":"prod","Donor":"donor"},"scope_repos":{"S1":["Donor"]},` +
			`"repo_targets":{"Prod":{"S1":["macOS"]},"Donor":{"S1":["macOS"]}},"repo_revisions":{"Donor":"` + commit + `"}}`
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) (int, string) {
		var stdout, stderr bytes.Buffer
		code := Run(append([]string{"validate-atom-report", "ledger.md", "--mode", "repo-ledger", "--repository", "Donor"}, args...), &stdout, &stderr)
		return code, stdout.String() + stderr.String()
	}

	manifestWith("rev.json", head)
	code, out := run("--manifest", "rev.json", "--require-revisions", "--write-receipt", "receipt.json")
	if code != 0 {
		t.Fatalf("clean bound run failed: %s", out)
	}
	receipt, err := os.ReadFile("receipt.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"revisionBound": true`, `"declaredRevisions": {` + "\n" + `    "Donor": "` + head + `"`, `"commit": "` + head + `"`, `"clean": true`} {
		if !strings.Contains(string(receipt), want) {
			t.Errorf("receipt lacks %q:\n%s", want, receipt)
		}
	}

	manifestWith("wrong.json", strings.Repeat("0", 40))
	code, out = run("--manifest", "wrong.json")
	if code != 1 || !strings.Contains(out, "REVISION_UNPROVEN: repository `Donor` revision mismatch: manifest declares "+strings.Repeat("0", 40)+", source is "+head) {
		t.Errorf("mismatch run = %d %s", code, out)
	}

	if err := os.WriteFile(filepath.Join(donor, "untracked.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out = run("--manifest", "rev.json")
	if code != 0 || !strings.HasPrefix(out, "PASS:") {
		t.Errorf("dirty non-strict run = %d %s", code, out)
	}
	code, out = run("--manifest", "rev.json", "--require-revisions")
	if code != 1 || !strings.Contains(out, "REVISION_UNPROVEN: repository `Donor` source snapshot has tracked or untracked changes") {
		t.Errorf("dirty strict run = %d %s", code, out)
	}

	sub := `{"product":"Prod","repo_roots":{"Prod":"prod","Donor":"donor/src"},"scope_repos":{"S1":["Donor"]},` +
		`"repo_targets":{"Prod":{"S1":["macOS"]},"Donor":{"S1":["macOS"]}},"repo_revisions":{"Donor":"` + head + `"}}`
	if err := os.WriteFile("sub.json", []byte(sub), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out = run("--manifest", "sub.json")
	if code != 1 || !strings.Contains(out, "could not inspect repository snapshot for `Donor`: declared source root is not the repository root") {
		t.Errorf("subdirectory root run = %d %s", code, out)
	}
}

func TestReadTextRejectsInvalidUTF8(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.md")
	if err := os.WriteFile(path, []byte("ok \xff"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readText(path); err == nil || err.Error() != "stream did not contain valid UTF-8" {
		t.Errorf("readText error = %v", err)
	}
}
