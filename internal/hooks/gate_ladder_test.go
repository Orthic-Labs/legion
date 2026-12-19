package hooks

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/delivery"
)

const (
	hgGateUnbuilt = `{"class_a":"none","tests_status":"missing","tree":"t","workspaces":{"root":{"not_stored":["test:1"],"stored":[]}}}`
	hgGateBuilt   = `{"class_a":"pass","tests_status":"pass","tree":"t","workspaces":{"root":{"not_stored":[],"stored":[{}]}}}`
)

// hgPushRepo is a repository with an isolated home and a gate that answers
// with stored for every commit; asked collects what the gate was asked.
func hgPushRepo(t *testing.T, stored string, found bool) (repo string, cfg map[string]any, asked *[]string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	repo = hgTestRepo(t)
	asked = &[]string{}
	real := delivery.DefaultRunner()
	hgDeliveryRunner = func(context.Context) delivery.Runner {
		return delivery.Runner{Git: real.Git, Gate: func(dir string, args ...string) (string, int, bool) {
			if args[0] == "preflight" {
				return `{"workspaces":[{"id":"root","reads":["."]}]}`, 0, found
			}
			*asked = append(*asked, dir+" "+strings.Join(args[2:], " "))
			return stored, 0, found
		}}
	}
	t.Cleanup(func() { hgDeliveryRunner = delivery.RunnerWithin })
	return repo, DefaultHookConfig(), asked
}

func TestPushWithoutAStoredGateBuildIsRefused(t *testing.T) {
	repo, cfg, _ := hgPushRepo(t, hgGateUnbuilt, true)
	got := hgGateRun(t, repo, "git push origin HEAD", cfg)
	if got.Decision != "deny" || got.Code != "push_policy" {
		t.Fatalf("a push of an unbuilt commit: %+v", got)
	}
	for _, want := range []string{"push refused: HEAD at ", "no stored passing gate preflight", "1 of the 1 workspaces this push touches have no stored passing build or tests: root test:1", "Remedy: run: gate preflight ., then gate build . --workspace root, then push again."} {
		if !strings.Contains(got.Reason, want) {
			t.Errorf("reason lacks %q: %q", want, got.Reason)
		}
	}
}

func TestPushGoesOnAStoredPassAndWhenTheGateCannotAnswer(t *testing.T) {
	repo, cfg, _ := hgPushRepo(t, hgGateBuilt, true)
	if got := hgGateRun(t, repo, "git push origin HEAD", cfg); got.Code == "push_policy" {
		t.Fatalf("a built commit: %+v", got)
	}
	repo, cfg, _ = hgPushRepo(t, "", false)
	if got := hgGateRun(t, repo, "git push origin HEAD", cfg); got.Code == "push_policy" {
		t.Fatalf("no gate on this machine must not refuse the push: %+v", got)
	}
}

func TestPushPolicyExemptions(t *testing.T) {
	repo, cfg, asked := hgPushRepo(t, hgGateUnbuilt, true)
	for _, command := range []string{
		"git push origin :old-branch",
		"git push --delete origin old-branch",
		"git push origin --tags",
		"git push origin HEAD:refs/heads/backup/wip",
		"git push origin HEAD:backup/wip",
		"git status",
		"gh pr merge 12 --squash",
		"npm publish",
		"gh release create v1",
	} {
		if got := hgGateRun(t, repo, command, cfg); got.Code == "push_policy" {
			t.Errorf("%q must not need a stored build: %+v", command, got)
		}
	}
	if len(*asked) != 0 {
		t.Fatalf("the gate was asked for an exempt command: %v", *asked)
	}
	off := DefaultHookConfig()
	off["gate"] = map[string]any{"require_verified_delivery": false}
	if got := hgGateRun(t, repo, "git push origin HEAD", off); got.Code == "push_policy" {
		t.Fatalf("gate.require_verified_delivery=false still enforced push policy: %+v", got)
	}
}

