package hooks

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Orthic-Labs/legion/internal/evidence"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/state"
)

// liveReopenOnEdit ports post_tool.reopen_on_edit: a relevant edit moves the
// active task back to "active" so earlier evidence cannot stand for the new
// tree (evidence.invalidate_on_edit). It reads edit paths lexically, ignores
// edits outside the project and is silent when there is no store or task.
func liveReopenOnEdit(ctx context.Context, db *sql.DB, env Envelope, cfg map[string]any) error {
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
		return nil // outside the project, or unreadable: nothing to reopen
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
	lst := lifecycle.Wrap(ctx, &state.Store{DB: db, Kind: "repo"}, "post_tool")
	lst.Proj = env.ProjectRoot
	_, err = evidence.InvalidateOnEdit(hgLadderEnvFor(cfg), lst, env.ProjectRoot, cfg, kept)
	return errors.Join(err, planUnprove(ctx, db, kept))
}
