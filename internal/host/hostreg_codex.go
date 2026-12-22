package host

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/updatecheck"
)

// codexForwarders is the number of earlier releases an open Codex session may
// have started on and still find its hook program.
const codexForwarders = 5

var codexForwarderFiles = []string{"core/hooks/legion-hook", "core/hooks/legion-hook.cmd", PluginIdentityName}

// PluginIdentityName is the file that names the release of a plugin copy.
const PluginIdentityName = "legion-release.json"

// forwardOpenCodexSessions keeps the hook program of the earlier plugin folders.
// Codex keeps its copy in a folder named by the version and deletes the others
// when it installs, and an open session goes on calling the folder it started
// with. The launcher finds the installed release by itself. Codex loads the
// highest version folder, so none above the installed release is made: after a
// rollback an open session needs a restart.
func forwardOpenCodexSessions(spec HostSpec, env HostEnv, before []string) error {
	source := env.SourceVersion()
	var earlier []string
	for _, version := range before {
		if order, ok := updatecheck.Compare(version, source); ok && order < 0 {
			earlier = append(earlier, version)
		}
	}
	sort.Slice(earlier, func(i, j int) bool {
		order, _ := updatecheck.Compare(earlier[i], earlier[j])
		return order > 0
	})
	if len(earlier) > codexForwarders {
		earlier = earlier[:codexForwarders]
	}
	cache := env.ConfigPath(spec.Probe.Directory)
	for _, version := range earlier {
		dir := filepath.Join(cache, version)
		if _, err := os.Stat(dir); err == nil {
			continue
		}
		for _, rel := range codexForwarderFiles {
			raw, err := os.ReadFile(filepath.Join(env.pluginDir(), filepath.FromSlash(rel)))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			path := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(path, raw, 0o755); err != nil {
				return err
			}
		}
	}
	return nil
}

// codexHookNotice says that Codex holds Legion's hooks back. Codex runs a
// plugin's hooks only after the user has approved them, and records that under
// the plugin's key. Only the user can give the approval.
func codexHookNotice(config string) string {
	if strings.Contains(config, `[hooks.state."`+codexPluginKey+`:`) {
		return ""
	}
	return "Codex does not run Legion's hooks yet: open Codex, type /hooks and approve the ones from legion"
}
