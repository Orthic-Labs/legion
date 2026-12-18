package ladder

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/state"
)

// fakeEnv answers repository questions from fields so the ladder runs without git.
type fakeEnv struct {
	GitEnv
	head, headTree string
	dirty          []string
	trees          []string // successive WorktreeTree answers; the last repeats
	treeCalls      int
	gitOut         map[string]string
	home           string
}

func (f *fakeEnv) Home() string               { return f.home }
func (f *fakeEnv) HeadSHA(string) string      { return f.head }
func (f *fakeEnv) HeadTree(string) string     { return f.headTree }
func (f *fakeEnv) DirtyPaths(string) []string { return f.dirty }
func (f *fakeEnv) Git(_ string, args ...string) string {
	return f.gitOut[strings.Join(args, " ")]
}
func (f *fakeEnv) WorktreeTree(string, []string) string {
	i := f.treeCalls
	f.treeCalls++
	if len(f.trees) == 0 {
		return "T"
	}
	if i >= len(f.trees) {
		i = len(f.trees) - 1
	}
	return f.trees[i]
}

type fakeRows func(query string, args ...any) []state.Row

func (f fakeRows) Rows(query string, args ...any) ([]state.Row, error) { return f(query, args...), nil }

func localCfg(extra map[string]any) map[string]any {
	cfg := map[string]any{
		"ladder":  map[string]any{"mode": "local", "R0": map[string]any{"source": "commands"}, "R2": map[string]any{"source": "commands"}, "R3": map[string]any{"source": "commands"}},
		"push":    map[string]any{"policy": "by_depth", "qualification": "local"},
		"verify":  map[string]any{"timeout_s": 30, "ignore": []any{"*.md"}},
		"receipt": map[string]any{},
		"budget":  map[string]any{},
		"depth":   map[string]any{},
		"signer":  map[string]any{},
	}
	for k, v := range extra {
		cfg[k] = v
	}
	return cfg
}

func rungs(results map[string]string) RungSet {
	rs := RungSet{}
	for _, n := range Rungs {
		res := results[n]
		if res == "" {
			res = "not-run"
		}
		reason := ""
		if res == "not-run" {
			reason = "unavailable"
		}
		rs[n] = rungObj(res, reason, "command", "legion", res == "pass")
	}
	return rs
}

func TestStatusTextAndHighestRung(t *testing.T) {
	tests := []struct {
		name    string
		highest int
		missing []string
		want    string
	}{
		{"nothing", -1, nil, "unverified"},
		{"verified", 2, nil, "verified@R2"},
		{"missing", 0, []string{"R2", "R3"}, "verified@R0, R2 R3 not run"},
		{"unverified with missing", -1, []string{"R0"}, "unverified, R0 not run"},
	}
	for _, tc := range tests {
		if got := StatusText(tc.highest, tc.missing); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
	if got := HighestRung(rungs(map[string]string{"R0": "pass", "R1": "fail", "R2": "pass"})); got != 2 {
		t.Fatalf("highest = %d", got)
	}
	if got := HighestRung(rungs(nil)); got != -1 {
		t.Fatalf("highest of nothing = %d", got)
	}
	if got := MissingRungs([]string{"R0", "R2"}, rungs(map[string]string{"R0": "pass"})); !reflect.DeepEqual(got, []string{"R2"}) {
		t.Fatalf("missing = %v", got)
	}
}

func TestOutcome(t *testing.T) {
	pending := rungs(map[string]string{"R0": "pass"})
	pending["R2"] = rungObj("pending", "no-receipt", "receipt", "self", false)
	noReceipt := rungs(map[string]string{"R0": "pass"})
	noReceipt["R2"] = rungObj("not-run", "no-receipt", "receipt", "self", false)
	tests := []struct {
		name       string
		required   []string
		rungs      RungSet
		wantTarget string
		wantWhy    string
	}{
		{"all pass", []string{"R0"}, rungs(map[string]string{"R0": "pass"}), "verified", "every required rung passed"},
		{"a failure wins", []string{"R0", "R2"}, rungs(map[string]string{"R0": "fail", "R2": "pass"}), "failed", "required rung failed: R0"},
		{"unavailable rung keeps task active", []string{"R0", "R2"}, rungs(map[string]string{"R0": "pass"}), "active", "required rung not run: R2 (unavailable)"},
		{"pending receipt waits", []string{"R0", "R2"}, pending, "awaiting-run", "waiting on a broker run: R2"},
		{"missing receipt waits", []string{"R0", "R2"}, noReceipt, "awaiting-run", "waiting on a broker run: R2"},
		{"nothing required is verified", nil, rungs(nil), "verified", "every required rung passed"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			target, why := Outcome(tc.required, tc.rungs)
			if target != tc.wantTarget || why != tc.wantWhy {
				t.Fatalf("Outcome = %q, %q; want %q, %q", target, why, tc.wantTarget, tc.wantWhy)
			}
		})
	}
}

