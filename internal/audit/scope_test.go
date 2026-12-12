package audit

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func mustClassify(t *testing.T, paths ...string) Scope {
	t.Helper()
	s, err := Classify(paths)
	if err != nil {
		t.Fatalf("Classify(%q): %v", paths, err)
	}
	return s
}

func eq(t *testing.T, name string, got []string, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %#v, want %#v", name, got, want)
	}
}

func TestClassifyRejectsInvalidInput(t *testing.T) {
	cases := map[string][]string{
		"nil":          nil,
		"empty":        {},
		"empty path":   {"a.go", ""},
		"root":         {"."},
		"absolute":     {"/a.go"},
		"trailing":     {"a/"},
		"double slash": {"a//b.go"},
		"dot segment":  {"./a.go"},
		"escape":       {"../a.go"},
		"inner escape": {"a/../b.go"},
		"bare escape":  {".."},
		"trailing dot": {"a/."},
		"trailing dd":  {"a/.."},
		"invalid utf8": {"a\xff.go"},
		"nul":          {"a\x00.go"},
		"nul in dir":   {"a/\x00/b.go"},
		"duplicate":    {"a.go", "b.go", "a.go"},
	}
	for name, paths := range cases {
		if _, err := Classify(paths); err == nil {
			t.Errorf("%s: expected error for %q", name, paths)
		}
	}
	if _, err := Classify([]string{"a.go", "A.go"}); err != nil {
		t.Errorf("case-distinct paths must be accepted: %v", err)
	}
}

func TestClassifyGoDiscovery(t *testing.T) {
	s := mustClassify(t,
		"go.mod",
		"go.work",
		"main.go",
		"qualification-gate/src/go.mod",
		"qualification-gate/src/main.go",
		"tools/x/go.mod",
		"tools/x/y_test.go",
	)
	eq(t, "modules", s.Go.Modules, "go.mod", "qualification-gate/src/go.mod", "tools/x/go.mod")
	eq(t, "nested", s.Go.NestedModules, "qualification-gate/src/go.mod", "tools/x/go.mod")
	eq(t, "workspaces", s.Go.Workspaces, "go.work")
	eq(t, "sources", s.Go.Sources, "main.go", "qualification-gate/src/main.go", "tools/x/y_test.go")
	if s.Unclassified == nil || len(s.Unclassified) != 0 {
		t.Errorf("unclassified = %#v, want empty", s.Unclassified)
	}
}

func TestClassifyStandaloneModuleWithoutAncestor(t *testing.T) {
	s := mustClassify(t, "sub/go.mod", "sub/a.go")
	eq(t, "modules", s.Go.Modules, "sub/go.mod")
	eq(t, "nested", s.Go.NestedModules)
	eq(t, "standalone", s.Go.StandaloneModules, "sub/go.mod")
}

func TestClassifyNestedVersusStandaloneModules(t *testing.T) {
	s := mustClassify(t,
		"go.mod",
		"a/go.mod",
		"a/b/c/go.mod",
		"x/y/go.mod",
		"x/y/z/go.mod",
		"w/go.mod",
		"wx/go.mod",
	)
	eq(t, "modules", s.Go.Modules, "a/b/c/go.mod", "a/go.mod", "go.mod", "w/go.mod", "wx/go.mod", "x/y/go.mod", "x/y/z/go.mod")
	eq(t, "nested", s.Go.NestedModules, "a/b/c/go.mod", "a/go.mod", "w/go.mod", "wx/go.mod", "x/y/go.mod", "x/y/z/go.mod")
	eq(t, "standalone", s.Go.StandaloneModules)

	s = mustClassify(t, "a/go.mod", "a/b/c/go.mod", "x/y/go.mod", "x/y/z/go.mod", "w/go.mod", "wx/go.mod")
	eq(t, "nested", s.Go.NestedModules, "a/b/c/go.mod", "x/y/z/go.mod")
	eq(t, "standalone", s.Go.StandaloneModules, "a/go.mod", "w/go.mod", "wx/go.mod", "x/y/go.mod")
}

