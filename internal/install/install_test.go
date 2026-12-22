package install

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/host"

	plugininstall "github.com/bogusyogi/rightkit/plugin-install"
)

// fakeGit models one repository's git answers so no real git runs. Config
// values are held as the strings git would print.
type fakeGit struct {
	top, common   string
	local, global *string
	calls         [][]string
}

func strp(s string) *string { return &s }

func (g *fakeGit) run(dir string, args ...string) (string, int, error) {
	g.calls = append(g.calls, args)
	join := strings.Join(args, " ")
	switch join {
	case "rev-parse --show-toplevel":
		if !strings.HasPrefix(filepath.Clean(dir), filepath.Clean(g.top)) {
			return "", 128, nil
		}
		return filepath.ToSlash(g.top) + "\n", 0, nil
	case "rev-parse --git-common-dir":
		return filepath.ToSlash(g.common) + "\n", 0, nil
	case "config --local --get core.hooksPath", "config --path --local --get core.hooksPath":
		return valueOrFail(g.local)
	case "config --path --global --get core.hooksPath", "config --global --get core.hooksPath":
		return valueOrFail(g.global)
	case "config --get core.hooksPath":
		if g.local != nil {
			return valueOrFail(g.local)
		}
		return valueOrFail(g.global)
	case "config --local --unset-all core.hooksPath":
		g.local = nil
		return "", 0, nil
	}
	if len(args) == 4 && args[0] == "config" && args[1] == "--local" && args[2] == "core.hooksPath" {
		g.local = strp(args[3])
		return "", 0, nil
	}
	return "", 129, fmt.Errorf("fake git does not know %q", join)
}

func valueOrFail(v *string) (string, int, error) {
	if v == nil {
		return "", 1, nil
	}
	return *v + "\n", 0, nil
}

type installFixture struct {
	env  *Env
	git  *fakeGit
	out  *bytes.Buffer
	errs *bytes.Buffer
	top  string
}

