package install

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// A release tree in f.env.Root. A release of one program (1.0.10 and after) has
// legion with the guard and decide subcommands. A release of the earlier layout
// has lg-guard and lg-decide beside a legion that has neither subcommand and
// refuses them. Every program appends what it was called with to a log.
type layoutFixture struct {
	t   *testing.T
	f   *installFixture
	log string
}

func newLayoutFixture(t *testing.T, f *installFixture) *layoutFixture {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skipf("no sh on this machine: %v", err)
	}
	return &layoutFixture{t: t, f: f, log: filepath.Join(t.TempDir(), "calls.log")}
}

// release replaces the installed tree with one of version. earlier gives it the
// lg-* programs and a legion that refuses guard and decide; version "" writes no
// identity.
func (l *layoutFixture) release(version string, earlier bool) {
	l.t.Helper()
	root := l.f.env.Root
	if err := os.RemoveAll(root); err != nil {
		l.t.Fatal(err)
	}
	if version != "" {
		raw, _ := json.Marshal(map[string]any{"schemaVersion": 1, "releaseVersion": version, "sourceRevision": "rev"})
		l.f.writeFile(l.t, filepath.Join(root, "share", "legion", "release.json"), string(raw)+"\n")
	}
	program := func(name, body string) {
		l.f.writeFile(l.t, filepath.Join(root, "bin", name), "#!/bin/sh\n"+body)
	}
	if earlier {
		program("legion", fmt.Sprintf("echo \"legion-of-%s $*\" >> '%s'\necho 'legion: unknown command' >&2\nexit 2\n", version, l.log))
		program("lg-guard", fmt.Sprintf(`cat > /dev/null; echo "lg-guard $*" >> '%s'`+"\nexit 0\n", l.log))
		program("lg-verify", fmt.Sprintf(`cat > /dev/null; echo "lg-verify $*" >> '%s'`+"\nexit 0\n", l.log))
		program("lg-decide", fmt.Sprintf(`echo "lg-decide $*" >> '%s'`+"\nexit 0\n", l.log))
		return
	}
	program("legion", fmt.Sprintf(`case "$1" in guard) cat > /dev/null;; esac`+"\n"+`echo "legion $*" >> '%s'`+"\nexit 0\n", l.log))
}

func (l *layoutFixture) calls() string {
	raw, _ := os.ReadFile(l.log)
	return string(raw)
}

// run starts a hook of the repository the way git does and returns its exit
// code and output. A hook that has not finished writing its log (post-commit
// runs the check in the background) is waited for.
func (l *layoutFixture) run(hook, stdin string, wantLog string) (int, string) {
	l.t.Helper()
	cmd := exec.Command("sh", filepath.Join(l.f.legionDir(), hook), "origin", "url")
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = append(os.Environ(), "HOME="+l.f.env.Home)
	out, err := cmd.CombinedOutput()
	code := 0
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	} else if err != nil {
		l.t.Fatal(err)
	}
	for deadline := time.Now().Add(3 * time.Second); wantLog != "" && !strings.Contains(l.calls(), wantLog) && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
	}
	return code, string(out)
}

func installHooks(t *testing.T, f *installFixture) {
	t.Helper()
	if code := Main([]string{"git"}, f.env); code != 0 {
		t.Fatalf("install git: code=%d err=%s", code, f.errs.String())
	}
}

const pushRefs = "refs/heads/x aaaa refs/heads/x 0000\n"

