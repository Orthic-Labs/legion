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
	slug string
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

// hgGhRepo is the OWNER/NAME a gh command names with --repo or -R, lower case.
func hgGhRepo(e ShellEntry) string {
	if e.Exe != "gh" {
		return ""
	}
	for i, a := range e.Argv {
		switch {
		case (a == "--repo" || a == "-R") && i+1 < len(e.Argv):
			return hgSlugOf(e.Argv[i+1])
		case strings.HasPrefix(a, "--repo="):
			return hgSlugOf(strings.TrimPrefix(a, "--repo="))
		}
	}
	return ""
}

// hgSlugOf reduces a repository argument or remote URL to owner/name.
func hgSlugOf(s string) string {
	s = strings.TrimSuffix(strings.TrimSpace(strings.ToLower(s)), "/")
	s = strings.TrimSuffix(s, ".git")
	if i := strings.Index(s, "github.com"); i >= 0 {
		s = strings.TrimLeft(s[i+len("github.com"):], ":/")
	}
	parts := strings.Split(s, "/")
	if len(parts) < 2 {
		return ""
	}
	return parts[len(parts)-2] + "/" + parts[len(parts)-1]
}

func hgCheckoutOf(ctx context.Context, dir string) hgTarget {
	top := strings.TrimSpace(hgGit(ctx, dir, 5*time.Second, "rev-parse", "--show-toplevel"))
	if top == "" {
		return hgTarget{}
	}
	top = filepath.Clean(filepath.FromSlash(top))
	return hgTarget{proj: top, slug: hgSlugOf(hgGit(ctx, top, 5*time.Second, "remote", "get-url", "origin"))}
}

func hgSameDir(a, b string) bool {
	ra, ea := filepath.EvalSymlinks(a)
	rb, eb := filepath.EvalSymlinks(b)
	if ea == nil && eb == nil {
		return ra == rb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
