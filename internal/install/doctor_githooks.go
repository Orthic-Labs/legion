package install

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// doctorGitHooks checks the git hooks git will actually run, in the repository
// the command is run in and in every repository this installation recorded
// hooks for. A hook that is missing, that Legion did not write, that is not the
// text this release writes, or that calls a program the active install does not
// have, is an error: it is not "current", and the commit or push it should
// check goes unchecked.
func (e *Env) doctorGitHooks(line func(bool, string, ...any)) {
	seen := map[string]bool{}
	type target struct {
		top string
		cwd bool
	}
	var targets []target
	if top, err := e.repoTop(e.Cwd); err == nil {
		seen[slash(top)] = true
		targets = append(targets, target{top: top, cwd: true})
	}
	for _, repo := range e.RecordedGitRepos() {
		if _, err := os.Stat(filepath.FromSlash(repo)); err != nil {
			e.println("     git hooks: %s is recorded but is not at that path; nothing to check there", repo)
			continue
		}
		top, err := e.repoTop(filepath.FromSlash(repo))
		if err != nil {
			line(false, "git hooks: %s: %v", repo, err)
			continue
		}
		if seen[slash(top)] {
			continue
		}
		seen[slash(top)] = true
		targets = append(targets, target{top: top})
	}
	for _, t := range targets {
		e.doctorGitRepo(t.top, t.cwd, line)
	}
}

func (e *Env) doctorGitRepo(top string, cwd bool, line func(bool, string, ...any)) {
	where := slash(top)
	dir, err := e.hooksDir(top)
	if err != nil {
		line(false, "git hooks in %s: %v", where, err)
		return
	}
	legionDir := slash(dir)
	chain, err := e.readChain(top)
	if err != nil {
		line(false, "git hooks in %s: %v; legion install git --repair --repo %s", where, err, shQuote(where))
		return
	}
	effective, hasEffective := e.gitOut(top, "config", "--get", "core.hooksPath")
	now := ""
	if hasEffective {
		now = e.absHooksPath(top, effective)
	}
	if chain == nil {
		if now == legionDir {
			line(false, "git hooks in %s: core.hooksPath points at %s but chain.json is missing, so git runs no hook there; legion install git --rollback --repo %s, then legion install git --repo %s", where, legionDir, shQuote(where), shQuote(where))
		} else if !cwd {
			e.println("     git hooks: not installed in %s (core.hooksPath is %s)", where, orUnset(now))
		}
		return
	}
	repair := "legion install git --repair --repo " + shQuote(where)
	line(now == legionDir, "core.hooksPath is %s (expected %s) in %s; git runs the hooks of that directory; %s restores it", orUnset(now), legionDir, where, repair)
	legacy := ProgramsOfEarlierLayout(e.Root, "lg-guard")
	for _, hook := range GitHooksOwn {
		path := filepath.Join(dir, hook)
		text, exists, owned, err := e.gitHookFile(dir, hook, chain.PreviousEffective)
		switch {
		case err != nil:
			line(false, "git hook %s in %s cannot be read: %v", hook, where, err)
			continue
		case !exists:
			line(false, "git hook %s is missing from %s, so git runs no Legion check at that step; %s writes it", hook, legionDir, repair)
			continue
		case !owned:
			line(false, "git hook %s in %s is not a hook Legion wrote, or it was edited since, so Legion's check is not in force at that step; move it aside, then %s", hook, legionDir, repair)
			continue
		}
		if info, err := os.Stat(path); err == nil && runtime.GOOS != "windows" && e.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
			line(false, "git hook %s in %s is not executable, and git skips a hook that is not; %s rewrites it", hook, legionDir, repair)
			continue
		}
		if text != e.GitShim(hook, chain.PreviousEffective) {
			why := "it is not the text this release writes (another install root, or an earlier release's form)"
			if hasLinePrefix(text, "LG_GUARD=") || hasLinePrefix(text, "LG_DECIDE=") {
				why = "it still calls the lg-guard and lg-decide programs of an earlier release directly, and the active release has none"
			}
			line(false, "git hook %s in %s is stale: %s; %s rewrites it", hook, legionDir, why, repair)
			continue
		}
		program, name := "legion", "legion guard"
		switch {
		case legacy && hook == "post-commit":
			program, name = "lg-decide", "lg-decide"
		case legacy:
			program, name = "lg-verify", "lg-verify --status"
		case hook == "post-commit":
			name = "legion decide"
		}
		bin := filepath.Join(e.Root, "bin", e.exeName(program))
		info, statErr := os.Stat(bin)
		if statErr == nil && info.Mode().IsRegular() {
			line(true, "git hook %s in %s calls %s; bin/%s exists in the active install", hook, where, name, e.exeName(program))
		} else {
			line(false, "git hook %s in %s calls %s, but the active install has no bin/%s; the check cannot run", hook, where, name, e.exeName(program))
		}
	}
	for _, hook := range previousHookNames(chain.PreviousEffective) {
		_, exists, owned, err := e.gitHookFile(dir, hook, chain.PreviousEffective)
		if err != nil || !exists || !owned {
			line(false, "the repository's own %s hook (%s) is not chained from %s, so git does not run it; %s", hook, chain.PreviousEffective, legionDir, repair)
		}
	}
}

func orUnset(value string) string {
	if value == "" {
		return "unset"
	}
	return value
}

func hasLinePrefix(text, prefix string) bool {
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, prefix) {
			return true
		}
	}
	return false
}
