package hooks

import (
	"context"
	"database/sql"
	"strings"
)

// livePlanOnEdit marks the proof of a plan slice stale when one of its files is
// edited. It moves no lifecycle state: legion verify compares the tree itself
// when someone runs it (C04 22D-2). It reads edit paths lexically, ignores edits
// outside the project and is silent when there is no store or plan.
func livePlanOnEdit(ctx context.Context, db *sql.DB, env Envelope) error {
	if db == nil || env.Tool == nil || env.ProjectRoot == "" {
		return nil
	}
	switch strings.ToLower(env.Tool.Kind) {
	case "edit", "write", "patch":
	default:
		return nil
	}
	paths, err := NormalizedEditPaths(env, env.ProjectRoot)
	if err != nil || len(paths) == 0 {
		return nil // outside the project, or unreadable: nothing to mark
	}
	var kept []string
	for _, p := range paths {
		if p != "" && p != "." && !strings.HasPrefix(p, ".legion/") {
			kept = append(kept, p)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return planUnprove(ctx, db, kept)
}
