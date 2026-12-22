package host

import (
	"bytes"
	"encoding/json"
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

// emptyCodexDeadHooks takes Legion's own old commands out of Codex's user hook
// file. Before the plugin was the root of its files, setup wrote commands there
// that start <current>/core/hooks. Codex keeps its approvals by position
// (event:group:hook), so a group left empty stays: without it the hooks of other
// programs behind it would lose their approval. Measured with hooks/list.
func emptyCodexDeadHooks(raw []byte, current string) ([]byte, int, error) {
	if current == "" {
		return nil, 0, nil
	}
	old := strings.ToLower(filepath.ToSlash(current) + "/core/hooks/")
	dead := 0
	root, err := hostParseObject(raw)
	if err != nil {
		return nil, 0, err
	}
	for i := range root {
		if root[i].key != "hooks" {
			continue
		}
		events, err := hostParseObject(root[i].value)
		if err != nil {
			return nil, 0, err
		}
		for j := range events {
			var groups []json.RawMessage
			if err := json.Unmarshal(events[j].value, &groups); err != nil {
				return nil, 0, err
			}
			for k := range groups {
				group, err := hostParseObject(groups[k])
				if err != nil {
					return nil, 0, err
				}
				for m := range group {
					if group[m].key != "hooks" {
						continue
					}
					var hooks []json.RawMessage
					if err := json.Unmarshal(group[m].value, &hooks); err != nil {
						return nil, 0, err
					}
					kept := []json.RawMessage{}
					for _, hook := range hooks {
						var h struct {
							Command string `json:"command"`
						}
						_ = json.Unmarshal(hook, &h)
						if strings.Contains(strings.ToLower(strings.ReplaceAll(h.Command, `\`, "/")), old) {
							dead++
							continue
						}
						kept = append(kept, hook)
					}
					group[m].value = codexArray(kept)
				}
				groups[k] = hostEncodeObject(group)
			}
			events[j].value = codexArray(groups)
		}
		root[i].value = hostEncodeObject(events)
	}
	next, err := hostIndentJSON(hostEncodeObject(root))
	return next, dead, err
}

func codexArray(items []json.RawMessage) json.RawMessage {
	return append(append(json.RawMessage("["), bytes.Join(rawSlices(items), []byte(","))...), ']')
}

func rawSlices(items []json.RawMessage) [][]byte {
	out := make([][]byte, len(items))
	for i, item := range items {
		out[i] = item
	}
	return out
}
