package hooks

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hgLadderRepo is a repository whose ladder is configured with one R0
// command, so push and delivery policy have something to require. The user
// home is isolated so no personal config leaks in.
func hgLadderRepo(t *testing.T) (string, map[string]any) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	repo := hgTestRepo(t)
	dir := filepath.Join(repo, ".legion")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"ladder":{"R0":{"cmd":"true"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultHookConfig()
	cfg["verify"] = map[string]any{"commands": []any{map[string]any{"name": "lint", "cmd": "true", "rung": float64(0)}}}
	return repo, cfg
}

func TestPushWithoutEvidenceIsDeniedByLadderPolicy(t *testing.T) {
	repo, cfg := hgLadderRepo(t)
	got := hgGateRun(t, repo, "git push origin HEAD", cfg)
	if got.Decision != "deny" || got.Code != "push_policy" {
		t.Fatalf("plain push without evidence: %+v", got)
	}
	want := hgGatePrefix + "push needs R0 on this tree; lifecycle: none (unverified, R0 not run)."
	if got.Reason != want {
		t.Fatalf("reason = %q, want %q", got.Reason, want)
	}
}

func TestPushPolicyExemptions(t *testing.T) {
	repo, cfg := hgLadderRepo(t)
	for _, command := range []string{
		"git push origin :old-branch",
		"git push --delete origin old-branch",
		"git push origin --tags",
		"git status",
	} {
		if got := hgGateRun(t, repo, command, cfg); got.Decision == "deny" && got.Code == "push_policy" {
			t.Errorf("%q must not need verification: %+v", command, got)
		}
	}
	off := DefaultHookConfig()
	off["verify"] = cfg["verify"]
	off["gate"] = map[string]any{"require_verified_delivery": false}
	if got := hgGateRun(t, repo, "git push origin HEAD", off); got.Code == "push_policy" {
		t.Fatalf("gate.require_verified_delivery=false still enforced push policy: %+v", got)
	}
}

func TestPushPolicyNeedsNothingWhenNothingIsUnpushed(t *testing.T) {
	repo, cfg := hgLadderRepo(t)
	remote := t.TempDir()
	hgGitIn(t, remote, "init", "-q", "--bare")
	hgGitIn(t, repo, "remote", "add", "origin", remote)
	hgGitIn(t, repo, "push", "-q", "origin", "HEAD:refs/heads/main")
	if got := hgGateRun(t, repo, "git push origin HEAD:main", cfg); got.Code == "push_policy" {
		t.Fatalf("nothing is unpushed, yet the policy fired: %+v", got)
	}
	// A new local commit is unpushed again and needs evidence.
	if err := os.WriteFile(filepath.Join(repo, "b.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hgGitIn(t, repo, "add", "b.txt")
	hgGitIn(t, repo, "commit", "-q", "-m", "second")
	got := hgGateRun(t, repo, "git push origin HEAD:main", cfg)
	if got.Decision != "deny" || got.Code != "push_policy" {
		t.Fatalf("an unpushed commit without evidence: %+v", got)
	}
}

func TestPushPolicyCIQualificationNamesTheTreeIdentity(t *testing.T) {
	repo, cfg := hgLadderRepo(t)
	cfg["push"] = map[string]any{"qualification": "ci"}
	got := hgGateRun(t, repo, "git push origin HEAD", cfg)
	if got.Decision != "deny" || !strings.Contains(got.Reason, "push needs R0 and the commit's tree identity on this tree") {
		t.Fatalf("ci qualification: %+v", got)
	}
}

func TestDeliveryCommandsNeedCompletionEvidence(t *testing.T) {
	repo, cfg := hgLadderRepo(t)
	for _, command := range []string{"gh pr merge 12 --squash", "npm publish", "cargo publish", "gh release create v1", "twine upload dist/*"} {
		got := hgGateRun(t, repo, command, cfg)
		want := hgGatePrefix + "delivery needs completion evidence (R0) on this tree; lifecycle: none (unverified, R0 not run)."
		if got.Decision != "deny" || got.Code != "push_policy" || got.Reason != want {
			t.Errorf("%q: %+v", command, got)
		}
	}
	for _, command := range []string{"gh pr view 12", "gh pr list", "npm install", "echo gh pr merge"} {
		if got := hgGateRun(t, repo, command, cfg); got.Code == "push_policy" {
			t.Errorf("%q is not a delivery command: %+v", command, got)
		}
	}
}

func TestDeliveryRegexMatchesOnlyCommandStarts(t *testing.T) {
	for text, want := range map[string]bool{
		"gh pr merge 3":         true,
		"gh  pr  ready":         true,
		"yarn publish":          true,
		"poetry publish":        true,
		"gem push x.gem":        true,
		"gh pr merged":          false,
		"cargo publishing":      false,
		"sudo npm publish":      false,
		"gh release create":     true,
		"gh release list":       false,
		"git push origin merge": false,
	} {
		if got := hgDelivery.MatchString(text); got != want {
			t.Errorf("hgDelivery(%q) = %v, want %v", text, got, want)
		}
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

func TestPushAndDeliveryAreJudgedInTheCheckoutTheyActOn(t *testing.T) {
	repo, cfg := hgLadderRepo(t)
	other := hgTestRepo(t)
	opened := ""
	hgTargetOpener = func(_ context.Context, project string) (*sql.DB, map[string]any, func()) {
		opened = project
		return nil, LoadHookConfig(os.Getenv("HOME"), project), func() {}
	}
	t.Cleanup(func() { hgTargetOpener = nil })
	if got := hgGateRun(t, repo, "git -C "+other+" push origin HEAD", cfg); got.Code == "push_policy" {
		t.Fatalf("a push in another checkout was judged by this one: %+v", got)
	}
	if !hgSameDir(opened, other) {
		t.Fatalf("the push opened %q, want the other checkout %q", opened, other)
	}
	if got := hgGateRun(t, repo, "cd "+other+" && gh pr merge 3 --squash", cfg); got.Code == "push_policy" {
		t.Fatalf("a merge after cd into another checkout was judged by this one: %+v", got)
	}
	if got := hgGateRun(t, repo, "git -C "+repo+" push origin HEAD", cfg); got.Decision != "deny" || got.Code != "push_policy" {
		t.Fatalf("git -C naming this checkout still needs its evidence: %+v", got)
	}
	got := hgGateRun(t, repo, "gh pr merge 3 --repo acme/elsewhere --squash", cfg)
	if got.Decision != "deny" || got.Code != "delivery_target" || !strings.Contains(got.Reason, "acme/elsewhere") {
		t.Fatalf("a merge of another repository from this checkout: %+v", got)
	}
	hgGitIn(t, repo, "remote", "add", "origin", "git@github.com:Acme/Here.git")
	if got := hgGateRun(t, repo, "gh pr merge 3 --repo acme/here --squash", cfg); got.Code != "push_policy" {
		t.Fatalf("--repo naming this checkout's own origin is judged here: %+v", got)
	}
}

func TestGhRepoAndSlug(t *testing.T) {
	for in, want := range map[string]string{
		"git@github.com:Orthic-Labs/legion.git":   "orthic-labs/legion",
		"https://github.com/bogusyogi/rightkit\n": "bogusyogi/rightkit",
		"Acme/Web": "acme/web",
		"nonsense": "",
	} {
		if got := hgSlugOf(in); got != want {
			t.Errorf("hgSlugOf(%q) = %q, want %q", in, got, want)
		}
	}
	if got := hgGhRepo(ShellEntry{Exe: "gh", Argv: []string{"pr", "merge", "1", "-R", "A/B"}}); got != "a/b" {
		t.Errorf("-R: %q", got)
	}
	if got := hgGhRepo(ShellEntry{Exe: "gh", Argv: []string{"pr", "merge", "--repo=A/B"}}); got != "a/b" {
		t.Errorf("--repo=: %q", got)
	}
}
