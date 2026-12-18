package ladder

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/route"
	"github.com/Orthic-Labs/legion/internal/state"
)

// GitEnv is the production Env: repository facts come from the git
// executable. It has no manifest-based seam (see Affected) and no router
// classifier; those report "unavailable" and depth uses the fallback rules.
type GitEnv struct {
	// HomeDir overrides the user's home directory.
	HomeDir string
	// Config, when set, supplies the effective config for the seam's ignore list.
	Config func(proj string) map[string]any
	// Timeout bounds plain git queries; zero means ten seconds.
	Timeout time.Duration
}

func (g GitEnv) timeout() time.Duration {
	if g.Timeout > 0 {
		return g.Timeout
	}
	return 10 * time.Second
}

// Home is the user's home directory.
func (g GitEnv) Home() string {
	if g.HomeDir != "" {
		return g.HomeDir
	}
	home, _ := os.UserHomeDir()
	return home
}

// Git runs git in proj and returns stdout, or "" on any failure.
func (g GitEnv) Git(proj string, args ...string) string {
	out, ok := state.Git(proj, g.timeout(), args...)
	if !ok {
		return ""
	}
	return out
}

// HeadSHA is the commit HEAD names, or "" in a repository without commits.
func (g GitEnv) HeadSHA(proj string) string {
	return strings.TrimSpace(g.Git(proj, "rev-parse", "HEAD"))
}

// HeadTree is the tree object of HEAD.
func (g GitEnv) HeadTree(proj string) string {
	return strings.TrimSpace(g.Git(proj, "rev-parse", "HEAD^{tree}"))
}

// CurrentBranch is the branch name, "HEAD" when detached, "" when unborn.
func (g GitEnv) CurrentBranch(proj string) string {
	return strings.TrimSpace(g.Git(proj, "rev-parse", "--abbrev-ref", "HEAD"))
}

