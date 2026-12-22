package state

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// repoFacts is what git says about where a folder's repository is. It does not
// change while a hook runs, and starting git is the most costly thing a hook
// does on Windows, so git is asked once and the answers are kept.
type repoFacts struct {
	top, common, gitDir, index string
	id                         os.FileInfo // the git folder the answers are about
}

var (
	factsMu sync.Mutex
	facts   = map[string]repoFacts{}
)

// RepoFact answers a rev-parse question about where dir's repository is, as git
// prints it. ok is false for any other command, and where git gives no such
// answers (no repository, a bare one): the caller then runs its command.
func RepoFact(ctx context.Context, dir string, args []string) (string, bool) {
	if len(args) < 2 || args[0] != "rev-parse" {
		return "", false
	}
	var pick func(repoFacts) string
	switch strings.Join(args[1:], " ") {
	case "--show-toplevel", "--path-format=absolute --show-toplevel":
		pick = func(f repoFacts) string { return f.top }
	case "--absolute-git-dir":
		pick = func(f repoFacts) string { return f.gitDir }
	case "--path-format=absolute --git-common-dir":
		pick = func(f repoFacts) string { return f.common }
	case "--path-format=absolute --git-path index":
		pick = func(f repoFacts) string { return f.index }
	case "--path-format=absolute --show-toplevel --git-common-dir":
		pick = func(f repoFacts) string { return f.top + "\n" + f.common }
	case "--is-inside-work-tree":
		pick = func(repoFacts) string { return "true" } // git names no top level outside one
	default:
		return "", false
	}
	f, ok := factsOf(ctx, dir)
	if !ok {
		return "", false
	}
	return pick(f) + "\n", true
}

func factsOf(ctx context.Context, dir string) (repoFacts, bool) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return repoFacts{}, false
	}
	key := abs
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_CEILING_DIRECTORIES"} {
		key += "\x00" + os.Getenv(name)
	}
	factsMu.Lock()
	f, known := facts[key]
	factsMu.Unlock()
	if known {
		if now, err := os.Stat(f.gitDir); err == nil && os.SameFile(now, f.id) {
			return f, true
		}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := Command(ctx, dir, "git", "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir", "--absolute-git-dir", "--git-path", "index").Output()
	lines := strings.Split(strings.TrimRight(string(out), "\r\n"), "\n")
	if err != nil || len(lines) != 4 {
		return repoFacts{}, false
	}
	f = repoFacts{top: lines[0], common: lines[1], gitDir: lines[2], index: lines[3]}
	if f.id, err = os.Stat(f.gitDir); err != nil {
		return repoFacts{}, false
	}
	factsMu.Lock()
	facts[key] = f
	factsMu.Unlock()
	return f, true
}