func TestPushPolicyNeedsNothingWhenNothingIsUnpushedOrOnlyIgnoredPathsChange(t *testing.T) {
	repo, cfg, asked := hgPushRepo(t, hgGateUnbuilt, true)
	remote := t.TempDir()
	hgGitIn(t, remote, "init", "-q", "--bare")
	hgGitIn(t, repo, "remote", "add", "origin", remote)
	hgGitIn(t, repo, "push", "-q", "origin", "HEAD:refs/heads/main")
	hgGitIn(t, repo, "fetch", "-q", "origin")
	if got := hgGateRun(t, repo, "git push origin HEAD:main", cfg); got.Code == "push_policy" || len(*asked) != 0 {
		t.Fatalf("nothing is unpushed, yet the policy fired: %+v asked %v", got, *asked)
	}
	if err := os.WriteFile(filepath.Join(repo, "NOTES.md"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hgGitIn(t, repo, "add", "NOTES.md")
	hgGitIn(t, repo, "commit", "-q", "-m", "notes")
	if got := hgGateRun(t, repo, "git push origin HEAD:main", cfg); got.Code == "push_policy" || len(*asked) != 0 {
		t.Fatalf("a commit of ignored paths needs no build: %+v asked %v", got, *asked)
	}
	if err := os.WriteFile(filepath.Join(repo, "b.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hgGitIn(t, repo, "add", "b.txt")
	hgGitIn(t, repo, "commit", "-q", "-m", "second")
	got := hgGateRun(t, repo, "git push origin HEAD:main", cfg)
	if got.Decision != "deny" || got.Code != "push_policy" {
		t.Fatalf("an unpushed commit with no stored build: %+v", got)
	}
}

func TestPushPolicyCIQualificationAsksOnlyForThePreflight(t *testing.T) {
	repo, cfg, asked := hgPushRepo(t, hgGateUnbuilt, true)
	cfg["push"] = map[string]any{"qualification": "ci"}
	got := hgGateRun(t, repo, "git push origin HEAD", cfg)
	if got.Decision != "deny" || !strings.Contains(got.Reason, "no stored passing gate preflight") || !strings.Contains(got.Reason, "Remedy: run: gate preflight .") {
		t.Fatalf("ci qualification: %+v", got)
	}
	if len(*asked) != 1 || !strings.HasSuffix((*asked)[0], "--to preflight") {
		t.Fatalf("asked: %v", *asked)
	}
}

func TestShellPushRuleLeavesThePushToGitsOwnHookWhenItIsLegions(t *testing.T) {
	repo, cfg, asked := hgPushRepo(t, hgGateUnbuilt, true)
	legion := filepath.Join(t.TempDir(), "legion")
	if err := os.WriteFile(legion, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	working := "#!/bin/sh\n# LG_GIT_HOOK=legion: written by legion install git\nLG_LEGION='" + filepath.ToSlash(legion) + "'\nLG_HOOK=pre-push\n"
	hook := filepath.Join(repo, ".git", "hooks", "pre-push")
	writeHook := func(path, text string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		// The record legion install git keeps beside the hooks it wrote.
		sum := sha256.Sum256([]byte(text))
		rec := `{"v":1,"sha256":{"pre-push":"` + hex.EncodeToString(sum[:]) + `"}}`
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), "written.json"), []byte(rec), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeHook(hook, working, 0o755)
	if got := hgGateRun(t, repo, "git push origin HEAD", cfg); got.Code == "push_policy" || len(*asked) != 0 {
		t.Fatalf("the installed pre-push hook decides, not the shell rule: %+v asked %v", got, *asked)
	}
	// A marker alone is not a working hook: no Legion mark, or a legion
	// program that is gone, leaves the shell rule on.
	for name, text := range map[string]string{
		"marker only":    "#!/bin/sh\nLG_HOOK=pre-push\n",
		"legion missing": strings.Replace(working, filepath.ToSlash(legion), filepath.ToSlash(legion)+"-gone", 1),
	} {
		writeHook(hook, text, 0o755)
		if got := hgGateRun(t, repo, "git push origin HEAD", cfg); got.Code != "push_policy" {
			t.Fatalf("%s: the shell rule still judges: %+v", name, got)
		}
	}
	// A hook edited after legion wrote it is not the hook legion wrote.
	writeHook(hook, working, 0o755)
	if err := os.WriteFile(hook, []byte(working+"exit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := hgGateRun(t, repo, "git push origin HEAD", cfg); got.Code != "push_policy" {
		t.Fatalf("an edited hook does not count: %+v", got)
	}
	if runtime.GOOS != "windows" {
		writeHook(hook, working, 0o644)
		if got := hgGateRun(t, repo, "git push origin HEAD", cfg); got.Code != "push_policy" {
			t.Fatalf("a hook git cannot execute does not count: %+v", got)
		}
	}
	// The configured hooks directory moves the hook git runs; one left in
	// .git/hooks is then idle.
	writeHook(hook, working, 0o755)
	hgGitIn(t, repo, "config", "core.hooksPath", "elsewhere")
	if got := hgGateRun(t, repo, "git push origin HEAD", cfg); got.Code != "push_policy" {
		t.Fatalf("the hook git really runs is the one judged: %+v", got)
	}
	writeHook(filepath.Join(repo, "elsewhere", "pre-push"), working, 0o755)
	*asked = nil
	if got := hgGateRun(t, repo, "git push origin HEAD", cfg); got.Code == "push_policy" || len(*asked) != 0 {
		t.Fatalf("a working hook in the configured directory decides: %+v asked %v", got, *asked)
	}
}

// Refs the shell cannot name or resolve are reported as not checked, never
// passed in silence.
func TestShellPushReportsRefsItCannotJudge(t *testing.T) {
	repo, cfg, _ := hgPushRepo(t, hgGateBuilt, true)
	for cmd, want := range map[string]string{
		"git push origin no-such-branch":              "could not resolve no-such-branch",
		"git push origin 'refs/heads/*:refs/heads/*'": "cannot name",
		"git push origin ^main":                       "cannot name",
	} {
		got := hgGateRun(t, repo, cmd, cfg)
		if got.Decision == "deny" || !strings.Contains(got.Context, "not checked") || !strings.Contains(got.Context, want) {
			t.Fatalf("%s: %+v", cmd, got)
		}
	}
	hgGitIn(t, repo, "config", "push.default", "matching")
	if got := hgGateRun(t, repo, "git push origin", cfg); !strings.Contains(got.Context, "cannot name") {
		t.Fatalf("push.default=matching sends more than HEAD: %+v", got)
	}
	hgGitIn(t, repo, "config", "--unset", "push.default")
	// Configuration the shell cannot read: on the command line or in the env.
	for _, cmd := range []string{"git -c push.default=matching push origin", "GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=push.default GIT_CONFIG_VALUE_0=matching git push origin", "env GIT_CONFIG_PARAMETERS=x git push origin", "export GIT_CONFIG_PARAMETERS=x; git push origin"} {
		if got := hgGateRun(t, repo, cmd, cfg); !strings.Contains(got.Context, "cannot name") {
			t.Fatalf("%s: %+v", cmd, got)
		}
	}
	// git's other spellings of true, and the remote --repo names.
	hgGitIn(t, repo, "config", "remote.mirror-host.url", "/nowhere")
	hgGitIn(t, repo, "config", "remote.mirror-host.mirror", "yes")
	for _, cmd := range []string{"git push mirror-host", "git push --repo mirror-host", "git push --repo=mirror-host"} {
		if got := hgGateRun(t, repo, cmd, cfg); !strings.Contains(got.Context, "cannot name") {
			t.Fatalf("%s: a mirror remote sends every ref: %+v", cmd, got)
		}
	}
	hgGitIn(t, repo, "config", "remote.origin.mirror", "true")
	if got := hgGateRun(t, repo, "git push origin", cfg); !strings.Contains(got.Context, "cannot name") {
		t.Fatalf("a mirror remote sends every ref: %+v", got)
	}
	// With no remote named, the one git pushes to is the configured one.
	hgGitIn(t, repo, "config", "--unset", "remote.origin.mirror")
	hgGitIn(t, repo, "config", "remote.pushDefault", "backup-host")
	hgGitIn(t, repo, "config", "remote.backup-host.push", "refs/heads/*:refs/heads/*")
	if got := hgGateRun(t, repo, "git push", cfg); !strings.Contains(got.Context, "cannot name") {
		t.Fatalf("the push-default remote's push setting decides: %+v", got)
	}
}

// Configuration cannot add sources to a named refspec: such a push is still
// judged, and refused without its proof.
func TestConfigDoesNotUncheckAnExplicitPush(t *testing.T) {
	repo, cfg, _ := hgPushRepo(t, hgGateUnbuilt, true)
	for _, cmd := range []string{"git -c core.pager=cat push origin HEAD", "GIT_CONFIG_NOSYSTEM=1 git push origin HEAD"} {
		if got := hgGateRun(t, repo, cmd, cfg); got.Code != "push_policy" {
			t.Fatalf("%s: an explicit push is still judged: %+v", cmd, got)
		}
	}
}

func TestShellPushChecksEveryRefItNames(t *testing.T) {
	repo, cfg, asked := hgPushRepo(t, hgGateUnbuilt, true)
	hgGitIn(t, repo, "branch", "two")
	hgGitIn(t, repo, "tag", "v1")
	got := hgGateRun(t, repo, "git push origin HEAD:backup/x two v1", cfg)
	if got.Code != "push_policy" || !strings.Contains(got.Reason, "two at ") {
		t.Fatalf("the first non-backup ref is refused: %+v", got)
	}
	*asked = nil
	if got := hgGateRun(t, repo, "git push origin HEAD:backup/today", cfg); got.Code == "push_policy" || len(*asked) != 0 {
		t.Fatalf("a backup-only push needs nothing: %+v asked %v", got, *asked)
	}
	for _, cmd := range []string{"git push --all origin", "git push --mirror origin", "git push --tags origin"} {
		*asked = nil
		res := hgGateRun(t, repo, cmd, cfg)
		if res.Decision == "deny" || len(*asked) != 0 || !strings.Contains(res.Context, "not checked") || !strings.Contains(res.Context, "legion install git") {
			t.Fatalf("%s: unknown refs are reported, never judged as one guessed tip: %+v asked %v", cmd, res, *asked)
		}
	}
}

func TestShellPushWithoutAGateIsVisiblyUnchecked(t *testing.T) {
	repo, cfg, _ := hgPushRepo(t, "", false)
	res := hgGateRun(t, repo, "git push origin HEAD", cfg)
	if res.Decision == "deny" || !strings.Contains(res.Context, "not checked") || !strings.Contains(res.UserMessage, "gate is not installed") {
		t.Fatalf("an unavailable gate is a visible warning: %+v", res)
	}
}

func TestNumstatLinesAndPolicyPhrase(t *testing.T) {
	if got := hgNumstatLines("3\t4\ta.go\n-\t-\timg.png\n10\t0\tb.go\n"); got != 17 {
		t.Fatalf("hgNumstatLines = %d, want 17", got)
	}
	v := hgView{State: ""}
	if got := v.lifecyclePhrase([]string{"R0", "R3"}); got != "lifecycle: none (unverified, R0 R3 not run)" {
		t.Fatalf("empty view phrase: %q", got)
	}
	if v.passes("R0", false) {
		t.Fatal("an empty view passes nothing")
	}
}

func TestPushIsJudgedInTheCheckoutItActsOn(t *testing.T) {
	repo, cfg, asked := hgPushRepo(t, hgGateUnbuilt, true)
	other := hgTestRepo(t)
	opened := ""
	hgTargetOpener = func(_ context.Context, project string) (*sql.DB, map[string]any, func()) {
		opened = project
		return nil, LoadHookConfig(os.Getenv("HOME"), project), func() {}
	}
	t.Cleanup(func() { hgTargetOpener = nil })
	got := hgGateRun(t, repo, "git -C "+filepath.ToSlash(other)+" push origin HEAD", cfg)
	if got.Code != "push_policy" || !strings.Contains(got.Reason, "(in ") {
		t.Fatalf("a push in another checkout is judged there and says so: %+v", got)
	}
	if !hgSameDir(opened, other) {
		t.Fatalf("the push opened %q, want the other checkout %q", opened, other)
	}
	if len(*asked) != 1 || !hgSameDir(strings.Fields((*asked)[0])[0], other) {
		t.Fatalf("the gate was asked about the wrong checkout: %v", *asked)
	}
	if got := hgGateRun(t, repo, "git -C "+filepath.ToSlash(repo)+" push origin HEAD", cfg); got.Decision != "deny" || got.Code != "push_policy" || strings.Contains(got.Reason, "(in ") {
		t.Fatalf("git -C naming this checkout is judged here: %+v", got)
	}
}