func TestUpgradeFromAnEarlierLayoutRefreshesTheHooksToLegionGuard(t *testing.T) {
	f := newInstallFixture(t, "linux")
	l := newLayoutFixture(t, f)
	l.release("1.0.9", true)
	installHooks(t, f)
	// What the release of the earlier layout left in the repository: hooks that call
	// lg-guard and lg-decide directly.
	prev := f.readChain(t).PreviousEffective
	for _, hook := range GitHooksOwn {
		f.writeFile(t, filepath.Join(f.legionDir(), hook), oldGitShim(filepath.ToSlash(f.env.Root), hook, prev))
	}
	// The upgrade installs the release of one program; its updater runs refresh-git.
	l.release("1.0.10", false)
	if got := StaleGitHooks(f.legionDir()); len(got) != 3 {
		t.Fatalf("before the refresh the hooks name the programs that are gone: %v", got)
	}
	f.out.Reset()
	if code := Main([]string{"refresh-git"}, f.env); code != 0 {
		t.Fatalf("refresh-git: code=%d out=%s err=%s", code, f.out.String(), f.errs.String())
	}
	if got := StaleGitHooks(f.legionDir()); len(got) != 0 {
		t.Fatalf("still stale: %v", got)
	}
	if code, out := l.run("pre-commit", "", "legion guard commit-check"); code != 0 {
		t.Fatalf("pre-commit: code=%d out=%s", code, out)
	}
	if code, out := l.run("pre-push", pushRefs, "legion guard push-check"); code != 0 {
		t.Fatalf("pre-push: code=%d out=%s", code, out)
	}
	if code, out := l.run("post-commit", "", "legion decide commit --rev HEAD"); code != 0 {
		t.Fatalf("post-commit: code=%d out=%s", code, out)
	}
	if strings.Contains(l.calls(), "lg-guard") || strings.Contains(l.calls(), "lg-decide") {
		t.Fatalf("the hooks of the new release called a program of the earlier layout:\n%s", l.calls())
	}
}

func TestDowngradeToAnEarlierLayoutLeavesTheHooksCallingLgGuard(t *testing.T) {
	f := newInstallFixture(t, "linux")
	l := newLayoutFixture(t, f)
	l.release("1.0.10", false)
	installHooks(t, f)
	if code, out := l.run("pre-commit", "", "legion guard commit-check"); code != 0 {
		t.Fatalf("on the new release: code=%d out=%s", code, out)
	}
	before := f.readChain(t)
	// An older installer puts release 1.0.9 back. It does not touch the hooks, and
	// its legion has no guard command: a hook that still called it would refuse
	// every commit and every push.
	l.release("1.0.9", true)
	if err := os.WriteFile(l.log, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := l.run("pre-commit", "", "lg-verify --status --for commit"); code != 0 {
		t.Fatalf("a commit is refused after the downgrade: code=%d out=%s", code, out)
	}
	if code, out := l.run("pre-push", pushRefs, "lg-verify --status --for push"); code != 0 {
		t.Fatalf("a push is refused after the downgrade: code=%d out=%s", code, out)
	}
	if code, out := l.run("post-commit", "", "lg-decide commit --rev HEAD"); code != 0 {
		t.Fatalf("post-commit after the downgrade: code=%d out=%s", code, out)
	}
	if strings.Contains(l.calls(), "legion-of-") {
		t.Fatalf("the hooks called the legion of the earlier release, which has no guard:\n%s", l.calls())
	}
	if again := f.readChain(t); again.PreviousEffective != before.PreviousEffective || again.InstalledAt != before.InstalledAt {
		t.Fatalf("the chain changed: %+v -> %+v", before, again)
	}
}

func TestAnEarlierReleaseWhoseGuardIsGoneFailsOpenAndNeverCallsItsLegion(t *testing.T) {
	f := newInstallFixture(t, "linux")
	l := newLayoutFixture(t, f)
	l.release("1.0.10", false)
	installHooks(t, f)
	l.release("1.0.9", true)
	if err := os.Remove(filepath.Join(f.env.Root, "bin", "lg-verify")); err != nil {
		t.Fatal(err)
	}
	if code, out := l.run("pre-commit", "", ""); code != 0 {
		t.Fatalf("a commit is refused: code=%d out=%s", code, out)
	}
	if code, out := l.run("pre-push", pushRefs, ""); code != 0 || !strings.Contains(out, "not checked: the Legion root") || !strings.Contains(out, "bin/lg-verify") {
		t.Fatalf("a push goes with a warning that names the missing program: code=%d out=%s", code, out)
	}
	if strings.Contains(l.calls(), "legion-of-") {
		t.Fatalf("the legion of the earlier release was asked for a guard it does not have:\n%s", l.calls())
	}
	raw, _ := os.ReadFile(filepath.Join(f.env.Home, ".legion", "hook-errors.log"))
	if !strings.Contains(string(raw), "no-lg-verify") {
		t.Fatalf("the unchecked commit is not logged: %q", raw)
	}
}

func TestTheReleaseIdentityDecidesWhichProgramAHookCalls(t *testing.T) {
	cases := []struct {
		name, version string
		earlierFiles  bool // lg-guard and lg-decide are in bin
		want          string
	}{
		{"1.0.10 with an lg-guard left in its bin", "1.0.10", true, "legion guard"},
		{"1.0.10-rc.1 with an lg-guard left in its bin", "1.0.10-rc.1", true, "legion guard"},
		{"1.1.0 with an lg-guard left in its bin", "1.1.0", true, "legion guard"},
		{"2.0.0 with an lg-guard left in its bin", "2.0.0", true, "legion guard"},
		{"1.0.9 with its programs", "1.0.9", true, "lg-guard"},
		{"1.0.0 with its programs", "1.0.0", true, "lg-guard"},
		{"0.9.0 with its programs", "0.9.0", true, "lg-guard"},
		{"0.0.0 development build of one program", "0.0.0", false, "legion guard"},
		{"no identity, programs of the earlier layout", "", true, "lg-guard"},
		{"no identity, one program", "", false, "legion guard"},
		{"an unreadable version, programs of the earlier layout", "one.two", true, "lg-guard"},
		{"1.0.10 of one program", "1.0.10", false, "legion guard"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newInstallFixture(t, "linux")
			l := newLayoutFixture(t, f)
			l.release("1.0.10", false)
			installHooks(t, f)
			l.release(c.version, c.earlierFiles)
			if c.earlierFiles && ReleaseVersionIsOneProgram(c.version) {
				// A newer release that still holds the earlier programs: its legion does guard.
				l.f.writeFile(t, filepath.Join(f.env.Root, "bin", "legion"), fmt.Sprintf("#!/bin/sh\ncat > /dev/null\necho \"legion $*\" >> '%s'\nexit 0\n", l.log))
			}
			want := c.want
			if want == "lg-guard" {
				want = "lg-verify --status --for commit"
			} else {
				want += " commit-check"
			}
			if code, out := l.run("pre-commit", "", want); code != 0 || !strings.Contains(l.calls(), want) {
				t.Fatalf("code=%d out=%s calls:\n%s\nwant %q", code, out, l.calls(), want)
			}
			// The Go side tells the same.
			wantEarlier := c.want == "lg-guard"
			if got := ProgramsOfEarlierLayout(f.env.Root, "lg-guard"); got != wantEarlier {
				t.Fatalf("ProgramsOfEarlierLayout = %v, the hook called %q", got, want)
			}
		})
	}
}

