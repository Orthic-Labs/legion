package hooks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/lifecycle"
)

func TestCleanupMatchesTheDiffChecksOfChecksPy(t *testing.T) {
	cases := []struct {
		name  string
		path  string
		added []stopLine
		ws    bool
		want  []string
	}{
		{"js debug output and debugger", "a.js", []stopLine{{1, "  debugger;"}, {2, "foo(); console.debug('x')"}, {3, "  * console.log(1)"}, {4, "x = 1 // console.log(2)"}}, false, []string{
			`a.js:2: debug output left in: foo(); console.debug('x')`,
			`a.js:4: debug output left in: x = 1 // console.log(2)`,
			`a.js:1: debug output left in: debugger;`,
		}},
		{"go print and empty err branch", "a.go", []stopLine{{1, `fmt.Println("DEBUG")`}, {2, `if err != nil {}`}, {3, `if err != nil {`}, {4, `}`}, {5, `panic("todo")`}}, false, []string{
			`a.go:1: debug output left in: fmt.Println("DEBUG")`,
			`a.go:2: empty catch/except swallows the error`,
			`a.go:3: empty catch/except swallows the error`,
			`a.go:5: placeholder/stub: panic("todo")`,
		}},
		{"rust", "a.rs", []stopLine{{1, "dbg!(x);"}, {2, "    todo!()"}, {3, "unimplemented!()"}}, false, []string{
			`a.rs:1: debug output left in: dbg!(x);`,
			`a.rs:2: placeholder/stub: todo!()`,
			`a.rs:3: placeholder/stub: unimplemented!()`,
		}},
		{"php", "a.php", []stopLine{{1, "var_dump($x);"}, {2, "dd($y)"}}, false, []string{
			`a.php:1: debug output left in: var_dump($x);`,
			`a.php:2: debug output left in: dd($y)`,
		}},
		{"ruby", "a.rb", []stopLine{{1, "binding.pry"}, {2, "x rescue nil; end"}}, false, []string{
			`a.rb:1: debug output left in: binding.pry`,
			`a.rb:2: empty catch/except swallows the error`,
		}},
		{"java", "A.java", []stopLine{{1, `System.out.println("DEBUG");`}, {2, "e.printStackTrace();"}}, false, []string{
			`A.java:1: debug output left in: System.out.println("DEBUG");`,
			`A.java:2: debug output left in: e.printStackTrace();`,
		}},
		{"python debug output", "a.py", []stopLine{{1, "import pdb; pdb.set_trace()"}, {2, "breakpoint()"}, {3, "print('HERE')"}, {4, `print(f"debug: {x}")`}}, false, []string{
			`a.py:1: debug output left in: import pdb; pdb.set_trace()`,
			`a.py:2: debug output left in: breakpoint()`,
			`a.py:3: debug output left in: print('HERE')`,
			`a.py:4: debug output left in: print(f"debug: {x}")`,
		}},
		{"console is allowed in scripts", "scripts/run.ts", []stopLine{{1, `console.log("fine")`}}, false, nil},
		{"console is reported in a view", "view.ts", []stopLine{{1, `console.log("x")`}, {2, `// console.log("y")`}}, false, []string{
			`view.ts:1: debug output left in: console.log("x")`,
		}},
		{"two commented-out runs", "a.py", []stopLine{{1, "# import os"}, {2, "# x = 1"}, {3, "# y = 2 "}, {5, "# z = 3"}, {6, "# w = 4"}, {7, "# q = 5"}}, false, []string{
			`a.py:1-3: commented-out code (3 lines)`,
			`a.py:5-7: commented-out code (3 lines)`,
		}},
		{"two commented lines and a triple slash break a run", "a.js", []stopLine{{1, "// foo();"}, {2, "// bar();"}, {4, "/// baz();"}, {5, "// a();"}, {6, "// b();"}, {7, "// c();"}, {8, "// d();"}}, false, []string{
			`a.js:5-8: commented-out code (4 lines)`,
		}},
		{"shebang, attribute and double dash comments", "a.sh", []stopLine{{1, "#!/bin/sh"}, {2, "#: x = 1"}, {3, "#[derive(x)]"}, {4, "-- select(1);"}, {5, "-- x = 2"}, {6, "-- y = 3"}}, false, []string{
			`a.sh:4-6: commented-out code (3 lines)`,
		}},
		{"empty catch on one line and across two", "a.js", []stopLine{{1, "try {"}, {2, "} catch (e) {"}, {3, "}"}, {4, "p.catch(() => {})"}, {5, "} catch (e) { }"}}, false, []string{
			`a.js:2: empty catch/except swallows the error`,
			`a.js:4: empty catch/except swallows the error`,
			`a.js:5: empty catch/except swallows the error`,
		}},
		{"empty except on one line", "a.py", []stopLine{{1, "try:"}, {2, "    y = 1"}, {3, "except Exception: pass"}}, false, []string{
			`a.py:3: empty catch/except swallows the error`,
		}},
		{"a skipped error that the code names", "a.py", []stopLine{{1, "except w.error:"}, {2, "    pass"}, {3, "except (OSError, ValueError) as e: pass"}, {4, "except:"}, {5, "    pass"}, {6, "except (OSError, Exception): pass"}}, false, []string{
			`a.py:4: empty catch/except swallows the error`,
			`a.py:6: empty catch/except swallows the error`,
		}},
		{"empty except across two lines", "a.py", []stopLine{{7, "    except Exception:"}, {8, "        pass"}}, false, []string{
			`a.py:7: empty catch/except swallows the error`,
		}},
		{"stubs", "a.ts", []stopLine{{1, "throw new Error('not implemented')"}, {2, "// stub"}, {3, "x = 1 // FIXME: hardcode this later"}, {4, "# placeholder"}}, false, []string{
			`a.ts:1: placeholder/stub: throw new Error('not implemented')`,
			`a.ts:2: placeholder/stub: // stub`,
			`a.ts:3: placeholder/stub: x = 1 // FIXME: hardcode this later`,
			`a.ts:4: placeholder/stub: # placeholder`,
		}},
		{"todo stub and unimplemented error", "dbg.py", []stopLine{{10, "raise NotImplementedError"}, {11, "# TODO: implement later"}}, false, []string{
			`dbg.py:10: placeholder/stub: raise NotImplementedError`,
			`dbg.py:11: placeholder/stub: # TODO: implement later`,
		}},
		{"whitespace-only change", "a.py", nil, true, []string{
			`a.py: whitespace/formatting-only change (unrelated churn?)`,
		}},
	}
	for _, tc := range cases {
		got := hgCleanup(tc.path, tc.added, hgChange{wsOnly: tc.ws})
		if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

func TestCleanupCommentMarkersHaveNoLookahead(t *testing.T) {
	cases := []struct {
		line string
		body string
		ok   bool
	}{
		{"// foo();", " foo();", true},
		{"///x", "", false},
		{"//", "", true},
		{"#", "", true},
		{"#!/bin/sh", "", false},
		{"#: x", "", false},
		{"#[derive]", "", false},
		{"# [ok]", " [ok]", true},
		{"-- x", "x", true},
		{"--x", "", false},
		{"  # indented", " indented", true},
		{"x = 1 # tail", "", false},
	}
	for _, tc := range cases {
		body, ok := hgCommentBody(tc.line)
		if body != tc.body || ok != tc.ok {
			t.Errorf("%q: got (%q, %v), want (%q, %v)", tc.line, body, ok, tc.body, tc.ok)
		}
	}
}

func complexityChange(added []stopLine, removed []string, before string, isNew, deleted bool) hgChange {
	return hgChange{added: added, removed: removed, beforeText: before, isNew: isNew, deleted: deleted}
}

func writeComplexityFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	proj := t.TempDir()
	for name, text := range files {
		full := filepath.Join(proj, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return proj
}

func TestComplexityReadsNewDependenciesFromEveryManifest(t *testing.T) {
	proj := writeComplexityFiles(t, map[string]string{
		"package.json":       `{"dependencies": {"zeta": "1", "alpha": "2"}, "peerDependencies": {"react": "1"}}`,
		"pyproject.toml":     "[project]\ndependencies = [\n  \"requests\",\n  \"httpx>=0.2\",\n]\n[tool.poetry.dependencies]\npython = \"^3\"\nrich = \"1\"\n[build-system]\nrequires = [\"setuptools\"]\n",
		"Cargo.toml":         "[package]\nname = \"x\"\n[dependencies]\nserde = \"1\"\ntokio = { version = \"1\" }\n[dev-dependencies]\ncriterion = \"0.5\"\n",
		"tests/package.json": `{"devDependencies": {"jest": "1"}}`,
	})
	changes := []hgPathChange{
		{"package.json", complexityChange(nil, nil, `{"dependencies": {"alpha": "2"}}`, false, false)},
		{"pyproject.toml", complexityChange([]stopLine{{1, "[project]"}, {2, "dependencies = ["}, {3, `  "requests",`}, {4, `  "httpx>=0.2",`}, {7, `python = "^3"`}, {8, `rich = "1"`}, {10, `requires = ["setuptools"]`}}, nil, "", false, false)},
		{"Cargo.toml", complexityChange([]stopLine{{3, "[dependencies]"}, {4, `serde = "1"`}, {5, `tokio = { version = "1" }`}, {7, `criterion = "0.5"`}}, nil, "", false, false)},
		{"go.mod", complexityChange([]stopLine{{1, "module x"}, {3, "require github.com/foo/bar v1.2.3"}, {4, "\tgolang.org/x/text v0.3.0"}, {5, "\tbad v1"}}, nil, "", false, false)},
		{"requirements-dev.txt", complexityChange([]stopLine{{1, "flask==2"}, {2, "# c"}, {3, "-r base.txt"}, {4, "  Django>=3"}}, nil, "", false, false)},
		{"Gemfile", complexityChange([]stopLine{{1, "gem 'rails'"}, {2, `  gem "rack", "~> 2"`}}, nil, "", false, false)},
		{"tests/package.json", complexityChange(nil, nil, "{}", false, false)},
	}
	got := hgComplexity(changes, "", 3, proj)
	want := []string{"new dependencies: zeta, react, requests, httpx, python, rich, serde, tokio, criterion, github.com/foo/bar, golang.org/x/text, flask, Django, rails, rack, jest"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("manifests:\n got %q\nwant %q", got, want)
	}
	got = hgComplexity(changes, "we add zeta, httpx, serde, bar, rails; criterion and flask too", 3, proj)
	want = []string{"new dependencies: react, requests, python, rich, tokio, github.com/foo/bar, golang.org/x/text, Django, rack, jest"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("justified:\n got %q\nwant %q", got, want)
	}
	if got := hgComplexity([]hgPathChange{{"package.json", complexityChange(nil, nil, `{"dependencies": {"alpha": "2"}}`, false, true)}}, "", 3, proj); len(got) != 0 {
		t.Errorf("a deleted manifest adds nothing: %q", got)
	}
	got = hgComplexity([]hgPathChange{{"package.json", complexityChange(nil, nil, "", false, false)}}, "", 3, proj)
	want = []string{"new dependencies: zeta, alpha, react"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("no earlier package.json:\n got %q\nwant %q", got, want)
	}
	if got := hgComplexity([]hgPathChange{{"package.json", complexityChange(nil, nil, "not json", false, false)}}, "", 3, proj); len(got) != 0 {
		t.Errorf("an unreadable earlier package.json adds nothing: %q", got)
	}
}

func TestComplexityReportsAbstractionsKnobsAndNewFiles(t *testing.T) {
	code := []hgPathChange{
		{"src/a.ts", complexityChange([]stopLine{{1, "const x = process.env.API_URL + process.env['TOKEN_X']"}, {2, "export abstract class BaseThing {"}, {3, "export default interface Shape {"}, {4, "class FooAdapter extends Bar {"}, {5, "interface FooProps {}"}, {6, "class Repo(ABC):"}, {7, "class Impl(Base, Protocol):"}, {8, "type Store interface {"}, {9, "struct EventFactoryData {"}, {10, "  object WidgetRegistry"}}, nil, "const y = process.env.OLD_KNOB\n", true, false)},
		{"py/b.py", complexityChange([]stopLine{{1, "os.environ['PY_KNOB'] + os.environ['LOCALAPPDATA']"}, {2, `os.environ.get("PY_TWO", 1)`}, {3, "os.getenv('PY_THREE')"}, {4, "import.meta.env.VITE_X"}}, []string{"os.getenv('PY_THREE')"}, "", false, false)},
		{"r.rs", complexityChange([]stopLine{{1, `let a = env::var("RS_KNOB");`}}, nil, "", true, false)},
		{"g.go", complexityChange([]stopLine{{1, `x := os.Getenv("GO_KNOB")`}}, nil, "", true, false)},
		{"j.java", complexityChange([]stopLine{{1, `System.getenv("JAVA_KNOB")`}}, nil, "", true, false)},
		{"z.rb", complexityChange([]stopLine{{1, "ENV['RB_KNOB']"}}, nil, "", true, false)},
		{"notes.txt", complexityChange([]stopLine{{1, "process.env.IGNORED"}}, nil, "", true, false)},
		{"tests/t.ts", complexityChange([]stopLine{{1, "process.env.TEST_KNOB"}}, nil, "", true, false)},
	}
	check := func(name string, got, want []string) {
		t.Helper()
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s:\n got %q\nwant %q", name, got, want)
		}
	}
	proj := t.TempDir()
	check("all", hgComplexity(code, "", 3, proj), []string{
		"new abstraction layers: BaseThing (src/a.ts), Shape (src/a.ts), FooAdapter (src/a.ts), Repo (src/a.ts), Impl (src/a.ts), Store (src/a.ts)",
		"new environment/config knobs: API_URL, TOKEN_X, PY_KNOB, PY_TWO, VITE_X, RS_KNOB, GO_KNOB, JAVA_KNOB",
		"5 new source files: src/a.ts, r.rs, g.go, j.java, z.rb",
	})
	check("justified", hgComplexity(code, "KNOB mentioned: API_URL, BaseThing, FooAdapter, src/a.ts", 3, proj), []string{
		"new abstraction layers: Shape (src/a.ts), Repo (src/a.ts), Impl (src/a.ts), Store (src/a.ts), WidgetRegistry (src/a.ts)",
		"new environment/config knobs: TOKEN_X, PY_KNOB, PY_TWO, VITE_X, RS_KNOB, GO_KNOB, JAVA_KNOB, RB_KNOB",
		"4 new source files: r.rs, g.go, j.java, z.rb",
	})
	var many []hgPathChange
	for _, name := range []string{"m0.go", "m1.go", "m2.go", "m3.go", "m4.go"} {
		many = append(many, hgPathChange{name, complexityChange(nil, nil, "", true, false)})
	}
	check("five new files", hgComplexity(many, "", 3, proj), []string{"5 new source files: m0.go, m1.go, m2.go, m3.go, m4.go"})
	check("three new files", hgComplexity(many[:3], "", 3, proj), nil)
	check("five new files, limit five", hgComplexity(many, "", 5, proj), nil)
	check("new files named in the plan", hgComplexity(many, "see m0.go m1.go", 3, proj), nil)
	var stems []hgPathChange
	for _, name := range []string{"widgetry0.go", "widgetry1.go", "widgetry2.go", "widgetry3.go", "widgetry4.go"} {
		stems = append(stems, hgPathChange{name, complexityChange(nil, nil, "", true, false)})
	}
	check("new files named by stem", hgComplexity(stems, "widgetry0 widgetry1", 3, proj), nil)
	var knobs []stopLine
	for i := 1; i <= 10; i++ {
		knobs = append(knobs, stopLine{i, "process.env.K" + string(rune('0'+i%10)) + "_X"})
	}
	knobs[9].text = "process.env.K10_X"
	check("eight knobs shown", hgComplexity([]hgPathChange{{"e.ts", complexityChange(knobs, nil, "", false, false)}}, "", 3, proj), []string{
		"new environment/config knobs: K1_X, K2_X, K3_X, K4_X, K5_X, K6_X, K7_X, K8_X",
	})
}

func TestTaskJustifyCarriesTheTaskText(t *testing.T) {
	if got := stopTaskJustify(nil); got != "" {
		t.Fatalf("no task = %q", got)
	}
	task := &lifecycle.Task{ID: "t1", Title: "add lodash", Scope: []string{"src/**"}, Criteria: []lifecycle.Criterion{{"text": "uses WidgetFactory"}}}
	got := stopTaskJustify(task)
	for _, want := range []string{`"id":"t1"`, "add lodash", "src/**", "WidgetFactory"} {
		if !strings.Contains(got, want) {
			t.Errorf("justify %q lacks %q", got, want)
		}
	}
}

func TestStopOtherItemsOrdersCleanupDriftComplexity(t *testing.T) {
	f := hgFindings{
		cleanup:    []string{"a.py:1: x", "b.py:2: y"},
		drift:      []string{"c.py"},
		plan:       "docs/plan.md",
		complexity: []string{"new dependencies: lodash"},
	}
	items := stopOtherItems(f, DefaultHookConfig())
	if len(items) != 3 {
		t.Fatalf("items = %+v", items)
	}
	want := []struct{ kind, reason string }{
		{"cleanup", "Cleanup: a.py:1: x; b.py:2: y. Remove these, or say why each must stay."},
		{"drift", "Outside the active plan or task (docs/plan.md): c.py. Justify each in your reply or revert it."},
		{"complexity", "Complexity added: new dependencies: lodash. Name the requirement each one serves, or remove it."},
	}
	for i, w := range want {
		if items[i].Kind != w.kind || items[i].Reason != w.reason || items[i].Reopen {
			t.Errorf("item %d = %+v, want %+v as a note", i, items[i], w)
		}
	}
	cfg := DefaultHookConfig()
	hgSetPath(cfg, "checks.cleanup", false)
	hgSetPath(cfg, "checks.complexity", false)
	if got := stopOtherItems(f, cfg); len(got) != 1 || got[0].Kind != "drift" {
		t.Errorf("cleanup and complexity switched off: %+v", got)
	}
}

func TestAnalyzeFindsCleanupAndComplexityLikeChecksPy(t *testing.T) {
	repo := hgTestRepo(t)
	write := func(name, text string) {
		t.Helper()
		full := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("ws.py", "def f():\n    return 1\n\n\nx = 2\n")
	write("package.json", "{\n  \"name\": \"a\",\n  \"dependencies\": {\"left\": \"1\"}\n}\n")
	write("pyproject.toml", "[project]\nname = \"a\"\ndependencies = [\n  \"requests\",\n]\n")
	write("old.go", "package a\n\nvar k = os.Getenv(\"KEPT_KNOB\")\n")
	hgGitIn(t, repo, "add", ".")
	hgGitIn(t, repo, "commit", "-q", "-m", "base")
	head := strings.TrimSpace(hgGitIn(t, repo, "rev-parse", "HEAD"))
	write("ws.py", "def f():\n  return 1\nx = 2\n")
	write("package.json", "{\n  \"name\": \"a\",\n  \"dependencies\": {\"left\": \"1\", \"lodash\": \"4\"},\n  \"devDependencies\": {\"vitest\": \"2\"}\n}\n")
	write("pyproject.toml", "[project]\nname = \"a\"\ndependencies = [\n  \"requests\",\n  \"httpx>=0.2\",\n]\n")
	write("old.go", "package a\n\nvar k = os.Getenv(\"KEPT_KNOB\")\nvar j = os.Getenv(\"KEPT_KNOB\")\nvar z = os.Getenv(\"FRESH_KNOB\")\n")
	write("dbg.py", "import os\nprint(\"DEBUG x\")\ntry:\n    pass\nexcept BaseException: pass\ntry:\n    y = 1\nexcept Exception:\n    pass\nraise NotImplementedError\n# TODO: implement later\n# x = foo(1)\n# y = bar(2)\n# return x\n# prose line here\n")
	write("view.ts", "console.log(\"x\")\n// console.log(\"y\")\nconst a = process.env.NEW_KNOB\nexport interface WidgetFactory {}\nclass PaymentManager {}\nclass ThingProps {}\n")
	write("scripts/run.ts", "console.log(\"fine\")\n")
	write("tests/test_x.py", "print(\"DEBUG\")\nexcept ValueError: pass\n")
	for _, n := range []string{"n0.go", "n1.go", "n2.go", "n3.go"} {
		write(n, "package a\n")
	}
	touched := []string{"dbg.py", "n0.go", "n1.go", "n2.go", "n3.go", "old.go", "package.json", "pyproject.toml", "scripts/run.ts", "tests/test_x.py", "view.ts", "ws.py"}
	f := hgAnalyze(context.Background(), nil, repo, head, touched, DefaultHookConfig(), map[string]string{}, nil)
	wantCleanup := []string{
		`dbg.py:2: debug output left in: print("DEBUG x")`,
		`dbg.py:5: empty catch/except swallows the error`,
		`dbg.py:8: empty catch/except swallows the error`,
		`dbg.py:10: placeholder/stub: raise NotImplementedError`,
		`dbg.py:11: placeholder/stub: # TODO: implement later`,
		`dbg.py:12-14: commented-out code (3 lines)`,
		`view.ts:1: debug output left in: console.log("x")`,
		`ws.py: whitespace/formatting-only change (unrelated churn?)`,
	}
	if strings.Join(f.cleanup, "\n") != strings.Join(wantCleanup, "\n") {
		t.Errorf("cleanup:\n got %q\nwant %q", f.cleanup, wantCleanup)
	}
	wantComplexity := []string{
		"new dependencies: lodash, vitest, httpx",
		"new abstraction layers: WidgetFactory (view.ts), PaymentManager (view.ts)",
		"new environment/config knobs: FRESH_KNOB, NEW_KNOB",
		"7 new source files: dbg.py, n0.go, n1.go, n2.go, n3.go, scripts/run.ts",
	}
	if strings.Join(f.complexity, "\n") != strings.Join(wantComplexity, "\n") {
		t.Errorf("complexity:\n got %q\nwant %q", f.complexity, wantComplexity)
	}

	capped := DefaultHookConfig()
	hgSetPath(capped, "checks.max_items", 2)
	hgSetPath(capped, "checks.complexity", false)
	f = hgAnalyze(context.Background(), nil, repo, head, touched, capped, map[string]string{}, nil)
	wantCapped := append(append([]string(nil), wantCleanup[:2]...), "… and 6 more")
	if strings.Join(f.cleanup, "\n") != strings.Join(wantCapped, "\n") {
		t.Errorf("capped cleanup = %q, want %q", f.cleanup, wantCapped)
	}
	if len(f.complexity) != 0 {
		t.Errorf("complexity switched off = %q", f.complexity)
	}
}

func TestFileChangeReportsWhitespaceOnlyEditsAndEarlierText(t *testing.T) {
	repo := hgTestRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "f.py"), []byte("def f():\n    return 1\n\n\nx = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hgGitIn(t, repo, "add", "f.py")
	hgGitIn(t, repo, "commit", "-q", "-m", "f")
	head := strings.TrimSpace(hgGitIn(t, repo, "rev-parse", "HEAD"))
	ctx := context.Background()

	if err := os.WriteFile(filepath.Join(repo, "f.py"), []byte("def f():\n  return 1\nx = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ch := hgFileChange(ctx, repo, head, "f.py", "")
	if !ch.wsOnly || ch.isNew || ch.deleted || ch.beforeText != "def f():\n    return 1\n\n\nx = 2\n" {
		t.Errorf("tracked whitespace edit = %+v", ch)
	}

	if err := os.WriteFile(filepath.Join(repo, "f.py"), []byte("def f():\n  return 2\nx = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ch = hgFileChange(ctx, repo, head, "f.py", ""); ch.wsOnly || len(ch.added) == 0 {
		t.Errorf("a real edit is not whitespace-only: %+v", ch)
	}

	blob := strings.TrimSpace(hgGitIn(t, repo, "hash-object", "-w", "f.py"))
	if err := os.WriteFile(filepath.Join(repo, "f.py"), []byte("def f():\n    return 2\n\n\nx = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ch = hgFileChange(ctx, repo, head, "f.py", blob); !ch.wsOnly || ch.beforeText != "def f():\n  return 2\nx = 2\n" || len(ch.added) != 3 {
		t.Errorf("edit against the turn-start blob = %+v", ch)
	}
	if err := os.WriteFile(filepath.Join(repo, "g.py"), []byte("a = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ch = hgFileChange(ctx, repo, head, "g.py", ""); !ch.isNew || ch.beforeText != "" || ch.wsOnly {
		t.Errorf("new file = %+v", ch)
	}
}
