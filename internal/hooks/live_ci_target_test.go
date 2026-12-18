package hooks

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/state"
)

func TestLiveCITargetReadsTheRepoAndTheExpectedSha(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	for command, want := range map[string]bool{
		"gh workflow run ci.yml --repo Acme/Web -f expected_sha=" + sha:                  true,
		"gh workflow run ci.yml -R acme/web --raw-field expected_sha=" + sha:             true,
		"gh workflow run ci.yml --repo=acme/web -fexpected_sha=" + sha:                   true,
		"gh workflow run ci.yml -f ref=main --repo acme/web --field=expected_sha=" + sha: true,
		"gh workflow run ci.yml --repo acme/web":                                         false,
		"gh workflow run ci.yml -f expected_sha=" + sha:                                  false,
		"gh workflow run ci.yml --repo acme/web -f expected_sha=zz":                      false,
		"gh workflow run ci.yml --repo nonsense -f expected_sha=" + sha:                  false,
		"gh run rerun 12 --repo acme/web":                                                false,
	} {
		got, ok := liveCITarget("ci", ParseShellEntries(command))
		if ok != want {
			t.Errorf("%q: ok = %v, want %v", command, ok, want)
			continue
		}
		if ok && (got.slug != "acme/web" || got.sha != sha || got.repoKey != state.SlugKey("ACME/web")) {
			t.Errorf("%q: target = %+v", command, got)
		}
	}
	if _, ok := liveCITarget("gate:build", ParseShellEntries("gh workflow run ci.yml --repo acme/web -f expected_sha=0123456")); ok {
		t.Error("a target was read for a command that is not a CI submission")
	}
}

func TestTargetedDispatchIsKeyedToTheRepoAndShaNotTheCheckout(t *testing.T) {
	ctx := context.Background()
	project, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	identity, err := readLiveRunIdentity(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	const sha = "0123456789abcdef0123456789abcdef01234567"
	command := "gh workflow run ci.yml --repo Acme/Web -f expected_sha=" + sha
	env := Envelope{ProjectRoot: project, Session: "s", Tool: &Tool{Kind: "shell", Command: &command}}
	db := ciRepeatTestDB(t)
	addIntent := func(repoKey, commit string) {
		t.Helper()
		if _, err := db.Exec("INSERT INTO run_records (type, repo_key, kind, commit_sha, purpose, status, created_at) VALUES ('intent', ?, 'ci', ?, 'package', 'open', 1)", repoKey, commit); err != nil {
			t.Fatal(err)
		}
	}
	addIntent(identity.repoKey, identity.commit)
	got, err := liveRunHalt(ctx, db, env)
	if err != nil || got.Decision != "deny" || !strings.Contains(got.Reason, "needs an intent record") {
		t.Fatalf("an intent for the checkout's HEAD must not cover a dispatch of another repo and sha: %+v, %v", got, err)
	}
	addIntent(state.SlugKey("acme/web"), sha)
	got, err = liveRunHalt(ctx, db, env)
	if err != nil || got.Decision != "" {
		t.Fatalf("the intent of the target must cover the dispatch: %+v, %v", got, err)
	}
	var repoKey, commit, dedupe string
	var tree *string
	if err := db.QueryRow("SELECT repo_key, commit_sha, dedupe_key, tree FROM runs WHERE kind = 'ci'").Scan(&repoKey, &commit, &dedupe, &tree); err != nil {
		t.Fatal(err)
	}
	want, _ := liveCITarget("ci", ParseShellEntries(command))
	if repoKey != state.SlugKey("acme/web") || commit != sha || dedupe != want.dedupeKey || tree != nil {
		t.Fatalf("run row = %q %q %q %v", repoKey, commit, dedupe, tree)
	}
	var open int
	if err := db.QueryRow("SELECT COUNT(*) FROM run_records WHERE type = 'intent' AND status = 'open' AND repo_key = ?", identity.repoKey).Scan(&open); err != nil || open != 1 {
		t.Fatalf("the checkout's own intent was consumed: %d, %v", open, err)
	}
	got, err = liveRunHalt(ctx, db, env)
	if err != nil || got.Decision != "deny" {
		t.Fatalf("a second dispatch without a new intent must be refused: %+v, %v", got, err)
	}
}