func newInstallFixture(t *testing.T, goos string) *installFixture {
	t.Helper()
	f := &installFixture{out: &bytes.Buffer{}, errs: &bytes.Buffer{}, top: t.TempDir()}
	common := filepath.Join(f.top, ".git")
	if err := os.MkdirAll(filepath.Join(common, "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.git = &fakeGit{top: f.top, common: common}
	tick := int64(1_800_000_000)
	f.env = &Env{
		Home: t.TempDir(), Root: t.TempDir(), Cwd: f.top, GOOS: goos, PATH: "",
		Git: f.git.run, Stdout: f.out, Stderr: f.errs,
		Now:      func() time.Time { tick++; return time.Unix(0, tick*int64(time.Millisecond)) },
		LookPath: func(name string) (string, error) { return "/usr/bin/" + name, nil },
	}
	return f
}

func (f *installFixture) writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func (f *installFixture) legionDir() string { return filepath.Join(f.top, ".git", "legion", "hooks") }

func (f *installFixture) readChain(t *testing.T) Chain {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.legionDir(), "chain.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c Chain
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestGitInstallWritesShimsChainAndConfig(t *testing.T) {
	f := newInstallFixture(t, "windows")
	prev := filepath.Join(f.top, ".git", "hooks")
	f.writeFile(t, filepath.Join(prev, "pre-commit"), "#!/bin/sh\nexit 0\n")
	f.writeFile(t, filepath.Join(prev, "commit-msg"), "#!/bin/sh\nexit 0\n")
	f.writeFile(t, filepath.Join(prev, "not-a-hook"), "x")
	f.writeFile(t, filepath.Join(prev, "pre-commit.sample"), "x")
	if code := Main([]string{"git"}, f.env); code != 0 {
		t.Fatalf("code=%d err=%s", code, f.errs.String())
	}
	for _, hook := range []string{"pre-commit", "pre-push", "post-commit", "commit-msg", "chain.json"} {
		if _, err := os.Stat(filepath.Join(f.legionDir(), hook)); err != nil {
			t.Errorf("missing %s", hook)
		}
	}
	for _, hook := range []string{"not-a-hook", "pre-commit.sample"} {
		if _, err := os.Stat(filepath.Join(f.legionDir(), hook)); err == nil {
			t.Errorf("%s must not be chained", hook)
		}
	}
	chain := f.readChain(t)
	if chain.V != 1 || chain.PreviousLocal != nil || chain.PreviousEffective != filepath.ToSlash(prev) || chain.InstalledAt == 0 {
		t.Fatalf("chain = %+v", chain)
	}
	if f.git.local == nil || *f.git.local != filepath.ToSlash(f.legionDir()) {
		t.Fatalf("core.hooksPath = %v", f.git.local)
	}
	for _, hook := range []string{"pre-commit", "pre-push", "post-commit"} {
		raw, _ := os.ReadFile(filepath.Join(f.legionDir(), hook))
		text := string(raw)
		if strings.Contains(strings.ToLower(text), "python") || strings.Contains(text, "py -3") {
			t.Errorf("%s still depends on an interpreter:\n%s", hook, text)
		}
		if !strings.HasPrefix(text, "#!/bin/sh\n") || !strings.Contains(text, "legion.exe") || !strings.Contains(text, "LG_PREVIOUS='"+filepath.ToSlash(prev)+"'") {
			t.Errorf("%s shim is wrong:\n%s", hook, text)
		}
	}
	pass, _ := os.ReadFile(filepath.Join(f.legionDir(), "commit-msg"))
	if strings.Contains(string(pass), "LG_LEGION") || !strings.Contains(string(pass), `exec "$LG_PREVIOUS/$LG_HOOK" "$@"`) {
		t.Errorf("passthrough shim is wrong:\n%s", pass)
	}
	st, err := f.env.LoadState()
	if err != nil || len(st.History) != 1 || st.History[0].Kind != "git" {
		t.Fatalf("history = %+v err=%v", st.History, err)
	}
	gitActions := 0
	for _, a := range st.History[0].Actions {
		if a.Op == "git" {
			gitActions++
		}
	}
	if gitActions != 1 || len(st.History[0].Actions) != 7 {
		t.Fatalf("actions = %+v", st.History[0].Actions)
	}
}

func TestGitShimsHandTheirCheckToLegionGuardAndNeverNeedAnInterpreter(t *testing.T) {
	f := newInstallFixture(t, "linux")
	push := f.env.GitShim("pre-push", "/prev")
	for _, want := range []string{
		`LG_LEGION='` + filepath.ToSlash(filepath.Join(f.env.Root, "bin", "legion")) + `'`,
		`lg_guard=$LG_LEGION; lg_decide=$LG_LEGION; lg_decide_sub=decide`,
		`lg_push_check() { "$LG_LEGION" guard push-check; }`,
		`lg_push_check() { "$LG_OLD_VERIFY" --status --for push </dev/null; }`,
		`printf '%s' "$lg_refs" | lg_push_check`,
		"refs/heads/backup/?*",
		"not checked: the Legion root",
	} {
		if !strings.Contains(push, want) {
			t.Errorf("pre-push shim lacks %q", want)
		}
	}
	commit := f.env.GitShim("pre-commit", "/prev")
	if !strings.Contains(commit, `lg_commit_check() { "$LG_LEGION" guard commit-check </dev/null; }`) ||
		!strings.Contains(commit, `lg_commit_check() { "$LG_OLD_VERIFY" --status --for commit </dev/null; }`) || !strings.Contains(commit, `lg_unverified "no-${lg_guard##*/}"`) {
		t.Errorf("pre-commit shim:\n%s", commit)
	}
	post := f.env.GitShim("post-commit", "/prev")
	if !strings.Contains(post, `"$lg_decide" ${lg_decide_sub:+"$lg_decide_sub"} commit --rev HEAD`) {
		t.Errorf("post-commit shim:\n%s", post)
	}
	if got := shQuote("it's"); got != `'it'\''s'` {
		t.Errorf("shQuote = %s", got)
	}
	for _, hook := range []string{"pre-commit", "pre-push", "post-commit"} {
		text := f.env.GitShim(hook, "/prev")
		// The shim names the earlier layout's programs only as the ones it falls
		// back to; it must not name them as the form StaleGitHooks looks for.
		if !strings.Contains(text, "LG_OLD_GUARD='"+filepath.ToSlash(filepath.Join(f.env.Root, "bin", "lg-guard"))+"'") || hasLinePrefix(text, "LG_GUARD=") || hasLinePrefix(text, "LG_DECIDE=") || !strings.Contains(text, GitHookMark) {
			t.Errorf("the %s shim is not in this release's form:\n%s", hook, text)
		}
		if !f.env.gitHookOwned(text, hook, nil, "/prev") {
			t.Errorf("the %s shim is not recognised as Legion's own", hook)
		}
	}
}

// oldGitShim is a hook as the releases before the one-program layout wrote it
// (v1.0.1 to v1.0.8 share one generator): it calls lg-verify and lg-decide.
func oldGitShim(root, hook, previous string) string {
	return earlierReleaseShim(root, hook, previous, "")
}

// The earlier form is checked against text written out by hand from the
// generator of v1.0.8, not against the code that recognises it.
func TestTheEarlierReleaseFormIsTheTextV108Wrote(t *testing.T) {
	head := []string{
		"#!/bin/sh",
		"LG_ROOT='/r'",
		"LG_VERIFY='/r/bin/lg-verify'",
		"LG_DECIDE='/r/bin/lg-decide'",
		"LG_PREVIOUS='/p'",
		"LG_HOOK=",
		`here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)`,
	}
	tail := []string{
		`if [ -n "$LG_PREVIOUS" ] && [ "$LG_PREVIOUS" != "$here" ] && [ -x "$LG_PREVIOUS/$LG_HOOK" ]; then`,
		`  exec "$LG_PREVIOUS/$LG_HOOK" "$@"`,
		"fi",
		"exit 0",
		"",
	}
	build := func(hook string, body []string) string {
		h := append([]string{}, head...)
		h[5] += hook
		return strings.Join(append(append(h, body...), tail...), "\n")
	}
	post := build("post-commit", []string{
		`if [ -f "$LG_DECIDE" ]; then`,
		`  ( "$LG_DECIDE" commit --rev HEAD </dev/null >/dev/null 2>&1 & )`,
		"fi",
	})
	commit := build("pre-commit", []string{
		`lg_unverified() { mkdir -p "$HOME/.legion" && printf '%s unverified git-hook %s: %s\n' "$(date +%s)" "$LG_HOOK" "$1" >> "$HOME/.legion/hook-errors.log"; }`,
		`if [ -f "$LG_VERIFY" ]; then`,
		`  "$LG_VERIFY" --status --for commit </dev/null`,
		"  code=$?",
		`  if [ "$code" -ne 0 ]; then exit "$code"; fi`,
		"else",
		"  lg_unverified no-lg-verify",
		"fi",
	})
	if got := earlierReleaseShim("/r", "post-commit", "/p", ""); got != post {
		t.Errorf("post-commit:\n%s\nwant:\n%s", got, post)
	}
	if got := earlierReleaseShim("/r", "pre-commit", "/p", ""); got != commit {
		t.Errorf("pre-commit:\n%s\nwant:\n%s", got, commit)
	}
	if got := earlierReleaseShim("/r", "pre-push", "/p", ""); !strings.Contains(got, `lg_refuse no-lg-verify "the Legion root $LG_ROOT has no bin/lg-verify"`) || !strings.Contains(got, "LG_VERIFY='/r/bin/lg-verify'\nLG_DECIDE") {
		t.Errorf("pre-push:\n%s", got)
	}
}

func TestGitHookOwnershipMeansUnedited(t *testing.T) {
	f := newInstallFixture(t, "linux")
	const prev = "/prev"
	record := func(hook, text string) map[string]string { return map[string]string{hook: hookDigest(text)} }
	for _, hook := range GitHooksOwn {
		current := f.env.GitShim(hook, prev)
		earlier := oldGitShim("/some/other/root", hook, prev)
		// Owned: the text this release writes, the exact text recorded for it
		// whatever it says, and the exact text an earlier release wrote.
		if !f.env.gitHookOwned(current, hook, nil, prev) {
			t.Errorf("this release's %s is not recognised", hook)
		}
		other := *f.env
		other.Root = "/not/this/root"
		moved := other.GitShim(hook, prev)
		if f.env.gitHookOwned(moved, hook, nil, prev) {
			t.Errorf("%s written for another install root, with no record, is taken for owned", hook)
		}
		if !f.env.gitHookOwned(moved, hook, record(hook, moved), prev) {
			t.Errorf("%s matches its recorded digest and is not recognised", hook)
		}
		for _, exe := range []string{"", ".exe"} {
			if !f.env.gitHookOwned(earlierReleaseShim("/r", hook, prev, exe), hook, nil, prev) {
				t.Errorf("an earlier release's %s (programs %q) is not recognised", hook, exe)
			}
		}
		if !f.env.gitHookOwned(earlier, hook, record(hook, current), prev) {
			t.Errorf("an earlier release's %s is not recognised when a record of another text exists", hook)
		}
		// Not owned: any edit, even one that keeps Legion's marker and structure.
		edits := map[string]string{
			"a line added":            strings.Replace(current, "LG_HOOK="+hook+"\n", "LG_HOOK="+hook+"\necho edited\n", 1),
			"a line appended":         current + "echo edited\n",
			"the check removed":       strings.Replace(current, "exit 0\n", "", 1),
			"a changed path":          strings.Replace(current, "LG_PREVIOUS='"+prev+"'", "LG_PREVIOUS='/elsewhere'", 1),
			"a comment added":         strings.Replace(current, "#!/bin/sh\n", "#!/bin/sh\n# mine\n", 1),
			"carriage returns":        strings.ReplaceAll(current, "\n", "\r\n"),
			"an earlier form edited":  earlier + "echo edited\n",
			"an earlier form, no nl":  strings.TrimSuffix(earlier, "\n"),
			"an earlier form, a path": strings.Replace(earlier, "/bin/lg-verify'", "/bin/evil'", 1),
		}
		for name, text := range edits {
			if text == current || text == earlier {
				t.Errorf("%s: the edit changed nothing for %s", name, hook)
			}
			if f.env.gitHookOwned(text, hook, record(hook, current), prev) || f.env.gitHookOwned(text, hook, nil, prev) {
				t.Errorf("%s: an edited %s is taken for Legion's:\n%s", name, hook, text)
			}
		}
		for name, text := range map[string]string{
			"a person's script":    "#!/bin/sh\nnpx lint-staged\n",
			"a bash script":        "#!/bin/bash\nLG_ROOT=x\nLG_LEGION=y\nLG_PREVIOUS=z\nLG_HOOK=" + hook + "\n",
			"a shim with no chain": "#!/bin/sh\nLG_ROOT=x\nLG_LEGION=y\nLG_HOOK=" + hook + "\n",
			"marker and structure": "#!/bin/sh\n# " + GitHookMark + "\nLG_ROOT='x'\nLG_LEGION='y'\nLG_PREVIOUS='z'\nLG_HOOK=" + hook + "\nexit 1\n",
			"an empty file":        "",
		} {
			if f.env.gitHookOwned(text, hook, nil, prev) {
				t.Errorf("%s is taken for Legion's %s", name, hook)
			}
		}
		// The digest of one hook is no claim on another hook's text.
		for _, name := range GitHooksOwn {
			if name != hook && f.env.gitHookOwned(f.env.GitShim(name, prev), hook, record(hook, current), prev) {
				t.Errorf("the %s shim is taken for Legion's %s", name, hook)
			}
		}
	}
	pass := PassthroughShim("commit-msg", prev)
	if !f.env.gitHookOwned(pass, "commit-msg", nil, prev) || !f.env.gitHookOwned(PassthroughShim("commit-msg", "/anywhere"), "commit-msg", nil, prev) {
		t.Error("an unedited pass-through shim is Legion's")
	}
	if f.env.gitHookOwned(pass+"echo edited\n", "commit-msg", nil, prev) || f.env.gitHookOwned("#!/bin/sh\nexit 1\n", "commit-msg", nil, prev) {
		t.Error("an edited pass-through shim, and a person's script, are not Legion's")
	}
}

func TestShUnquoteIsTheInverseOfShQuote(t *testing.T) {
	for _, s := range []string{"", "a b", "it's", "'", "''", `a\b`, "C:/Users/x y/z"} {
		if got, ok := shUnquote(shQuote(s)); !ok || got != s {
			t.Errorf("shUnquote(shQuote(%q)) = %q, %v", s, got, ok)
		}
	}
	for _, s := range []string{"", "'", "a", "'a", "a'", "'a'b'", "'a'; echo x; 'b'", `'a'\'b`} {
		if got, ok := shUnquote(s); ok {
			t.Errorf("shUnquote(%q) = %q, true; it is not one quoted word", s, got)
		}
	}
}

func TestGitInstallRecordsTheDigestOfEveryHookItWrites(t *testing.T) {
	f := newInstallFixture(t, "linux")
	f.writeFile(t, filepath.Join(f.top, ".git", "hooks", "commit-msg"), "#!/bin/sh\nexit 0\n")
	if code := Main([]string{"git"}, f.env); code != 0 {
		t.Fatalf("install: %s", f.errs.String())
	}
	record := readHookRecord(f.legionDir())
	for _, hook := range []string{"pre-commit", "pre-push", "post-commit", "commit-msg"} {
		raw, err := os.ReadFile(filepath.Join(f.legionDir(), hook))
		if err != nil || record[hook] != hookDigest(string(raw)) {
			t.Errorf("%s: recorded %q, written %q (%v)", hook, record[hook], hookDigest(string(raw)), err)
		}
	}
	if raw, _ := os.ReadFile(filepath.Join(f.legionDir(), "chain.json")); strings.Contains(string(raw), "sha256") {
		t.Errorf("chain.json is read by earlier releases and stays as it was:\n%s", raw)
	}
}

func TestGitInstallAndRepairNeverReplaceAnEditedLegionHook(t *testing.T) {
	f := newInstallFixture(t, "linux")
	if code := Main([]string{"git"}, f.env); code != 0 {
		t.Fatal(f.errs.String())
	}
	file := filepath.Join(f.legionDir(), "pre-commit")
	raw, _ := os.ReadFile(file)
	edited := strings.Replace(string(raw), "exit 0\n", "echo mine\nexit 0\n", 1)
	if edited == string(raw) || !strings.Contains(edited, GitHookMark) {
		t.Fatal("the edit must keep Legion's marker and structure")
	}
	if err := os.WriteFile(file, []byte(edited), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"git", "--repair"}, {"git"}} {
		f.errs.Reset()
		if code := Main(args, f.env); code != 1 || !strings.Contains(f.errs.String(), "pre-commit is not a hook Legion wrote") {
			t.Fatalf("%v over an edited hook: code=%d err=%s", args, code, f.errs.String())
		}
		if got, _ := os.ReadFile(file); string(got) != edited {
			t.Fatalf("%v overwrote the edit:\n%s", args, got)
		}
	}
}

func TestGitInstallKeepsPreviousLocalPathAndRollbackRestoresIt(t *testing.T) {
	f := newInstallFixture(t, "linux")
	f.git.local = strp("custom-hooks")
	f.writeFile(t, filepath.Join(f.top, "custom-hooks", "commit-msg"), "#!/bin/sh\n")
	if code := Main([]string{"git"}, f.env); code != 0 {
		t.Fatalf("install: %s", f.errs.String())
	}
	chain := f.readChain(t)
	if chain.PreviousLocal == nil || *chain.PreviousLocal != "custom-hooks" || chain.PreviousEffective != filepath.ToSlash(filepath.Join(f.top, "custom-hooks")) {
		t.Fatalf("chain = %+v", chain)
	}
	if code := Main([]string{"git", "--rollback"}, f.env); code != 0 {
		t.Fatalf("rollback: %s", f.errs.String())
	}
	if f.git.local == nil || *f.git.local != "custom-hooks" {
		t.Fatalf("core.hooksPath after rollback = %v", f.git.local)
	}
	if _, err := os.Stat(f.legionDir()); err == nil {
		t.Fatal("legion hook directory survived rollback")
	}
}

func TestGitRollbackUnsetsWhenNothingWasConfigured(t *testing.T) {
	f := newInstallFixture(t, "linux")
	if code := Main([]string{"git"}, f.env); code != 0 {
		t.Fatal(f.errs.String())
	}
	if code := Main([]string{"uninstall", "git"}, f.env); code != 0 {
		t.Fatal(f.errs.String())
	}
	if f.git.local != nil {
		t.Fatalf("core.hooksPath left behind: %s", *f.git.local)
	}
	if !strings.Contains(f.out.String(), "core.hooksPath restored: unset") {
		t.Fatalf("output = %s", f.out.String())
	}
}

func TestGitInstallRefusals(t *testing.T) {
	t.Run("repair without an install", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		if code := Main([]string{"git", "--repair"}, f.env); code != 1 || !strings.Contains(f.errs.String(), "not installed") {
			t.Fatalf("code=%d err=%s", code, f.errs.String())
		}
	})
	t.Run("hooksPath already points here without a chain", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		f.git.local = strp(filepath.ToSlash(f.legionDir()))
		if code := Main([]string{"git"}, f.env); code != 1 || !strings.Contains(f.errs.String(), "chain.json is missing") {
			t.Fatalf("code=%d err=%s", code, f.errs.String())
		}
	})
	t.Run("not a repository", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		f.env.Cwd = t.TempDir()
		if code := Main([]string{"git"}, f.env); code != 1 || !strings.Contains(f.errs.String(), "not inside a git repository") {
			t.Fatalf("code=%d err=%s", code, f.errs.String())
		}
	})
	t.Run("rollback when never installed", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		if code := Main([]string{"git", "--rollback"}, f.env); code != 1 || !strings.Contains(f.errs.String(), "not installed") {
			t.Fatalf("code=%d err=%s", code, f.errs.String())
		}
		if err := f.env.GitRollback(f.top, true); err != nil {
			t.Fatalf("quiet rollback must tolerate no install: %v", err)
		}
	})
	t.Run("previous directory is Legion's own", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		f.git.global = strp(filepath.ToSlash(f.legionDir()))
		if code := Main([]string{"git"}, f.env); code != 1 || !strings.Contains(f.errs.String(), "resolves to the legion directory") {
			t.Fatalf("code=%d err=%s", code, f.errs.String())
		}
	})
}