// BaseBranch is the branch changes are measured against.
func (g GitEnv) BaseBranch(proj string) string {
	if ref := strings.TrimSpace(g.Git(proj, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD")); ref != "" {
		return strings.Replace(ref, "refs/remotes/", "", 1)
	}
	for _, cand := range []string{"origin/main", "origin/master", "main", "master"} {
		if strings.TrimSpace(g.Git(proj, "rev-parse", "--verify", "--quiet", cand)) != "" {
			return cand
		}
	}
	return "HEAD"
}

// MergeBase is the merge base of the base branch and HEAD, or HEAD itself.
func (g GitEnv) MergeBase(proj string) string {
	if mb := strings.TrimSpace(g.Git(proj, "merge-base", g.BaseBranch(proj), "HEAD")); mb != "" {
		return mb
	}
	return g.HeadSHA(proj)
}

func untrackedFiles(g GitEnv, proj string) []string {
	return strings.Split(g.Git(proj, "ls-files", "--others", "--exclude-standard"), "\n")
}

// ChangedPaths lists files changed since base plus untracked files.
func (g GitEnv) ChangedPaths(proj, base string) []string {
	names := map[string]bool{}
	if base != "" {
		for _, n := range strings.Split(g.Git(proj, "diff", "--name-only", base), "\n") {
			names[n] = true
		}
	}
	for _, n := range untrackedFiles(g, proj) {
		names[n] = true
	}
	out := []string{}
	for n := range names {
		s := Slash(n)
		if n != "" && !strings.HasPrefix(s, StateDir+"/") {
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// ChangedLines counts added plus removed lines since base, plus the lines of
// untracked text files.
func (g GitEnv) ChangedLines(proj, base string) int {
	total := 0
	if base != "" {
		for _, line := range strings.Split(g.Git(proj, "diff", "--numstat", base), "\n") {
			parts := strings.Split(line, "\t")
			if len(parts) >= 3 {
				for _, v := range parts[:2] {
					if isDigits(v) {
						n, _ := strconv.Atoi(v)
						total += n
					}
				}
			}
		}
	}
	for _, f := range untrackedFiles(g, proj) {
		if f == "" || strings.HasPrefix(Slash(f), StateDir+"/") {
			continue
		}
		file, err := os.Open(filepath.Join(proj, f))
		if err != nil {
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(file, 400000))
		file.Close()
		head := data
		if len(head) > 4096 {
			head = head[:4096]
		}
		if strings.IndexByte(string(head), 0) >= 0 {
			continue
		}
		total += strings.Count(string(data), "\n")
		if len(data) > 0 && data[len(data)-1] != '\n' {
			total++
		}
	}
	return total
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// DirtyPaths lists changed and untracked paths outside .legion.
func (g GitEnv) DirtyPaths(proj string) []string {
	out := g.Git(proj, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	var paths []string
	parts := strings.Split(out, "\x00")
	for i := 0; i < len(parts); {
		entry := parts[i]
		i++
		if len(entry) < 4 {
			continue
		}
		status, path := entry[:2], entry[3:]
		if status[0] == 'R' || status[0] == 'C' {
			i++
		}
		if !strings.HasPrefix(Slash(path), StateDir+"/") {
			paths = append(paths, Slash(path))
		}
	}
	return paths
}

func (g GitEnv) gitPath(proj, name string) string {
	out := strings.TrimSpace(g.Git(proj, "rev-parse", "--git-path", name))
	if out == "" {
		return ""
	}
	if filepath.IsAbs(out) {
		return out
	}
	return filepath.Join(proj, out)
}

func pathspecExcludes(ignore []string) []string {
	out := []string{":(exclude).legion", ":(exclude,glob).legion/**"}
	for _, g := range ignore {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		if !strings.Contains(g, "/") {
			g = "**/" + g
		}
		out = append(out, ":(exclude,glob)"+g)
	}
	return out
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// WorktreeTree returns the tree object of the working tree, built in a
// private copy of the index so the real index is never touched.
func (g GitEnv) WorktreeTree(proj string, ignore []string) string {
	gd := strings.TrimSpace(g.Git(proj, "rev-parse", "--absolute-git-dir"))
	if gd == "" {
		return ""
	}
	cache := filepath.Join(gd, "legion-index")
	tmp := fmt.Sprintf("%s.%d.%d", cache, os.Getpid(), time.Now().UnixMilli()%100000)
	defer os.Remove(tmp)
	src := ""
	if _, err := os.Stat(cache); err == nil {
		src = cache
	} else if real := g.gitPath(proj, "index"); real != "" {
		if _, err := os.Stat(real); err == nil {
			src = real
		}
	}
	if src != "" {
		if err := copyFile(src, tmp); err != nil {
			return ""
		}
		// git trusts an entry whose file was last changed before the index was
		// written, and it reads that time from the index file. A copy made now
		// would look newer than a change made in the second of the last check,
		// and a same-size change would be missed; so the copy keeps the time.
		if info, err := os.Stat(src); err == nil {
			_ = os.Chtimes(tmp, info.ModTime(), info.ModTime())
		}
	}
	env := []string{"GIT_INDEX_FILE=" + tmp}
	add := append([]string{"add", "-A", "--ignore-errors", "--", "."}, pathspecExcludes(ignore)...)
	_, _, _ = state.GitRun(proj, 60*time.Second, env, nil, add...)
	out, code, err := state.GitRun(proj, 30*time.Second, env, nil, "write-tree")
	if err != nil || code != 0 {
		return ""
	}
	tree := strings.TrimSpace(string(out))
	if tree != "" {
		_ = os.Rename(tmp, cache)
	}
	return tree
}

// Diagnostics: the manifest provider has no diagnostics.
func (g GitEnv) Diagnostics(paths []string, tree, proj string) map[string]any {
	return map[string]any{"status": "unavailable", "items": []any{}, "reason": "the manifest provider has no diagnostics"}
}

// Affected reports "ok" with nothing affected when no relevant path changed
// and "unavailable" otherwise: the manifest package discovery of seam.py is
// not part of this port.
func (g GitEnv) Affected(paths []string, tree, proj string) map[string]any {
	var cfg map[string]any
	if g.Config != nil {
		cfg = g.Config(proj)
	}
	ignore := IgnoreList(cfg)
	seen := map[string]bool{}
	for _, p := range paths {
		p = Slash(p)
		p = strings.TrimPrefix(p, "./")
		if p != "" && !Ignored(p, ignore) && !strings.HasPrefix(p, StateDir+"/") {
			seen[p] = true
		}
	}
	if len(seen) == 0 {
		return map[string]any{"status": "ok", "packages": []any{}, "tests": []any{}, "inputs": []any{},
			"provider": "manifest", "precision": "package"}
	}
	return map[string]any{"status": "unavailable", "packages": []any{}, "tests": []any{}, "inputs": []any{},
		"provider": "manifest", "precision": "package", "reason": "manifest package discovery is not available in the Go build"}
}

// DepthFromDiff has no router classifier here; the fallback rules apply.
// It is the router's classifier over the paths' own signals (packages, a new
// dependency, a public API), so the hooks and lg-verify size a change alike.
func (g GitEnv) DepthFromDiff(paths []string, changedLines int, packages []string, newDep, publicAPI bool, cfg map[string]any) (int, bool) {
	sig := route.DepthSignals(paths)
	if len(packages) == 0 {
		packages = sig.Packages
	}
	critical, _ := state.AsStrings(G(cfg, "depth.critical_paths", nil))
	ignore, _ := state.AsStrings(G(cfg, "verify.ignore", nil))
	switch route.DepthFromDiff(paths, changedLines, packages, newDep || sig.NewDependency, publicAPI || sig.PublicAPI,
		route.Config{CriticalPaths: critical, VerifyIgnore: ignore}) {
	case "L0":
		return 0, true
	case "L1":
		return 1, true
	case "L2":
		return 2, true
	case "L3":
		return 3, true
	}
	return 0, false
}

// SaveFullLog stores output under .legion/logs.
func (g GitEnv) SaveFullLog(text, proj, prefix string) string { return SaveLog(text, proj, prefix) }

// Squeeze shortens command output.
func (g GitEnv) Squeeze(text string, maxChars, head, tail int) string {
	return SqueezeText(text, maxChars, head, tail)
}

// NormPath returns path relative to proj, or an error when it is outside.
func (g GitEnv) NormPath(path, proj string) (string, error) {
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(proj, abs)
	}
	root, err := filepath.Abs(proj)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, filepath.Clean(abs))
	if err != nil || !filepath.IsLocal(rel) {
		return "", errors.New("path is outside the project")
	}
	return Slash(rel), nil
}

var _ Env = GitEnv{}
