package lgtask

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"modernc.org/sqlite"

	"github.com/Orthic-Labs/legion/internal/delivery"
	"github.com/Orthic-Labs/legion/internal/testkit"
)

const (
	gateUnbuilt = `{"class_a":"none","tests_status":"missing","tree":"t","workspaces":{"root":{"not_stored":["test:1"],"stored":[]}}}`
	gateBuilt   = `{"class_a":"pass","tests_status":"pass","tree":"t","workspaces":{"root":{"not_stored":[],"stored":[{}]}}}`
	zeroRef     = "0000000000000000000000000000000000000000"
)

// Git starts this test program as its hook (TestGitRunsTheChecksItself).
func init() {
	check := os.Getenv("LEGION_TEST_GIT_HOOK")
	if check == "" {
		return
	}
	real := delivery.DefaultRunner()
	deliveryRunner = func(context.Context) delivery.Runner {
		return delivery.Runner{Git: real.Git, Gate: func(_ string, args ...string) (string, int, bool) {
			if args[0] == "preflight" {
				return `{"workspaces":[{"id":"root","reads":["."]}]}`, 0, true
			}
			raw, err := os.ReadFile(os.Getenv("LEGION_TEST_GATE_ANSWER"))
			return string(raw), 0, err == nil
		}}
	}
	cwd, _ := os.Getwd()
	home := os.Getenv("LEGION_TEST_HOOK_HOME")
	os.Exit(RunGuard(&Env{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Getenv: func(string) string { return "" }, Cwd: cwd, Home: home, Driver: &sqlite.Driver{},
		Terminal: func() bool { return false }, StdinTerminal: func() bool { return false }, Decider: UnavailableDecider{}, Classifier: UnavailableClassifier{}, Now: time.Now}, []string{check}))
}

func hookGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// hookRepoEnv is a test Env whose project is a real repository with one commit
// and a gate that answers stored for every commit.
func hookRepoEnv(t *testing.T, stored *string) (*testEnv, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git is not installed: %v", err)
	}
	te := newTestEnv(t)
	te.proj = testkit.Repo(t, "one-file", func(dir string) {
		hookGit(t, dir, "init", "-q")
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		hookGit(t, dir, "add", "a.txt")
		hookGit(t, dir, "commit", "-q", "-m", "init")
	})
	te.Env.Cwd = te.proj
	real := delivery.DefaultRunner()
	deliveryRunner = func(context.Context) delivery.Runner {
		return delivery.Runner{Git: real.Git, Gate: func(_ string, args ...string) (string, int, bool) {
			if args[0] == "preflight" {
				return `{"workspaces":[{"id":"root","reads":["."]}]}`, 0, true
			}
			return *stored, 0, true
		}}
	}
	t.Cleanup(func() { deliveryRunner = delivery.RunnerWithin })
	return te, hookGit(t, te.proj, "rev-parse", "HEAD")
}

// A commit that went out to a backup branch is not thereby delivered: pushing
// it to a real branch afterwards is still judged.
func TestABackupPushDoesNotClearTheWayForTheSameCommits(t *testing.T) {
	stored := gateUnbuilt
	te, head := hookRepoEnv(t, &stored)
	bare := t.TempDir()
	hookGit(t, bare, "init", "-q", "--bare")
	hookGit(t, te.proj, "remote", "add", "origin", bare)
	hookGit(t, te.proj, "push", "-q", "--no-verify", "origin", "HEAD:refs/heads/backup/x")
	if got := hookGit(t, te.proj, "rev-parse", "origin/backup/x"); got != head {
		t.Fatalf("the backup branch is a remote-tracking ref: %q", got)
	}
	te.Stdin = strings.NewReader("refs/heads/main " + head + " refs/heads/main " + zeroRef + "\n")
	if code := RunGuard(te.Env, []string{"push-check"}); code != 1 {
		t.Fatalf("commits only on a backup branch still need their proof: %d %s", code, te.errOut.String())
	}
	hookGit(t, te.proj, "push", "-q", "--no-verify", "origin", "HEAD:refs/heads/main")
	te.reset()
	te.Stdin = strings.NewReader("refs/heads/other " + head + " refs/heads/other " + zeroRef + "\n")
	if code := RunGuard(te.Env, []string{"push-check"}); code != 0 {
		t.Fatalf("commits already on a real remote branch need nothing: %d %s", code, te.errOut.String())
	}
}