// ReleaseVersionIsOneProgram is a test helper over ReleaseLayout: the version is
// known and is not older than OneProgramFrom.
func ReleaseVersionIsOneProgram(version string) bool {
	known, older := ReleaseLayout(version)
	return known && !older
}

func TestReleaseLayout(t *testing.T) {
	for version, want := range map[string][2]bool{
		"1.0.9": {true, true}, "1.0.10": {true, false}, "v1.0.10": {true, false}, "1.0.10-rc.2": {true, false}, "1.0.9+build": {true, true},
		"1.1.0": {true, false}, "2.0.0": {true, false}, "0.3.4": {true, true}, "0.0.0": {true, true}, "1.0.099": {true, false},
		"": {false, false}, "1.0": {false, false}, "1.0.x": {false, false}, "1.0.9.1": {false, false}, "1..9": {false, false}, "latest": {false, false},
	} {
		if known, older := ReleaseLayout(version); known != want[0] || older != want[1] {
			t.Errorf("ReleaseLayout(%q) = %v, %v; want %v, %v", version, known, older, want[0], want[1])
		}
	}
}

func TestRefreshNeverOverwritesAHookLegionDidNotWriteAndSaysSo(t *testing.T) {
	f := newInstallFixture(t, "linux")
	prev := filepath.Join(f.top, ".git", "hooks")
	f.writeFile(t, filepath.Join(prev, "pre-push"), "#!/bin/sh\nexit 0\n")
	f.writeFile(t, filepath.Join(prev, "commit-msg"), "#!/bin/sh\nexit 0\n")
	installHooks(t, f)
	chainBefore, _ := os.ReadFile(filepath.Join(f.legionDir(), "chain.json"))
	passBefore, _ := os.ReadFile(filepath.Join(f.legionDir(), "commit-msg"))
	mine := "#!/bin/sh\n# a person's pre-commit: runs the repository's own checks\nnpx lint-staged\n"
	f.writeFile(t, filepath.Join(f.legionDir(), "pre-commit"), mine)
	f.writeFile(t, filepath.Join(f.legionDir(), "pre-push"), oldGitShim("/r", "pre-push", filepath.ToSlash(prev)))

	results := f.env.RefreshGitRepos()
	if len(results) != 1 {
		t.Fatalf("one recorded repository, one result: %+v", results)
	}
	got := results[0]
	if got.Status != GitSkippedNotOwned || !got.Degraded() || len(got.Hooks) != 1 || got.Hooks[0] != "pre-commit" ||
		got.Repo != filepath.ToSlash(f.top) || !strings.Contains(got.Detail, "pre-commit") || !strings.Contains(got.Detail, "rewritten: pre-push, post-commit") || !strings.Contains(got.Repair, "legion install git --repair --repo") {
		t.Fatalf("result = %+v", got)
	}
	if raw, _ := os.ReadFile(filepath.Join(f.legionDir(), "pre-commit")); string(raw) != mine {
		t.Fatalf("the hook Legion did not write was overwritten:\n%s", raw)
	}
	if raw, _ := os.ReadFile(filepath.Join(f.legionDir(), "pre-push")); !strings.Contains(string(raw), "LG_OLD_GUARD=") || hasLinePrefix(string(raw), "LG_GUARD=") {
		t.Fatalf("the hook Legion wrote beside it was not refreshed:\n%s", raw)
	}
	// The chain is exactly what it was.
	if raw, _ := os.ReadFile(filepath.Join(f.legionDir(), "chain.json")); string(raw) != string(chainBefore) {
		t.Fatalf("chain.json changed:\n%s", raw)
	}
	if raw, _ := os.ReadFile(filepath.Join(f.legionDir(), "commit-msg")); string(raw) != string(passBefore) {
		t.Fatalf("a pass-through hook changed:\n%s", raw)
	}
	if text, _ := os.ReadFile(filepath.Join(f.legionDir(), "pre-push")); !gitHookChains(string(text), filepath.ToSlash(prev)) {
		t.Fatalf("the refreshed hook no longer chains to the previous hooks:\n%s", text)
	}
	f.errs.Reset()
	if code := Main([]string{"refresh-git"}, f.env); code != 1 {
		t.Fatalf("a repository left degraded is not a clean run: code=%d", code)
	}
	if !strings.Contains(f.errs.String(), "skipped-not-owned") || !strings.Contains(f.errs.String(), "repair: ") {
		t.Fatalf("the refusal is not reported with its repair: %s", f.errs.String())
	}
	f.out.Reset()
	if code := Main([]string{"refresh-git", "--json"}, f.env); code != 1 {
		t.Fatalf("json: code=%d", code)
	}
	var report struct {
		Repos    []GitHookResult `json:"repos"`
		Degraded int             `json:"degraded"`
	}
	if err := json.Unmarshal(f.out.Bytes(), &report); err != nil || len(report.Repos) != 1 || report.Degraded != 1 || report.Repos[0].Status != GitSkippedNotOwned {
		t.Fatalf("json report: %v %+v\n%s", err, report, f.out.String())
	}
}

