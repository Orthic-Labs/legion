package audit

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func repoFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func repoGit(t *testing.T, root string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// repoGitFixture is a committed git repository holding the files; it skips when git is not on PATH.
func repoGitFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}
	root := repoFixture(t, files)
	repoGit(t, root, "-c", "init.defaultBranch=main", "init")
	repoGit(t, root, "add", "-A")
	repoGit(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-m", "init")
	return root
}

func repoOutcome(t *testing.T, root, check string) ToolOutcome {
	t.Helper()
	res := RunToolTable(context.Background(), realPath(t, root), frozenOf(t, root), ToolTableOptions{Applicable: map[string]bool{check: true}})
	return res.Outcomes[check]
}

// repoExpect wants a finding with this rule, severity and file.
func repoExpect(t *testing.T, o ToolOutcome, rule, severity, file string) {
	t.Helper()
	for _, f := range o.Findings {
		if f.Title == rule && f.Severity == severity && locationPath(f.Location) == file {
			return
		}
	}
	t.Fatalf("want %s %s at %q; got %+v (gaps %v)", rule, severity, file, o.Findings, o.Gaps)
}

// repoExpectClean wants the check to have run and to have found nothing.
func repoExpectClean(t *testing.T, o ToolOutcome) {
	t.Helper()
	if !o.Active {
		t.Fatalf("check did not run: gaps %v", o.Gaps)
	}
	if len(o.Findings) > 0 {
		t.Fatalf("want no findings; got %+v", o.Findings)
	}
}

type repoCase struct {
	name, check, rule, severity, file string
	pos, neg                          map[string]string
}