func TestPushCheckJudgesTheRefsGitHandsIt(t *testing.T) {
	stored := gateUnbuilt
	te, head := hookRepoEnv(t, &stored)
	te.Stdin = strings.NewReader("refs/heads/x " + head + " refs/heads/x " + zeroRef + "\n")
	if code := RunGuard(te.Env, []string{"push-check"}); code != 1 {
		t.Fatalf("an unbuilt outgoing commit is refused: %d %s", code, te.errOut.String())
	}
	for _, want := range []string{"legion pre-push: refused: refs/heads/x at " + head[:10], "remedy: run: gate preflight ., then gate build . --workspace root, then push again.", "git push --no-verify"} {
		if !strings.Contains(te.errOut.String(), want) {
			t.Errorf("message lacks %q:\n%s", want, te.errOut.String())
		}
	}
	te.reset()
	te.Stdin = strings.NewReader("refs/heads/x " + head + " refs/heads/backup/x " + zeroRef + "\n")
	if code := RunGuard(te.Env, []string{"push-check"}); code != 0 {
		t.Fatalf("a backup ref is not checked: %d %s", code, te.errOut.String())
	}
	stored = gateBuilt
	te.Stdin = strings.NewReader("refs/heads/x " + head + " refs/heads/x " + zeroRef + "\n")
	if code := RunGuard(te.Env, []string{"push-check"}); code != 0 || te.errOut.String() != "legion pre-push: "+head[:10]+" has a stored passing gate result.\n" {
		t.Fatalf("a built commit goes and says so: %d %s", code, te.errOut.String())
	}
}

