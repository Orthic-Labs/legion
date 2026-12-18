package hooks

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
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
	hgDeliveryRunner = func() delivery.Runner {
		return delivery.Runner{Git: real.Git, Gate: func(dir string, args ...string) (string, int, bool) {
			*asked = append(*asked, dir+" "+strings.Join(args[2:], " "))
			return stored, 0, found
		}}
	}
	t.Cleanup(func() { hgDeliveryRunner = delivery.DefaultRunner })
	return repo, DefaultHookConfig(), asked
}

func TestPushWithoutAStoredGateBuildIsRefused(t *testing.T) {
	repo, cfg, _ := hgPushRepo(t, hgGateUnbuilt, true)
	got := hgGateRun(t, repo, "git push origin HEAD", cfg)
	if got.Decision != "deny" || got.Code != "push_policy" {
		t.Fatalf("a push of an unbuilt commit: %+v", got)
	}
	for _, want := range []string{"push refused: HEAD at ", "no stored passing gate build", "not stored: root test:1", "Remedy: run: gate build . --workspace root, then push again."} {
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
	hook := filepath.Join(repo, ".git", "hooks", "pre-push")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nLG_HOOK=pre-push\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := hgGateRun(t, repo, "git push origin HEAD", cfg); got.Code == "push_policy" || len(*asked) != 0 {
		t.Fatalf("the installed pre-push hook decides, not the shell rule: %+v asked %v", got, *asked)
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