func TestRefreshLeavesAnEditedLegionHookAloneAndSaysSo(t *testing.T) {
	f := newInstallFixture(t, "linux")
	installHooks(t, f)
	file := filepath.Join(f.legionDir(), "pre-push")
	raw, _ := os.ReadFile(file)
	edited := strings.Replace(string(raw), "exit 0\n", "echo mine\nexit 0\n", 1)
	if edited == string(raw) || !strings.Contains(edited, GitHookMark) || !strings.Contains(edited, "LG_ROOT=") {
		t.Fatal("the edit must keep Legion's marker and structure")
	}
	f.writeFile(t, file, edited)
	recordedBefore := readHookRecord(f.legionDir())["pre-push"]

	got := f.env.RefreshGitRepos()
	if len(got) != 1 || got[0].Status != GitSkippedNotOwned || !got[0].Degraded() || len(got[0].Hooks) != 1 || got[0].Hooks[0] != "pre-push" ||
		!strings.Contains(got[0].Detail, "edited") || !strings.Contains(got[0].Detail, "rewritten: pre-commit, post-commit") || got[0].Repair == "" {
		t.Fatalf("an edited hook is reported, not rewritten: %+v", got)
	}
	if now, _ := os.ReadFile(file); string(now) != edited {
		t.Fatalf("the edit was overwritten:\n%s", now)
	}
	if after := readHookRecord(f.legionDir())["pre-push"]; after != recordedBefore || after == hookDigest(edited) {
		t.Fatalf("the record must keep the digest of what Legion wrote, not take the edit: before %s after %s", recordedBefore, after)
	}
	// It stays the person's on every later refresh.
	if again := f.env.RefreshGitRepos(); len(again) != 1 || again[0].Status != GitSkippedNotOwned {
		t.Fatalf("second refresh: %+v", again)
	}
	f.errs.Reset()
	if code := Main([]string{"refresh-git"}, f.env); code != 1 || !strings.Contains(f.errs.String(), "skipped-not-owned") {
		t.Fatalf("code=%d err=%s", code, f.errs.String())
	}
}

