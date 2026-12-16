package seam

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

func writeFiles(t *testing.T, root string, files map[string]string) []string {
	t.Helper()
	var names []string
	for rel, body := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		names = append(names, rel)
	}
	return sortedNames(names)
}

func sortedNames(names []string) []string {
	set := map[string]bool{}
	for _, n := range names {
		set[n] = true
	}
	return sortedKeys(set)
}

// cargoWorkspace is a workspace root with one app, one local crate and one
// shared crate reached through [workspace.dependencies].
var cargoWorkspace = map[string]string{
	"Cargo.toml": "[workspace]\n[workspace.dependencies]\nshared = { path = \"libs/shared\" }\n",
	"crates/app/Cargo.toml": "[package]\nname = \"app\"\n\n[dependencies]\nshared = { workspace = true }\n" +
		"local = { path = \"../local\" } # trailing comment\n",
	"crates/local/Cargo.toml": "[package]\nname = \"local\"\n",
	"crates/local/src/lib.rs": "",
	"crates/local/tests/a.rs": "",
	"libs/shared/Cargo.toml":  "[package]\nname = \"shared\"\n",
	"libs/shared/src/lib.rs":  "",
}

func TestTomlLite(t *testing.T) {
	text := "[package]\nname = \"demo\" # note\n\n[dependencies.\"serde\"]\npath = '../serde'\n" +
		"list = [\n  \"a\",\n  \"b\",\n]\n[workspace.dependencies]\nx = { path = \"x\" }\n"
	doc := tomlLite(text)
	if got := doc.value("package", "name"); got != "\"demo\"" {
		t.Errorf("package.name = %q", got)
	}
	if got := doc.value("dependencies.serde", "path"); got != "'../serde'" {
		t.Errorf("dependencies.serde.path = %q", got)
	}
	if got := doc.value("", "list"); got != "" {
		t.Errorf("list leaked to root table: %q", got)
	}
	if got := doc.value("dependencies.serde", "list"); got == "" {
		t.Errorf("list missing from serde table")
	}
	if !doc.has("workspace.dependencies") || doc.has("workspace") {
		t.Errorf("table presence wrong: %v", doc.names)
	}
	wantNames := []string{"", "package", "dependencies.serde", "workspace.dependencies"}
	if !reflect.DeepEqual(doc.names, wantNames) {
		t.Errorf("table order = %v, want %v", doc.names, wantNames)
	}
}

func TestTomlLiteMultilineValue(t *testing.T) {
	doc := tomlLite("[t]\nlist = [\n  \"a\",\n  \"b\",\n]\nafter = 1\n")
	if got := doc.value("t", "list"); strings.TrimSpace(got) == "" || !strings.Contains(got, "\"b\"") {
		t.Errorf("multi-line value = %q", got)
	}
	if got := doc.value("t", "after"); got != "1" {
		t.Errorf("after = %q", got)
	}
}

