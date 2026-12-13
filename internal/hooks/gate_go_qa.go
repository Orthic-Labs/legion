package hooks

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var hgGoOutputFlag = hgRx(`^--?(c|o)(=|$)`)

// hgToplevel is store.toplevel: the git top level of dir, or "".
func hgToplevel(ctx context.Context, dir string) string {
	if dir == "" {
		return ""
	}
	return strings.TrimSpace(hgGit(ctx, dir, 5*time.Second, "rev-parse", "--show-toplevel"))
}

func hgSamePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	norm := func(p string) string {
		p = filepath.ToSlash(hgRealpath(filepath.FromSlash(p)))
		p = strings.TrimRight(p, "/")
		if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
			p = strings.ToLower(p)
		}
		return p
	}
	return norm(a) == norm(b)
}

// hgGoQAProblem ports checks.go_qa_problem (G20). Go QA is never submitted or
// cached by Legion: a direct "go test" is allowed only when RustRight's exact
// Class A verdict for this clean commit is green. A "cd" before the command
// moves the directory it runs in; "go -C", an unknown directory, another
// repository, an overlay, an alternate exec or toolexec are refused because
// the verdict could not describe what would run. go test -c and -o build a
// binary instead and are decided as builds by the caller.
func hgGoQAProblem(ctx context.Context, proj string, cfg map[string]any, entries []ShellEntry) string {
	here := proj
	for _, e := range entries {
		args := e.Argv
		if e.Exe == "cd" {
			target := ""
			if len(args) > 0 {
				target = args[len(args)-1]
			}
			if here != "" && target != "" && !strings.ContainsAny(target, "$~`") {
				p := target
				if !filepath.IsAbs(p) {
					p = filepath.Join(here, target)
				}
				here = hgRealpath(p)
			} else {
				here = ""
			}
			continue
		}
		if e.Exe != "go" {
			continue
		}
		if len(args) > 0 && (args[0] == "-C" || strings.HasPrefix(args[0], "-C=")) {
			return "Run Go from the module directory so Class A can be matched to its repository."
		}
		if len(args) == 0 || args[0] != "test" {
			continue
		}
		outputFlag := false
		for _, a := range args[1:] {
			if hgGoOutputFlag.MatchString(a) {
				outputFlag = true
			}
		}
		if outputFlag {
			continue
		}
		info, statErr := os.Stat(here)
		if here == "" || statErr != nil || !info.IsDir() || !hgSamePath(hgToplevel(ctx, here), hgToplevel(ctx, proj)) {
			return "Go QA needs Class A in the repository being tested."
		}
		for _, a := range args[1:] {
			for _, prefix := range []string{"-overlay", "--overlay", "-exec", "--exec", "-toolexec", "--toolexec"} {
				if strings.HasPrefix(a, prefix) {
					return "Go QA must use the code and tools checked by Class A."
				}
			}
		}
		if !hgGoQAVerified(ctx, proj, cfg) {
			return "Go QA needs green Class A on this clean commit. Run rightkit-gate --to check first."
		}
	}
	return ""
}

// hgGoQAVerified ports checks.go_qa_verified: a clean tree whose HEAD has a
// RustRight Class A verdict that passes every scan. The verdict file is the
// configured ladder.R0.verdict_file ({commit} is replaced), else the gate's
// own store under GATE_HOME or ~/.simple-gate.
func hgGoQAVerified(ctx context.Context, proj string, cfg map[string]any) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	if !filepath.IsAbs(proj) {
		return false
	}
	git := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = proj
		raw, err := cmd.Output()
		return strings.TrimSpace(string(raw)), err
	}
	dirty, err := git("status", "--porcelain=v1", "--untracked-files=all")
	if err != nil || dirty != "" {
		return false
	}
	identity, err := readLiveRunIdentity(ctx, proj)
	if err != nil || len(identity.commit) != 40 || len(identity.tree) != 40 {
		return false
	}
	common, err := git("rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || !filepath.IsAbs(common) {
		return false
	}
	common, err = filepath.EvalSymlinks(common)
	if err != nil {
		return false
	}
	common = strings.TrimRight(filepath.ToSlash(common), "/")
	if len(common) > 1 && common[1] == ':' {
		common = strings.ToLower(common[:1]) + common[1:]
	}
	digest := sha256.Sum256([]byte(common))
	key := hex.EncodeToString(digest[:8])
	var path string
	if configured := cfgString(cfg, "ladder.R0.verdict_file"); configured != "" {
		path = strings.ReplaceAll(configured, "{commit}", identity.commit)
		if !filepath.IsAbs(path) {
			path = filepath.Join(proj, path)
		}
	} else {
		home := os.Getenv("GATE_HOME")
		if home == "" {
			user, err := os.UserHomeDir()
			if err != nil {
				return false
			}
			home = filepath.Join(user, ".simple-gate")
		}
		if !filepath.IsAbs(home) {
			return false
		}
		path = filepath.Join(home, "verdicts", key, identity.commit+".json")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return matchesLiveVerdict(raw, identity.commit, identity.tree, key)
}
