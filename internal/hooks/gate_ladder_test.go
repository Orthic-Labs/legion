package hooks

import (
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