func TestRefreshRecordsWhatItWritesAndRewritesWhatItRecorded(t *testing.T) {
	f := newInstallFixture(t, "linux")
	installHooks(t, f)
	prev := f.readChain(t).PreviousEffective
	// Another install root wrote these hooks and recorded their text.
	other := *f.env
	other.Root = filepath.Join(t.TempDir(), "elsewhere")
	sums := readHookRecord(f.legionDir())
	for _, hook := range GitHooksOwn {
		text := other.GitShim(hook, prev)
		f.writeFile(t, filepath.Join(f.legionDir(), hook), text)
		sums[hook] = hookDigest(text)
	}
	recorded, err := encodeHookRecord(sums)
	if err != nil {
		t.Fatal(err)
	}
	f.writeFile(t, filepath.Join(f.legionDir(), HookRecordFile), string(recorded))

	if got := f.env.RefreshGitRepos(); len(got) != 1 || got[0].Status != GitRefreshed || len(got[0].Hooks) != 3 {
		t.Fatalf("hooks that match their record are Legion's: %+v", got)
	}
	record := readHookRecord(f.legionDir())
	for _, hook := range GitHooksOwn {
		raw, _ := os.ReadFile(filepath.Join(f.legionDir(), hook))
		if string(raw) != f.env.GitShim(hook, prev) || record[hook] != hookDigest(string(raw)) {
			t.Errorf("%s is not this release's text, or the record does not hold its digest", hook)
		}
	}
}

func TestRefreshRewritesAnUneditedHookOfAnEarlierReleaseThatHasNoRecord(t *testing.T) {
	f := newInstallFixture(t, "linux")
	installHooks(t, f)
	prev := f.readChain(t).PreviousEffective
	if err := os.Remove(filepath.Join(f.legionDir(), HookRecordFile)); err != nil {
		t.Fatal(err)
	}
	for _, hook := range GitHooksOwn {
		f.writeFile(t, filepath.Join(f.legionDir(), hook), oldGitShim("/some/older/install root", hook, prev))
	}
	if got := f.env.RefreshGitRepos(); len(got) != 1 || got[0].Status != GitRefreshed || len(got[0].Hooks) != 3 {
		t.Fatalf("what an earlier release wrote, unedited, is Legion's: %+v", got)
	}
	record := readHookRecord(f.legionDir())
	for _, hook := range GitHooksOwn {
		raw, _ := os.ReadFile(filepath.Join(f.legionDir(), hook))
		if !hasLinePrefix(string(raw), "LG_OLD_GUARD=") || record[hook] != hookDigest(string(raw)) {
			t.Errorf("%s was not rewritten and recorded:\n%s", hook, raw)
		}
	}
}

func TestRefreshLeavesAnEditedHookOfAnEarlierRelease(t *testing.T) {
	f := newInstallFixture(t, "linux")
	installHooks(t, f)
	prev := f.readChain(t).PreviousEffective
	if err := os.Remove(filepath.Join(f.legionDir(), HookRecordFile)); err != nil {
		t.Fatal(err)
	}
	edited := oldGitShim("/r", "pre-commit", prev) + "npx lint-staged\n"
	f.writeFile(t, filepath.Join(f.legionDir(), "pre-commit"), edited)
	f.writeFile(t, filepath.Join(f.legionDir(), "pre-push"), oldGitShim("/r", "pre-push", prev))
	got := f.env.RefreshGitRepos()
	if len(got) != 1 || got[0].Status != GitSkippedNotOwned || len(got[0].Hooks) != 1 || got[0].Hooks[0] != "pre-commit" {
		t.Fatalf("an edited hook of an earlier release is reported: %+v", got)
	}
	if raw, _ := os.ReadFile(filepath.Join(f.legionDir(), "pre-commit")); string(raw) != edited {
		t.Fatalf("the edit was overwritten:\n%s", raw)
	}
	if raw, _ := os.ReadFile(filepath.Join(f.legionDir(), "pre-push")); !hasLinePrefix(string(raw), "LG_OLD_GUARD=") {
		t.Fatalf("the unedited hook beside it was not refreshed:\n%s", raw)
	}
}

