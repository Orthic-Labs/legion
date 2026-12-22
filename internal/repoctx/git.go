package repoctx

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/state"
)

// gitRun runs git in dir. It returns stdout (raw bytes as a string), the exit
// code and whether git started at all. A zero timeout means no timeout.
func gitRun(dir string, timeout time.Duration, input []byte, args []string) (string, string, int, bool) {
	ctx := context.Background()
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.String(), stderr.String(), 0, true
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return stdout.String(), stderr.String(), exitErr.ExitCode(), true
	}
	return "", "", -1, false
}

// Git runs git in dir and returns its stdout without newline translation. It
// returns "" when git cannot run or exits non-zero (lg._git and store.git_run).
// A zero timeout means no timeout.
func Git(dir string, timeout time.Duration, args ...string) string {
	if out, ok := state.RepoFact(context.Background(), dir, args); ok {
		return out
	}
	out, _, code, started := gitRun(dir, timeout, nil, args)
	if !started || code != 0 {
		return ""
	}
	return out
}

// GitOutput runs git in dir and returns stdout whatever the exit code, as the
// Python tools do when they read git's stdout directly.
func GitOutput(dir string, args ...string) string {
	out, _, _, _ := gitRun(dir, 0, nil, args)
	return out
}

// GitWithInput runs git in dir with stdin input and returns stdout, stderr and
// the exit code (-1 when git did not start).
func GitWithInput(dir string, input []byte, args ...string) (string, string, int) {
	if input == nil {
		input = []byte{}
	}
	out, errOut, code, _ := gitRun(dir, 0, input, args)
	return out, errOut, code
}

// Run runs git the way repo._run does: stdout in text mode, returned only when
// the exit code is one of okCodes, otherwise "".
func Run(dir string, okCodes []int, args ...string) string {
	out, _, code, started := gitRun(dir, 0, nil, args)
	if !started {
		return ""
	}
	for _, ok := range okCodes {
		if code == ok {
			return NormalizeText(out)
		}
	}
	return ""
}

// repoGit is repo.git: git with a 10 second timeout and "" on failure.
func repoGit(proj string, args ...string) string {
	return Git(proj, 10*time.Second, args...)
}

// TopLevel returns the slash-separated git top level of start, or start itself
// when git reports none (store.toplevel).
func TopLevel(start string) string {
	out := strings.TrimSpace(Git(start, 2*time.Second, "rev-parse", "--show-toplevel"))
	if out != "" {
		return Slash(out)
	}
	return Slash(start)
}

// ProjectRoot mirrors lg.project_root for the current directory: the
// LEGION_PROJECT_DIR or CLAUDE_PROJECT_DIR override, else the git top level,
// else the working directory.
func ProjectRoot() (string, error) {
	if env := firstNonEmpty(os.Getenv("LEGION_PROJECT_DIR"), os.Getenv("CLAUDE_PROJECT_DIR")); env != "" {
		return Slash(env), nil
	}
	start, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return TopLevel(start), nil
}

// ProjectRootFor mirrors lg.project_root(cwd) for an explicit directory: its git
// top level, else the directory itself. The environment override does not apply.
func ProjectRootFor(cwd string) string {
	return TopLevel(cwd)
}

// IsGit reports whether proj is inside a git repository (lg._is_git).
func IsGit(proj string) bool {
	return strings.TrimSpace(Git(proj, 5*time.Second, "rev-parse", "--git-dir")) != ""
}

// CurrentBranch returns the abbreviated HEAD name (lg._current_branch).
func CurrentBranch(proj string) string {
	return strings.TrimSpace(Git(proj, 5*time.Second, "rev-parse", "--abbrev-ref", "HEAD"))
}

// HeadSha returns HEAD's full object name (lg._head_sha).
func HeadSha(proj string) string {
	return strings.TrimSpace(Git(proj, 5*time.Second, "rev-parse", "HEAD"))
}

// BaseBranch returns the default branch name used as the review base
// (lg._base_branch). It asks git where origin/HEAD points, then tries the
// usual candidates, and falls back to "HEAD".
func BaseBranch(proj string) string {
	refs := state.BaseRefs(func(args ...string) string { return Git(proj, 5*time.Second, args...) })
	return append(refs, "HEAD")[0]
}

// MergeBase returns the merge base of the base branch and HEAD, or HEAD when
// there is none (repo.merge_base).
func MergeBase(proj string) string {
	mb := strings.TrimSpace(repoGit(proj, "merge-base", BaseBranch(proj), "HEAD"))
	if mb == "" {
		return HeadSha(proj)
	}
	return mb
}

// generated names what Legion writes into its folder, that file included. The
// repository's own config, plans and policy there stay visible to git.
const (
	generated    = "logs/\nhandoff/\ncache/\nstate/\n.gitignore\n"
	oldGenerated = "logs/\nhandoff/\n"
)

// LegionDir creates and returns .legion (or .legion/sub) under proj and keeps
// what Legion generates there out of git. It writes the ignore file once, and
// again over the one an earlier release wrote, unless the repository tracks it.
func LegionDir(proj, sub string) (string, error) {
	dir := filepath.Join(proj, StateDir)
	if sub != "" {
		dir = filepath.Join(dir, sub)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	gi := filepath.Join(proj, StateDir, ".gitignore")
	have, err := os.ReadFile(gi)
	old := err == nil && strings.ReplaceAll(string(have), "\r\n", "\n") == oldGenerated &&
		strings.TrimSpace(repoGit(proj, "ls-files", "--", StateDir+"/.gitignore")) == ""
	if old || os.IsNotExist(err) {
		_ = os.WriteFile(gi, WriteText(generated), 0o644)
	}
	return dir, nil
}

// SaveFullLog writes text to .legion/logs under a timestamped name and returns
// its slash-separated path relative to proj (lg.save_full_log). Write failures
// are ignored, as in Python; only a failure to create the directory is returned.
func SaveFullLog(text, proj, prefix string) (string, error) {
	dir, err := LegionDir(proj, "logs")
	if err != nil {
		return "", err
	}
	sum := sha1.Sum([]byte(RunePrefix(text, 5000)))
	name := fmt.Sprintf("%s-%s-%s.log", prefix, time.Now().Format("20060102-150405"), hex.EncodeToString(sum[:])[:6])
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, WriteText(text), 0o644); err == nil {
		pruneLogs(dir)
	}
	rel, err := filepath.Rel(proj, path)
	if err != nil {
		return "", err
	}
	return Slash(rel), nil
}

// pruneLogs keeps the 200 newest .log files in dir, as save_full_log does.
func pruneLogs(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type logFile struct {
		path string
		mod  time.Time
	}
	var logs []logFile
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		logs = append(logs, logFile{filepath.Join(dir, e.Name()), info.ModTime()})
	}
	sort.SliceStable(logs, func(i, j int) bool { return logs[i].mod.Before(logs[j].mod) })
	if len(logs) > 200 {
		for _, old := range logs[:len(logs)-200] {
			_ = os.Remove(old.path)
		}
	}
}