func TestClassifyNonportablePathsAreOpaqueAndVisible(t *testing.T) {
	paths := []string{
		"a\tb.go",
		"back\\slash.ts",
		"co:lon.rs",
		"C:/a.go",
		"dir/new\nline.py",
		"notes\tfile",
		"ok.go",
		"aux/x.go",
		"trail./y.go",
	}
	s := mustClassify(t, paths...)
	if s.Total != len(paths) {
		t.Errorf("total = %d, want %d", s.Total, len(paths))
	}
	if s.Classified+len(s.Unclassified) != s.Total {
		t.Errorf("classified %d + unclassified %d != total %d", s.Classified, len(s.Unclassified), s.Total)
	}
	eq(t, "unclassified", s.Unclassified, "notes\tfile")
	eq(t, "sources", s.Go.Sources, "C:/a.go", "a\tb.go", "aux/x.go", "ok.go", "trail./y.go")
	eq(t, "typescript", s.Stacks.TypeScript, "back\\slash.ts")
	eq(t, "rust", s.Stacks.Rust, "co:lon.rs")
	eq(t, "python", s.Stacks.Python, "dir/new\nline.py")
	eq(t, "nonportable", s.Flags.Nonportable,
		"C:/a.go", "a\tb.go", "aux/x.go", "back\\slash.ts", "co:lon.rs", "dir/new\nline.py", "notes\tfile", "trail./y.go")
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var back Scope
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s, back) {
		t.Errorf("json round trip changed bytes:\n%+v\n%+v", s, back)
	}
}

func TestClassifyPortablePathsAreNotFlagged(t *testing.T) {
	s := mustClassify(t, "src/main.go", "docs/a b.md", "console/x.go", "src/auxiliary.go", "com10/a.go")
	eq(t, "nonportable", s.Flags.Nonportable)
}

func TestClassifyTauriConfigForms(t *testing.T) {
	s := mustClassify(t,
		"src-tauri/tauri.conf.json5",
		"src-tauri/tauri.linux.conf.json",
		"src-tauri/tauri.windows.conf.json5",
		"src-tauri/tauri.macos.conf.json5",
		"src-tauri/Tauri.toml",
		"src-tauri/Tauri.android.toml",
		"src-tauri/capabilities/main.json5",
		"src-tauri/capabilities/extra.toml",
		"other/capabilities/x.json",
		"src-tauri/other.conf.json5",
	)
	eq(t, "tauri", s.Stacks.Tauri,
		"src-tauri/Tauri.android.toml",
		"src-tauri/Tauri.toml",
		"src-tauri/capabilities/extra.toml",
		"src-tauri/capabilities/main.json5",
		"src-tauri/tauri.conf.json5",
		"src-tauri/tauri.linux.conf.json",
		"src-tauri/tauri.macos.conf.json5",
		"src-tauri/tauri.windows.conf.json5",
	)
	eq(t, "unclassified", s.Unclassified, "other/capabilities/x.json", "src-tauri/other.conf.json5")
}

func TestClassifyStackEvidence(t *testing.T) {
	s := mustClassify(t,
		"app/main.py",
		"pyproject.toml",
		"requirements-dev.txt",
		"web/index.js",
		"web/index.mjs",
		"web/lib.ts",
		"web/types.d.ts",
		"tsconfig.base.json",
		"package.json",
		"pnpm-lock.yaml",
		"src-tauri/tauri.conf.json",
		"src-tauri/capabilities/default.json",
		"src-tauri/src/main.rs",
		"Cargo.toml",
		"db/001.sql",
		".github/workflows/ci.yml",
		".github/workflows/release.yaml",
		"README.md",
	)
	eq(t, "python", s.Stacks.Python, "app/main.py", "pyproject.toml", "requirements-dev.txt")
	eq(t, "javascript", s.Stacks.JavaScript, "web/index.js", "web/index.mjs")
	eq(t, "typescript", s.Stacks.TypeScript, "tsconfig.base.json", "web/lib.ts", "web/types.d.ts")
	eq(t, "node", s.Stacks.Node, "package.json", "pnpm-lock.yaml")
	eq(t, "rust", s.Stacks.Rust, "Cargo.toml", "src-tauri/src/main.rs")
	eq(t, "tauri", s.Stacks.Tauri, "src-tauri/capabilities/default.json", "src-tauri/tauri.conf.json")
	eq(t, "sql", s.Stacks.SQL, "db/001.sql")
	eq(t, "workflows", s.Stacks.Workflows, ".github/workflows/ci.yml", ".github/workflows/release.yaml")
	eq(t, "unclassified", s.Unclassified, "README.md")
}