func TestRefreshKeepsAHooksChainThatDiffersFromChainJson(t *testing.T) {
	f := newInstallFixture(t, "linux")
	installHooks(t, f)
	elsewhere := filepath.ToSlash(t.TempDir())
	f.writeFile(t, filepath.Join(f.legionDir(), "pre-push"), f.env.GitShim("pre-push", elsewhere))
	got := f.env.RefreshGitRepos()
	if len(got) != 1 || got[0].Status != GitSkippedNotOwned || got[0].Hooks[0] != "pre-push" {
		t.Fatalf("a hook that chains somewhere else is not rewritten under the recorded chain: %+v", got)
	}
	if raw, _ := os.ReadFile(filepath.Join(f.legionDir(), "pre-push")); !gitHookChains(string(raw), elsewhere) {
		t.Fatalf("its chain was changed:\n%s", raw)
	}
}

func TestRefreshGivesEveryRecordedRepositoryAResult(t *testing.T) {
	t.Run("refreshed", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		installHooks(t, f)
		got := f.env.RefreshGitRepos()
		if len(got) != 1 || got[0].Status != GitRefreshed || got[0].Degraded() || len(got[0].Hooks) != 3 {
			t.Fatalf("results = %+v", got)
		}
		f.out.Reset()
		if code := Main([]string{"refresh-git"}, f.env); code != 0 || !strings.Contains(f.out.String(), ": refreshed") || !strings.Contains(f.out.String(), "refreshed in 1 of 1") {
			t.Fatalf("code=%d out=%s", code, f.out.String())
		}
	})
	t.Run("a missing hook is written again", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		installHooks(t, f)
		if err := os.Remove(filepath.Join(f.legionDir(), "pre-push")); err != nil {
			t.Fatal(err)
		}
		if got := f.env.RefreshGitRepos(); len(got) != 1 || got[0].Status != GitRefreshed {
			t.Fatalf("results = %+v", got)
		}
		if raw, _ := os.ReadFile(filepath.Join(f.legionDir(), "pre-push")); !f.env.gitHookOwned(string(raw), "pre-push", readHookRecord(f.legionDir()), f.readChain(t).PreviousEffective) {
			t.Fatalf("pre-push was not written again:\n%s", raw)
		}
	})
	t.Run("a hook that is a directory is not Legion's", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		installHooks(t, f)
		path := filepath.Join(f.legionDir(), "post-commit")
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
		if got := f.env.RefreshGitRepos(); len(got) != 1 || got[0].Status != GitSkippedNotOwned || got[0].Hooks[0] != "post-commit" {
			t.Fatalf("results = %+v", got)
		}
	})
	t.Run("a chain.json that does not parse fails the repository", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		installHooks(t, f)
		if err := os.WriteFile(filepath.Join(f.legionDir(), "chain.json"), []byte("{broken"), 0o644); err != nil {
			t.Fatal(err)
		}
		got := f.env.RefreshGitRepos()
		if len(got) != 1 || got[0].Status != GitFailed || !got[0].Degraded() || !strings.Contains(got[0].Detail, "chain.json") || got[0].Repair == "" {
			t.Fatalf("results = %+v", got)
		}
		f.errs.Reset()
		if code := Main([]string{"refresh-git"}, f.env); code != 1 || !strings.Contains(f.errs.String(), "failed") {
			t.Fatalf("code=%d err=%s", code, f.errs.String())
		}
	})
	t.Run("a repository that git cannot read fails", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		installHooks(t, f)
		other := t.TempDir() // exists, but the fake git knows only the fixture's repository
		txn := f.env.NewTxn("git", filepath.ToSlash(other), false)
		txn.NoteGit(other)
		if err := txn.Commit(); err != nil {
			t.Fatal(err)
		}
		results := f.env.RefreshGitRepos()
		if len(results) != 2 {
			t.Fatalf("both recorded repositories have a result: %+v", results)
		}
		if results[0].Repo != filepath.ToSlash(other) || results[0].Status != GitFailed || results[1].Status != GitRefreshed {
			t.Fatalf("results = %+v", results)
		}
	})
	t.Run("a repository that is gone and one whose hooks were rolled back are named, not failures", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		installHooks(t, f)
		gone := filepath.Join(t.TempDir(), "deleted")
		txn := f.env.NewTxn("git", filepath.ToSlash(gone), false)
		txn.NoteGit(gone)
		if err := txn.Commit(); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(f.legionDir(), "chain.json")); err != nil {
			t.Fatal(err)
		}
		results := f.env.RefreshGitRepos()
		if len(results) != 2 || results[0].Status != GitSkippedMissing || results[1].Status != GitSkippedNoInstall || results[0].Degraded() || results[1].Degraded() {
			t.Fatalf("results = %+v", results)
		}
		f.out.Reset()
		if code := Main([]string{"refresh-git"}, f.env); code != 0 || !strings.Contains(f.out.String(), "skipped-missing") || !strings.Contains(f.out.String(), "skipped-not-installed") {
			t.Fatalf("code=%d out=%s", code, f.out.String())
		}
	})
	t.Run("no recorded repository is an empty list", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		f.out.Reset()
		if code := Main([]string{"refresh-git", "--json"}, f.env); code != 0 || !strings.Contains(f.out.String(), `"repos": []`) {
			t.Fatalf("code=%d out=%s", code, f.out.String())
		}
	})
	t.Run("hooksPath that no longer points at Legion is noted", func(t *testing.T) {
		f := newInstallFixture(t, "linux")
		installHooks(t, f)
		f.git.local = strp("husky")
		got := f.env.RefreshGitRepos()
		if len(got) != 1 || got[0].Status != GitRefreshed || !strings.Contains(got[0].Detail, "core.hooksPath no longer points") {
			t.Fatalf("results = %+v", got)
		}
	})
}

