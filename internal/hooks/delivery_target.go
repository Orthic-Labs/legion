package hooks

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"time"
)

// hgTargetOpener opens another repository's state and config, for a push or
// delivery command that names a checkout other than the session's own. It is
// set for each request by DispatchWithRuntime; nil means no other store opens.
var hgTargetOpener func(ctx context.Context, project string) (*sql.DB, map[string]any, func())

// hgTarget is the checkout a push or delivery command acts on.
type hgTarget struct {
	proj string
}

// hgEntryDir is the directory a command runs in: the shell's directory after
// any earlier cd, then git's -C.
func hgEntryDir(cwd string, e ShellEntry) string {
	if e.Exe != "git" {
		return cwd
	}
	dir := cwd
	for i := 0; i < len(e.Argv) && strings.HasPrefix(e.Argv[i], "-"); i++ {
		switch e.Argv[i] {
		case "-C":
			if i+1 < len(e.Argv) {
				dir = hgJoinDir(dir, e.Argv[i+1])
				i++
			}
		case "-c", "--git-dir", "--work-tree", "--namespace", "--exec-path":
			i++
		}
	}
	return dir
}

func hgJoinDir(base, next string) string {
	if next == "" {
		return base
	}
	if filepath.IsAbs(next) {
		return filepath.Clean(next)
	}
	return filepath.Join(base, next)
}

func hgCheckoutOf(ctx context.Context, dir string) hgTarget {
	top := strings.TrimSpace(hgGit(ctx, dir, 5*time.Second, "rev-parse", "--show-toplevel"))
	if top == "" {
		return hgTarget{}
	}
	top = filepath.Clean(filepath.FromSlash(top))
	return hgTarget{proj: top}
}

func hgSameDir(a, b string) bool {
	ra, ea := filepath.EvalSymlinks(a)
	rb, eb := filepath.EvalSymlinks(b)
	if ea == nil && eb == nil {
		return ra == rb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
