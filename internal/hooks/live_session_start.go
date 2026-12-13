package hooks

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// liveSessionStart returns the bounded startup context used by session_start.
// It is fail-soft: inability to inspect a repository never blocks a session.
func liveSessionStart(ctx context.Context, _ *sql.DB, env Envelope) (HookResult, error) {
	if env.ProjectRoot == "" {
		return HookResult{}, nil
	}
	lines := []string{}
	if out := liveSessionGit(ctx, env.ProjectRoot, "status", "--short"); out != "" {
		lines = append(lines, "worktree: dirty")
	} else if liveSessionGit(ctx, env.ProjectRoot, "rev-parse", "--is-inside-work-tree") == "true" {
		lines = append(lines, "worktree: clean")
	}
	for _, sub := range []string{"handoff", "plans"} {
		dir := filepath.Join(env.ProjectRoot, ".legion", sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var latest string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") && (latest == "" || e.Name() > latest) {
				latest = e.Name()
			}
		}
		if latest != "" {
			lines = append(lines, fmt.Sprintf("latest %s: .legion/%s/%s", strings.TrimSuffix(sub, "s"), sub, latest))
		}
	}
	if len(lines) == 0 {
		return HookResult{}, nil
	}
	return HookResult{Context: "[legion] " + strings.Join(lines, "; ")}, nil
}

func liveSessionGit(ctx context.Context, dir string, args ...string) string {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