func TestDoctorChecksTheHooksGitWillRun(t *testing.T) {
	setup := func(t *testing.T, version string, earlier bool) (*installFixture, *layoutFixture) {
		f := newInstallFixture(t, "linux")
		l := newLayoutFixture(t, f)
		l.release(version, earlier)
		installHooks(t, f)
		return f, l
	}
	doctor := func(f *installFixture) string {
		f.out.Reset()
		f.env.Doctor()
		return f.out.String()
	}
	t.Run("healthy hooks are current", func(t *testing.T) {
		f, _ := setup(t, "1.0.10", false)
		out := doctor(f)
		for _, want := range []string{"ok   git hook pre-commit in", "calls legion guard; bin/legion exists", "ok   git hook post-commit in", "calls legion decide", "ok   core.hooksPath is"} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in:\n%s", want, out)
			}
		}
		if strings.Contains(out, "FAIL git hook") || strings.Contains(out, "FAIL core.hooksPath") {
			t.Errorf("a healthy hook directory fails:\n%s", out)
		}
	})
	t.Run("a missing hook file is an error", func(t *testing.T) {
		f, _ := setup(t, "1.0.10", false)
		if err := os.Remove(filepath.Join(f.legionDir(), "pre-push")); err != nil {
			t.Fatal(err)
		}
		if out := doctor(f); !strings.Contains(out, "FAIL git hook pre-push is missing") || !strings.Contains(out, "legion install git --repair") {
			t.Fatalf("out=%s", out)
		}
	})
	t.Run("a hook Legion did not write is an error", func(t *testing.T) {
		f, _ := setup(t, "1.0.10", false)
		f.writeFile(t, filepath.Join(f.legionDir(), "pre-commit"), "#!/bin/sh\nnpx lint-staged\n")
		if out := doctor(f); !strings.Contains(out, "FAIL git hook pre-commit in") || !strings.Contains(out, "is not a hook Legion wrote") {
			t.Fatalf("out=%s", out)
		}
	})
	t.Run("a hook that is not executable is an error", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows files have no executable bit for git to honour")
		}
		f, _ := setup(t, "1.0.10", false)
		if err := os.Chmod(filepath.Join(f.legionDir(), "pre-commit"), 0o644); err != nil {
			t.Fatal(err)
		}
		if out := doctor(f); !strings.Contains(out, "FAIL git hook pre-commit in") || !strings.Contains(out, "is not executable") {
			t.Fatalf("out=%s", out)
		}
	})
	t.Run("a hook of an earlier release is stale, not current", func(t *testing.T) {
		f, _ := setup(t, "1.0.10", false)
		f.writeFile(t, filepath.Join(f.legionDir(), "pre-push"), oldGitShim("/r", "pre-push", f.readChain(t).PreviousEffective))
		if out := doctor(f); !strings.Contains(out, "FAIL git hook pre-push in") || !strings.Contains(out, "still calls the lg-guard and lg-decide programs") {
			t.Fatalf("out=%s", out)
		}
	})
	t.Run("a hook that names another install root is stale", func(t *testing.T) {
		f, _ := setup(t, "1.0.10", false)
		other := *f.env
		other.Root = t.TempDir()
		// Another install of Legion wrote it, and recorded the text it wrote.
		text := other.GitShim("pre-commit", f.readChain(t).PreviousEffective)
		f.writeFile(t, filepath.Join(f.legionDir(), "pre-commit"), text)
		sums := readHookRecord(f.legionDir())
		sums["pre-commit"] = hookDigest(text)
		recorded, err := encodeHookRecord(sums)
		if err != nil {
			t.Fatal(err)
		}
		f.writeFile(t, filepath.Join(f.legionDir(), HookRecordFile), string(recorded))
		if out := doctor(f); !strings.Contains(out, "FAIL git hook pre-commit in") || !strings.Contains(out, "is stale") {
			t.Fatalf("out=%s", out)
		}
	})
	t.Run("a program the active install does not have is an error", func(t *testing.T) {
		f, _ := setup(t, "1.0.10", false)
		if err := os.Remove(filepath.Join(f.env.Root, "bin", "legion")); err != nil {
			t.Fatal(err)
		}
		if out := doctor(f); !strings.Contains(out, "FAIL git hook pre-commit in") || !strings.Contains(out, "has no bin/legion") {
			t.Fatalf("out=%s", out)
		}
	})
	t.Run("on an earlier layout the programs are lg-guard and lg-decide", func(t *testing.T) {
		f, _ := setup(t, "1.0.9", true)
		out := doctor(f)
		for _, want := range []string{"ok   git hook pre-commit in", "calls lg-verify --status; bin/lg-verify exists", "calls lg-decide; bin/lg-decide exists"} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in:\n%s", want, out)
			}
		}
		if err := os.Remove(filepath.Join(f.env.Root, "bin", "lg-verify")); err != nil {
			t.Fatal(err)
		}
		// Without lg-verify the identity still says earlier layout, and the program is gone.
		if out := doctor(f); strings.Contains(out, "ok   git hook pre-commit in") || !strings.Contains(out, "FAIL git hook pre-commit in") || !strings.Contains(out, "has no bin/lg-verify") {
			t.Fatalf("a hook whose program is gone is current:\n%s", out)
		}
	})
	t.Run("hooks git does not run are an error", func(t *testing.T) {
		f, _ := setup(t, "1.0.10", false)
		f.git.local = strp("husky")
		if out := doctor(f); !strings.Contains(out, "FAIL core.hooksPath is") {
			t.Fatalf("out=%s", out)
		}
	})
	t.Run("a hooksPath into a directory with no chain is an error", func(t *testing.T) {
		f, _ := setup(t, "1.0.10", false)
		if err := os.Remove(filepath.Join(f.legionDir(), "chain.json")); err != nil {
			t.Fatal(err)
		}
		if out := doctor(f); !strings.Contains(out, "FAIL git hooks in") || !strings.Contains(out, "chain.json is missing") {
			t.Fatalf("out=%s", out)
		}
	})
	t.Run("a previous hook that is not chained is an error", func(t *testing.T) {
		f, _ := setup(t, "1.0.10", false)
		prev := f.readChain(t).PreviousEffective
		f.writeFile(t, filepath.Join(filepath.FromSlash(prev), "commit-msg"), "#!/bin/sh\nexit 0\n")
		if out := doctor(f); !strings.Contains(out, "FAIL the repository's own commit-msg hook") {
			t.Fatalf("out=%s", out)
		}
	})
	t.Run("a recorded repository is checked from anywhere", func(t *testing.T) {
		f, _ := setup(t, "1.0.10", false)
		f.env.Cwd = t.TempDir() // not inside the repository
		if err := os.Remove(filepath.Join(f.legionDir(), "pre-push")); err != nil {
			t.Fatal(err)
		}
		if out := doctor(f); !strings.Contains(out, "FAIL git hook pre-push is missing") {
			t.Fatalf("out=%s", out)
		}
	})
}
