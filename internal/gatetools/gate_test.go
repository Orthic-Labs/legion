package gatetools

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repoRootForTest(t *testing.T) string {
	t.Helper()
	root := FindRepoRoot(".")
	if !isFile(filepath.Join(root, ".gate.toml")) && !isFile(filepath.Join(root, "gate.json")) {
		t.Fatalf("repository root not found from the test directory: %s", root)
	}
	return root
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSplitFrontmatter(t *testing.T) {
	cases := []struct {
		in, front, body string
	}{
		{"---\na: 1\n---\nbody\n", "\na: 1", "body\n"},
		{"no front matter", "", "no front matter"},
		{"---\nunterminated", "", "---\nunterminated"},
		{"---\na: 1\n---\n\n\nbody", "\na: 1", "body"},
	}
	for _, c := range cases {
		front, body := SplitFrontmatter(c.in)
		if front != c.front || body != c.body {
			t.Errorf("SplitFrontmatter(%q) = %q, %q; want %q, %q", c.in, front, body, c.front, c.body)
		}
	}
}

func TestCommentLine(t *testing.T) {
	cases := map[string]bool{
		"# note\n":       true,
		"#!/bin/sh\n":    false,
		"  // x\n":       true,
		"/* x */\n":      true,
		" * x\n":         true,
		"-- sql\n":       true,
		"--\n":           true,
		"--flag\n":       false,
		"code # x\n":     false,
		"":               false,
		"\t# indented\n": true,
	}
	for line, want := range cases {
		if got := commentLine(line); got != want {
			t.Errorf("commentLine(%q) = %v, want %v", line, got, want)
		}
	}
}

func TestCheckBudgetsPassAndFail(t *testing.T) {
	dir := t.TempDir()
	long := strings.Repeat("x", BudgetLimits["skill_body"]+1)
	writeTree(t, dir, map[string]string{
		"skills/alchemist/SKILL.md":                "---\nname: alchemist\n---\n" + long,
		"skill-library/library/core/big/SKILL.md":  "---\nname: big\n---\n" + long,
		"skill-library/library/core/wide/SKILL.md": "---\nname: wide\ndescription: \"" + strings.Repeat("d", 141) + "\"\nmetadata:\n  legion:\n    tier: domain\n---\nshort",
		"skill-library/library/core/ok/SKILL.md":   "---\nname: ok\ndescription: \"" + strings.Repeat("d", 200) + "\"\nmetadata:\n  legion:\n    tier: always\n---\nshort",
		"skill-library/library/_shared/SKILL.md":   long,
		"roster/legion/SOUL.md":                    strings.Repeat("s", BudgetLimits["soul"]+1),
		"adapters/claude/agents/a.md":              strings.Repeat("a", BudgetLimits["generated_agent"]+1),
		"adapters/cards/c.md":                      "---\nk: v\n---\n" + strings.Repeat("c", BudgetLimits["role_card_body"]+1),
		"adapters/codex/agents/ok.toml":            "small",
		"newfile.sh":                               "#!/bin/sh\n# a comment\n",
		"nested/sub/new.json":                      "{}",
		"docs/guide.md":                            "# heading is fine\n",
	})
	var out, errOut bytes.Buffer
	code := CheckBudgets(dir, []string{"--new-files", "newfile.sh", "docs/guide.md", "nested/sub/new.json"}, &out, &errOut)
	if code != 1 {
		t.Fatalf("exit = %d, want 1; stderr %s", code, errOut.String())
	}
	msg := errOut.String()
	for _, want := range []string{
		"skills/alchemist/SKILL.md: body 6145 bytes, limit 6144",
		"skill-library/library/core/big/SKILL.md: body 6145 bytes, limit 6144",
		"skill-library/library/core/wide/SKILL.md: description 141 characters, limit 140",
		"roster/legion/SOUL.md: 1025 bytes, limit 1024",
		"adapters/claude/agents/a.md: 2049 bytes, limit 2048",
		"adapters/cards/c.md: body 1537 bytes, limit 1536",
		"newfile.sh:2: comment line in a new file",
		"budget error(s)",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("stderr lacks %q:\n%s", want, msg)
		}
	}
	if strings.Contains(msg, "core/ok") || strings.Contains(msg, "_shared") || strings.Contains(msg, "guide.md") || strings.Contains(msg, "new.json") {
		t.Errorf("only shipped skills over a limit and code files are checked:\n%s", msg)
	}

	clean := t.TempDir()
	writeTree(t, clean, map[string]string{"skill-library/library/core/ok/SKILL.md": "---\nname: ok\n---\nshort"})
	out.Reset()
	errOut.Reset()
	if code := CheckBudgets(clean, nil, &out, &errOut); code != 0 || out.String() != "budgets ok\n" {
		t.Fatalf("clean repo: exit %d, out %q, err %q", code, out.String(), errOut.String())
	}
	if code := CheckBudgets(clean, []string{"--bogus"}, &out, &errOut); code != 2 {
		t.Fatalf("unknown flag must exit 2, got %d", code)
	}
	if code := CheckBudgets(clean, []string{"--orders"}, &out, &errOut); code != 2 {
		t.Fatalf("missing flag value must exit 2, got %d", code)
	}
}