func TestStripCommentAndUnquote(t *testing.T) {
	stripCases := map[string]string{
		"a = 1 # c":          "a = 1 ",
		"a = \"#x\" # c":     "a = \"#x\" ",
		"a = '#x'":           "a = '#x'",
		"no comment":         "no comment",
		"b = \"unclosed # x": "b = \"unclosed # x",
	}
	for in, want := range stripCases {
		if got := stripComment(in); got != want {
			t.Errorf("stripComment(%q) = %q, want %q", in, got, want)
		}
	}
	unquoteCases := map[string]string{
		"\"x\"":    "x",
		"'x'":      "x",
		"x":        "x",
		"\"x":      "\"x",
		"\"\"":     "",
		"  \"y\" ": "y",
		"\"x'":     "\"x'",
	}
	for in, want := range unquoteCases {
		if got := unquote(in); got != want {
			t.Errorf("unquote(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPathHelpers(t *testing.T) {
	if got := dirOf("a/b/c.toml"); got != "a/b" {
		t.Errorf("dirOf = %q", got)
	}
	if got := dirOf("Cargo.toml"); got != "." {
		t.Errorf("dirOf root = %q", got)
	}
	if got := dirOf("/x"); got != "." {
		t.Errorf("dirOf leading slash = %q", got)
	}
	joins := []struct{ base, rel, want string }{
		{".", "libs/x", "libs/x"},
		{"crates/app", "../local", "crates/local"},
		{"a", "./", "a"},
		{"a", "/abs", "/abs"},
		{".", "", "."},
	}
	for _, c := range joins {
		if got := join(c.base, c.rel); got != c.want {
			t.Errorf("join(%q, %q) = %q, want %q", c.base, c.rel, got, c.want)
		}
	}
	if !owns(".", "anything") || owns("crates/app", "crates/apple/x") || !owns("crates/app", "crates/app/x") {
		t.Errorf("owns wrong")
	}
	if got := normName("Foo_Bar.baz--qux"); got != "foo-bar-baz-qux" {
		t.Errorf("normName = %q", got)
	}
	if got := depName("requests[security]>=2.0"); got != "requests" {
		t.Errorf("depName = %q", got)
	}
	if got := depName(">=2.0"); got != "" {
		t.Errorf("depName invalid = %q", got)
	}
}

func TestDiscoverCargoWorkspace(t *testing.T) {
	root := t.TempDir()
	files := writeFiles(t, root, cargoWorkspace)
	pkgs := discover(root, files)
	byDir := map[string]*pkg{}
	for _, p := range pkgs {
		byDir[p.dir] = p
	}
	app := byDir["crates/app"]
	if app == nil {
		t.Fatalf("no crates/app package in %v", files)
	}
	if app.name != "app" || app.eco != "cargo" {
		t.Errorf("app = %+v", app)
	}
	wantDeps := []string{"crates/local", "libs/shared"}
	var gotDeps []string
	for d := range app.deps {
		gotDeps = append(gotDeps, d)
	}
	sort.Strings(gotDeps)
	if !reflect.DeepEqual(gotDeps, wantDeps) {
		t.Errorf("app deps = %v, want %v", gotDeps, wantDeps)
	}
	if _, isPkg := byDir["."]; isPkg {
		t.Errorf("workspace root without [package] reported as a package")
	}
}

func TestAffectedFromClosure(t *testing.T) {
	root := t.TempDir()
	files := writeFiles(t, root, cargoWorkspace)
	pkgs := discover(root, files)
	deadline := time.Now().Add(time.Minute)
	res := affectedFrom([]string{"crates/local/src/lib.rs"}, files, pkgs, nil, deadline)
	if res.Status != "ok" || res.Provider != "manifest" || res.Precision != "package" {
		t.Fatalf("result = %+v", res)
	}
	if want := []string{"crates/app", "crates/local"}; !reflect.DeepEqual(res.Packages, want) {
		t.Errorf("packages = %v, want %v", res.Packages, want)
	}
	if want := []string{"crates/local/tests/a.rs"}; !reflect.DeepEqual(res.Tests, want) {
		t.Errorf("tests = %v, want %v", res.Tests, want)
	}
	if !contains(res.Inputs, "libs/shared/Cargo.toml") {
		t.Errorf("inputs missing dependency closure: %v", res.Inputs)
	}
}

func TestAffectedFromUnowned(t *testing.T) {
	root := t.TempDir()
	files := writeFiles(t, root, cargoWorkspace)
	pkgs := discover(root, files)
	deadline := time.Now().Add(time.Minute)
	res := affectedFrom(relevantPaths([]string{"docs/a.txt", "b.txt", "c.txt", "d.txt"}, nil), files, pkgs, nil, deadline)
	if res.Status != "unavailable" || res.Provider != "manifest" {
		t.Fatalf("result = %+v", res)
	}
	if want := "no manifest package owns the changed paths: b.txt, c.txt, d.txt"; res.Reason != want {
		t.Errorf("reason = %q, want %q", res.Reason, want)
	}
	if res.Packages == nil || len(res.Packages) != 0 {
		t.Errorf("unavailable packages must be empty, got %v", res.Packages)
	}
}

func TestManifestAffectedIgnoredAndNoManifest(t *testing.T) {
	cfg := settings{timeoutMS: 2000, ignore: []string{"*.rs"}}
	res := manifestAffected([]string{"./src/x.rs", ".legion/x.json"}, "", t.TempDir(), cfg)
	if res.Status != "ok" || len(res.Packages) != 0 || res.Provider != "manifest" {
		t.Errorf("ignored paths result = %+v", res)
	}
	res = manifestAffected([]string{"x/y.go"}, "", t.TempDir(), settings{timeoutMS: 2000})
	if res.Status != "unavailable" {
		t.Fatalf("no-manifest result = %+v", res)
	}
	if want := "no Cargo, npm, SwiftPM, pyproject or go.mod manifest found"; res.Reason != want {
		t.Errorf("reason = %q", res.Reason)
	}
}

func TestParseBlueprint(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		status  string
		reason  string
		precise string
	}{
		{name: "ok symbol", body: `{"status":"ok","packages":["a"],"tests":[],"inputs":["a/x"],"precision":"symbol"}`, status: "ok", precise: "symbol"},
		{name: "ok default precision", body: `{"status":"ok","packages":[],"tests":[],"inputs":[],"precision":"other"}`, status: "ok", precise: "package"},
		{name: "unavailable reason", body: `{"status":"unavailable","reason":"index stale"}`, status: "unavailable", reason: "index stale"},
		{name: "unavailable no reason", body: `{"status":"unavailable"}`, status: "unavailable", reason: "unavailable"},
		{name: "not json", body: `nope`, status: "unavailable", reason: "bad-output"},
		{name: "not object", body: `[]`, status: "unavailable", reason: "bad-output"},
		{name: "bad status", body: `{"status":"maybe"}`, status: "unavailable", reason: "bad-output"},
		{name: "packages not list", body: `{"status":"ok","packages":"a","tests":[],"inputs":[]}`, status: "unavailable", reason: "bad-output"},
		{name: "non-string item", body: `{"status":"ok","packages":[1],"tests":[],"inputs":[]}`, status: "unavailable", reason: "bad-output"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := parseBlueprint([]byte(c.body))
			if res.Status != c.status {
				t.Fatalf("status = %q, want %q (%+v)", res.Status, c.status, res)
			}
			if c.status == "unavailable" && res.Reason != c.reason {
				t.Errorf("reason = %q, want %q", res.Reason, c.reason)
			}
			if c.status == "ok" && res.Precision != c.precise {
				t.Errorf("precision = %q, want %q", res.Precision, c.precise)
			}
		})
	}
}

func TestResultObjectKeys(t *testing.T) {
	ok := Result{Status: "ok", Provider: "manifest", Precision: "package"}.Object()
	if len(ok) != 6 || ok[0].Key != "status" || ok[5].Key != "precision" {
		t.Errorf("ok object keys = %v", ok)
	}
	bad := unavailable("manifest", strings.Repeat("x", 300), "package").Object()
	if len(bad) != 7 || bad[6].Key != "reason" {
		t.Fatalf("unavailable object keys = %v", bad)
	}
	if got, _ := bad[6].Value.(string); len([]rune(got)) != maxReasonChars {
		t.Errorf("reason length = %d, want %d", len([]rune(got)), maxReasonChars)
	}
}

func TestLoadSettings(t *testing.T) {
	if s := loadSettings(nil); s.timeoutMS != defaultTimeoutMS || s.provider != "" || s.ignore != nil {
		t.Errorf("nil source = %+v", s)
	}
	if s := loadSettings(fakeConfig{"seam.timeout_ms": 0.0}); s.timeoutMS != defaultTimeoutMS {
		t.Errorf("zero timeout not defaulted: %d", s.timeoutMS)
	}
	if s := loadSettings(fakeConfig{"seam.timeout_ms": "not a number"}); s.timeoutMS != defaultTimeoutMS {
		t.Errorf("bad timeout not defaulted: %d", s.timeoutMS)
	}
	if s := loadSettings(fakeConfig{"seam.timeout_ms": 5.0}); s.timeout() != minTimeoutMS*time.Millisecond {
		t.Errorf("timeout floor not applied: %v", s.timeout())
	}
	if s := loadSettings(fakeConfig{"verify.ignore": []any{}}); s.ignore == nil || len(s.ignore) != 0 {
		t.Errorf("empty configured ignore must stay a non-nil empty list: %v", s.ignore)
	}
	if s := loadSettings(fakeConfig{"seam.provider": "blueprint"}); s.provider != "blueprint" {
		t.Errorf("provider = %q", s.provider)
	}
}

type fakeConfig map[string]any

func (f fakeConfig) Get(key string) (any, bool) {
	v, ok := f[key]
	return v, ok
}

func contains(items []string, want string) bool {
	for _, s := range items {
		if s == want {
			return true
		}
	}
	return false
}