func TestAnInstalledOlderPushHookStillGetsADecision(t *testing.T) {
	stored := gateUnbuilt
	te, head := hookRepoEnv(t, &stored)
	if code := RunVerify(te.Env, []string{"--status", "--for", "push"}); code != 1 || !strings.Contains(te.errOut.String(), "refused: HEAD at "+head[:10]) {
		t.Fatalf("lg-verify --status --for push with no refs judges HEAD: %d %s", code, te.errOut.String())
	}
	te.reset()
	if err := os.MkdirAll(filepath.Join(te.proj, ".legion"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(te.proj, ".legion", "config.json"), []byte(`{"gate":{"require_verified_delivery":false}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := RunVerify(te.Env, []string{"--status", "--for", "push"}); code != 0 {
		t.Fatalf("gate.require_verified_delivery=false switches the check off: %d %s", code, te.errOut.String())
	}
}

func TestCommitCheckScansTheIndexAndNothingElse(t *testing.T) {
	stored := gateBuilt
	te, _ := hookRepoEnv(t, &stored)
	key := "AKIA" + "ABCDEFGHIJKLMNOP"
	if err := os.WriteFile(filepath.Join(te.proj, "fixture.txt"), []byte("aws="+key+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(te.proj, "a.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hookGit(t, te.proj, "add", "a.txt")
	if code := RunGuard(te.Env, []string{"commit-check"}); code != 0 {
		t.Fatalf("an untracked file is not in the commit: %d %s", code, te.errOut.String())
	}
	hookGit(t, te.proj, "add", "fixture.txt")
	if code := RunGuard(te.Env, []string{"commit-check"}); code != 1 || !strings.Contains(te.errOut.String(), "likely AWS access key (AKIAABCDEFGH...)") {
		t.Fatalf("a staged key is refused: %d %s", code, te.errOut.String())
	}
	te.reset()
	if code := RunVerify(te.Env, []string{"--status", "--for", "commit"}); code != 1 {
		t.Fatalf("an installed older pre-commit hook gets the same decision: %d %s", code, te.errOut.String())
	}
}

func TestPushCheckSeesCodeThatArrivesInAMerge(t *testing.T) {
	stored := gateUnbuilt
	te, _ := hookRepoEnv(t, &stored)
	remote := t.TempDir()
	hookGit(t, remote, "init", "-q", "--bare")
	hookGit(t, te.proj, "remote", "add", "origin", remote)
	hookGit(t, te.proj, "push", "-q", "origin", "HEAD:refs/heads/main")
	hookGit(t, te.proj, "fetch", "-q", "origin")
	base := hookGit(t, te.proj, "rev-parse", "--abbrev-ref", "HEAD")
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(te.proj, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		hookGit(t, te.proj, "add", name)
		hookGit(t, te.proj, "commit", "-q", "-m", name)
	}
	push := func() int {
		te.reset()
		te.Stdin = strings.NewReader("refs/heads/main " + hookGit(t, te.proj, "rev-parse", "HEAD") + " refs/heads/main " + zeroRef + "\n")
		return RunGuard(te.Env, []string{"push-check"})
	}
	hookGit(t, te.proj, "checkout", "-q", "-b", "feature")
	write("code.go", "package x\n")
	hookGit(t, te.proj, "checkout", "-q", base)
	write("NOTES.md", "notes\n")
	if code := push(); code != 0 {
		t.Fatalf("a commit of ignored paths needs no build: %d %s", code, te.errOut.String())
	}
	hookGit(t, te.proj, "merge", "-q", "--no-ff", "--no-edit", "feature")
	if code := push(); code != 1 || !strings.Contains(te.errOut.String(), "have no stored passing build or tests: root test:1") {
		t.Fatalf("code that arrives in a merge needs the build: %d %s", code, te.errOut.String())
	}
}

// The two checks where they really run: git starts them, with its own index and
// its own list of refs. The commit check reads what is staged, and a push says
// whether its commit passed or was not checked.
func TestGitRunsTheChecksItself(t *testing.T) {
	stored := gateBuilt
	te, _ := hookRepoEnv(t, &stored)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	hooks := filepath.Join(t.TempDir(), "hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	for hook, check := range map[string]string{"pre-commit": "commit-check", "pre-push": "push-check"} {
		write(filepath.Join(hooks, hook), "#!/bin/sh\nLEGION_TEST_GIT_HOOK="+check+" exec '"+filepath.ToSlash(self)+"'\n")
	}
	answer := filepath.Join(t.TempDir(), "answer")
	t.Setenv("LEGION_TEST_GATE_ANSWER", answer)
	t.Setenv("LEGION_TEST_HOOK_HOME", t.TempDir())
	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + filepath.ToSlash(hooks)}, args...)...)
		cmd.Dir = te.proj
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	key := "aws=AKIA" + "ABCDEFGHIJKLMNOP\n"
	write(filepath.Join(te.proj, "a.txt"), "two\n")
	hookGit(t, te.proj, "add", "a.txt")
	write(filepath.Join(te.proj, "a.txt"), key) // changed again, not staged
	if out, err := git("commit", "-q", "-m", "clean"); err != nil {
		t.Fatalf("a key that is not staged is not in the commit: %v %s", err, out)
	}
	hookGit(t, te.proj, "add", "a.txt")
	if out, err := git("commit", "-q", "-m", "key"); err == nil || !strings.Contains(out, "legion pre-commit: refused") {
		t.Fatalf("a staged key: %v %s", err, out)
	}
	bare := t.TempDir()
	hookGit(t, bare, "init", "-q", "--bare")
	hookGit(t, te.proj, "remote", "add", "origin", bare)
	push := func(ref string) (string, error) { return git("push", "-q", "origin", "HEAD:refs/heads/"+ref) }
	write(answer, gateUnbuilt)
	if out, err := push("a"); err == nil || !strings.Contains(out, "legion pre-push: refused") {
		t.Fatalf("a commit the gate has no pass for: %v %s", err, out)
	}
	os.Remove(answer) // no gate on this machine
	if out, err := push("a"); err != nil || !strings.Contains(out, "was not checked") || strings.Contains(out, "passing gate result") {
		t.Fatalf("an unchecked push says so: %v %s", err, out)
	}
	hookGit(t, bare, "update-ref", "-d", "refs/heads/a")
	hookGit(t, te.proj, "update-ref", "-d", "refs/remotes/origin/a")
	write(answer, gateBuilt)
	if out, err := push("b"); err != nil || !strings.Contains(out, "has a stored passing gate result") || strings.Contains(out, "not checked") {
		t.Fatalf("a passed push says so: %v %s", err, out)
	}
}