func TestCheckBudgetsLineFiles(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"orders.txt": strings.Repeat("o", 4097), "router.txt": strings.Repeat("é", 301)})
	var out, errOut bytes.Buffer
	code := CheckBudgets(dir, []string{"--skip-skills", "--orders", filepath.Join(dir, "orders.txt"), "--router-line", filepath.Join(dir, "router.txt")}, &out, &errOut)
	if code != 1 || !strings.Contains(errOut.String(), "orders: 4097, limit 4096") || !strings.Contains(errOut.String(), "router line: 301, limit 300") {
		t.Fatalf("exit %d, stderr %s", code, errOut.String())
	}
}

func ledgerRows() []LedgerRow {
	return []LedgerRow{
		{Path: "a/new.go", Status: "new", Lane: "L01", Action: "create"},
		{Path: "a/old.go", Status: "existing", Lane: "L01", Action: "delete"},
		{Path: "a/keep.go", Status: "existing", Lane: "L01", Action: "edit"},
		{Path: "b/src.go", Status: "existing", Lane: "L02", Action: "move", Dest: "b/dst.go"},
		{Path: "c/gen.json", Status: "generated", Lane: "INT", Action: "generate"},
		{Path: "d/stay.go", Status: "existing", Lane: "L03", Action: "keep"},
		{Path: "engine/bins/legion-hook/main.rs", Status: "existing", Lane: "L09", Action: "delete"},
	}
}