func TestClassifyReactIsEvidenceNotVerdict(t *testing.T) {
	s := mustClassify(t, "ui/App.tsx", "ui/Legacy.jsx", "ui/util.ts", "ui/plain.js")
	eq(t, "jsx_tsx", s.Stacks.React.JSXTSX, "ui/App.tsx", "ui/Legacy.jsx")
	eq(t, "confirmed", s.Stacks.React.Confirmed)
	eq(t, "typescript", s.Stacks.TypeScript, "ui/App.tsx", "ui/util.ts")
	eq(t, "javascript", s.Stacks.JavaScript, "ui/Legacy.jsx", "ui/plain.js")
}

func TestClassifyAccountsForEveryPath(t *testing.T) {
	paths := []string{"a.go", "b.py", "LICENSE", "docs/notes.md", "vendor/x.go", "testdata/in.py", ".hidden/z.rs", "Makefile"}
	s := mustClassify(t, paths...)
	if s.Total != len(paths) {
		t.Errorf("total = %d, want %d", s.Total, len(paths))
	}
	if s.Classified+len(s.Unclassified) != s.Total {
		t.Errorf("classified %d + unclassified %d != total %d", s.Classified, len(s.Unclassified), s.Total)
	}
	eq(t, "unclassified", s.Unclassified, "LICENSE", "Makefile", "docs/notes.md")
	if s.Classified != 5 {
		t.Errorf("classified = %d, want 5", s.Classified)
	}
}

func TestClassifyFlagsNeverSkip(t *testing.T) {
	s := mustClassify(t,
		"vendor/lib/a.go",
		"web/node_modules/pkg/index.js",
		"pkg/testdata/case.py",
		"fixtures/app.ts",
		".hidden/z.rs",
		".github/workflows/ci.yml",
		"src/ok.go",
	)
	eq(t, "vendor", s.Flags.Vendor, "vendor/lib/a.go", "web/node_modules/pkg/index.js")
	eq(t, "fixtures", s.Flags.Fixtures, "fixtures/app.ts", "pkg/testdata/case.py")
	eq(t, "hidden", s.Flags.Hidden, ".github/workflows/ci.yml", ".hidden/z.rs")
	eq(t, "sources", s.Go.Sources, "src/ok.go", "vendor/lib/a.go")
	eq(t, "javascript", s.Stacks.JavaScript, "web/node_modules/pkg/index.js")
	eq(t, "python", s.Stacks.Python, "pkg/testdata/case.py")
	eq(t, "rust", s.Stacks.Rust, ".hidden/z.rs")
	if s.Classified != 7 || len(s.Unclassified) != 0 {
		t.Errorf("classified=%d unclassified=%q, want 7 and none", s.Classified, s.Unclassified)
	}
}

func TestClassifyIsOrderIndependentAndPure(t *testing.T) {
	a := []string{"z.go", "a/go.mod", "b.py", "m.tsx", "README"}
	b := []string{"README", "m.tsx", "b.py", "a/go.mod", "z.go"}
	keep := append([]string(nil), a...)
	sa := mustClassify(t, a...)
	sb := mustClassify(t, b...)
	if !reflect.DeepEqual(sa, sb) {
		t.Errorf("order changed result:\n%+v\n%+v", sa, sb)
	}
	if !reflect.DeepEqual(a, keep) {
		t.Errorf("input mutated: %q", a)
	}
}

func TestClassifyJSONHasNoNulls(t *testing.T) {
	s := mustClassify(t, "only.go")
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "null") {
		t.Errorf("json contains null: %s", raw)
	}
	for _, key := range []string{`"go_modules"`, `"nested_modules"`, `"jsx_tsx"`, `"unclassified":[]`, `"total":1`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("json missing %s: %s", key, raw)
		}
	}
}