func TestRepoLineChecks(t *testing.T) {
	cases := []repoCase{
		{name: "javascript empty catch", check: "code.javascript", rule: "empty-catch", severity: "medium", file: "src/a.js",
			pos: map[string]string{"src/a.js": "try { x() } catch (e) {}\n"},
			neg: map[string]string{"src/a.js": "try { x() } catch (e) { throw e }\n"}},
		{name: "javascript empty catch across lines", check: "code.javascript", rule: "empty-catch", severity: "medium", file: "src/a.js",
			pos: map[string]string{"src/a.js": "try {\n  x();\n} catch (e) {\n}\n"},
			neg: map[string]string{"src/a.js": "try {\n  x();\n} catch (e) {\n  log(e);\n}\n"}},
		{name: "javascript debugger", check: "code.javascript", rule: "debug-leftover", severity: "low", file: "src/a.js",
			pos: map[string]string{"src/a.js": "debugger;\n"},
			neg: map[string]string{"src/a.js": "const d = 1;\n"}},
		{name: "javascript eval", check: "code.javascript", rule: "dynamic-eval", severity: "medium", file: "src/a.js",
			pos: map[string]string{"src/a.js": "const v = eval(code);\n"},
			neg: map[string]string{"src/a.js": "const v = evaluate(code);\n"}},
		{name: "dotnet Debugger.Break", check: "code.dotnet", rule: "debug-leftover", severity: "low", file: "src/A.cs",
			pos: map[string]string{"src/A.cs": "class A { void F() { Debugger.Break(); } }\n"},
			neg: map[string]string{"src/A.cs": "class A { void F() { Console.WriteLine(1); } }\n"}},
		{name: "dotnet empty catch", check: "code.dotnet", rule: "empty-catch", severity: "medium", file: "src/A.cs",
			pos: map[string]string{"src/A.cs": "class A { void F() { try { G(); } catch (Exception e) { } } }\n"},
			neg: map[string]string{"src/A.cs": "class A { void F() { try { G(); } catch (Exception e) { H(e); } } }\n"}},
		{name: "jvm printStackTrace", check: "code.jvm", rule: "debug-leftover", severity: "low", file: "src/A.java",
			pos: map[string]string{"src/A.java": "class A { void f(Exception e) { e.printStackTrace(); } }\n"},
			neg: map[string]string{"src/A.java": "class A { void f() { log(); } }\n"}},
		{name: "jvm System.out", check: "code.jvm", rule: "debug-leftover", severity: "low", file: "src/A.kt",
			pos: map[string]string{"src/A.kt": "fun f() { System.out.println(1) }\n"},
			neg: map[string]string{"src/A.kt": "fun f() { log(1) }\n"}},
		{name: "mobile force try", check: "code.mobile", rule: "force-try", severity: "medium", file: "src/A.swift",
			pos: map[string]string{"src/A.swift": "let v = try! parse()\n"},
			neg: map[string]string{"src/A.swift": "let v = try parse()\n"}},
		{name: "mobile force cast", check: "code.mobile", rule: "force-cast", severity: "low", file: "src/B.swift",
			pos: map[string]string{"src/B.swift": "let v = x as! Int\n"},
			neg: map[string]string{"src/B.swift": "let v = x as Int\n"}},
		{name: "mobile NSLog", check: "code.mobile", rule: "debug-leftover", severity: "low", file: "src/C.m",
			pos: map[string]string{"src/C.m": "NSLog(@\"x\");\n"},
			neg: map[string]string{"src/C.m": "[self log:@\"x\"];\n"}},
		{name: "rust ok discarded", check: "code.rust", rule: "error-swallowed", severity: "medium", file: "src/lib.rs",
			pos: map[string]string{"src/lib.rs": "fn f() {\n    parse().ok();\n}\n"},
			neg: map[string]string{"src/lib.rs": "fn f() -> Result<(), E> {\n    parse()?;\n    Ok(())\n}\n"}},
		{name: "rust let underscore", check: "code.rust", rule: "error-swallowed", severity: "medium", file: "src/z.rs",
			pos: map[string]string{"src/z.rs": "fn f() {\n    let _ = send();\n}\n"},
			neg: map[string]string{"src/z.rs": "fn f() {\n    let v = send()?;\n}\n"}},
		{name: "rust dbg", check: "code.rust", rule: "debug-leftover", severity: "low", file: "src/x.rs",
			pos: map[string]string{"src/x.rs": "fn f() {\n    dbg!(1);\n}\n"},
			neg: map[string]string{"src/x.rs": "fn f() {}\n"}},
		{name: "rust todo", check: "code.rust", rule: "placeholder-macro", severity: "medium", file: "src/y.rs",
			pos: map[string]string{"src/y.rs": "fn f() {\n    todo!()\n}\n"},
			neg: map[string]string{"src/y.rs": "fn f() {}\n"}},
		{name: "long tail oversized", check: "code.long-tail", rule: "oversized-file", severity: "low", file: "src/big.scala",
			pos: map[string]string{"src/big.scala": strings.Repeat("val x = 1\n", 1501)},
			neg: map[string]string{"src/big.scala": "val x = 1\n"}},
		{name: "architecture cycle", check: "architecture.core", rule: "import-cycle", severity: "medium", file: "src/a.ts",
			pos: map[string]string{"src/a.ts": "import { b } from './b';\n", "src/b.ts": "import { a } from './a';\n"},
			neg: map[string]string{"src/a.ts": "import { b } from './b';\n", "src/b.ts": "export const b = 1;\n"}},
		{name: "architecture python cycle", check: "architecture.core", rule: "import-cycle", severity: "medium", file: "pkg/a.py",
			pos: map[string]string{"pkg/__init__.py": "", "pkg/a.py": "from . import b\n", "pkg/b.py": "from . import a\n"},
			neg: map[string]string{"pkg/__init__.py": "", "pkg/a.py": "from . import b\n", "pkg/b.py": "X = 1\n"}},
		{name: "architecture rust cycle", check: "architecture.core", rule: "import-cycle", severity: "medium", file: "src/a.rs",
			pos: map[string]string{"src/lib.rs": "mod a;\n", "src/a.rs": "mod lib;\n"},
			neg: map[string]string{"src/lib.rs": "mod a;\n", "src/a.rs": "pub fn f() {}\n"}},
		{name: "decomposition runtime", check: "legacy.architecture.decomposition", rule: "decomposition-review", severity: "medium", file: "src/big.ts",
			pos: map[string]string{"src/big.ts": strings.Repeat("const x = 1;\n", 401)},
			neg: map[string]string{"src/small.ts": "const x = 1;\n"}},
		{name: "decomposition test", check: "legacy.architecture.decomposition", rule: "decomposition-review", severity: "low", file: "tests/big.test.ts",
			pos: map[string]string{"tests/big.test.ts": strings.Repeat("const x = 1;\n", 401)},
			neg: map[string]string{"tests/small.test.ts": "const x = 1;\n"}},
		{name: "debt markers", check: "legacy.quality.debt-markers", rule: "debt-markers", severity: "low", file: "notes.txt",
			pos: map[string]string{"notes.txt": "first line\n// TODO: fix this\nFIXME later\n"},
			neg: map[string]string{"notes.txt": "todos and hacker things\n"}},
		{name: "empty source file", check: "legacy.quality.negative-space", rule: "empty-source-file", severity: "low", file: "src/empty.ts",
			pos: map[string]string{"src/empty.ts": "  \n\t\n"},
			neg: map[string]string{"src/full.ts": "export {};\n", "pkg/__init__.py": ""}},
		{name: "fake assertion", check: "test-quality.core", rule: "fake-assertion", severity: "medium", file: "tests/fake.test.ts",
			pos: map[string]string{"tests/fake.test.ts": "it('fake', () => { expect(true).toBe(true); });\n"},
			neg: map[string]string{"src/covered.ts": "export const y = 2;\n", "tests/covered.test.ts": "it('works', () => { expect(y).toBe(2); });\n"}},
		{name: "test without assertion", check: "test-quality.core", rule: "test-without-assertion", severity: "medium", file: "tests/empty.test.ts",
			pos: map[string]string{"tests/empty.test.ts": "it('does nothing', () => {});\n"},
			neg: map[string]string{"src/covered.ts": "export const y = 2;\n", "tests/covered.test.ts": "it('works', () => { expect(y).toBe(2); });\n"}},
		{name: "untested source", check: "test-quality.core", rule: "untested-source", severity: "low", file: "src/lonely.ts",
			pos: map[string]string{"src/lonely.ts": "export const x = 1;\n"},
			neg: map[string]string{"src/covered.ts": "export const y = 2;\n", "tests/covered.test.ts": "it('works', () => { expect(y).toBe(2); });\n"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repoExpect(t, repoOutcome(t, repoFixture(t, c.pos), c.check), c.rule, c.severity, c.file)
			repoExpectClean(t, repoOutcome(t, repoFixture(t, c.neg), c.check))
		})
	}
}