func TestRequiredRungs(t *testing.T) {
	all := map[string]bool{"R0": true, "R1": true, "R2": true, "R3": true}
	only0 := map[string]bool{"R0": true}
	ciCfg := localCfg(map[string]any{"push": map[string]any{"policy": "by_depth", "qualification": "ci"}})
	r3Cfg := localCfg(map[string]any{"push": map[string]any{"policy": "r3", "qualification": "local"}})
	managed := localCfg(map[string]any{"ladder": map[string]any{"mode": "managed"}})
	tests := []struct {
		name    string
		depth   int
		cfg     map[string]any
		context string
		app     map[string]bool
		legacy  bool
		want    []string
	}{
		{"legacy with R0", 2, localCfg(nil), "completion", only0, true, []string{"R0"}},
		{"legacy without R0", 2, localCfg(nil), "completion", map[string]bool{}, true, []string{}},
		{"depth 0 completion", 0, localCfg(nil), "completion", all, false, []string{"R0"}},
		{"depth 1 completion", 1, localCfg(nil), "completion", all, false, []string{"R0", "R1", "R2"}},
		{"depth 2 completion", 2, localCfg(nil), "completion", all, false, []string{"R0", "R1", "R2", "R3"}},
		{"commit local", 3, localCfg(nil), "commit", all, false, []string{"R0"}},
		{"commit managed", 3, managed, "commit", all, false, []string{}},
		{"push local depth 2", 2, localCfg(nil), "push", all, false, []string{"R3"}},
		{"push local depth 1", 1, localCfg(nil), "push", all, false, []string{"R0", "R1", "R2"}},
		{"push ci strict", 2, ciCfg, "push", all, false, []string{"R0"}},
		{"push r3 policy forces R3", 0, r3Cfg, "push", only0, false, []string{"R0", "R3"}},
		{"delivery strict", 3, localCfg(nil), "delivery", all, false, []string{"R3"}},
		{"unapplicable rung dropped", 2, localCfg(nil), "completion", only0, false, []string{"R0"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := RequiredRungs(tc.depth, tc.cfg, tc.context, tc.app, tc.legacy)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
	if !NeedVerified(3, "push") || NeedVerified(2, "push") || NeedVerified(3, "completion") {
		t.Fatal("NeedVerified rules wrong")
	}
}

func TestSourceOf(t *testing.T) {
	cfg := localCfg(map[string]any{
		"ladder": map[string]any{"R0": map[string]any{"source": "verdict"}, "R2": map[string]any{"source": "receipt"}, "R3": map[string]any{"source": "commands", "ci_cmd": "gh run view"}},
		"push":   map[string]any{"qualification": "ci"},
	})
	for rung, want := range map[string]string{"R0": "verdict", "R1": "seam", "R2": "receipt", "R3": "ci"} {
		if got := SourceOf(cfg, rung); got != want {
			t.Errorf("SourceOf(%s) = %s, want %s", rung, got, want)
		}
	}
	if got := SourceOf(localCfg(nil), "R3"); got != "command" {
		t.Errorf("default R3 source = %s", got)
	}
}

func TestGlobMatch(t *testing.T) {
	tests := []struct {
		path, pat string
		want      bool
	}{
		{"README.md", "*.md", true},
		{"docs/guide.md", "*.md", true},
		{"docs/guide.md", "docs/**", true},
		{"src/docs/guide.txt", "docs/**", false},
		{"a/b/c.go", "**/c.go", true},
		{"c.go", "**/c.go", true},
		{"a/b/c.go", "a/*/c.go", true},
		{"a/b/d/c.go", "a/*/c.go", false},
		{"x/migrations/001.sql", "**/migrations/**", true},
		{"main.go", "?ain.go", true},
		{"a/main.go", "?ain.go", true},
		{"pkg\\win\\file.go", "pkg/win/*.go", true},
		{"file.txt", "[ab]ile.txt", false},
		{"bile.txt", "[ab]ile.txt", true},
		{"x.go", "[bad", false},
	}
	for _, tc := range tests {
		if got := GlobMatch(tc.path, tc.pat); got != tc.want {
			t.Errorf("GlobMatch(%q, %q) = %v, want %v", tc.path, tc.pat, got, tc.want)
		}
	}
	if !Ignored("node_modules/x/y.js", DefaultIgnore) || Ignored("src/a.go", DefaultIgnore) {
		t.Fatal("default ignore list wrong")
	}
}

func TestIgnoreList(t *testing.T) {
	if got := IgnoreList(nil); !reflect.DeepEqual(got, DefaultIgnore) {
		t.Fatalf("default = %v", got)
	}
	if got := IgnoreList(localCfg(nil)); !reflect.DeepEqual(got, []string{"*.md"}) {
		t.Fatalf("configured = %v", got)
	}
}

func TestConfiguredCommands(t *testing.T) {
	cfg := map[string]any{"verify": map[string]any{"commands": []any{
		"echo plain",
		map[string]any{"name": "lint", "cmd": "make lint", "rung": 0, "compiles": false},
		map[string]any{"cmd": "  "},
		map[string]any{"cmd": "bad rung", "rung": 9},
		map[string]any{"cmd": "bool rung", "rung": true},
		42,
	}}}
	got := ConfiguredCommands(cfg)
	want := []Entry{
		{Name: "cmd1", Cmd: "echo plain", Rung: 2, Compiles: true},
		{Name: "lint", Cmd: "make lint", Rung: 0, Compiles: false},
		{Name: "cmd4", Cmd: "bad rung", Rung: 2, Compiles: true},
		{Name: "cmd5", Cmd: "bool rung", Rung: 2, Compiles: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
}

func TestDetectEntries(t *testing.T) {
	write := func(dir, name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	auto := map[string]any{"verify": map[string]any{"autodetect": true}}

	t.Run("autodetect off", func(t *testing.T) {
		label, entries := DetectEntries(t.TempDir(), localCfg(nil))
		if entries != nil || !strings.HasPrefix(label, "managed") {
			t.Fatalf("label %q entries %v", label, entries)
		}
	})
	t.Run("go module", func(t *testing.T) {
		dir := t.TempDir()
		write(dir, "go.mod", "module x\n")
		label, entries := DetectEntries(dir, auto)
		if label != "go" || len(entries) != 2 || entries[0].Cmd != "go vet ./..." || entries[1].Rung != 2 {
			t.Fatalf("label %q entries %#v", label, entries)
		}
	})
	t.Run("node with pnpm", func(t *testing.T) {
		dir := t.TempDir()
		write(dir, "package.json", `{"scripts":{"typecheck":"tsc","lint":"eslint .","test":"vitest","build":"vite build"}}`)
		write(dir, "pnpm-lock.yaml", "")
		label, entries := DetectEntries(dir, auto)
		if label != "node(pnpm)" || len(entries) != 3 {
			t.Fatalf("label %q entries %#v", label, entries)
		}
		if entries[0].Cmd != "pnpm -s typecheck" || entries[1].Cmd != "pnpm -s lint" || entries[2].Cmd != "pnpm -s test" {
			t.Fatalf("entries %#v", entries)
		}
	})
	t.Run("makefile verify target wins", func(t *testing.T) {
		dir := t.TempDir()
		write(dir, "Makefile", "VAR := 1\nverify:\n\techo ok\ncheck:\n")
		write(dir, "go.mod", "module x\n")
		label, entries := DetectEntries(dir, auto)
		if label != "make" || len(entries) != 1 || entries[0].Cmd != "make -s verify" || entries[0].Rung != 3 {
			t.Fatalf("label %q entries %#v", label, entries)
		}
	})
	t.Run("make assignment is not a target", func(t *testing.T) {
		dir := t.TempDir()
		write(dir, "Makefile", "check := yes\n")
		label, entries := DetectEntries(dir, auto)
		if label != "unknown" || len(entries) != 0 {
			t.Fatalf("label %q entries %#v", label, entries)
		}
	})
	t.Run("configured commands beat detection", func(t *testing.T) {
		dir := t.TempDir()
		write(dir, "go.mod", "module x\n")
		cfg := map[string]any{"verify": map[string]any{"autodetect": true, "commands": []any{"true"}}}
		label, entries := DetectEntries(dir, cfg)
		if label != "configured" || len(entries) != 1 {
			t.Fatalf("label %q entries %#v", label, entries)
		}
	})
}

func TestCriteriaEntries(t *testing.T) {
	got := CriteriaEntries([]map[string]any{
		{"id": "ac1", "text": "manual", "cmd": nil},
		{"id": "ac2", "text": "auto", "cmd": "go test"},
	})
	want := []Entry{{Name: "ac2", Cmd: "go test", Rung: 2, Compiles: true, Criterion: true}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v", got)
	}
}

func TestCanStart(t *testing.T) {
	proj := t.TempDir()
	repoLocal := filepath.Join(proj, ".legion")
	if err := os.MkdirAll(repoLocal, 0o755); err != nil {
		t.Fatal(err)
	}
	cheap := Entry{Name: "n", Cmd: "echo hi", Compiles: false}
	heavy := Entry{Name: "n", Cmd: "echo hi", Compiles: true}
	expensive := Entry{Name: "n", Cmd: "cargo build", Compiles: false}
	managed := localCfg(map[string]any{"ladder": map[string]any{"mode": "managed"}})
	tests := []struct {
		name  string
		cfg   map[string]any
		entry Entry
		ok    bool
		why   string
	}{
		{"cheap local", localCfg(nil), cheap, true, ""},
		{"heavy needs repo opt-in", localCfg(nil), heavy, false, "local-not-enabled"},
		{"expensive needs repo opt-in", localCfg(nil), expensive, false, "local-not-enabled"},
		{"managed refuses heavy", managed, heavy, false, "managed-no-compile"},
		{"managed allows cheap", managed, cheap, true, ""},
	}
	for _, tc := range tests {
		ok, why := CanStart(tc.cfg, proj, tc.entry)
		if ok != tc.ok || why != tc.why {
			t.Errorf("%s: got %v %q want %v %q", tc.name, ok, why, tc.ok, tc.why)
		}
	}
	if err := os.WriteFile(filepath.Join(repoLocal, "config.json"), []byte(`{"ladder":{"mode":"local"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, _ := CanStart(localCfg(nil), proj, heavy); !ok {
		t.Fatal("a repository that selects local mode may start heavy commands")
	}
}

func TestLadderConfigured(t *testing.T) {
	proj, home := t.TempDir(), t.TempDir()
	env := &fakeEnv{home: home}
	if LadderConfigured(env, proj) {
		t.Fatal("empty dirs configure a ladder")
	}
	if err := os.MkdirAll(filepath.Join(home, ".legion"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".legion", "config.json"), []byte(`{"ladder":{"mode":"managed"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if !LadderConfigured(env, proj) {
		t.Fatal("user ladder not seen")
	}
	if err := os.WriteFile(filepath.Join(home, ".legion", "config.json"), []byte(`{"ladder":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if LadderConfigured(env, proj) {
		t.Fatal("an empty ladder object counts as configured")
	}
}

func TestDepthFallback(t *testing.T) {
	env := &fakeEnv{}
	cfg := localCfg(nil)
	tests := []struct {
		name  string
		facts Facts
		task  int
		want  int
	}{
		{"nothing changed", Facts{}, 0, 0},
		{"only ignored paths", Facts{Paths: []string{"README.md"}, ChangedLines: 500}, 0, 0},
		{"one small non-code file", Facts{Paths: []string{"notes.txt"}, ChangedLines: 5}, 0, 0},
		{"one small code file", Facts{Paths: []string{"a.go"}, ChangedLines: 5}, 0, 1},
		{"many lines", Facts{Paths: []string{"notes.txt"}, ChangedLines: 40}, 0, 1},
		{"two packages", Facts{Paths: []string{"a.go"}, Packages: []string{"a", "b"}}, 0, 2},
		{"three packages", Facts{Paths: []string{"a.go"}, Packages: []string{"a", "b", "c"}}, 0, 3},
		{"new dependency", Facts{Paths: []string{"go.mod"}, NewDependency: true}, 0, 2},
		{"critical path", Facts{Paths: []string{"svc/auth/token.go"}}, 0, 3},
		{"task depth is a floor", Facts{Paths: []string{"notes.txt"}}, 2, 2},
	}
	for _, tc := range tests {
		if got := DepthOf(env, cfg, tc.facts, tc.task); got != tc.want {
			t.Errorf("%s: depth %d want %d", tc.name, got, tc.want)
		}
	}
}

func TestNewDependency(t *testing.T) {
	env := &fakeEnv{gitOut: map[string]string{
		"diff -U0 base -- go.mod":               "--- a/go.mod\n+++ b/go.mod\n@@ -1 +1,2 @@\n-\tgithub.com/old/dep v1.0.0\n+\tgithub.com/new/dep v1.2.0\n",
		"diff -U0 base -- Cargo.toml":           "+serde = \"1\"\n-serde = \"0.9\"\n",
		"diff -U0 base -- requirements-dev.txt": "+pytest>=8\n",
		"diff -U0 base -- package.json":         "+  \"left-pad\": \"^1.0.0\",\n",
	}}
	tests := []struct {
		path string
		want bool
	}{
		{"go.mod", true},
		{"Cargo.toml", false},
		{"requirements-dev.txt", true},
		{"package.json", true},
		{"main.go", false},
	}
	for _, tc := range tests {
		if got := newDependency(env, "p", []string{tc.path}, "base"); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.path, got, tc.want)
		}
	}
	if newDependency(env, "p", []string{"go.mod"}, "") {
		t.Fatal("no base means no dependency diff")
	}
}

func TestRunKind(t *testing.T) {
	tests := []struct{ cmd, want string }{
		{"", ""},
		{"gate build . --workspace root", "gate:build"},
		{"gate build . --workspace root --to package", "gate:package"},
		{"gate build . --workspace root --to=package", "gate:package"},
		{"gate ci . --workspace root", "gate:ci"},
		{"gate remote .", "gate:remote"},
		{"gate preflight .", ""},
		{"gate preflight . && gate build . --workspace root", "gate:build"},
		{"gate status", ""},
		{"gate wait", ""},
		{"rustright cargo check -p x", "cargo:check"},
		{"rustright adapter pack", "adapter:pack"},
		{"./run-batch.sh nightly", "batch:nightly"},
		{"gh workflow run ci.yml", "ci"},
		{"make test", ""},
	}
	for _, tc := range tests {
		if got := RunKind(tc.cmd); got != tc.want {
			t.Errorf("RunKind(%q) = %q, want %q", tc.cmd, got, tc.want)
		}
	}
}

func TestApplicability(t *testing.T) {
	cfg := localCfg(map[string]any{"ladder": map[string]any{"R2": map[string]any{"source": "receipt"}, "R3": map[string]any{"source": "commands"}}})
	entries := []Entry{{Name: "a", Cmd: "x", Rung: 0}}
	app := Applicability(cfg, entries, nil)
	want := map[string]bool{"R0": true, "R1": false, "R2": true, "R3": false}
	if !reflect.DeepEqual(app, want) {
		t.Fatalf("app = %v", app)
	}
	app = Applicability(cfg, entries, map[string]any{"status": "ok"})
	if !app["R1"] {
		t.Fatal("seam diagnostics did not make R1 applicable")
	}
}

func TestSqueezeText(t *testing.T) {
	var lines []string
	for i := 0; i < 200; i++ {
		lines = append(lines, "Compiling crate"+strings.Repeat("x", i%3))
	}
	lines = append(lines, "src/main.rs:12:5: error: boom")
	for i := 0; i < 50; i++ {
		lines = append(lines, "ok test_"+strings.Repeat("y", i%4))
	}
	text := strings.Join(lines, "\n")
	got := SqueezeText(text, 500, 3, 3)
	if !strings.Contains(got, "error: boom") {
		t.Fatalf("signal line lost: %q", got)
	}
	if len(got) >= len(text) || strings.Contains(got, "Compiling cratexx") {
		t.Fatalf("noise kept: %q", got)
	}
	if !strings.Contains(got, "passing/ok lines omitted") {
		t.Fatalf("pass count missing: %q", got)
	}
	short := "\x1b[31mred\x1b[0m"
	if got := SqueezeText(short, 100, 3, 3); got != "red" {
		t.Fatalf("short text = %q", got)
	}
}

func TestSaveLog(t *testing.T) {
	proj := t.TempDir()
	rel := SaveLog("hello", proj, "verify-x")
	if !strings.HasPrefix(rel, ".legion/logs/verify-x-") || !strings.HasSuffix(rel, ".log") {
		t.Fatalf("rel = %q", rel)
	}
	raw, err := os.ReadFile(filepath.Join(proj, filepath.FromSlash(rel)))
	if err != nil || string(raw) != "hello" {
		t.Fatalf("log body %q err %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(proj, ".legion", ".gitignore")); err != nil {
		t.Fatalf("gitignore missing: %v", err)
	}
}