func TestLedgerCheckLane(t *testing.T) {
	rows := ledgerRows()
	cases := []struct {
		name  string
		lane  string
		items []LedgerChange
		want  []string
	}{
		{"own add", "L01", []LedgerChange{{"A", "a/new.go"}}, nil},
		{"own edit", "L01", []LedgerChange{{"M", "a/keep.go"}, {"T", "a/new.go"}}, nil},
		{"own delete", "L01", []LedgerChange{{"D", "a/old.go"}}, nil},
		{"foreign add", "L01", []LedgerChange{{"A", "c/gen.json"}}, []string{"L01 may not add c/gen.json"}},
		{"delete a created path", "L01", []LedgerChange{{"D", "a/new.go"}}, []string{"L01 may not delete a/new.go"}},
		{"edit another lane's path", "L01", []LedgerChange{{"M", "d/stay.go"}}, []string{"L01 may not edit d/stay.go"}},
		{"move target", "L02", []LedgerChange{{"A", "b/dst.go"}, {"D", "b/src.go"}}, nil},
		{"rename status", "L01", []LedgerChange{{"R100", "a/new.go"}}, []string{"unexpected change R100 a/new.go"}},
		{"empty status", "L01", []LedgerChange{{"", "a/new.go"}}, []string{"unexpected change  a/new.go"}},
	}
	for _, c := range cases {
		got := LedgerCheckLane(rows, c.lane, c.items)
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestLedgerCheckFinal(t *testing.T) {
	rows := ledgerRows()
	tree := map[string]bool{"a/new.go": true, "a/keep.go": true, "b/dst.go": true, "c/gen.json": true, "d/stay.go": true}
	if errs := LedgerCheckFinal(rows, tree, false); len(errs) != 0 {
		t.Fatalf("a consistent tree must pass: %v", errs)
	}
	bad := map[string]bool{"a/new.go": true, "a/old.go": true, "b/src.go": true, "d/stay.go": true, "stray.txt": true, "engine/bins/legion-hook/main.rs": true}
	errs := strings.Join(LedgerCheckFinal(rows, bad, false), "\n")
	for _, want := range []string{
		"missing (edit): a/keep.go",
		"still present (delete): a/old.go",
		"source still present (move): b/src.go",
		"destination missing (move): b/dst.go",
		"missing (generate): c/gen.json",
		"still present (delete): engine/bins/legion-hook/main.rs",
		"outside the ledger: stray.txt",
	} {
		if !strings.Contains(errs, want) {
			t.Errorf("missing %q in\n%s", want, errs)
		}
	}
	deferred := strings.Join(LedgerCheckFinal(rows, bad, true), "\n")
	if strings.Contains(deferred, "still present (delete): engine/bins/legion-hook/main.rs") {
		t.Error("a deferred hook delete is expected to stay in the tree")
	}
	late := map[string]bool{"a/new.go": true, "a/keep.go": true, "b/dst.go": true, "c/gen.json": true, "d/stay.go": true}
	if got := strings.Join(LedgerCheckFinal(rows, late, true), "\n"); !strings.Contains(got, "missing (delete): engine/bins/legion-hook/main.rs") {
		t.Errorf("a deferred row must be present in the tree: %s", got)
	}
}

func TestLoadLedgerAndHook(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"docs/legion-1.0/MIGRATION-LEDGER.csv": LedgerHeader + "\r\na/b.go,existing,L01,keep,,,\"note, with comma\"\r\nc.go,new,L02,create,,src,\r\n",
	})
	rows, err := LoadLedger(dir)
	if err != nil || len(rows) != 2 || rows[0].Note != "note, with comma" || rows[1].Source != "src" || rows[1].Action != "create" {
		t.Fatalf("rows = %+v, err = %v", rows, err)
	}
	if _, err := LoadLedger(t.TempDir()); err == nil {
		t.Fatal("a missing ledger must fail")
	}
	var out, errOut bytes.Buffer
	if code := CheckLedger(dir, []string{"--print-hook"}, &out, &errOut); code != 0 || out.String() != LedgerHook {
		t.Fatalf("print-hook: %d %q", code, out.String())
	}
	if !strings.Contains(LedgerHook, `exec "$dev" check-ledger --staged --lane "$LEGION_LANE"`) || strings.Contains(LedgerHook, "python") {
		t.Fatal("the hook must run the Go lane check and no Python")
	}
	if code := CheckLedger(dir, []string{"--lane", "NOPE"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "unknown lane: NOPE") {
		t.Fatalf("unknown lane: %d %q", code, errOut.String())
	}
}

func TestFrozenHelpers(t *testing.T) {
	rule := map[string]any{"path": "docs/provenance/**", "except": []any{"docs/provenance/README.md"}, "kind": "history", "why": "w"}
	if !FrozenRuleCovers(rule, "docs/provenance/a/b.md") {
		t.Error("a path under the glob is covered")
	}
	if FrozenRuleCovers(rule, "docs/provenance/README.md") {
		t.Error("an excepted path is not covered")
	}
	if FrozenRuleCovers(rule, "src/a.go") || FrozenRuleCovers("not a map", "x") || FrozenRuleCovers(map[string]any{"path": 3}, "x") {
		t.Error("an unrelated path or a malformed rule covers nothing")
	}
	want := map[string]string{"a": "1", "b": "2", "d": "4"}
	lock := map[string]frozenLockLine{"a": {blob: "1"}, "b": {blob: "9"}, "c": {blob: "3"}}
	changed, added, removed := frozenDifferences(want, lock)
	if strings.Join(changed, ",") != "b" || strings.Join(added, ",") != "d" || strings.Join(removed, ",") != "c" {
		t.Fatalf("changed %v added %v removed %v", changed, added, removed)
	}
	got := frozenContentPaths([]any{rule, map[string]any{"path": "gen/**", "kind": "generated"}}, map[string]string{
		"docs/provenance/x.md": "b1", "gen/y": "b2", FrozenLock: "b3", "other": "b4",
	})
	if len(got) != 1 || got["docs/provenance/x.md"] != "b1" {
		t.Fatalf("content paths = %v", got)
	}
}

func TestFrozenAuthorisationDates(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{FrozenAuth: `{"authorisations": [
		{"paths": ["docs/**"], "by": "o", "words": "w", "where": "chat 1", "until": "2026-12-31"},
		{"paths": ["old/**"], "by": "o", "words": "w", "where": "chat 2", "until": "2020-01-01"},
		{"paths": ["incomplete/**"], "by": "o"}
	]}`})
	if a := FrozenAuthorisation("docs/a.md", dir, "2026-12-30"); a == nil || a["where"] != "chat 1" {
		t.Fatalf("authorisation = %v", a)
	}
	if FrozenAuthorisation("docs/a.md", dir, "2027-01-01") != nil {
		t.Error("an expired authorisation must not apply")
	}
	if FrozenAuthorisation("old/a", dir, "2019-01-01") == nil {
		t.Error("an authorisation holds up to its last day")
	}
	if FrozenAuthorisation("incomplete/a", dir, "2026-01-01") != nil {
		t.Error("an authorisation that lacks fields must not apply")
	}
	if FrozenAuthorisation("docs/a.md", t.TempDir(), "2026-01-01") != nil {
		t.Error("a missing record authorises nothing")
	}
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com", "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func TestFrozenPathsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		FrozenList:  `{"frozen": [{"path": "hist/**", "kind": "history", "why": "frozen history"}]}`,
		FrozenAuth:  `{"authorisations": []}`,
		"hist/a.md": "one\n",
	})
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "add", "--all")
	var out, errOut bytes.Buffer
	if code := FrozenPaths(dir, []string{"check"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "missing") {
		t.Fatalf("check without a lock must fail: %d %s", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := FrozenPaths(dir, []string{"record"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "recorded 1 files") {
		t.Fatalf("record: %d %s %s", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := FrozenPaths(dir, []string{"check"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "1 frozen files hold their recorded content") {
		t.Fatalf("check after record: %d %s %s", code, out.String(), errOut.String())
	}
	writeTree(t, dir, map[string]string{"hist/a.md": "two\n"})
	gitRun(t, dir, "add", "--all")
	errOut.Reset()
	if code := FrozenPaths(dir, []string{"check"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "hist/a.md changed") {
		t.Fatalf("a changed frozen file must fail: %d %s", code, errOut.String())
	}
	errOut.Reset()
	if code := FrozenPaths(dir, []string{"record"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "refused: hist/a.md") {
		t.Fatalf("record without an authorisation must refuse: %d %s", code, errOut.String())
	}
	if code := FrozenPaths(dir, nil, &out, &errOut); code != 2 {
		t.Fatalf("no subcommand must exit 2, got %d", code)
	}
}