func TestRepoRequirementsTraceability(t *testing.T) {
	const check = "requirements.traceability"
	o := repoOutcome(t, repoFixture(t, map[string]string{
		"docs/spec.md":      "REQ-1 REQ-2 REQ-3 REQ-4 REQ-5\n",
		"src/app.go":        "package app // REQ-1 and REQ-4\n",
		"tests/app_test.go": "package app // REQ-1 and REQ-5\n",
	}), check)
	repoExpect(t, o, "requirement-missing", "medium", "docs/spec.md")
	repoExpect(t, o, "requirement-untested", "low", "docs/spec.md")
	repoExpect(t, o, "requirement-unimplemented", "medium", "docs/spec.md")
	for _, f := range o.Findings {
		if strings.HasPrefix(f.Message, "REQ-1 ") {
			t.Fatalf("REQ-1 is in code and tests; got %+v", f)
		}
	}
	repoExpectClean(t, repoOutcome(t, repoFixture(t, map[string]string{
		"docs/spec.md":      "REQ-1\n",
		"src/app.go":        "package app // REQ-1\n",
		"tests/app_test.go": "package app // REQ-1\n",
	}), check))
}

func TestRepoGitWorkTree(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}
	dirty := repoGitFixture(t, map[string]string{"a.txt": "a\n"})
	if err := os.WriteFile(filepath.Join(dirty, "b.txt"), []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repoExpect(t, repoOutcome(t, dirty, "legacy.core.repo"), "uncommitted-changes", "low", "")
	repoExpectClean(t, repoOutcome(t, repoGitFixture(t, map[string]string{"a.txt": "a\n"}), "legacy.core.repo"))
	o := repoOutcome(t, repoFixture(t, map[string]string{"a.txt": "a\n"}), "legacy.core.repo")
	if !slices.Contains(o.Gaps, "not-a-git-repository") {
		t.Fatalf("want gap not-a-git-repository; got %v", o.Gaps)
	}
}

func TestRepoTauri(t *testing.T) {
	pos := repoFixture(t, map[string]string{
		"src-tauri/capabilities/default.json": `{"permissions": ["shell:allow-execute"]}`,
		"src-tauri/src/main.rs":               "fn main() {}\n",
		"src/app.ts":                          "invoke('greet_user');\n",
	})
	caps := repoOutcome(t, pos, "legacy.tauri.capabilities")
	repoExpect(t, caps, "broad-capability", "medium", "src-tauri/capabilities/default.json")
	repoExpect(t, caps, "config-missing", "high", "src-tauri/capabilities/default.json")
	for _, f := range caps.Findings {
		if f.Title == "unregistered-command" {
			t.Fatalf("unmatched invokes belong to legacy.tauri.contract-mirror only; got %+v", f)
		}
	}
	repoExpect(t, repoOutcome(t, pos, "legacy.tauri.contract-mirror"), "contract-missing", "high", "src/app.ts")

	// Prose in Markdown is documentation, not a frontend invoke.
	doc := repoFixture(t, map[string]string{
		"src-tauri/src/main.rs": "fn main() {}\n",
		"docs/contracts/ui.md":  "Call `invoke('ghost_command')` from the shell.\n",
		"src/app.ts":            "export {};\n",
	})
	repoExpectClean(t, repoOutcome(t, doc, "legacy.tauri.contract-mirror"))

	neg := repoFixture(t, map[string]string{
		"src-tauri/tauri.conf.json":           `{"app": {}}`,
		"src-tauri/capabilities/default.json": `{"windows": ["main"], "permissions": ["core:default"]}`,
		"src-tauri/src/main.rs":               "#[tauri::command]\nfn greet_user() {}\n",
		"src/app.ts":                          "invoke('greet_user');\n",
	})
	repoExpectClean(t, repoOutcome(t, neg, "legacy.tauri.capabilities"))
	repoExpectClean(t, repoOutcome(t, neg, "legacy.tauri.contract-mirror"))

	allow := repoFixture(t, map[string]string{
		"src-tauri/tauri.conf.json": `{"permissions": ["allow-all"]}`,
		"src-tauri/src/main.rs":     "fn main() {}\n",
	})
	repoExpect(t, repoOutcome(t, allow, "legacy.tauri.contract-mirror"), "broad-permission", "medium", "src-tauri/tauri.conf.json")
}
