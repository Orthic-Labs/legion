package audit

import (
	"slices"
	"strings"
	"testing"
)

// A manifest kept as test input is not a project of the repository; the same manifest elsewhere is.
func TestFixtureFoldersAreNotProjects(t *testing.T) {
	in := toolPlanInput{Paths: []string{"package.json", "app/package.json", "app/testdata/npm/package.json", "bench/fixtures/001/package.json", "my-fixtures-app/package.json"}}
	if got, want := in.dirsHolding("package.json"), []string{"", "app", "my-fixtures-app"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if _, _, active := inspectNginx(toolPlanInput{Paths: []string{"internal/testdata/nginx.conf"}}); active {
		t.Fatal("a fixture nginx.conf was read as a deployed configuration")
	}
}

// Test-only findings stay visible at medium; shipped code and every secret keep their severity.
func TestOnlyNonSecretTestFindingsAreCapped(t *testing.T) {
	for _, c := range []struct{ check, loc, want string }{
		{"dependency.osv", "a/testdata/npm/package-lock.json", "medium"},
		{"security.misuse-resistance", "internal/audit/x_test.go:55", "medium"},
		{"security.misuse-resistance", "src/contest/handler.go:5", "high"},
		{"dependency.osv", "package-lock.json", "high"},
		{"legacy.security.secrets", "a/testdata/key.js:7", "high"},
		{"secrets.current-history", "tests/key.js:7", "high"},
		{"security.credentials", "fixtures/key.js:7", "high"},
	} {
		got := capTestFinding(ToolFinding{Check: c.check, Severity: "high", Location: c.loc, Message: "m"})
		if got.Severity != c.want || (c.want == "medium") != strings.Contains(got.Message, "rated high") {
			t.Errorf("%s %s: %+v", c.check, c.loc, got)
		}
	}
}

func TestArgvPathIsNotTraversal(t *testing.T) {
	rules := func(line string) (out []string) {
		for _, f := range secMisuseFindings(secFile{path: "tool.py", lines: []string{line}}) {
			out = append(out, f.Title)
		}
		return out
	}
	if got := rules("open(sys.argv[1]).read()"); len(got) != 0 {
		t.Fatalf("a command-line path was reported: %v", got)
	}
	if got := rules("open(request.args['p']).read()"); !slices.Contains(got, "path-traversal") {
		t.Fatalf("a request path was not reported: %v", got)
	}
}

// Mypy's syntax-error exit is a complete report only when it was given one file.
func TestMypySyntaxErrorIsAFinding(t *testing.T) {
	in := ToolReadInput{Exit: 2, Inv: ToolInvocation{Files: []string{"a.py"}},
		Stdout: []byte("a.py:1:2: error: Expected a statement  [syntax]\nFound 1 error in 1 file (errors prevented further checking)\n")}
	if out, err := readMypy(in); err != nil || len(out) != 1 {
		t.Fatalf("%v %v", out, err)
	}
	in.Inv.Files = []string{"a.py", "b.py"}
	if _, err := readMypy(in); err == nil {
		t.Fatal("an unchecked second file was accepted as examined")
	}
}
