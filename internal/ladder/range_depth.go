package ladder

import (
	"strconv"
	"strings"
)

// SplitLines returns the non-empty lines of text.
func SplitLines(text string) []string {
	var out []string
	for _, ln := range strings.Split(text, "\n") {
		if ln = strings.TrimRight(ln, "\r"); ln != "" {
			out = append(out, ln)
		}
	}
	return out
}

// NumstatLines sums the added and removed lines of `git diff --numstat`.
func NumstatLines(text string) int {
	total := 0
	for _, ln := range strings.Split(text, "\n") {
		parts := strings.Split(ln, "\t")
		if len(parts) >= 3 {
			for _, p := range parts[:2] {
				if n, err := strconv.Atoi(p); err == nil && n >= 0 && !strings.HasPrefix(p, "+") {
					total += n
				}
			}
		}
	}
	return total
}

// Unpushed lists the commits reachable from commit and from no remote, newest first.
func Unpushed(env Env, proj, commit string) []string {
	return strings.Fields(env.Git(proj, "rev-list", commit, "--not", "--remotes"))
}

// RangeDepth is the depth of the change the commits make together.
func RangeDepth(env Env, cfg map[string]any, proj string, commits []string) int {
	if len(commits) == 0 {
		return 0
	}
	oldest, newest := commits[len(commits)-1], commits[0]
	base := oldest + "^"
	if strings.TrimSpace(env.Git(proj, "rev-parse", "--verify", "--quiet", base)) == "" {
		return DepthOf(env, cfg, Facts{Paths: SplitLines(env.Git(proj, "ls-tree", "-r", "--name-only", newest))}, 0)
	}
	paths := SplitLines(env.Git(proj, "diff", "--name-only", base, newest))
	lines := NumstatLines(env.Git(proj, "diff", "--numstat", base, newest))
	return DepthOf(env, cfg, Facts{Paths: paths, ChangedLines: lines}, 0)
}

// UnpushedDepth is the depth the push and delivery rules give the commits not yet on a remote.
// A repository with no remote has nothing to push, so it gives 0.
func UnpushedDepth(env Env, cfg map[string]any, proj string) int {
	if strings.TrimSpace(env.Git(proj, "remote")) == "" {
		return 0
	}
	return RangeDepth(env, cfg, proj, Unpushed(env, proj, "HEAD"))
}
