package install

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/Orthic-Labs/legion/internal/host"
)

// Doctor checks the install without changing anything and returns the exit
// code: 0 when every check passes. Host registration is reported as state
// lines, not failures: a host that is not installed is not a fault.
func (e *Env) Doctor() int {
	ok := true
	line := func(good bool, format string, args ...any) {
		ok = ok && good
		prefix := "ok   "
		if !good {
			prefix = "FAIL "
		}
		e.println(prefix+format, args...)
	}
	lookPath := e.LookPath
	if lookPath == nil {
		lookPath = func(string) (string, error) { return "", os.ErrNotExist }
	}
	_, gitErr := lookPath("git")
	line(gitErr == nil, "git on PATH")
	if e.Root == "" {
		line(false, "not running from an installed release")
		return 1
	}
	for _, rel := range []string{
		"share/legion/release.json", "share/legion/composition.json",
		"plugin/.claude-plugin/plugin.json", "plugin/.codex-plugin/plugin.json", "plugin/.antigravity-plugin/plugin.json", "plugin/.muse-plugin/plugin.json",
		".claude-plugin/marketplace.json", ".agents/plugins/marketplace.json",
		"plugin/hooks.json", "plugin/hooks/claude-hooks.json",
	} {
		raw, err := os.ReadFile(filepath.Join(e.Root, filepath.FromSlash(rel)))
		var doc any
		line(err == nil && json.Unmarshal(raw, &doc) == nil, "%s parses", rel)
	}
	for _, rel := range []string{"bin/" + e.exeName("legion"), "plugin/rules/AGENTS.md", "plugin/assets/logo.svg"} {
		info, err := os.Stat(filepath.Join(e.Root, filepath.FromSlash(rel)))
		line(err == nil && info.Mode().IsRegular(), "%s exists", rel)
	}
	codex := checkCodexHooks(filepath.Join(e.Root, "plugin"), e.GOOS)
	for _, problem := range codex.Problems {
		line(false, "codex hooks: %s", problem)
	}
	if len(codex.Problems) == 0 {
		line(true, "codex hooks: %d hooks on %s start %s", codex.Hooks, e.GOOS, strings.Join(codex.Launchers, ", "))
	}
	if tools, err := e.ToolNames(); err == nil {
		line(len(tools) > 0, "%d program in bin", len(tools))
	} else {
		line(false, "tools: %v", err)
	}
	if left := e.staleProgramsInBin(); len(left) > 0 {
		line(false, "bin holds programs of an earlier release that no longer exist as programs: %s; legion update removes them", strings.Join(left, ", "))
	}
	if top, err := e.repoTop(e.Cwd); err == nil {
		if chain, err := e.readChain(top); err == nil && chain != nil {
			dir, _ := e.hooksDir(top)
			current, has := e.configValue(top, "--local", true)
			now := ""
			if has {
				now = e.absHooksPath(top, current)
			}
			line(now == slash(dir), "core.hooksPath is %s (expected %s); legion install git --repair restores it", now, slash(dir))
			stale := StaleGitHooks(dir)
			line(len(stale) == 0, "git hooks call this release's program (stale: %s); legion install git --repair rewrites them", strings.Join(stale, ", "))
		}
	}
	if e.HostEnv != nil {
		for _, st := range host.HostStatuses(host.DefaultHosts(), e.HostEnv()) {
			detail := st.State
			if len(st.Evidence) > 0 && st.State != host.StateCurrent && st.State != host.StateNotDetected {
				detail += " (" + strings.Join(st.Evidence, "; ") + ")"
			}
			if len(st.Stray) > 0 {
				detail += " [stray state present]"
			}
			e.println("     %-12s %s", st.ID, detail)
		}
	}
	if ok {
		return 0
	}
	return 1
}

// staleProgramsInBin lists the lg-* files left in the installed bin directory.
// There is one executable now; a left-over lg-* program is a stale file.
func (e Env) staleProgramsInBin() []string {
	entries, err := os.ReadDir(filepath.Join(e.Root, "bin"))
	if err != nil {
		return nil
	}
	var left []string
	for _, ent := range entries {
		if !ent.IsDir() && strings.HasPrefix(ent.Name(), "lg-") {
			left = append(left, ent.Name())
		}
	}
	return left
}
