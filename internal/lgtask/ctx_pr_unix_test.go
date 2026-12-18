//go:build !windows

package lgtask

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCtxPullRequest runs lg-ctx --pr against a fake gh on PATH and pins the
// output the Python tool printed for the same reply.
func TestCtxPullRequest(t *testing.T) {
	te := ctxRepoEnv(t)
	ctxFixture(t, te)
	bin := t.TempDir()
	script := "#!/bin/sh\ncat <<'EOF'\n" +
		`{"number": 42, "state": "OPEN", "title": "Fix the thing", "isDraft": true, "reviewDecision": "APPROVED", "statusCheckRollup": [{"conclusion": "SUCCESS"}, {"conclusion": "FAILURE"}, {"state": "PENDING"}, {"status": "COMPLETED"}, {"conclusion": "SUCCESS"}, {}]}` +
		"\nEOF\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	wantPR := `pr: #42 OPEN draft "Fix the thing" review=APPROVED checks={'success': 2, 'failure': 1, 'pending': 1, 'completed': 1, '?': 1}` + "\n"
	if got := te.mustRun(t, RunCtx, "--pr"); !strings.Contains(got, "\n"+wantPR) {
		t.Fatalf("text --pr missing %q in %q", wantPR, got)
	}
	wantJSON := `"pr": {"number": 42, "state": "OPEN", "title": "Fix the thing", "draft": true, "review": "APPROVED", ` +
		`"checks": {"success": 2, "failure": 1, "pending": 1, "completed": 1, "?": 1}}}` + "\n"
	if got := te.mustRun(t, RunCtx, "--pr", "--json"); !strings.HasSuffix(got, wantJSON) {
		t.Fatalf("json --pr missing %q in %q", wantJSON, got)
	}
	// Without --pr the pull request is never asked for.
	if got := te.mustRun(t, RunCtx, "--json"); !strings.HasSuffix(got, `"pr": null}`+"\n") {
		t.Fatalf("json without --pr: %q", got)
	}
}