func TestGitRepairRewritesShimsAndKeepsTheChain(t *testing.T) {
	f := newInstallFixture(t, "linux")
	if code := Main([]string{"git"}, f.env); code != 0 {
		t.Fatal(f.errs.String())
	}
	first := f.readChain(t)
	shim := filepath.Join(f.legionDir(), "pre-push")
	stale := oldGitShim("/r", "pre-push", first.PreviousEffective)
	if err := os.WriteFile(shim, []byte(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	f.git.local = strp("elsewhere") // repair must not re-read previous config as the new previous
	f.git.local = strp(filepath.ToSlash(f.legionDir()))
	if code := Main([]string{"git", "--repair"}, f.env); code != 0 {
		t.Fatalf("repair: %s", f.errs.String())
	}
	if raw, _ := os.ReadFile(shim); string(raw) == stale {
		t.Fatal("repair left the stale hook")
	}
	if again := f.readChain(t); again.InstalledAt != first.InstalledAt || again.PreviousEffective != first.PreviousEffective {
		t.Fatalf("chain changed: %+v -> %+v", first, again)
	}
}

func TestGitInstallAndRepairNeverReplaceAHookLegionDidNotWrite(t *testing.T) {
	f := newInstallFixture(t, "linux")
	if code := Main([]string{"git"}, f.env); code != 0 {
		t.Fatal(f.errs.String())
	}
	mine := filepath.Join(f.legionDir(), "pre-commit")
	if err := os.WriteFile(mine, []byte("#!/bin/sh\nnpx lint-staged\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.errs.Reset()
	if code := Main([]string{"git", "--repair"}, f.env); code != 1 || !strings.Contains(f.errs.String(), "pre-commit is not a hook Legion wrote") {
		t.Fatalf("repair over a hook of someone's: code=%d err=%s", code, f.errs.String())
	}
	if raw, _ := os.ReadFile(mine); string(raw) != "#!/bin/sh\nnpx lint-staged\n" {
		t.Fatalf("the hook was overwritten: %q", raw)
	}
	for _, hook := range []string{"pre-push", "post-commit"} {
		if raw, _ := os.ReadFile(filepath.Join(f.legionDir(), hook)); !f.env.gitHookOwned(string(raw), hook, readHookRecord(f.legionDir()), f.readChain(t).PreviousEffective) {
			t.Fatalf("a refused repair left %s changed or half-written:\n%s", hook, raw)
		}
	}
}

func TestGitDryRunChangesNothing(t *testing.T) {
	f := newInstallFixture(t, "linux")
	if code := Main([]string{"git", "--dry-run"}, f.env); code != 0 {
		t.Fatal(f.errs.String())
	}
	if _, err := os.Stat(f.legionDir()); err == nil {
		t.Fatal("dry run wrote hooks")
	}
	if f.git.local != nil {
		t.Fatal("dry run set core.hooksPath")
	}
	if _, err := os.Stat(f.env.statePath()); err == nil {
		t.Fatal("dry run recorded history")
	}
	if !strings.Contains(f.out.String(), "would write") || !strings.Contains(f.out.String(), "would set core.hooksPath") {
		t.Fatalf("output = %s", f.out.String())
	}
}

func newToolRoot(t *testing.T, f *installFixture, suffix string, names ...string) {
	t.Helper()
	for _, n := range names {
		f.writeFile(t, filepath.Join(f.env.Root, "bin", n+suffix), "binary")
	}
}

func TestPathInstallWritesLaunchersAndRollbackReversesThem(t *testing.T) {
	for _, tc := range []struct {
		goos, suffix, launcher string
	}{{"windows", ".exe", ".cmd"}, {"linux", "", ""}} {
		t.Run(tc.goos, func(t *testing.T) {
			f := newInstallFixture(t, tc.goos)
			newToolRoot(t, f, tc.suffix, "lg-verify", "lg-decide", "legion", "legion-dev")
			stale := filepath.Join(t.TempDir(), "launchers")
			f.writeFile(t, filepath.Join(stale, "lg-verify"+tc.launcher), "#!/bin/sh\n"+ShimMark+"\nexec x\n")
			f.writeFile(t, filepath.Join(stale, "lg-theirs"+tc.launcher), "#!/bin/sh\necho mine\n")
			f.writeFile(t, filepath.Join(f.env.Root, "bin", "notes.txt"), "x")
			dir := stale
			if code := Main([]string{"path", "--dir", dir}, f.env); code != 0 {
				t.Fatalf("code=%d err=%s", code, f.errs.String())
			}
			if _, err := os.Stat(filepath.Join(dir, "lg-verify"+tc.launcher)); err == nil {
				t.Error("a launcher an earlier release wrote for lg-verify is still there")
			}
			if _, err := os.Stat(filepath.Join(dir, "lg-theirs"+tc.launcher)); err != nil {
				t.Error("a file of the user's own with an lg- name was removed")
			}
			for _, name := range []string{"lg-verify", "lg-decide"} {
				if _, err := os.Stat(filepath.Join(dir, name+tc.launcher)); err == nil {
					t.Errorf("a launcher was written for %s, which is not a program of this release", name)
				}
			}
			for _, name := range []string{"legion"} {
				raw, err := os.ReadFile(filepath.Join(dir, name+tc.launcher))
				if err != nil {
					t.Fatalf("launcher %s: %v", name, err)
				}
				if !strings.Contains(string(raw), ShimMark) || !strings.Contains(string(raw), name+tc.suffix) {
					t.Errorf("launcher %s = %q", name, raw)
				}
				if tc.goos == "windows" && !strings.Contains(string(raw), "\r\n") {
					t.Errorf("a .cmd launcher needs CRLF: %q", raw)
				}
			}
			if _, err := os.Stat(filepath.Join(dir, "legion-dev"+tc.launcher)); err == nil {
				t.Error("a program that is not legion got a launcher")
			}
			if !strings.Contains(f.out.String(), "(add it to your PATH)") {
				t.Errorf("PATH hint missing: %s", f.out.String())
			}
			if code := f.env.Rollback(false, ""); code != 0 {
				t.Fatalf("rollback: %s", f.errs.String())
			}
			if _, err := os.Stat(filepath.Join(dir, "legion"+tc.launcher)); err == nil {
				t.Fatal("the launcher survived rollback")
			}
			if _, err := os.Stat(filepath.Join(dir, "lg-verify"+tc.launcher)); err != nil {
				t.Fatalf("rollback did not give back the launcher the install removed: %v", err)
			}
			if st, _ := f.env.LoadState(); len(st.History) != 0 {
				t.Fatalf("history = %+v", st.History)
			}
		})
	}
}

func TestPathUninstallRemovesOnlyOwnLaunchers(t *testing.T) {
	f := newInstallFixture(t, "linux")
	dir := t.TempDir()
	f.writeFile(t, filepath.Join(dir, "lg-ours"), "#!/bin/sh\n"+ShimMark+"\nexec x\n")
	f.writeFile(t, filepath.Join(dir, "legion"), "#!/bin/sh\n"+ShimMark+"\nexec x\n")
	f.writeFile(t, filepath.Join(dir, "lg-theirs"), "#!/bin/sh\necho mine\n")
	f.writeFile(t, filepath.Join(dir, "other"), ShimMark)
	if code := Main([]string{"uninstall", "path", "--dir", dir}, f.env); code != 0 {
		t.Fatal(f.errs.String())
	}
	for _, gone := range []string{"lg-ours", "legion"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); err == nil {
			t.Errorf("own launcher %s kept", gone)
		}
	}
	for _, keep := range []string{"lg-theirs", "other"} {
		if _, err := os.Stat(filepath.Join(dir, keep)); err != nil {
			t.Errorf("%s was removed", keep)
		}
	}
}

func TestPathInstallRefusals(t *testing.T) {
	t.Run("not an installed release", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		f.env.Root = ""
		if code := Main([]string{"path"}, f.env); code != 1 || !strings.Contains(f.errs.String(), "not running from an installed release") {
			t.Fatalf("code=%d err=%s", code, f.errs.String())
		}
	})
	t.Run("a git checkout", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		newToolRoot(t, f, "", "legion")
		if err := os.MkdirAll(filepath.Join(f.env.Root, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		if code := Main([]string{"path", "--dir", t.TempDir()}, f.env); code != 1 || !strings.Contains(f.errs.String(), "git checkout") {
			t.Fatalf("code=%d err=%s", code, f.errs.String())
		}
	})
	t.Run("unknown style", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		newToolRoot(t, f, "", "legion")
		if code := Main([]string{"path", "--dir", t.TempDir(), "--style", "fish"}, f.env); code != 1 || !strings.Contains(f.errs.String(), "unknown launcher style") {
			t.Fatalf("code=%d err=%s", code, f.errs.String())
		}
	})
	t.Run("dry run writes nothing", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		newToolRoot(t, f, "", "legion")
		dir := filepath.Join(t.TempDir(), "d")
		if code := Main([]string{"path", "--dir", dir, "--dry-run"}, f.env); code != 0 {
			t.Fatal(f.errs.String())
		}
		if _, err := os.Stat(dir); err == nil {
			t.Fatal("dry run created the directory")
		}
	})
}

func TestRollbackRestoresAReplacedFile(t *testing.T) {
	f := newInstallFixture(t, "linux")
	newToolRoot(t, f, "", "legion")
	dir := t.TempDir()
	existing := filepath.Join(dir, "legion")
	f.writeFile(t, existing, "user's own script")
	if code := Main([]string{"path", "--dir", dir}, f.env); code != 0 {
		t.Fatal(f.errs.String())
	}
	if raw, _ := os.ReadFile(existing); strings.Contains(string(raw), "user's own") {
		t.Fatal("launcher did not replace the file")
	}
	if code := Main([]string{"rollback"}, f.env); code != 0 {
		t.Fatal(f.errs.String())
	}
	if raw, _ := os.ReadFile(existing); string(raw) != "user's own script" {
		t.Fatalf("file after rollback = %q", raw)
	}
	if _, err := os.Stat(filepath.Join(f.env.installDir(), "backups")); err == nil {
		entries, _ := os.ReadDir(filepath.Join(f.env.installDir(), "backups"))
		if len(entries) != 0 {
			t.Fatalf("backups left behind: %v", entries)
		}
	}
}

func TestRollbackListAndSelection(t *testing.T) {
	f := newInstallFixture(t, "linux")
	newToolRoot(t, f, "", "legion")
	for i := 0; i < 2; i++ {
		if code := Main([]string{"path", "--dir", filepath.Join(t.TempDir(), "d")}, f.env); code != 0 {
			t.Fatal(f.errs.String())
		}
	}
	st, _ := f.env.LoadState()
	if len(st.History) != 2 {
		t.Fatalf("history = %d", len(st.History))
	}
	f.out.Reset()
	if code := Main([]string{"rollback", "--list"}, f.env); code != 0 || strings.Count(f.out.String(), "path") < 2 {
		t.Fatalf("list = %s", f.out.String())
	}
	if code := Main([]string{"rollback", "--id", "nope"}, f.env); code != 1 || !strings.Contains(f.errs.String(), "no install with id nope") {
		t.Fatalf("code=%d err=%s", code, f.errs.String())
	}
	if code := Main([]string{"rollback", "--id", st.History[0].ID}, f.env); code != 0 {
		t.Fatal(f.errs.String())
	}
	if after, _ := f.env.LoadState(); len(after.History) != 1 || after.History[0].ID != st.History[1].ID {
		t.Fatalf("wrong entry removed: %+v", after.History)
	}
	empty := newInstallFixture(t, "linux")
	if code := Main([]string{"rollback"}, empty.env); code != 1 || !strings.Contains(empty.errs.String(), "nothing to roll back") {
		t.Fatalf("code=%d err=%s", code, empty.errs.String())
	}
}

func TestStateKeepsUnknownFieldsTrimsHistoryAndRejectsGarbage(t *testing.T) {
	f := newInstallFixture(t, "linux")
	writeState := func(content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(f.env.statePath()), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f.env.statePath(), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeState(`{"v":1,"history":[{"id":"1","at":5,"kind":"claude","label":"x","version":"1.0.0","root":"/r","actions":[{"op":"git","repo":"/x"}],"plugin_root":"/p"}]}`)
	st, err := f.env.LoadState()
	if err != nil || len(st.History) != 1 || st.History[0].Kind != "claude" {
		t.Fatalf("state = %+v err=%v", st, err)
	}
	if err := f.env.SaveState(st); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(f.env.statePath()); !strings.Contains(string(raw), `"plugin_root": "/p"`) {
		t.Fatalf("a field written by the Python tool was dropped:\n%s", raw)
	}
	writeState(`{not json`)
	if _, err := f.env.LoadState(); err == nil {
		t.Fatal("garbage state accepted")
	}
	writeState(`{"v":1,"history":"nope"}`)
	if _, err := f.env.LoadState(); err == nil {
		t.Fatal("wrong history type accepted")
	}
	if err := os.Remove(f.env.statePath()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < HistoryLimit+3; i++ {
		txn := f.env.NewTxn("test", fmt.Sprintf("n%d", i), false)
		if err := txn.WriteFile(filepath.Join(t.TempDir(), "f"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := txn.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	st, _ = f.env.LoadState()
	if len(st.History) != HistoryLimit || st.History[0].Label != "n3" {
		t.Fatalf("history length %d, first %q", len(st.History), st.History[0].Label)
	}
}

func TestMainRoutesAndSupersededCommands(t *testing.T) {
	f := newInstallFixture(t, "linux")
	if code := Main(nil, f.env); code != 0 || !strings.Contains(f.out.String(), "usage: legion install") {
		t.Fatalf("help: code=%d out=%s", code, f.out.String())
	}
	for cmd, hint := range map[string]string{"codex": "legion setup install --client codex", "agy": "--client antigravity", "muse": "--client muse", "claude": "--client claude-code", "library": "ships inside", "app": "installer"} {
		f.errs.Reset()
		if code := Main([]string{cmd}, f.env); code != 2 || !strings.Contains(f.errs.String(), hint) {
			t.Errorf("%s: code=%d err=%s", cmd, code, f.errs.String())
		}
	}
	for _, args := range [][]string{{"bogus"}, {"path", "--nope"}, {"path", "extra"}, {"git", "extra"}, {"rollback", "extra"}, {"uninstall"}, {"uninstall", "path", "extra"}, {"uninstall", "weird"}} {
		if code := Main(args, f.env); code != 2 {
			t.Errorf("%v: code=%d", args, code)
		}
	}
}

func hostFixtureEnv(t *testing.T) func() plugininstall.HostEnv {
	home, current := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(current, "plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	return func() plugininstall.HostEnv {
		return plugininstall.HostEnv{
			Product: host.Product(), Home: home, Current: current,
			LookPath: func(string) (string, error) { return "", os.ErrNotExist },
			Run:      failingRunner{},
		}
	}
}

type failingRunner struct{}

func (failingRunner) Run(call plugininstall.HostCall) plugininstall.HostRunResult {
	return plugininstall.HostRunResult{ExitCode: 1, Output: "should not run: " + strings.Join(call.Argv, " ")}
}

func TestHostCommandsGoThroughTheDescriptorList(t *testing.T) {
	f := newInstallFixture(t, "linux")
	f.env.HostEnv = hostFixtureEnv(t)
	if code := Main([]string{"refresh-hosts"}, f.env); code != 0 || !strings.Contains(f.out.String(), "hosts: complete") {
		t.Fatalf("refresh-hosts: code=%d out=%s err=%s", code, f.out.String(), f.errs.String())
	}
	f.out.Reset()
	if code := Main([]string{"uninstall", "codex"}, f.env); code != 0 || !strings.Contains(f.out.String(), "skipped") {
		t.Fatalf("uninstall codex: code=%d out=%s err=%s", code, f.out.String(), f.errs.String())
	}
	f.env.HostEnv = nil
	if code := Main([]string{"refresh-hosts"}, f.env); code != 1 {
		t.Fatalf("missing host environment: code=%d", code)
	}
}

const codexHooksFixture = `{"hooks":{
 "SessionStart":[{"hooks":[{"type":"command","command":"sh \"$PLUGIN_ROOT/core/hooks/legion-hook\" codex session_start","commandWindows":"cmd /d /s /c \"\"%PLUGIN_ROOT%\\core\\hooks\\legion-hook.cmd\" codex session_start\""}]}],
 "Stop":[{"hooks":[{"type":"command","command":"sh \"$PLUGIN_ROOT/core/hooks/legion-hook\" codex stop","commandWindows":"cmd /d /s /c \"\"%PLUGIN_ROOT%\\core\\hooks\\legion-hook.cmd\" codex stop\""}]}]}}`

func TestDoctor(t *testing.T) {
	build := func(t *testing.T) *installFixture {
		f := newInstallFixture(t, "linux")
		f.env.HostEnv = hostFixtureEnv(t)
		for _, rel := range []string{
			"share/legion/release.json", "share/legion/composition.json",
			"plugin/.claude-plugin/plugin.json", "plugin/.codex-plugin/plugin.json", "plugin/.antigravity-plugin/plugin.json", "plugin/.muse-plugin/plugin.json",
			".claude-plugin/marketplace.json", ".agents/plugins/marketplace.json", "plugin/hooks.json", "plugin/hooks/claude-hooks.json",
		} {
			f.writeFile(t, filepath.Join(f.env.Root, filepath.FromSlash(rel)), `{}`)
		}
		for _, rel := range []string{"bin/legion", "plugin/rules/AGENTS.md", "plugin/assets/logo.svg", "plugin/core/hooks/legion-hook", "plugin/core/hooks/legion-hook.cmd"} {
			f.writeFile(t, filepath.Join(f.env.Root, filepath.FromSlash(rel)), "x")
		}
		f.writeFile(t, filepath.Join(f.env.Root, "plugin", ".codex-plugin", "plugin.json"), `{"version":"1.0.1","hooks":"./core/hooks/codex.json"}`)
		f.writeFile(t, filepath.Join(f.env.Root, "plugin", "core", "hooks", "codex.json"), codexHooksFixture)
		return f
	}
	t.Run("healthy", func(t *testing.T) {
		f := build(t)
		if code := f.env.Doctor(); code != 0 || strings.Contains(f.out.String(), "FAIL") {
			t.Fatalf("code=%d out=%s", code, f.out.String())
		}
		if !strings.Contains(f.out.String(), "claude-code") || !strings.Contains(f.out.String(), "not-detected") {
			t.Fatalf("host states missing: %s", f.out.String())
		}
	})
	t.Run("broken json fails", func(t *testing.T) {
		f := build(t)
		f.writeFile(t, filepath.Join(f.env.Root, "share", "legion", "release.json"), `{broken`)
		if code := f.env.Doctor(); code != 1 || !strings.Contains(f.out.String(), "FAIL share/legion/release.json parses") {
			t.Fatalf("code=%d out=%s", code, f.out.String())
		}
	})
	t.Run("missing logo fails", func(t *testing.T) {
		f := build(t)
		os.Remove(filepath.Join(f.env.Root, "plugin", "assets", "logo.svg"))
		if code := f.env.Doctor(); code != 1 || !strings.Contains(f.out.String(), "FAIL plugin/assets/logo.svg exists") {
			t.Fatalf("code=%d out=%s", code, f.out.String())
		}
	})
	t.Run("no git fails", func(t *testing.T) {
		f := build(t)
		f.env.LookPath = func(string) (string, error) { return "", os.ErrNotExist }
		if code := f.env.Doctor(); code != 1 || !strings.Contains(f.out.String(), "FAIL git on PATH") {
			t.Fatalf("code=%d out=%s", code, f.out.String())
		}
	})
	t.Run("not installed", func(t *testing.T) {
		f := build(t)
		f.env.Root = ""
		if code := f.env.Doctor(); code != 1 {
			t.Fatalf("code=%d", code)
		}
	})
	t.Run("drifted core.hooksPath fails", func(t *testing.T) {
		f := build(t)
		if code := Main([]string{"git"}, f.env); code != 0 {
			t.Fatal(f.errs.String())
		}
		f.git.local = strp("somewhere/else")
		f.out.Reset()
		if code := f.env.Doctor(); code != 1 || !strings.Contains(f.out.String(), "core.hooksPath is") {
			t.Fatalf("code=%d out=%s", code, f.out.String())
		}
	})
	t.Run("codex hooks name the launcher of this OS", func(t *testing.T) {
		for goos, want := range map[string]string{"linux": "core/hooks/legion-hook\n", "windows": "core/hooks/legion-hook.cmd\n"} {
			f := build(t)
			f.env.GOOS = goos
			f.env.Doctor()
			if !strings.Contains(f.out.String(), "ok   codex hooks: 2 hooks on "+goos+" start "+want) {
				t.Fatalf("%s: out=%s", goos, f.out.String())
			}
		}
	})
	t.Run("a Windows hook that needs sh fails", func(t *testing.T) {
		f := build(t)
		f.env.GOOS = "windows"
		f.writeFile(t, filepath.Join(f.env.Root, "plugin", "core", "hooks", "codex.json"),
			`{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"sh \"$PLUGIN_ROOT/core/hooks/legion-hook\" codex stop"}]}]}}`)
		if code := f.env.Doctor(); code != 1 || !strings.Contains(f.out.String(), "FAIL codex hooks: Stop starts") || !strings.Contains(f.out.String(), "no sh") {
			t.Fatalf("code=%d out=%s", code, f.out.String())
		}
	})
	t.Run("a Windows hook that leaves PLUGIN_ROOT unquoted fails", func(t *testing.T) {
		f := build(t)
		f.env.GOOS = "windows"
		f.writeFile(t, filepath.Join(f.env.Root, "plugin", "core", "hooks", "codex.json"),
			`{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"sh x","commandWindows":"cmd /d /c %PLUGIN_ROOT%\\core\\hooks\\legion-hook.cmd codex stop"}]}]}}`)
		if code := f.env.Doctor(); code != 1 || !strings.Contains(f.out.String(), "FAIL codex hooks: Stop runs") || !strings.Contains(f.out.String(), "does not quote PLUGIN_ROOT") {
			t.Fatalf("code=%d out=%s", code, f.out.String())
		}
	})
	t.Run("a missing launcher fails", func(t *testing.T) {
		f := build(t)
		f.env.GOOS = "windows"
		os.Remove(filepath.Join(f.env.Root, "plugin", "core", "hooks", "legion-hook.cmd"))
		if code := f.env.Doctor(); code != 1 || !strings.Contains(f.out.String(), "FAIL codex hooks: Stop launcher core/hooks/legion-hook.cmd is missing") {
			t.Fatalf("code=%d out=%s", code, f.out.String())
		}
	})
	t.Run("codex is reported by its plugin registration, not by a hooks file", func(t *testing.T) {
		f := build(t)
		home := t.TempDir()
		root := f.env.Root
		f.env.HostEnv = func() plugininstall.HostEnv {
			return plugininstall.HostEnv{Product: host.Product(), Home: home, Current: root, LookPath: func(string) (string, error) { return "", os.ErrNotExist }, Run: failingRunner{}}
		}
		state := func() string {
			f.out.Reset()
			f.env.Doctor()
			for _, l := range strings.Split(f.out.String(), "\n") {
				if fields := strings.Fields(l); len(fields) > 1 && fields[0] == "codex" {
					return strings.Join(fields[1:], " ")
				}
			}
			return ""
		}
		f.writeFile(t, filepath.Join(home, ".codex", "hooks.json"), `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"sh lg-hook codex stop"}]}]}}`)
		if got := state(); strings.HasPrefix(got, "current") || strings.HasPrefix(got, "stale") {
			t.Fatalf("a retired hooks file is not a registration: %q", got)
		}
		f.writeFile(t, filepath.Join(home, ".codex", "config.toml"), "[marketplaces.legion]\nsource_type = \"local\"\nsource = '"+root+"'\n\n[plugins.\"legion@legion\"]\nenabled = true\n")
		if got := state(); !strings.HasPrefix(got, "stale") || !strings.Contains(got, "no cached plugin copy") {
			t.Fatalf("registered without a cached copy: %q", got)
		}
		cache := filepath.Join(home, ".codex", "plugins", "cache", "legion", "legion", "1.0.1")
		for _, rel := range []string{".codex-plugin/plugin.json", "core/hooks/codex.json", "hooks.json"} {
			raw, err := os.ReadFile(filepath.Join(root, "plugin", filepath.FromSlash(rel)))
			if err != nil {
				t.Fatal(err)
			}
			f.writeFile(t, filepath.Join(cache, filepath.FromSlash(rel)), string(raw))
		}
		if got := state(); got != "current" {
			t.Fatalf("registered with the current hook definition: %q", got)
		}
		f.writeFile(t, filepath.Join(cache, "core", "hooks", "codex.json"), `{"hooks":{}}`)
		if got := state(); !strings.HasPrefix(got, "stale") || !strings.Contains(got, "core/hooks/codex.json") {
			t.Fatalf("a cached hook definition that differs from the payload: %q", got)
		}
	})
}

func TestAFailedRegistrationWithoutACommandPrintsItsReason(t *testing.T) {
	f := newInstallFixture(t, "linux")
	f.env.HostEnv = hostFixtureEnv(t)
	for _, family := range []string{"standalone", "app-server-daemon"} {
		f.writeFile(t, filepath.Join(f.env.HostEnv().Home, ".codex", "packages", family, "releases", "0.179.0", "bin", "codex.exe"), "")
	}
	if code := f.env.hostOperation(plugininstall.OpRefresh, "codex", true); code != 1 || !strings.Contains(f.out.String(), "put the intended codex on PATH") {
		t.Fatalf("code=%d out=%s err=%s", code, f.out.String(), f.errs.String())
	}
}

func TestPrePushScriptRunsUnderShAndHandsGitsRefsToLegionGuard(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skipf("no sh on this machine: %v", err)
	}
	f := newInstallFixture(t, "linux")
	seen := filepath.Join(t.TempDir(), "seen")
	prev := t.TempDir()
	guard := filepath.Join(f.env.Root, "bin", "legion")
	f.writeFile(t, guard, "#!/bin/sh\ncat > '"+seen+"'\nif [ -f '"+seen+".fail' ]; then exit 1; fi\nexit 0\n")
	f.writeFile(t, filepath.Join(prev, "pre-push"), "#!/bin/sh\ncat > '"+seen+".prev'\n")
	script := filepath.Join(t.TempDir(), "pre-push")
	f.writeFile(t, script, f.env.GitShim("pre-push", filepath.ToSlash(prev)))
	run := func(refs string) (int, string) {
		t.Helper()
		cmd := exec.Command(sh, script, "origin", "url")
		cmd.Stdin = strings.NewReader(refs)
		cmd.Env = append(os.Environ(), "HOME="+f.env.Home)
		out, err := cmd.CombinedOutput()
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode(), string(out)
		}
		if err != nil {
			t.Fatal(err)
		}
		return 0, string(out)
	}
	read := func(path string) string {
		raw, _ := os.ReadFile(path)
		return string(raw)
	}
	refs := "refs/heads/x aaaa refs/heads/x 0000\n"
	if code, out := run(refs); code != 0 || read(seen) != refs || read(seen+".prev") != refs {
		t.Fatalf("the check and the previous hook each get git's ref lines: code=%d guard=%q previous=%q out=%s", code, read(seen), read(seen+".prev"), out)
	}
	f.writeFile(t, seen+".fail", "")
	os.Remove(seen + ".prev")
	if code, out := run(refs); code != 1 || read(seen+".prev") != "" {
		t.Fatalf("a refusal is the hook's exit status and stops the chain: code=%d out=%s", code, out)
	}
	os.Remove(seen)
	if code, out := run("refs/heads/x aaaa refs/heads/backup/x 0000\n"); code != 0 || read(seen) != "" {
		t.Fatalf("a backup-only push is not checked: code=%d guard=%q out=%s", code, read(seen), out)
	}
	os.Remove(seen + ".fail")
	os.Remove(guard)
	if code, out := run(refs); code != 0 || !strings.Contains(out, "not checked: the Legion root") {
		t.Fatalf("a missing legion lets the push go with a warning: code=%d out=%s", code, out)
	}
}

func TestAnEarlierReleasesGitHooksAreRefreshedInPlace(t *testing.T) {
	f := newInstallFixture(t, "linux")
	if code := Main([]string{"git"}, f.env); code != 0 {
		t.Fatalf("code=%d err=%s", code, f.errs.String())
	}
	for _, hook := range GitHooksOwn {
		f.writeFile(t, filepath.Join(f.legionDir(), hook), oldGitShim("/r", hook, filepath.ToSlash(filepath.Join(f.top, ".git", "hooks"))))
	}
	if got := StaleGitHooks(f.legionDir()); len(got) != 3 {
		t.Fatalf("stale hooks = %v", got)
	}
	f.env.Cwd = f.top
	if got := f.env.RecordedGitRepos(); len(got) != 1 || got[0] != filepath.ToSlash(f.top) {
		t.Fatalf("recorded repos = %v", got)
	}
	f.out.Reset()
	if code := Main([]string{"refresh-git"}, f.env); code != 0 {
		t.Fatalf("code=%d err=%s", code, f.errs.String())
	}
	if got := StaleGitHooks(f.legionDir()); len(got) != 0 {
		t.Fatalf("still stale after the refresh: %v", got)
	}
	for _, hook := range GitHooksOwn {
		raw, _ := os.ReadFile(filepath.Join(f.legionDir(), hook))
		if !strings.Contains(string(raw), "LG_LEGION='"+filepath.ToSlash(filepath.Join(f.env.Root, "bin", "legion"))+"'") {
			t.Errorf("%s does not call this release:\n%s", hook, raw)
		}
		info, err := os.Stat(filepath.Join(f.legionDir(), hook))
		if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm()&0o100 == 0) {
			t.Errorf("%s is not executable after the refresh: %v", hook, err)
		}
	}
	if chain := f.readChain(t); chain.PreviousEffective != filepath.ToSlash(filepath.Join(f.top, ".git", "hooks")) {
		t.Errorf("the chain of the repository's own hooks changed: %+v", chain)
	}
	if st, _ := f.env.LoadState(); len(st.History) != 1 {
		t.Errorf("the refresh added history: %d entries", len(st.History))
	}
}
